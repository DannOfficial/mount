package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"mountstore/internal/domain"
	"mountstore/internal/repository"
	"mountstore/internal/security"
)

// Alur bukti penyelesaian Joki Rank:
//
//      admin "Tandai Selesai" -> CompleteOrder
//        -> pesanan joki TANPA bukti -> ErrEvidenceRequired (tidak selesai)
//           -> sesi telegram_upload_sessions dibuat untuk admin (bila via TG)
//           -> admin mengirim foto ke bot TG ATAU unggah dari panel admin
//        -> bukti tersimpan (order_evidence) -> pesanan otomatis diselesaikan
//        -> pelanggan dinotifikasi + bukti tampil di halaman pesanannya.
//
// Pengecualian: CompleteOrderException menyelesaikan tanpa bukti dengan alasan
// wajib + catatan audit (alur resmi untuk kasus khusus).

// ErrEvidenceRequired didefinisikan di internal/domain (dipakai lintas paket).

// UploadSessionTTL: masa berlaku sesi unggah Telegram.
const UploadSessionTTL = 24 * time.Hour

// EvidenceMaxBytes: ukuran maksimum satu berkas bukti (10 MB).
const EvidenceMaxBytes = 10 << 20

// sensitiveFieldAllowlist: nama field kredensial yang boleh dikumpulkan
// produk (hanya bersama flag sensitive=true pada konfigurasi field).
var sensitiveFieldAllowlist = map[string]bool{
	"account_password": true,
	"login_password":   true,
}

// evidenceMimeAllowed: jenis berkas bukti yang diterima.
func evidenceMimeAllowed(mimeType string) bool {
	switch strings.ToLower(strings.TrimSpace(mimeType)) {
	case "image/jpeg", "image/jpg", "image/png", "image/webp":
		return true
	}
	return false
}

// evidenceRoot: direktori penyimpanan bukti (di bawah root uploads).
func evidenceRoot() string {
	if root := os.Getenv("UPLOADS_DIR"); root != "" {
		return filepath.Join(root, "evidence")
	}
	if os.Getenv("VERCEL") != "" || os.Getenv("SERVERLESS") == "1" {
		return filepath.Join(os.TempDir(), "mountstore", "uploads", "evidence")
	}
	return filepath.Join("storage", "uploads", "evidence")
}

// SaveEvidenceFile menyimpan berkas bukti ke disk dengan nama acak aman dan
// mengembalikan path relatifnya.
func SaveEvidenceFile(orderID string, data []byte, mimeType string) (string, error) {
	if int64(len(data)) > EvidenceMaxBytes {
		return "", fmt.Errorf("ukuran berkas melebihi batas 10 MB")
	}
	if !evidenceMimeAllowed(mimeType) {
		return "", fmt.Errorf("jenis berkas tidak didukung (hanya JPG/PNG/WebP)")
	}
	ext := ".jpg"
	switch strings.ToLower(strings.TrimSpace(mimeType)) {
	case "image/png":
		ext = ".png"
	case "image/webp":
		ext = ".webp"
	}
	dir := filepath.Join(evidenceRoot(), orderID)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", fmt.Errorf("gagal menyiapkan direktori bukti: %w", err)
	}
	name := uuid.NewString() + ext
	full := filepath.Join(dir, name)
	if err := os.WriteFile(full, data, 0o640); err != nil {
		return "", fmt.Errorf("gagal menyimpan berkas bukti: %w", err)
	}
	return filepath.Join("evidence", orderID, name), nil
}

// EvidenceFilePath mengembalikan path absolut berkas bukti dari path relatif.
func EvidenceFilePath(relative string) (string, error) {
	clean := filepath.Clean(relative)
	if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return "", fmt.Errorf("path bukti tidak valid")
	}
	return filepath.Join(evidenceRoot(), strings.TrimPrefix(clean, "evidence"+string(os.PathSeparator))), nil
}

// orderNeedsEvidence: pesanan joki wajib menyertakan bukti penyelesaian.
func (s *CommerceService) orderNeedsEvidence(order *domain.Order) bool {
	if order == nil {
		return false
	}
	if s.settings != nil && !s.settings.Bool("joki_evidence_required", true) {
		return false
	}
	product, err := s.repo.FindProduct(order.ProductID)
	if err != nil || product == nil {
		// Produk terhapus: andalkan penanda mode snapshot pesanan.
		return order.FulfillmentMode == domain.FulfillmentManual && productLooksJoky(order.Destination)
	}
	return IsJokiProduct(product)
}

// IsJokiProduct: produk joki rank (nama mengandung "joki" atau konfigurasi
// joki aktif).
func IsJokiProduct(product *domain.Product) bool {
	if product == nil {
		return false
	}
	if strings.TrimSpace(product.JokiConfig) != "" {
		return true
	}
	haystack := strings.ToLower(product.Name + " " + product.Brand + " " + product.BrandSlug + " " + product.GroupName)
	return strings.Contains(haystack, "joki")
}

func productLooksJoky(text string) bool {
	return strings.Contains(strings.ToLower(text), "joki")
}

// AttachOrderEvidence menyimpan bukti baru; bila pesanan menunggu bukti maka
// pesanan otomatis diselesaikan + pelanggan dinotifikasi. Idempotent: berkas
// Telegram dengan file_id sama ditolak tanpa efek samping.
func (s *CommerceService) AttachOrderEvidence(orderID, uploadedBy, source, relativePath, fileID, mimeType string, sizeBytes int64, caption string) (*domain.OrderEvidence, error) {
	if _, err := s.repo.FindOrder(orderID, ""); err != nil {
		return nil, repository.ErrOrderNotFound
	}
	caption = strings.TrimSpace(caption)
	if len(caption) > 480 {
		caption = caption[:480]
	}
	evidence, err := s.repo.SaveOrderEvidence(orderID, uploadedBy, source, relativePath, fileID, mimeType, sizeBytes, caption)
	if err != nil {
		return nil, err
	}
	_ = s.repo.RecordOrderEvent(nil, orderID, "evidence_uploaded", uploadedBy, source, "Bukti penyelesaian diunggah ("+source+")")
	s.orderEvent("order_evidence", orderID)
	// Selesaikan sesi unggah aktif (bila ada) lalu coba selesaikan pesanan.
	if session, serr := s.repo.ActiveUploadSessionForOrder(orderID); serr == nil && session != nil {
		_ = s.repo.CompleteUploadSession(session.ID)
	}
	if res, cerr := s.CompleteOrder(orderID, uploadedBy, ""); cerr == nil && res.Changed {
		s.DeliverEvidenceToCustomer(orderID)
	} else if res.Order != nil && res.Order.Status == domain.OrderCompleted {
		// Sudah selesai sebelumnya: pastikan pelanggan tetap menerima bukti.
		s.DeliverEvidenceToCustomer(orderID)
	}
	return evidence, nil
}

// RequestCompletionEvidence mencatat permintaan bukti + membuat sesi unggah
// Telegram untuk admin terkait. Aman dipanggil berulang (sesi lama diganti).
func (s *CommerceService) RequestCompletionEvidence(orderID string, adminChatID int64) (*domain.TelegramUploadSession, error) {
	if adminChatID > 0 {
		session, err := s.repo.CreateUploadSession(orderID, adminChatID, UploadSessionTTL)
		if err != nil {
			return nil, err
		}
		_ = s.repo.RecordOrderEvent(nil, orderID, "evidence_requested", fmt.Sprintf("telegram:%d", adminChatID), "telegram", "Permintaan bukti penyelesaian dikirim ke admin Telegram")
		return session, nil
	}
	_ = s.repo.RecordOrderEvent(nil, orderID, "evidence_requested", "admin", "admin", "Menunggu bukti penyelesaian diunggah admin")
	return nil, nil
}

// CompleteOrderException: menyelesaikan pesanan joki TANPA bukti melalui
// alur pengecualian resmi — alasan wajib, sesi unggah dibatalkan, dan
// pengecualian dicatat di timeline + audit log.
func (s *CommerceService) CompleteOrderException(orderID, actorID, reason string) (orderWorkflowResult, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return orderWorkflowResult{}, fmt.Errorf("alasan pengecualian wajib diisi")
	}
	if len(reason) > 400 {
		reason = reason[:400]
	}
	res, err := s.CompleteOrder(orderID, actorID, "")
	if err != nil {
		if errors.Is(err, domain.ErrEvidenceRequired) {
			// Buka jalur pengecualian: tandai persetujuan eksplisit di
			// timeline, batalkan sesi unggah, lalu selesaikan.
			_ = s.repo.RecordOrderEvent(nil, orderID, "completion_exception", actorID, "", "Pengecualian tanpa bukti: "+reason)
			_ = s.repo.CancelUploadSessionsForOrder(orderID)
			res, err = s.completeOrderBypassEvidence(orderID, actorID)
			if err != nil {
				return res, err
			}
			res.Message = "Pesanan diselesaikan tanpa bukti (pengecualian tercatat)."
			s.afterOrderTransition(res, "Pesanan "+res.Order.OrderNumber+" selesai. Terima kasih sudah berbelanja di MOUNT STORE!", "")
			return res, nil
		}
		return res, err
	}
	return res, nil
}

// completeOrderBypassEvidence: transisi selesai untuk jalur pengecualian.
func (s *CommerceService) completeOrderBypassEvidence(orderID, actorID string) (orderWorkflowResult, error) {
	changed, order, err := s.repo.CompleteOrderWithDelivery(orderID, actorID, "")
	if err != nil {
		return orderWorkflowResult{}, err
	}
	return orderWorkflowResult{Order: order, Changed: changed}, nil
}

// DeliverEvidenceToCustomer: kirim notifikasi selesai + tautan bukti ke
// pelanggan (in-app + email). Idempotent — hanya mengirim sekali per pesanan
// (ditandai event customer_evidence_delivered).
func (s *CommerceService) DeliverEvidenceToCustomer(orderID string) {
	order, err := s.repo.FindOrder(orderID, "")
	if err != nil || order == nil || order.Status != domain.OrderCompleted {
		return
	}
	events, err := s.repo.ListOrderEvents(orderID, 200)
	if err != nil {
		return
	}
	for _, event := range events {
		if event.Event == "customer_evidence_delivered" {
			return
		}
	}
	evidence, err := s.repo.ListOrderEvidence(orderID)
	if err != nil || len(evidence) == 0 {
		return
	}
	if order.UserID != "" {
		_ = s.notify.Notify(order.UserID, "order_evidence", "Bukti pesanan "+order.OrderNumber+" siap",
			fmt.Sprintf("Pesanan %s sudah selesai. %d bukti hasil pengerjaan dapat dilihat di halaman pesananmu.", order.OrderNumber, len(evidence)))
	}
	_ = s.repo.RecordOrderEvent(nil, orderID, "customer_evidence_delivered", "", "", fmt.Sprintf("Bukti dikirim ke pelanggan (%d berkas)", len(evidence)))
	s.orderEvent("order_evidence_delivered", orderID)
}

// RevealOrderCredentials membuka kredensial tersegel untuk admin — akses
// tercatat di audit log. Hanya dipanggil dari endpoint admin ber-RBAC.
func (s *CommerceService) RevealOrderCredentials(orderID, actorUserID, actorName, ip string) (map[string]string, error) {
	order, err := s.repo.FindOrder(orderID, "")
	if err != nil {
		return nil, repository.ErrOrderNotFound
	}
	raw := map[string]string{}
	if err := json.Unmarshal([]byte(order.CustomerData), &raw); err != nil {
		return map[string]string{}, nil
	}
	revealed := map[string]string{}
	for key, value := range raw {
		if !security.IsSealedCredential(value) && !sensitiveFieldAllowlist[strings.ToLower(key)] {
			continue
		}
		plaintext, err := security.OpenCredentials(value)
		if err != nil {
			revealed[key] = "(gagal dekripsi: " + err.Error() + ")"
			continue
		}
		revealed[key] = plaintext
	}
	if len(revealed) > 0 {
		_ = s.repo.CreateAudit(&domain.AuditLog{
			ID: uuid.NewString(), UserID: actorUserID, Action: "order_credentials_reveal",
			Entity: "order", EntityID: order.OrderNumber,
			Detail: "Kredensial dilihat oleh " + actorName, IPAddress: ip, CreatedAt: time.Now().UTC(),
		})
		_ = s.repo.RecordOrderEvent(nil, orderID, "credentials_revealed", actorUserID, actorName, "Kredensial akun dilihat admin")
	}
	return revealed, nil
}

// MaskCustomerDataForDisplay: bentuk aman CustomerData untuk daftar admin,
// ekspor, dan log — kredensial selalu bermask.
func MaskCustomerDataForDisplay(customerData string) map[string]string {
	out := map[string]string{}
	raw := map[string]string{}
	if err := json.Unmarshal([]byte(customerData), &raw); err != nil {
		return out
	}
	for key, value := range raw {
		lower := strings.ToLower(key)
		credential := security.IsSealedCredential(value) ||
			sensitiveFieldAllowlist[lower] ||
			// Nama field warisan (sebelum fitur seal) tetap diperlakukan
			// rahasia: other_id/password pernah menyimpan plaintext.
			lower == "other_id" || lower == "password"
		if credential {
			if strings.TrimSpace(value) != "" {
				out[key] = security.CredentialPlaceholder
			}
			continue
		}
		out[key] = value
	}
	return out
}

// PurgeExpiredJokiCredentials menghapus kredensial tersegel dari pesanan
// yang selesai melewati masa retensi (default 7 hari, setting
// joki_credential_retention_days). Akses tercatat di audit log.
func (s *CommerceService) PurgeExpiredJokiCredentials() (int, error) {
	retentionDays := 7
	if s.settings != nil {
		if v := s.settings.Int("joki_credential_retention_days", 7); v > 0 {
			retentionDays = v
		}
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -retentionDays)
	var orders []domain.Order
	if err := s.repo.DB.Where("status = ? AND updated_at < ?", domain.OrderCompleted, cutoff).Find(&orders).Error; err != nil {
		return 0, err
	}
	purged := 0
	for _, order := range orders {
		raw := map[string]string{}
		if err := json.Unmarshal([]byte(order.CustomerData), &raw); err != nil {
			continue
		}
		changed := false
		for key, value := range raw {
			lower := strings.ToLower(key)
			passwordish := strings.Contains(lower, "password") || sensitiveFieldAllowlist[lower]
			if security.IsSealedCredential(value) {
				raw[key] = "(dihapus otomatis — masa retensi habis)"
				changed = true
			} else if passwordish && strings.TrimSpace(value) != "" && !strings.Contains(value, "dihapus otomatis") {
				// Nilai plaintext warisan (sebelum fitur seal) juga wajib
				// dihapus — tidak boleh tersisa di database tanpa batas waktu.
				raw[key] = "(dihapus otomatis — masa retensi habis)"
				changed = true
			}
		}
		if !changed {
			continue
		}
		encoded, err := json.Marshal(raw)
		if err != nil {
			continue
		}
		if err := s.repo.DB.Model(&domain.Order{}).Where("id = ?", order.ID).
			Update("customer_data", string(encoded)).Error; err != nil {
			continue
		}
		_ = s.repo.RecordOrderEvent(nil, order.ID, "credentials_purged", "system", "", "Kredensial akun dihapus setelah masa retensi")
		purged++
	}
	return purged, nil
}

// EvidenceMimeFromExtension menebak mime dari ekstensi berkas bukti.
func EvidenceMimeFromExtension(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	default:
		return "image/jpeg"
	}
}

// ReadEvidenceFile membaca isi berkas bukti untuk dikirim/disajikan.
func ReadEvidenceFile(relative string) ([]byte, string, error) {
	full, err := EvidenceFilePath(relative)
	if err != nil {
		return nil, "", err
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return nil, "", err
	}
	mimeType := mime.TypeByExtension(filepath.Ext(full))
	if mimeType == "" {
		mimeType = EvidenceMimeFromExtension(full)
	}
	return data, mimeType, nil
}
