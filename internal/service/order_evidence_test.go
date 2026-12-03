package service

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"mountstore/internal/config"
	"mountstore/internal/domain"
	"mountstore/internal/repository"
	"mountstore/internal/security"
)

// newEvidenceTestDB: DB SQLite terisolasi dengan skema alur bukti lengkap.
func newEvidenceTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "evidence.db")), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("buka db: %v", err)
	}
	if err := db.AutoMigrate(
		&domain.Order{}, &domain.Payment{}, &domain.OrderEvent{}, &domain.Product{}, &domain.User{},
		&domain.OrderEvidence{}, &domain.TelegramUploadSession{}, &domain.TelegramStagedPhoto{},
		&domain.Notification{}, &domain.AuditLog{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func newCommerceForEvidence(t *testing.T) (*CommerceService, *repository.Repository) {
	t.Helper()
	if err := security.ConfigureVault("kunci-uji-alur-bukti-minimal-32-karakter"); err != nil {
		t.Fatalf("vault: %v", err)
	}
	t.Setenv("UPLOADS_DIR", filepath.Join(t.TempDir(), "uploads"))
	repo := &repository.Repository{DB: newEvidenceTestDB(t)}
	cfg := &config.Config{}
	settings := NewSettingsService(repo, cfg)
	notify := NewNotificationService(repo, NewHub())
	commerce := NewCommerceService(repo, cfg, settings, notify, nil)
	return commerce, repo
}

func seedJokiOrder(t *testing.T, repo *repository.Repository, status string) *domain.Order {
	t.Helper()
	product := &domain.Product{
		ID: "prod-joki", Code: "JOKI-ML", Name: "Joki Rank Mobile Legends", Slug: "joki-rank-ml",
		CategoryID: "cat-1", SellingPrice: 150000, Status: "active", Visible: true,
		RequiredFields: `[{"name":"user_id","label":"User ID","required":true},{"name":"account_password","label":"Password Akun","type":"password","required":true,"sensitive":true}]`,
		JokiConfig:     `{"game":"Mobile Legends","requires_account":true}`,
	}
	if err := repo.DB.Create(product).Error; err != nil {
		t.Fatalf("seed produk: %v", err)
	}
	order := &domain.Order{
		ID: "order-joki", OrderNumber: "MS-20261203-JOKI0001", UserID: "user-1", ProductID: "prod-joki",
		Quantity: 1, UnitPrice: 150000, Total: 150000, Status: status, PaymentStatus: domain.PaymentPaid,
		FulfillmentMode: domain.FulfillmentManual,
		CustomerData:    `{"user_id":"12345678","account_password":"enc:v1:dummy"}`,
		IdempotencyKey:  "idem-joki-0001", Destination: "12345678",
	}
	if err := repo.DB.Create(order).Error; err != nil {
		t.Fatalf("seed order: %v", err)
	}
	return order
}

// Pesanan joki TIDAK boleh selesai tanpa bukti.
func TestCompleteJokiOrderRequiresEvidence(t *testing.T) {
	commerce, repo := newCommerceForEvidence(t)
	order := seedJokiOrder(t, repo, domain.OrderProcessing)

	_, err := commerce.CompleteOrder(order.ID, "admin-1", "")
	if !errors.Is(err, domain.ErrEvidenceRequired) {
		t.Fatalf("harus ErrEvidenceRequired, dapat %v", err)
	}
	fresh, _ := repo.FindOrder(order.ID, "")
	if fresh.Status != domain.OrderProcessing {
		t.Fatalf("status tidak boleh berubah tanpa bukti: %s", fresh.Status)
	}
}

// Bukti terlampir -> pesanan otomatis selesai + pelanggan menerima event.
func TestAttachEvidenceCompletesOrder(t *testing.T) {
	commerce, repo := newCommerceForEvidence(t)
	order := seedJokiOrder(t, repo, domain.OrderProcessing)

	relative, err := SaveEvidenceFile(order.ID, fakeJPEG(), "image/jpeg")
	if err != nil {
		t.Fatalf("simpan berkas: %v", err)
	}
	if _, err := commerce.AttachOrderEvidence(order.ID, "admin-1", "telegram", relative, "tg-file-1", "image/jpeg", 64, "hasil rank"); err != nil {
		t.Fatalf("attach: %v", err)
	}
	fresh, _ := repo.FindOrder(order.ID, "")
	if fresh.Status != domain.OrderCompleted {
		t.Fatalf("pesanan harus otomatis selesai: %s", fresh.Status)
	}
	evidence, _ := repo.ListOrderEvidence(order.ID)
	if len(evidence) != 1 {
		t.Fatalf("bukti harus tersimpan: %+v", evidence)
	}
	events, _ := repo.ListOrderEvents(order.ID, 50)
	found := map[string]bool{}
	for _, event := range events {
		found[event.Event] = true
	}
	if !found["evidence_uploaded"] || !found["customer_evidence_delivered"] {
		t.Fatalf("timeline kurang: %+v", found)
	}

	// Pesanan selesai + bukti cukup: CompleteOrder kini normal (idempotent).
	res, err := commerce.CompleteOrder(order.ID, "admin-1", "")
	if err != nil {
		t.Fatalf("complete setelah bukti: %v", err)
	}
	if res.Changed {
		t.Fatalf("penyelesaian kedua harus idempotent")
	}
}

// Duplikasi berkas Telegram dengan file_id sama ditolak.
func TestAttachDuplicateFileRejected(t *testing.T) {
	commerce, repo := newCommerceForEvidence(t)
	order := seedJokiOrder(t, repo, domain.OrderProcessing)

	relative, _ := SaveEvidenceFile(order.ID, fakeJPEG(), "image/jpeg")
	if _, err := commerce.AttachOrderEvidence(order.ID, "admin-1", "telegram", relative, "tg-file-dup", "image/jpeg", 64, ""); err != nil {
		t.Fatalf("attach pertama: %v", err)
	}
	relative2, _ := SaveEvidenceFile(order.ID, fakeJPEG(), "image/jpeg")
	if _, err := commerce.AttachOrderEvidence(order.ID, "admin-1", "telegram", relative2, "tg-file-dup", "image/jpeg", 64, ""); !errors.Is(err, repository.ErrDuplicateEvidence) {
		t.Fatalf("duplikat harus ditolak, dapat %v", err)
	}
	evidence, _ := repo.ListOrderEvidence(order.ID)
	if len(evidence) != 1 {
		t.Fatalf("bukti tidak boleh dobel: %+v", evidence)
	}
}

// Pengecualian tanpa bukti: alasan wajib + tercatat di timeline.
func TestCompleteOrderException(t *testing.T) {
	commerce, repo := newCommerceForEvidence(t)
	order := seedJokiOrder(t, repo, domain.OrderProcessing)

	if _, err := commerce.CompleteOrderException(order.ID, "admin-1", "  "); err == nil {
		t.Fatalf("alasan kosong harus ditolak")
	}
	res, err := commerce.CompleteOrderException(order.ID, "admin-1", "pelanggan minta cepat, hasil dikirim via chat")
	if err != nil {
		t.Fatalf("exception: %v", err)
	}
	if !res.Changed {
		t.Fatalf("exception harus menyelesaikan pesanan")
	}
	events, _ := repo.ListOrderEvents(order.ID, 50)
	found := false
	for _, event := range events {
		if event.Event == "completion_exception" {
			found = true
		}
	}
	if !found {
		t.Fatalf("pengecualian harus tercatat di timeline")
	}
}

// Sesi unggah Telegram: satu sesi aktif per pesanan, bisa dibatalkan.
func TestUploadSessionLifecycle(t *testing.T) {
	commerce, repo := newCommerceForEvidence(t)
	order := seedJokiOrder(t, repo, domain.OrderProcessing)

	if _, err := commerce.RequestCompletionEvidence(order.ID, 555001); err != nil {
		t.Fatalf("request: %v", err)
	}
	// Sesi kedua untuk pesanan yang sama mengganti yang pertama.
	if _, err := commerce.RequestCompletionEvidence(order.ID, 555001); err != nil {
		t.Fatalf("request ulang: %v", err)
	}
	sessions, err := repo.PendingUploadSessions(555001)
	if err != nil {
		t.Fatalf("pending: %v", err)
	}
	if len(sessions) != 1 {
		t.Fatalf("harus tepat satu sesi aktif, dapat %d", len(sessions))
	}
	if sessions[0].OrderID != order.ID {
		t.Fatalf("sesi salah pesanan: %+v", sessions[0])
	}
	ok, err := repo.CancelUploadSessionByID(sessions[0].ID, 555001)
	if err != nil || !ok {
		t.Fatalf("batal: ok=%v err=%v", ok, err)
	}
	sessions, _ = repo.PendingUploadSessions(555001)
	if len(sessions) != 0 {
		t.Fatalf("sesi batal harus hilang dari daftar aktif")
	}
}

// Field sensitif pada konfigurasi produk: nilai disegel saat checkout.
func TestValidatedCustomerFieldsSealsSensitiveValues(t *testing.T) {
	if err := security.ConfigureVault("kunci-uji-alur-bukti-minimal-32-karakter"); err != nil {
		t.Fatalf("vault: %v", err)
	}
	raw := `[{"name":"user_id","label":"User ID","required":true},{"name":"account_password","label":"Password","required":true,"sensitive":true}]`
	values := map[string]string{"user_id": "12345678", "account_password": "rahasiaKu123"}
	filtered, err := validatedCustomerFields(raw, values)
	if err != nil {
		t.Fatalf("validasi: %v", err)
	}
	if filtered["user_id"] != "12345678" {
		t.Fatalf("field biasa harus apa adanya")
	}
	if filtered["account_password"] == "rahasiaKu123" {
		t.Fatalf("password TIDAK boleh tersimpan plaintext")
	}
	if !security.IsSealedCredential(filtered["account_password"]) {
		t.Fatalf("password harus tersegel: %q", filtered["account_password"])
	}

	// Nama field sensitif di luar allowlist tetap ditolak.
	bad := `[{"name":"api_password","label":"X","required":true,"sensitive":true}]`
	if _, err := validatedCustomerFields(bad, map[string]string{"api_password": "x"}); err == nil {
		t.Fatalf("nama sensitif di luar allowlist harus ditolak")
	}
	// Field biasa bernama password tanpa flag tetap ditolak.
	bad2 := `[{"name":"account_password","label":"X","required":true}]`
	if _, err := validatedCustomerFields(bad2, map[string]string{"account_password": "x"}); err == nil {
		t.Fatalf("field password tanpa flag sensitive harus ditolak")
	}
}

// Masking data pelanggan untuk tampilan/ekspor.
func TestMaskCustomerDataForDisplay(t *testing.T) {
	masked := MaskCustomerDataForDisplay(`{"user_id":"12345678","account_password":"enc:v1:abc","zone_id":"2001"}`)
	if masked["user_id"] != "12345678" || masked["zone_id"] != "2001" {
		t.Fatalf("field biasa tidak boleh berubah: %+v", masked)
	}
	if masked["account_password"] != security.CredentialPlaceholder {
		t.Fatalf("kredensial harus bermask: %+v", masked)
	}
}

// Retensi: kredensial tersegel dihapus setelah masa retensi.
func TestPurgeExpiredJokiCredentials(t *testing.T) {
	commerce, repo := newCommerceForEvidence(t)
	order := seedJokiOrder(t, repo, domain.OrderCompleted)
	// Mundurkan updated_at melewati masa retensi (default 7 hari).
	if err := repo.DB.Model(&domain.Order{}).Where("id = ?", order.ID).
		Update("updated_at", "2026-01-01 00:00:00").Error; err != nil {
		t.Fatalf("backdate: %v", err)
	}
	purged, err := commerce.PurgeExpiredJokiCredentials()
	if err != nil {
		t.Fatalf("purge: %v", err)
	}
	if purged != 1 {
		t.Fatalf("1 pesanan harus dibersihkan, dapat %d", purged)
	}
	fresh, _ := repo.FindOrder(order.ID, "")
	if !containsString(fresh.CustomerData, "dihapus otomatis") {
		t.Fatalf("kredensial harus tergantikan penanda: %s", fresh.CustomerData)
	}
}

func fakeJPEG() []byte {
	// Header JPEG minimal + payload kecil (isi tidak diverifikasi di test).
	return append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, make([]byte, 60)...)
}

func containsString(haystack, needle string) bool {
	return len(haystack) >= len(needle) && (func() bool {
		for i := 0; i+len(needle) <= len(haystack); i++ {
			if haystack[i:i+len(needle)] == needle {
				return true
			}
		}
		return false
	})()
}
