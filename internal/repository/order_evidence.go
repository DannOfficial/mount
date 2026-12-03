package repository

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"mountstore/internal/domain"
)

// Bukti penyelesaian pesanan + sesi unggah Telegram (state mesin percakapan
// persisten). Semua operasi di sini idempotent dan aman dipanggil ulang.

// ErrDuplicateEvidence: berkas Telegram yang sama sudah pernah tersimpan.
var ErrDuplicateEvidence = errors.New("bukti dengan berkas yang sama sudah tersimpan")

// SaveOrderEvidence menyimpan satu bukti penyelesaian. fileID boleh nil
// (unggahan panel admin); untuk unggahan Telegram, duplikat fileID ditolak.
func (r *Repository) SaveOrderEvidence(orderID, uploadedBy, source, filePath, fileID, mimeType string, sizeBytes int64, caption string) (*domain.OrderEvidence, error) {
	evidence := &domain.OrderEvidence{
		ID: uuid.NewString(), OrderID: orderID, UploadedBy: uploadedBy, Source: source,
		FilePath: filePath, MimeType: mimeType, SizeBytes: sizeBytes, Caption: caption,
		CreatedAt: time.Now().UTC(),
	}
	if fileID != "" {
		evidence.FileID = &fileID
	}
	err := r.DB.Create(evidence).Error
	if err != nil && isUniqueViolation(err) {
		return nil, ErrDuplicateEvidence
	}
	if err != nil {
		return nil, err
	}
	return evidence, nil
}

// CountOrderEvidence menghitung bukti yang melekat pada pesanan.
func (r *Repository) CountOrderEvidence(orderID string) (int64, error) {
	var count int64
	err := r.DB.Model(&domain.OrderEvidence{}).Where("order_id = ?", orderID).Count(&count).Error
	return count, err
}

// ListOrderEvidence mengembalikan seluruh bukti pesanan (terbaru dulu).
func (r *Repository) ListOrderEvidence(orderID string) ([]domain.OrderEvidence, error) {
	var items []domain.OrderEvidence
	err := r.DB.Where("order_id = ?", orderID).Order("created_at DESC, id DESC").Find(&items).Error
	return items, err
}

// FindOrderEvidence mencari satu bukti berdasarkan ID-nya.
func (r *Repository) FindOrderEvidence(evidenceID string) (*domain.OrderEvidence, error) {
	var item domain.OrderEvidence
	if err := r.DB.Where("id = ?", evidenceID).First(&item).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrOrderNotFound
		}
		return nil, err
	}
	return &item, nil
}

// CreateUploadSession membuat sesi menunggu bukti untuk pesanan. Sesi aktif
// lama untuk pesanan yang sama dibatalkan dulu (indeks unik partial).
func (r *Repository) CreateUploadSession(orderID string, adminChatID int64, ttl time.Duration) (*domain.TelegramUploadSession, error) {
	var session *domain.TelegramUploadSession
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		if err := tx.Model(&domain.TelegramUploadSession{}).
			Where("order_id = ? AND state = ?", orderID, domain.UploadAwaiting).
			Updates(map[string]interface{}{"state": domain.UploadCancelled, "cancelled_at": now}).Error; err != nil {
			return err
		}
		session = &domain.TelegramUploadSession{
			ID: uuid.NewString(), OrderID: orderID, AdminChatID: adminChatID,
			State: domain.UploadAwaiting, CreatedAt: now, ExpiresAt: now.Add(ttl),
		}
		return tx.Create(session).Error
	})
	if err != nil {
		return nil, err
	}
	return session, nil
}

// PendingUploadSessions: daftar sesi menunggu bukti milik seorang admin
// (kedaluwarsa otomatis dibuang). Urutan: terbaru dulu.
func (r *Repository) PendingUploadSessions(adminChatID int64) ([]domain.TelegramUploadSession, error) {
	now := time.Now().UTC()
	r.expireStaleSessions(now)
	var sessions []domain.TelegramUploadSession
	err := r.DB.Where("admin_chat_id = ? AND state = ?", adminChatID, domain.UploadAwaiting).
		Order("created_at DESC").Find(&sessions).Error
	return sessions, err
}

// ActiveUploadSessionForOrder: sesi menunggu bukti milik pesanan (bila ada).
func (r *Repository) ActiveUploadSessionForOrder(orderID string) (*domain.TelegramUploadSession, error) {
	now := time.Now().UTC()
	r.expireStaleSessions(now)
	var session domain.TelegramUploadSession
	err := r.DB.Where("order_id = ? AND state = ? AND expires_at > ?", orderID, domain.UploadAwaiting, now).
		First(&session).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &session, nil
}

// CompleteUploadSession menandai sesi selesai.
func (r *Repository) CompleteUploadSession(sessionID string) error {
	now := time.Now().UTC()
	return r.DB.Model(&domain.TelegramUploadSession{}).Where("id = ? AND state = ?", sessionID, domain.UploadAwaiting).
		Updates(map[string]interface{}{"state": domain.UploadCompleted, "completed_at": now}).Error
}

// CancelUploadSessionsForOrder membatalkan semua sesi aktif milik pesanan
// (dipakai saat pesanan dibatalkan/ditolak/diselesaikan tanpa bukti).
func (r *Repository) CancelUploadSessionsForOrder(orderID string) error {
	now := time.Now().UTC()
	return r.DB.Model(&domain.TelegramUploadSession{}).
		Where("order_id = ? AND state = ?", orderID, domain.UploadAwaiting).
		Updates(map[string]interface{}{"state": domain.UploadCancelled, "cancelled_at": now}).Error
}

// CancelUploadSessionByID membatalkan satu sesi (perintah /batal).
func (r *Repository) CancelUploadSessionByID(sessionID string, adminChatID int64) (bool, error) {
	now := time.Now().UTC()
	res := r.DB.Model(&domain.TelegramUploadSession{}).
		Where("id = ? AND admin_chat_id = ? AND state = ?", sessionID, adminChatID, domain.UploadAwaiting).
		Updates(map[string]interface{}{"state": domain.UploadCancelled, "cancelled_at": now})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// expireStaleSessions menandai kedaluwarsa sesi yang lewat masa berlaku.
func (r *Repository) expireStaleSessions(now time.Time) {
	_ = r.DB.Model(&domain.TelegramUploadSession{}).
		Where("state = ? AND expires_at <= ?", domain.UploadAwaiting, now).
		Update("state", domain.UploadExpired).Error
}

// StagePhoto menyimpan foto sementara milik chat (menunggu pemilihan pesanan).
func (r *Repository) StagePhoto(chatID int64, fileID string, isDocument bool) (*domain.TelegramStagedPhoto, error) {
	photo := &domain.TelegramStagedPhoto{
		ID: uuid.NewString(), ChatID: chatID, FileID: fileID,
		IsDocument: isDocument, CreatedAt: time.Now().UTC(),
	}
	if err := r.DB.Create(photo).Error; err != nil {
		return nil, err
	}
	return photo, nil
}

// LatestStagedPhoto mengambil foto ter-staging terbaru milik chat lalu
// menghapusnya (konsumsi sekali).
func (r *Repository) LatestStagedPhoto(chatID int64) (*domain.TelegramStagedPhoto, error) {
	var photo domain.TelegramStagedPhoto
	err := r.DB.Where("chat_id = ?", chatID).Order("created_at DESC").First(&photo).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := r.DB.Delete(&domain.TelegramStagedPhoto{}, "id = ?", photo.ID).Error; err != nil {
		return nil, err
	}
	return &photo, nil
}

// CleanStaleStagedPhotos menghapus foto ter-staging lebih tua dari maxAge.
func (r *Repository) CleanStaleStagedPhotos(maxAge time.Duration) error {
	cutoff := time.Now().UTC().Add(-maxAge)
	return r.DB.Where("created_at < ?", cutoff).Delete(&domain.TelegramStagedPhoto{}).Error
}

// isUniqueViolation mendeteksi pelanggaran constraint unik SQLite/GORM.
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, gorm.ErrDuplicatedKey) || containsAny(err.Error(), "UNIQUE constraint failed", "constraint failed: UNIQUE")
}

func containsAny(haystack string, needles ...string) bool {
	for _, needle := range needles {
		if needle != "" && len(haystack) >= len(needle) && indexOf(haystack, needle) >= 0 {
			return true
		}
	}
	return false
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}
