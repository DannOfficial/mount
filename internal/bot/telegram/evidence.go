package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"mountstore/internal/bot/bridge"
)

// Alur bukti penyelesaian Joki Rank via Telegram:
//
//      admin menekan "Selesaikan" -> server menolak (ErrEvidenceRequired)
//        -> bot membuat sesi telegram_upload_sessions + meminta screenshot
//        -> admin mengirim foto/dokumen
//           - 1 sesi aktif  -> langsung dilampirkan ke pesanan itu
//           - >1 sesi aktif -> foto di-staging, admin memilih pesanan (tombol)
//        -> bukti tersimpan -> pesanan otomatis selesai -> pelanggan dinotifikasi
//
// Semua state hidup di database: restart bot tidak kehilangan sesi menunggu.

const evidenceMaxDownloadBytes = 10 << 20 // 10 MB

// registerEvidenceHandlers dipasang SEBELUM onAnyText agar pesan foto tidak
// ditelan handler teks.
func registerEvidenceHandlers(app *bot.Bot, m *Manager) {
	app.RegisterHandlerMatchFunc(func(u *models.Update) bool {
		if u.Message == nil {
			return false
		}
		return len(u.Message.Photo) > 0 || u.Message.Document != nil
	}, m.onEvidencePhoto)
}

// requestCompletionEvidence: kirim permintaan screenshot hasil ke admin.
func (m *Manager) requestCompletionEvidence(ctx context.Context, b *bot.Bot, chatID int64, ref string) {
	if m.bridge == nil {
		m.sendText(chatID, "Pesanan joki memerlukan bukti penyelesaian (screenshot hasil). Unggah melalui panel admin.")
		return
	}
	session, err := m.bridge.RequestEvidenceSession(ref, chatID)
	if err != nil {
		m.sendText(chatID, "Gagal: "+escapeHTML(err.Error()))
		return
	}
	text := fmt.Sprintf(
		"📸 <b>BUKTI PENYELESAIAN DIBUTUHKAN</b>\n\n"+
			"Order: <b>%s</b>\nProduk: %s\n\n"+
			"Kirim <b>screenshot hasil</b> (foto) ke chat ini sebagai balasan. "+
			"Bukti akan dilampirkan ke pesanan ini dan pesanan otomatis ditandai selesai setelah bukti diterima.\n\n"+
			"<i>Sesi unggah berlaku 24 jam. Ketik /batal untuk membatalkan.</i>",
		escapeHTML(session.OrderNumber), escapeHTML(truncateString(session.Product, 80)))
	rows := [][]models.InlineKeyboardButton{{
		{Text: "❌ Batalkan sesi unggah", CallbackData: "tg:ev:cancel:" + session.SessionID},
	}}
	_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
		ChatID:      chatID,
		Text:        text,
		ParseMode:   models.ParseModeHTML,
		ReplyMarkup: models.InlineKeyboardMarkup{InlineKeyboard: rows},
	})
}

// onEvidencePhoto: admin mengirim foto/dokumen bukti.
func (m *Manager) onEvidencePhoto(ctx context.Context, b *bot.Bot, update *models.Update) {
	msg := update.Message
	if msg == nil {
		return
	}
	chatID := msg.Chat.ID
	m.recordKnownChat(chatID)
	if !m.IsAdmin(chatID) {
		return // abaikan foto dari non-admin secara diam-diam
	}
	fileID, isDocument := evidenceFileOf(msg)
	if fileID == "" {
		return
	}
	sessions, err := m.bridge.EvidencePendingSessions(chatID)
	if err != nil {
		m.sendText(chatID, "Gagal membaca sesi unggah: "+escapeHTML(err.Error()))
		return
	}
	switch {
	case len(sessions) == 0:
		m.sendText(chatID, "Tidak ada permintaan bukti aktif. Gunakan tombol <b>Selesaikan</b> pada kartu pesanan joki dulu, atau /selesaikan &lt;nomor order&gt;.")
		return
	case len(sessions) == 1:
		m.processEvidenceUpload(ctx, b, chatID, sessions[0], fileID, isDocument, msg.Caption)
	default:
		// Beberapa sesi aktif: staging foto + minta pilih pesanan.
		if err := m.bridge.StageEvidencePhoto(chatID, fileID, isDocument); err != nil {
			m.sendText(chatID, "Gagal menyiapkan berkas: "+escapeHTML(err.Error()))
			return
		}
		var rows [][]models.InlineKeyboardButton
		for _, session := range sessions {
			rows = append(rows, []models.InlineKeyboardButton{{
				Text:         "📸 " + session.OrderNumber,
				CallbackData: "tg:ev:pick:" + session.SessionID,
			}})
		}
		rows = append(rows, []models.InlineKeyboardButton{{
			Text: "❌ Buang foto ini", CallbackData: "tg:ev:discard",
		}})
		_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
			ChatID:      chatID,
			Text:        "Kamu punya <b>" + fmt.Sprint(len(sessions)) + " permintaan bukti aktif</b>. Pilih pesanan untuk foto ini:",
			ParseMode:   models.ParseModeHTML,
			ReplyMarkup: models.InlineKeyboardMarkup{InlineKeyboard: rows},
		})
	}
}

// processEvidenceUpload: unduh berkas Telegram lalu lampirkan ke pesanan.
func (m *Manager) processEvidenceUpload(ctx context.Context, b *bot.Bot, chatID int64, session bridge.EvidenceSessionRow, fileID string, isDocument bool, caption string) {
	data, mimeType, err := m.downloadTelegramFile(ctx, b, fileID)
	if err != nil {
		m.sendText(chatID, "Gagal mengunduh berkas: "+escapeHTML(err.Error()))
		return
	}
	if isDocument && mimeType == "" {
		mimeType = "image/jpeg"
	}
	actor := fmt.Sprintf("telegram:%d", chatID)
	result, err := m.bridge.AttachOrderEvidence(session.OrderID, fileID, data, mimeType, caption, actor)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "sudah tersimpan") || strings.Contains(strings.ToLower(err.Error()), "duplikat") {
			m.sendText(chatID, "Bukti dengan berkas yang sama sudah tersimpan sebelumnya — tidak diduplikasi.")
			return
		}
		m.sendText(chatID, "Gagal menyimpan bukti: "+escapeHTML(err.Error()))
		return
	}
	text := fmt.Sprintf("✅ Bukti tersimpan untuk order <b>%s</b>.\n%s\nPelanggan akan menerima notifikasi penyelesaian.",
		escapeHTML(session.OrderNumber), escapeHTML(result))
	_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
		ChatID:    chatID,
		Text:      text,
		ParseMode: models.ParseModeHTML,
	})
}

// onEvidenceCallback: tombol ev:pick / ev:cancel / ev:discard.
func (m *Manager) onEvidenceCallback(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update.CallbackQuery == nil {
		return
	}
	chatID := m.chatID(update)
	data := strings.TrimPrefix(update.CallbackQuery.Data, "tg:ev:")
	parts := strings.Split(data, ":")
	switch parts[0] {
	case "discard":
		if _, _, ok, _ := m.bridge.TakeStagedEvidencePhoto(chatID); ok {
			m.answer(ctx, b, update, "Foto dibuang.")
		} else {
			m.answer(ctx, b, update, "Tidak ada foto tersimpan.")
		}
	case "cancel":
		if len(parts) < 2 {
			m.answer(ctx, b, update, "")
			return
		}
		ok, err := m.bridge.CancelEvidenceSessionByID(parts[1], chatID)
		if err != nil {
			m.answer(ctx, b, update, "Gagal membatalkan.")
			return
		}
		if ok {
			m.answer(ctx, b, update, "Sesi unggah dibatalkan.")
			m.sendText(chatID, "Sesi unggah bukti dibatalkan. Pesanan tetap menunggu bukti sebelum bisa diselesaikan.")
		} else {
			m.answer(ctx, b, update, "Sesi sudah tidak aktif.")
		}
	case "pick":
		if len(parts) < 2 {
			m.answer(ctx, b, update, "")
			return
		}
		m.answer(ctx, b, update, "Memproses foto...")
		sessions, err := m.bridge.EvidencePendingSessions(chatID)
		if err != nil {
			m.sendText(chatID, "Gagal membaca sesi: "+escapeHTML(err.Error()))
			return
		}
		var target *bridge.EvidenceSessionRow
		for i := range sessions {
			if sessions[i].SessionID == parts[1] {
				target = &sessions[i]
				break
			}
		}
		if target == nil {
			m.sendText(chatID, "Sesi unggah tidak ditemukan atau sudah tidak aktif.")
			return
		}
		fileID, isDocument, ok, err := m.bridge.TakeStagedEvidencePhoto(chatID)
		if err != nil || !ok {
			m.sendText(chatID, "Foto tidak ditemukan — kirim ulang fotonya lalu pilih pesanan lagi.")
			return
		}
		m.processEvidenceUpload(ctx, b, chatID, *target, fileID, isDocument, "")
	}
}

// downloadTelegramFile mengunduh isi berkas (foto/dokumen) dari server
// Telegram dengan batas ukuran.
func (m *Manager) downloadTelegramFile(ctx context.Context, b *bot.Bot, fileID string) ([]byte, string, error) {
	file, err := b.GetFile(ctx, &bot.GetFileParams{FileID: fileID})
	if err != nil {
		return nil, "", err
	}
	link := b.FileDownloadLink(file)
	if link == "" {
		return nil, "", errors.New("tautan unduhan berkas kosong")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, "", err
	}
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("unduhan berkas gagal (HTTP %d)", resp.StatusCode)
	}
	limited := io.LimitReader(resp.Body, evidenceMaxDownloadBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, "", err
	}
	if len(data) > evidenceMaxDownloadBytes {
		return nil, "", errors.New("ukuran berkas melebihi 10 MB")
	}
	mimeType := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if idx := strings.Index(mimeType, ";"); idx > 0 {
		mimeType = mimeType[:idx]
	}
	return data, mimeType, nil
}

// evidenceFileOf mengambil file_id terbaik dari pesan foto/dokumen.
func evidenceFileOf(msg *models.Message) (string, bool) {
	if msg == nil {
		return "", false
	}
	if len(msg.Photo) > 0 {
		// PhotoSize terakhir = resolusi tertinggi.
		return msg.Photo[len(msg.Photo)-1].FileID, false
	}
	if msg.Document != nil {
		mimeType := strings.ToLower(msg.Document.MimeType)
		if mimeType == "image/jpeg" || mimeType == "image/jpg" || mimeType == "image/png" || mimeType == "image/webp" {
			return msg.Document.FileID, true
		}
	}
	return "", false
}

// onEvidenceStatus (/bukti): daftar sesi unggah aktif milik admin.
func (m *Manager) onEvidenceStatus(ctx context.Context, b *bot.Bot, update *models.Update) {
	chatID := m.chatID(update)
	if chatID == 0 || !m.requireAdmin(chatID) {
		return
	}
	sessions, err := m.bridge.EvidencePendingSessions(chatID)
	if err != nil {
		m.sendText(chatID, "Gagal membaca sesi unggah: "+escapeHTML(err.Error()))
		return
	}
	if len(sessions) == 0 {
		m.sendText(chatID, "Tidak ada permintaan bukti aktif. Pesanan joki akan meminta bukti saat kamu menekan <b>Selesaikan</b>.")
		return
	}
	var sb strings.Builder
	sb.WriteString("📸 <b>PERMINTAAN BUKTI AKTIF</b>\n\n")
	for _, session := range sessions {
		fmt.Fprintf(&sb, "• <b>%s</b> — %s\n", escapeHTML(session.OrderNumber), escapeHTML(truncateString(session.Product, 60)))
	}
	sb.WriteString("\nKirim foto untuk melampirkan bukti. /batal untuk membatalkan semua sesi.")
	m.sendText(chatID, sb.String())
}

// onEvidenceCancel (/batal): batalkan semua sesi unggah admin.
func (m *Manager) onEvidenceCancel(ctx context.Context, b *bot.Bot, update *models.Update) {
	chatID := m.chatID(update)
	if chatID == 0 || !m.requireAdmin(chatID) {
		return
	}
	sessions, err := m.bridge.EvidencePendingSessions(chatID)
	if err != nil {
		m.sendText(chatID, "Gagal membaca sesi unggah.")
		return
	}
	cancelled := 0
	for _, session := range sessions {
		if ok, _ := m.bridge.CancelEvidenceSessionByID(session.SessionID, chatID); ok {
			cancelled++
		}
	}
	if cancelled == 0 {
		m.sendText(chatID, "Tidak ada sesi unggah aktif untuk dibatalkan.")
		return
	}
	m.sendText(chatID, fmt.Sprintf("%d sesi unggah bukti dibatalkan. Pesanan terkait tetap menunggu bukti sebelum bisa diselesaikan (atau selesaikan dengan pengecualian dari panel admin).", cancelled))
}
