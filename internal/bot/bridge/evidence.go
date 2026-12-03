package bridge

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"mountstore/internal/domain"
)

// Bukti penyelesaian + sesi unggah Telegram dari sisi bot. Bot membuka DB
// toko lewat Bridge (SQLite WAL) sehingga state percakapan tetap hidup
// walau bot/server direstart.

// EvidenceSessionRow: sesi menunggu bukti + info pesanannya.
type EvidenceSessionRow struct {
	SessionID   string
	OrderID     string
	OrderNumber string
	Product     string
	Status      string
	ExpiresAt   time.Time
}

// RequestEvidenceSession membuat (atau mengganti) sesi menunggu bukti untuk
// pesanan milik admin chat tertentu. Mengembalikan info sesi + pesanan.
func (b *Bridge) RequestEvidenceSession(ref string, adminChatID int64) (*EvidenceSessionRow, error) {
	if b == nil || b.store == nil {
		return nil, errors.New("bridge database tidak tersedia")
	}
	order, err := b.OrderDetail(ref)
	if err != nil {
		order, err = b.OrderDetailByID(ref)
		if err != nil {
			return nil, errors.New("order tidak ditemukan")
		}
	}
	now := time.Now().UTC()
	if _, err := b.store.Exec(
		`UPDATE telegram_upload_sessions SET state = ?, cancelled_at = ?
                 WHERE order_id = ? AND state = ?`,
		domain.UploadCancelled, now, order.ID, domain.UploadAwaiting); err != nil {
		return nil, err
	}
	sessionID := newBridgeUUID()
	expires := now.Add(24 * time.Hour)
	if _, err := b.store.Exec(
		`INSERT INTO telegram_upload_sessions (id, order_id, admin_chat_id, state, created_at, expires_at)
                 VALUES (?, ?, ?, ?, ?, ?)`,
		sessionID, order.ID, adminChatID, domain.UploadAwaiting, now, expires); err != nil {
		return nil, err
	}
	if _, err := b.store.Exec(
		`INSERT INTO order_events (id, order_id, event, actor_id, actor_name, note, created_at)
                 VALUES (?, ?, 'evidence_requested', ?, 'telegram', 'Permintaan bukti penyelesaian dikirim ke admin Telegram', ?)`,
		newBridgeUUID(), order.ID, fmt.Sprintf("telegram:%d", adminChatID), now); err != nil {
		return nil, err
	}
	return &EvidenceSessionRow{
		SessionID: sessionID, OrderID: order.ID, OrderNumber: order.Number,
		Product: order.Product, Status: domain.UploadAwaiting, ExpiresAt: expires,
	}, nil
}

// EvidencePendingSessions: daftar sesi menunggu bukti milik admin (belum
// kedaluwarsa), terbaru dulu.
func (b *Bridge) EvidencePendingSessions(adminChatID int64) ([]EvidenceSessionRow, error) {
	if b == nil || b.store == nil {
		return nil, errors.New("bridge database tidak tersedia")
	}
	now := time.Now().UTC()
	// Lewatkan sesi kedaluwarsa secara malas.
	if _, err := b.store.Exec(
		`UPDATE telegram_upload_sessions SET state = ? WHERE state = ? AND expires_at <= ?`,
		domain.UploadExpired, domain.UploadAwaiting, now); err != nil {
		return nil, err
	}
	rows, err := b.store.Query(`
                SELECT s.id, s.order_id, o.order_number, COALESCE(p.name, o.destination, ''), s.expires_at
                  FROM telegram_upload_sessions s
                  JOIN orders o ON o.id = s.order_id
                  LEFT JOIN products p ON p.id = o.product_id
                 WHERE s.admin_chat_id = ? AND s.state = ?
                 ORDER BY s.created_at DESC LIMIT 10`, adminChatID, domain.UploadAwaiting)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EvidenceSessionRow
	for rows.Next() {
		var row EvidenceSessionRow
		var expires string
		if err := rows.Scan(&row.SessionID, &row.OrderID, &row.OrderNumber, &row.Product, &expires); err != nil {
			return nil, err
		}
		if parsed, err := time.Parse(time.RFC3339, expires); err == nil {
			row.ExpiresAt = parsed
		} else if parsed, err := time.Parse("2006-01-02 15:04:05.999999999-07:00", expires); err == nil {
			row.ExpiresAt = parsed
		} else {
			row.ExpiresAt = time.Time{}
		}
		row.Status = domain.UploadAwaiting
		out = append(out, row)
	}
	return out, rows.Err()
}

// CancelEvidenceSessionByID membatalkan sesi (perintah /batal admin).
func (b *Bridge) CancelEvidenceSessionByID(sessionID string, adminChatID int64) (bool, error) {
	if b == nil || b.store == nil {
		return false, errors.New("bridge database tidak tersedia")
	}
	res, err := b.store.Exec(
		`UPDATE telegram_upload_sessions SET state = ?, cancelled_at = ?
                 WHERE id = ? AND admin_chat_id = ? AND state = ?`,
		domain.UploadCancelled, time.Now().UTC(), sessionID, adminChatID, domain.UploadAwaiting)
	if err != nil {
		return false, err
	}
	affected, _ := res.RowsAffected()
	return affected > 0, nil
}

// StageEvidencePhoto menyimpan foto sementara (menunggu pemilihan pesanan).
func (b *Bridge) StageEvidencePhoto(chatID int64, fileID string, isDocument bool) error {
	if b == nil || b.store == nil {
		return errors.New("bridge database tidak tersedia")
	}
	_, err := b.store.Exec(
		`INSERT INTO telegram_staged_photos (id, chat_id, file_id, is_document, created_at)
                 VALUES (?, ?, ?, ?, ?)`,
		newBridgeUUID(), chatID, fileID, boolToInt(isDocument), time.Now().UTC())
	return err
}

// TakeStagedEvidencePhoto mengambil foto ter-staged terbaru chat lalu menghapusnya.
func (b *Bridge) TakeStagedEvidencePhoto(chatID int64) (fileID string, isDocument bool, ok bool, err error) {
	if b == nil || b.store == nil {
		return "", false, false, errors.New("bridge database tidak tersedia")
	}
	row := b.store.QueryRow(
		`SELECT id, file_id, is_document FROM telegram_staged_photos
                 WHERE chat_id = ? ORDER BY created_at DESC LIMIT 1`, chatID)
	var id string
	var doc int
	if err := row.Scan(&id, &fileID, &doc); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, false, nil
		}
		return "", false, false, err
	}
	if _, err := b.store.Exec(`DELETE FROM telegram_staged_photos WHERE id = ?`, id); err != nil {
		return "", false, false, err
	}
	return fileID, doc == 1, true, nil
}

// AttachOrderEvidence meneruskan berkas bukti ke aksi service (menyimpan
// berkas, menyelesaikan sesi, menyelesaikan pesanan, memberi tahu pelanggan).
func (b *Bridge) AttachOrderEvidence(ref, fileID string, data []byte, mimeType, caption, actor string) (string, error) {
	if b == nil {
		return "", errors.New("bridge tidak tersedia")
	}
	order, err := b.OrderDetail(ref)
	if err != nil {
		order, err = b.OrderDetailByID(ref)
		if err != nil {
			return "", errors.New("order tidak ditemukan")
		}
	}
	actions := orderActions.Load()
	if actions == nil || actions.AttachEvidence == nil {
		return "", errors.New("aksi unggah bukti belum tersedia")
	}
	return actions.AttachEvidence(order.ID, fileID, data, mimeType, caption, actor)
}

func newBridgeUUID() string {
	return domain.NewID()
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
