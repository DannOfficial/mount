package service

import (
        "context"
        "database/sql"
        "encoding/base64"
        "encoding/json"
        "errors"
        "fmt"
        _ "github.com/glebarez/go-sqlite"
        "github.com/google/uuid"
        "gorm.io/gorm"
        "io"
        "log"
        "mountstore/internal/config"
        "mountstore/internal/database"
        "mountstore/internal/domain"
        "mountstore/internal/repository"
        "net/http"
        "net/url"
        "os"
        "path/filepath"
        "strings"
        "time"
        "unicode"
)

type restoreOperations struct {
        open      func(string) (*gorm.DB, error)
        close     func(*gorm.DB) error
        copy      func(string, string) error
        rename    func(string, string) error
        remove    func(string) error
        integrity func(*gorm.DB) (string, error)
}

func defaultRestoreOperations() restoreOperations {
        return restoreOperations{
                open: database.Open, close: database.Close, copy: copyFile,
                rename: os.Rename, remove: os.Remove, integrity: database.IntegrityCheck,
        }
}

type AdminService struct {
        repo     *repository.Repository
        cfg      *config.Config
        hub      *Hub
        settings *SettingsService
        restore  restoreOperations
}

func NewAdminService(repo *repository.Repository, cfg *config.Config, hub *Hub, settings *SettingsService) *AdminService {
        return &AdminService{repo: repo, cfg: cfg, hub: hub, settings: settings, restore: defaultRestoreOperations()}
}

type ProductInput struct {
        Code           string `json:"code"`
        Name           string `json:"name"`
        CategoryID     string `json:"category_id"`
        Description    string `json:"description"`
        ImageURL       string `json:"image_url"`
        Brand          string `json:"brand"`
        SupplierType   string `json:"supplier_type"`
        ProductType    string `json:"product_type"`
        SupplierID     string `json:"supplier_id"`
        SupplierSKU    string `json:"supplier_sku"`
        CapitalPrice   int64  `json:"capital_price"`
        SellingPrice   int64  `json:"selling_price"`
        Stock          int    `json:"stock"`
        UnlimitedStock bool   `json:"unlimited_stock"`
        Status         string `json:"status"`
        Visible        bool   `json:"visible"`
        Featured       bool   `json:"featured"`
        Popular        bool   `json:"popular"`
        RequiredFields string `json:"required_fields"`
        FulfillmentMode string `json:"fulfillment_mode"`
}

func (s *AdminService) SaveProduct(id string, input ProductInput) (*domain.Product, error) {
        input.Code = strings.TrimSpace(input.Code)
        input.Name = strings.TrimSpace(input.Name)
        input.Brand = strings.TrimSpace(input.Brand)
        input.SupplierType = strings.TrimSpace(input.SupplierType)
        if input.Code == "" || input.Name == "" || input.CategoryID == "" {
                return nil, fmt.Errorf("kode, nama, dan kategori wajib diisi")
        }
        if len([]rune(input.Brand)) > 100 || len([]rune(input.SupplierType)) > 100 {
                return nil, fmt.Errorf("merek dan tipe supplier maksimum 100 karakter")
        }
        if input.SellingPrice <= 0 || input.CapitalPrice < 0 || input.Stock < 0 {
                return nil, fmt.Errorf("harga dan stok tidak valid")
        }
        if input.UnlimitedStock {
                input.Stock = 0
        }
        if input.RequiredFields == "" {
                input.RequiredFields = "[]"
        }
        var fields []map[string]interface{}
        if err := json.Unmarshal([]byte(input.RequiredFields), &fields); err != nil {
                return nil, fmt.Errorf("required_fields harus JSON array")
        }
        if input.ProductType == "" {
                input.ProductType = "prepaid"
        }
        if input.Status == "" {
                input.Status = "active"
        }
        now := time.Now().UTC()
        var supplierID *string
        if input.SupplierID != "" {
                supplierID = &input.SupplierID
        }
        product := &domain.Product{ID: id, Code: input.Code, Name: input.Name, Slug: slugify(input.Name + "-" + input.Code), CategoryID: input.CategoryID, Description: input.Description, ImageURL: input.ImageURL, Brand: input.Brand, SupplierType: input.SupplierType, ProductType: input.ProductType, SupplierID: supplierID, SupplierSKU: input.SupplierSKU, CapitalPrice: input.CapitalPrice, SellingPrice: input.SellingPrice, Stock: input.Stock, UnlimitedStock: input.UnlimitedStock, Status: input.Status, Visible: input.Visible, Featured: input.Featured, Popular: input.Popular, RequiredFields: input.RequiredFields, FulfillmentMode: normalizeFulfillmentMode(input.FulfillmentMode), UpdatedAt: now}
        if id == "" {
                product.ID = uuid.NewString()
                product.CreatedAt = now
                if err := s.repo.SaveProduct(product); err != nil {
                        return nil, err
                }
        } else {
                existing, err := s.repo.FindProduct(id)
                if err != nil {
                        return nil, err
                }
                product.CreatedAt = existing.CreatedAt
                product.Sold = existing.Sold
                if err := s.repo.SaveProduct(product); err != nil {
                        return nil, err
                }
        }
        if input.SupplierID != "" && input.SupplierSKU != "" {
                _ = s.repo.SaveSupplierProduct(&domain.SupplierProduct{ID: uuid.NewString(), SupplierID: input.SupplierID, ProductID: product.ID, SupplierSKU: input.SupplierSKU, Cost: input.CapitalPrice, Stock: input.Stock, UnlimitedStock: input.UnlimitedStock, Status: "mapped", LastSyncedAt: &now})
        }
        return product, nil
}
func (s *AdminService) DeleteProduct(id string) error {
        if _, err := s.repo.FindProduct(id); err != nil {
                return err
        }
        return s.repo.DeleteProduct(id)
}
func (s *AdminService) DeleteCategory(id string) error {
        return s.repo.DeleteCategory(id)
}
func slugify(value string) string {
        value = strings.ToLower(value)
        var builder strings.Builder
        dash := false
        for _, r := range value {
                if unicode.IsLetter(r) || unicode.IsDigit(r) {
                        builder.WriteRune(r)
                        dash = false
                } else if !dash {
                        builder.WriteByte('-')
                        dash = true
                }
        }
        return strings.Trim(builder.String(), "-")
}

type CategoryInput struct {
        Name        string `json:"name"`
        Description string `json:"description"`
        Icon        string `json:"icon"`
        SortOrder   int    `json:"sort_order"`
        Active      bool   `json:"active"`
}

func (s *AdminService) SaveCategory(id string, input CategoryInput) (*domain.Category, error) {
        if strings.TrimSpace(input.Name) == "" {
                return nil, fmt.Errorf("nama kategori wajib diisi")
        }
        now := time.Now().UTC()
        category := &domain.Category{ID: id, Name: strings.TrimSpace(input.Name), Slug: slugify(input.Name), Description: input.Description, Icon: input.Icon, SortOrder: input.SortOrder, Active: input.Active, UpdatedAt: now}
        if id == "" {
                category.ID = uuid.NewString()
                category.CreatedAt = now
        }
        return category, s.repo.SaveCategory(category)
}

type SupplierInput struct {
        Enabled        bool   `json:"enabled"`
        Priority       int    `json:"priority"`
        Primary        bool   `json:"primary"`
        BaseURL        string `json:"base_url"`
        TimeoutSeconds int    `json:"timeout_seconds"`
        RetryCount     int    `json:"retry_count"`
}

func (s *AdminService) SaveSupplier(id string, input SupplierInput) (*domain.Supplier, error) {
        supplier, err := s.repo.FindSupplier(id)
        if err != nil {
                return nil, err
        }
        if input.TimeoutSeconds < 5 || input.TimeoutSeconds > 120 {
                return nil, fmt.Errorf("timeout harus 5-120 detik")
        }
        supplier.Enabled = input.Enabled
        supplier.Priority = input.Priority
        supplier.Primary = input.Primary
        if input.BaseURL != "" {
                supplier.BaseURL = strings.TrimRight(input.BaseURL, "/")
        }
        supplier.TimeoutSeconds = input.TimeoutSeconds
        supplier.RetryCount = input.RetryCount
        supplier.UpdatedAt = time.Now().UTC()
        return supplier, s.repo.SaveSupplier(supplier)
}

type MarqueeInput struct {
        Text      string `json:"text"`
        Link      string `json:"link"`
        Direction string `json:"direction"`
        Speed     int    `json:"speed"`
        Position  string `json:"position"`
        Active    bool   `json:"active"`
        SortOrder int    `json:"sort_order"`
        StartsAt  string `json:"starts_at"`
        EndsAt    string `json:"ends_at"`
}

func (s *AdminService) SaveMarquee(id string, input MarqueeInput) (*domain.Marquee, error) {
        input.Text = strings.TrimSpace(input.Text)
        if input.Text == "" || len([]rune(input.Text)) > 300 {
                return nil, fmt.Errorf("teks marquee wajib diisi dalam batas 300 karakter")
        }
        if input.Direction != "left" && input.Direction != "right" {
                input.Direction = "left"
        }
        if input.Speed < 5 || input.Speed > 120 {
                input.Speed = 28
        }
        if input.Position != "header" && input.Position != "footer" {
                return nil, fmt.Errorf("posisi marquee tidak valid")
        }
        startsAt, err := parseContentTime(input.StartsAt)
        if err != nil {
                return nil, err
        }
        endsAt, err := parseContentTime(input.EndsAt)
        if err != nil {
                return nil, err
        }
        if startsAt != nil && endsAt != nil && !startsAt.Before(*endsAt) {
                return nil, fmt.Errorf("waktu selesai harus setelah waktu mulai")
        }
        now := time.Now().UTC()
        marquee := &domain.Marquee{ID: id, Text: input.Text, Link: input.Link, Direction: input.Direction, Speed: input.Speed, Position: input.Position, Active: input.Active, SortOrder: input.SortOrder, StartsAt: startsAt, EndsAt: endsAt, UpdatedAt: now}
        if id == "" {
                marquee.ID = uuid.NewString()
                marquee.CreatedAt = now
        } else {
                existing, err := s.repo.FindMarquee(id)
                if err != nil {
                        return nil, err
                }
                marquee.CreatedAt = existing.CreatedAt
        }
        return marquee, s.repo.SaveMarquee(marquee)
}

type BroadcastInput struct {
        ID               string `json:"id"`
        Title            string `json:"title"`
        Message          string `json:"message"`
        Type             string `json:"type"`
        Category         string `json:"category"`
        Audience         string `json:"audience"`
        Role             string `json:"role"`
        RegisteredAfter  string `json:"registered_after"`
        RegisteredBefore string `json:"registered_before"`
        UserIDs          string `json:"user_ids"`
        Status           string `json:"status"`
        ScheduledAt      string `json:"scheduled_at"`
}

func parseContentTime(value string) (*time.Time, error) {
        value = strings.TrimSpace(value)
        if value == "" {
                return nil, nil
        }
        if len(value) == 16 {
                value += ":00+07:00"
        }
        parsed, err := time.Parse(time.RFC3339, value)
        if err != nil {
                return nil, fmt.Errorf("format tanggal broadcast tidak valid")
        }
        return &parsed, nil
}
func (s *AdminService) buildBroadcast(adminID string, input BroadcastInput) (*domain.Broadcast, error) {
        input.Title = strings.TrimSpace(input.Title)
        input.Message = strings.TrimSpace(input.Message)
        if input.Title == "" || len([]rune(input.Title)) > 160 || input.Message == "" || len([]rune(input.Message)) > 20000 {
                return nil, fmt.Errorf("judul dan pesan broadcast wajib diisi dalam batas yang diizinkan")
        }
        if input.Type == "" {
                input.Type = "in_app"
        }
        if input.Type != "in_app" && input.Type != "email" && input.Type != "both" {
                return nil, fmt.Errorf("kanal broadcast tidak valid")
        }
        if input.Category == "" {
                input.Category = "announcement"
        }
        if input.Category != "announcement" && input.Category != "system" && input.Category != "dashboard" && input.Category != "promotional" {
                return nil, fmt.Errorf("jenis broadcast tidak valid")
        }
        if input.Audience != "all" && input.Audience != "active" && input.Audience != "new" && input.Audience != "role" && input.Audience != "registered" && input.Audience != "buyers" && input.Audience != "specific" {
                return nil, fmt.Errorf("audiens broadcast tidak valid")
        }
        if input.Audience == "role" && input.Role != domain.RoleCustomer && input.Role != domain.RoleAdmin {
                return nil, fmt.Errorf("peran penerima tidak valid")
        }
        registeredAfter, err := parseContentTime(input.RegisteredAfter)
        if err != nil {
                return nil, err
        }
        registeredBefore, err := parseContentTime(input.RegisteredBefore)
        if err != nil {
                return nil, err
        }
        if registeredAfter != nil && registeredBefore != nil && !registeredAfter.Before(*registeredBefore) {
                return nil, fmt.Errorf("rentang tanggal pendaftaran tidak valid")
        }
        if input.Audience == "registered" && registeredAfter == nil && registeredBefore == nil {
                return nil, fmt.Errorf("rentang tanggal pendaftaran wajib diisi")
        }
        userIDs, err := repository.NormalizeUserIDs(input.UserIDs)
        if err != nil {
                return nil, err
        }
        if input.Audience == "specific" && userIDs == "[]" {
                return nil, fmt.Errorf("penerima spesifik wajib diisi")
        }
        scheduledAt, err := parseContentTime(input.ScheduledAt)
        if err != nil {
                return nil, err
        }
        now := time.Now().UTC()
        broadcast := &domain.Broadcast{
                ID: uuid.NewString(), Title: input.Title, Message: input.Message, Type: input.Type, Category: input.Category,
                Audience: input.Audience, Role: input.Role, RegisteredAfter: registeredAfter, RegisteredBefore: registeredBefore,
                UserIDs: userIDs, Status: input.Status, ScheduledAt: scheduledAt, CreatedBy: adminID, CreatedAt: now, UpdatedAt: now,
        }
        return broadcast, nil
}
func (s *AdminService) PreviewBroadcast(adminID string, input BroadcastInput) (*domain.Broadcast, []domain.User, int64, error) {
        broadcast, err := s.buildBroadcast(adminID, input)
        if err != nil {
                return nil, nil, 0, err
        }
        users, total, err := s.repo.BroadcastRecipients(broadcast, broadcast.Type != "in_app", 10, 0)
        return broadcast, users, total, err
}
func (s *AdminService) SaveBroadcast(adminID string, input BroadcastInput) (*domain.Broadcast, error) {
        if input.Status != "draft" && input.Status != "send" && input.Status != "scheduled" {
                return nil, fmt.Errorf("status broadcast tidak valid")
        }
        broadcast, err := s.buildBroadcast(adminID, input)
        if err != nil {
                return nil, err
        }
        if input.Status == "scheduled" {
                if broadcast.ScheduledAt == nil || !broadcast.ScheduledAt.After(time.Now().UTC()) {
                        return nil, fmt.Errorf("jadwal broadcast harus berada di masa depan")
                }
        }
        if input.ID != "" {
                existing, err := s.repo.FindBroadcast(input.ID)
                if err != nil {
                        return nil, err
                }
                if existing.Status != "draft" && existing.Status != "scheduled" && existing.Status != "cancelled" && existing.Status != "failed" {
                        return nil, fmt.Errorf("broadcast yang sedang atau sudah terkirim tidak dapat diedit")
                }
                broadcast.ID = existing.ID
                broadcast.CreatedBy = existing.CreatedBy
                broadcast.CreatedAt = existing.CreatedAt
        }
        if input.Status != "send" {
                return broadcast, s.repo.SaveBroadcast(broadcast)
        }
        broadcast.Status = "queued"
        payload, _ := json.Marshal(map[string]string{"broadcast_id": broadcast.ID})
        now := time.Now().UTC()
        job := &domain.BackgroundJob{
                ID: uuid.NewString(), Type: "broadcast.send", Payload: string(payload), DedupeKey: fmt.Sprintf("broadcast:%s:%d", broadcast.ID, now.UnixNano()),
                Status: "pending", MaxAttempts: 5, AvailableAt: now, CreatedAt: now, UpdatedAt: now,
        }
        return broadcast, s.repo.SaveBroadcastAndJob(broadcast, job)
}
func (s *AdminService) CancelBroadcast(id string) (bool, error) {
        return s.repo.CancelBroadcast(id)
}
func (s *AdminService) DeleteBroadcast(id string) error {
        return s.repo.DeleteBroadcast(id)
}
func (s *AdminService) Audit(userID, action, entity, entityID, detail, ip string) {
        _ = s.repo.CreateAudit(&domain.AuditLog{ID: uuid.NewString(), UserID: userID, Action: action, Entity: entity, EntityID: entityID, Detail: detail, IPAddress: ip, CreatedAt: time.Now().UTC()})
}
func (s *AdminService) Backup(adminID string) (*domain.DatabaseBackup, error) {
        backupDir := filepath.Join(filepath.Dir(s.cfg.DBPath), "backups")
        if err := os.MkdirAll(backupDir, 0o750); err != nil {
                return nil, err
        }
        filename := "mount-store-" + time.Now().UTC().Format("20060102-150405") + "-" + uuid.NewString()[:8] + ".db"
        path, err := filepath.Abs(filepath.Join(backupDir, filename))
        if err != nil {
                return nil, err
        }
        var checkpoint struct{ Busy int }
        if err := s.repo.DB.Raw("PRAGMA wal_checkpoint(TRUNCATE)").Scan(&checkpoint).Error; err != nil {
                return nil, err
        }
        if checkpoint.Busy != 0 {
                return nil, fmt.Errorf("checkpoint backup terblokir")
        }
        if err := s.repo.DB.Exec("VACUUM INTO ?", path).Error; err != nil {
                return nil, fmt.Errorf("backup database: %w", err)
        }
        info, err := os.Stat(path)
        if err != nil {
                return nil, err
        }
        integrity, err := checkSQLite(path)
        if err != nil {
                return nil, err
        }
        if integrity != "ok" {
                return nil, fmt.Errorf("backup integrity check: %s", integrity)
        }
        backup := &domain.DatabaseBackup{ID: uuid.NewString(), Filename: filename, SizeBytes: info.Size(), Integrity: integrity, Status: "completed", CreatedBy: adminID, CreatedAt: time.Now().UTC()}
        return backup, s.repo.CreateBackup(backup)
}
func (s *AdminService) Restore(backupID, adminID, ip string) (resultErr error) {
        releaseGate := s.repo.Gate.AcquireRestore()
        gateHeld := true
        dbUsable := true
        backup, err := s.repo.FindBackup(backupID)
        if err != nil {
                releaseGate()
                return err
        }
        backupDir, _ := filepath.Abs(filepath.Join(filepath.Dir(s.cfg.DBPath), "backups"))
        source, err := filepath.Abs(filepath.Join(backupDir, filepath.Base(backup.Filename)))
        if err != nil || filepath.Dir(source) != backupDir {
                releaseGate()
                return fmt.Errorf("lokasi backup tidak valid")
        }
        integrity, err := checkSQLite(source)
        if err != nil || integrity != "ok" {
                releaseGate()
                return fmt.Errorf("backup tidak lolos integrity check")
        }
        previousMaintenance := s.settings.Bool("maintenance_mode", false)
        defer func() {
                if dbUsable {
                        if err := s.settings.Set("maintenance_mode", previousMaintenance); err != nil {
                                resultErr = errors.Join(resultErr, fmt.Errorf("pulihkan maintenance mode: %w", err))
                        }
                }
                if gateHeld {
                        releaseGate()
                }
        }()
        if err := s.settings.Set("maintenance_mode", true); err != nil {
                return err
        }
        safety, err := s.Backup(adminID)
        if err != nil {
                return fmt.Errorf("safety backup: %w", err)
        }
        target, err := filepath.Abs(s.cfg.DBPath)
        if err != nil {
                return err
        }
        stage, err := stageSQLite(source, target, s.restore)
        if err != nil {
                return err
        }
        defer func() { _ = s.restore.remove(stage) }()
        rollback := target + "." + uuid.NewString() + ".rollback.db"
        rollbackMoved := false
        recoverClosed := func(cause error) error {
                var recoveryErr error
                if rollbackMoved {
                        for _, suffix := range []string{"-wal", "-shm"} {
                                if err := removeIfExists(s.restore.remove, target+suffix); err != nil {
                                        recoveryErr = errors.Join(recoveryErr, err)
                                }
                        }
                        if err := removeIfExists(s.restore.remove, target); err != nil {
                                recoveryErr = errors.Join(recoveryErr, err)
                        }
                        if err := s.restore.rename(rollback, target); err != nil {
                                recoveryErr = errors.Join(recoveryErr, err)
                        }
                }
                if err := s.reopenVerified(); err != nil {
                        gateHeld = false
                        return errors.Join(cause, fmt.Errorf("rollback gagal: %w", errors.Join(recoveryErr, err)))
                }
                dbUsable = true
                return errors.Join(cause, recoveryErr)
        }
        var checkpoint struct{ Busy int }
        if err := s.repo.DB.Raw("PRAGMA wal_checkpoint(TRUNCATE)").Scan(&checkpoint).Error; err != nil {
                return err
        }
        if checkpoint.Busy != 0 {
                return fmt.Errorf("checkpoint restore terblokir")
        }
        dbUsable = false
        if err := s.restore.close(s.repo.DB); err != nil {
                return recoverClosed(fmt.Errorf("tutup database: %w", err))
        }
        for _, suffix := range []string{"-wal", "-shm"} {
                if err := removeIfExists(s.restore.remove, target+suffix); err != nil {
                        return recoverClosed(fmt.Errorf("hapus SQLite sidecar: %w", err))
                }
        }
        if err := s.restore.rename(target, rollback); err != nil {
                return recoverClosed(fmt.Errorf("simpan database lama: %w", err))
        }
        rollbackMoved = true
        if err := s.restore.rename(stage, target); err != nil {
                return recoverClosed(fmt.Errorf("pasang database restore: %w", err))
        }
        if err := s.reopenVerified(); err != nil {
                return recoverClosed(fmt.Errorf("buka database restore: %w", err))
        }
        dbUsable = true
        if err := s.repo.CreateBackup(safety); err != nil {
                log.Printf("restore safety backup metadata: %v", err)
        }
        if err := s.restore.remove(rollback); err != nil && !errors.Is(err, os.ErrNotExist) {
                log.Printf("restore cleanup rollback file: %v", err)
        }
        s.Audit(adminID, "database.restore", "database", backupID, "Restore selesai", ip)
        return nil
}
func (s *AdminService) reopenVerified() error {
        db, err := s.restore.open(s.cfg.DBPath)
        if err != nil {
                return err
        }
        integrity, err := s.restore.integrity(db)
        if err != nil || integrity != "ok" {
                closeErr := s.restore.close(db)
                if err == nil {
                        err = fmt.Errorf("integrity check: %s", integrity)
                }
                return errors.Join(err, closeErr)
        }
        s.repo.DB = db
        return nil
}
func stageSQLite(source, target string, operations restoreOperations) (path string, err error) {
        file, err := os.CreateTemp(filepath.Dir(target), ".mount-store-restore-*.db")
        if err != nil {
                return "", err
        }
        path = file.Name()
        if err := file.Close(); err != nil {
                _ = operations.remove(path)
                return "", err
        }
        complete := false
        defer func() {
                if !complete {
                        _ = operations.remove(path)
                }
        }()
        if err := operations.copy(source, path); err != nil {
                return "", fmt.Errorf("stage backup: %w", err)
        }
        synced, err := os.OpenFile(path, os.O_RDWR, 0)
        if err != nil {
                return "", err
        }
        syncErr := synced.Sync()
        closeErr := synced.Close()
        if err := errors.Join(syncErr, closeErr); err != nil {
                return "", err
        }
        integrity, err := checkSQLite(path)
        if err != nil {
                return "", err
        }
        if integrity != "ok" {
                return "", fmt.Errorf("staged integrity check: %s", integrity)
        }
        complete = true
        return path, nil
}
func removeIfExists(remove func(string) error, path string) error {
        err := remove(path)
        if errors.Is(err, os.ErrNotExist) {
                return nil
        }
        return err
}
func checkSQLite(path string) (string, error) {
        db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
        if err != nil {
                return "", err
        }
        defer db.Close()
        var result string
        if err := db.QueryRow("PRAGMA integrity_check").Scan(&result); err != nil {
                return "", err
        }
        if result != "ok" {
                return result, fmt.Errorf("integrity check: %s", result)
        }
        return result, nil
}
func copyFile(source, target string) error {
        input, err := os.Open(source)
        if err != nil {
                return err
        }
        defer input.Close()
        output, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
        if err != nil {
                return err
        }
        _, copyErr := io.Copy(output, input)
        closeErr := output.Close()
        if copyErr != nil {
                return copyErr
        }
        return closeErr
}

var safeExportColumns = map[string][]string{
        "categories":          {"id", "name", "slug", "description", "icon", "sort_order", "active", "created_at", "updated_at"},
        "products":            {"id", "code", "name", "slug", "category_id", "description", "image_url", "product_type", "selling_price", "stock", "status", "visible", "featured", "popular", "sold", "created_at", "updated_at"},
        "orders":              {"id", "order_number", "user_id", "product_id", "quantity", "unit_price", "total", "status", "payment_status", "expires_at", "paid_at", "created_at", "updated_at"},
        "payments":            {"id", "order_id", "provider", "amount", "status", "invoice_id", "expires_at", "paid_at", "created_at", "updated_at"},
        "notifications":       {"id", "user_id", "broadcast_id", "type", "title", "message", "read_at", "created_at"},
        "audit_logs":          {"id", "user_id", "action", "entity", "entity_id", "detail", "ip_address", "created_at"},
        "system_logs":         {"id", "level", "component", "message", "detail", "created_at"},
        "suppliers":           {"id", "code", "name", "enabled", "priority", "is_primary", "base_url", "status", "last_check_at", "last_sync_at", "last_error", "timeout_seconds", "retry_count", "created_at", "updated_at"},
        "supplier_sync_logs":  {"id", "supplier_id", "status", "records", "failed", "started_at", "finished_at", "duration_ms"},
        "broadcasts":          {"id", "title", "message", "type", "audience", "status", "scheduled_at", "sent_at", "created_by", "created_at", "updated_at"},
        "marquees":            {"id", "text", "link", "direction", "speed", "position", "active", "sort_order", "starts_at", "ends_at", "created_at", "updated_at"},
        "database_backups":    {"id", "filename", "size_bytes", "integrity", "status", "created_by", "created_at"},
        "email_templates":     {"id", "code", "name", "subject", "body", "variables", "created_at", "updated_at"},
        "email_delivery_logs": {"id", "job_id", "template_code", "recipient", "status", "attempts", "last_error", "created_at", "updated_at", "accepted_at"},
}
var safeSearchColumns = map[string][]string{
        "categories":          {"id", "name", "slug", "description"},
        "products":            {"id", "code", "name", "slug", "description", "status"},
        "orders":              {"id", "order_number", "user_id", "product_id", "status", "payment_status"},
        "payments":            {"id", "order_id", "provider", "invoice_id", "status"},
        "notifications":       {"id", "user_id", "type", "title", "message"},
        "audit_logs":          {"id", "user_id", "action", "entity", "entity_id", "detail", "ip_address"},
        "system_logs":         {"id", "level", "component", "message", "detail"},
        "suppliers":           {"id", "code", "name", "base_url", "status", "last_error"},
        "supplier_sync_logs":  {"id", "supplier_id", "status"},
        "broadcasts":          {"id", "title", "message", "type", "audience", "status"},
        "marquees":            {"id", "text", "link", "position"},
        "database_backups":    {"id", "filename", "integrity", "status"},
        "email_templates":     {"id", "code", "name", "subject"},
        "email_delivery_logs": {"id", "job_id", "template_code", "recipient", "status", "last_error"},
}

type ExploreResult struct {
        Rows    []map[string]interface{}
        Total   int64
        Columns []string
}

func (s *AdminService) ExplorePage(table, search string, limit, offset int) (ExploreResult, error) {
        columns, ok := safeExportColumns[table]
        if !ok {
                return ExploreResult{}, fmt.Errorf("tabel tidak tersedia untuk eksplorasi umum")
        }
        if limit < 1 || limit > 200 {
                limit = 50
        }
        if offset < 0 {
                offset = 0
        }
        searchColumns := safeSearchColumns[table]
        query := s.repo.DB.Table(table)
        if search = strings.TrimSpace(search); search != "" {
                if len(searchColumns) == 0 {
                        return ExploreResult{}, fmt.Errorf("pencarian tidak tersedia untuk tabel ini")
                }
                like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.ToLower(search)) + "%"
                conditions := make([]string, 0, len(searchColumns))
                arguments := make([]interface{}, 0, len(searchColumns))
                for _, column := range searchColumns {
                        conditions = append(conditions, "LOWER(CAST("+column+" AS TEXT)) LIKE ? ESCAPE '\\'")
                        arguments = append(arguments, like)
                }
                query = query.Where("("+strings.Join(conditions, " OR ")+")", arguments...)
        }
        var total int64
        if err := query.Count(&total).Error; err != nil {
                return ExploreResult{}, err
        }
        rows := make([]map[string]interface{}, 0)
        dataQuery := s.repo.DB.Table(table).Select(strings.Join(columns, ", ")).Order("rowid DESC").Limit(limit).Offset(offset)
        if search != "" {
                like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.ToLower(search)) + "%"
                conditions := make([]string, 0, len(searchColumns))
                arguments := make([]interface{}, 0, len(searchColumns))
                for _, column := range searchColumns {
                        conditions = append(conditions, "LOWER(CAST("+column+" AS TEXT)) LIKE ? ESCAPE '\\'")
                        arguments = append(arguments, like)
                }
                dataQuery = dataQuery.Where("("+strings.Join(conditions, " OR ")+")", arguments...)
        }
        if err := dataQuery.Find(&rows).Error; err != nil {
                return ExploreResult{}, err
        }
        return ExploreResult{Rows: rows, Total: total, Columns: append([]string(nil), columns...)}, nil
}
func (s *AdminService) Explore(table string, limit, offset int) ([]map[string]interface{}, int64, error) {
        result, err := s.ExplorePage(table, "", limit, offset)
        return result.Rows, result.Total, err
}
func (s *AdminService) DatabaseIntegrity(ctx context.Context) (string, error) {
        return database.IntegrityCheck(s.repo.DB)
}

// bannerMaxDataBytes batas data-URL banner yang disimpan langsung di DB (8MB).
const bannerMaxDataBytes = 8 << 20

type BannerInput struct {
        Title       string
        ImageURL    string
        Link        string
        ProductSlug string
        Position    string
        Placement   int
        Active      bool
        StartsAt    string
        EndsAt      string
}

func (s *AdminService) SaveBanner(id string, input BannerInput) (*domain.Banner, error) {
        input.ImageURL = strings.TrimSpace(input.ImageURL)
        if input.ImageURL == "" {
                return nil, fmt.Errorf("gambar banner wajib diisi")
        }
        if strings.HasPrefix(input.ImageURL, "data:image/") {
                header, encoded, ok := strings.Cut(input.ImageURL, ",")
                if !ok || !strings.HasSuffix(header, ";base64") || len(encoded) > 3<<20 {
                        return nil, fmt.Errorf("data gambar banner tidak valid atau terlalu besar")
                }
                raw, err := base64.StdEncoding.DecodeString(encoded)
                detected := http.DetectContentType(raw)
                declared := strings.TrimSuffix(strings.TrimPrefix(header, "data:"), ";base64")
                if err != nil || len(raw) == 0 || len(raw) > bannerMaxDataBytes || detected != declared ||
                        (declared != "image/png" && declared != "image/jpeg" && declared != "image/gif" && declared != "image/webp") {
                        return nil, fmt.Errorf("gambar banner harus PNG, JPG, GIF, atau WebP valid maksimal 2MB")
                }
        } else if len(input.ImageURL) > 500 || (!validHTTPURL(input.ImageURL) && !strings.HasPrefix(input.ImageURL, "/")) {
                return nil, fmt.Errorf("url gambar harus http(s) atau path internal maksimal 500 karakter")
        }
        input.Link = strings.TrimSpace(input.Link)
        if input.Link != "" && !validHTTPURL(input.Link) && !strings.HasPrefix(input.Link, "/") {
                return nil, fmt.Errorf("link banner harus http(s) atau path internal")
        }
        if input.Position == "" {
                input.Position = "home"
        }
        if input.Position != "home" && input.Position != "all" {
                return nil, fmt.Errorf("posisi banner tidak valid")
        }
        startsAt, err := parseContentTime(input.StartsAt)
        if err != nil {
                return nil, err
        }
        endsAt, err := parseContentTime(input.EndsAt)
        if err != nil {
                return nil, err
        }
        if startsAt != nil && endsAt != nil && !startsAt.Before(*endsAt) {
                return nil, fmt.Errorf("waktu selesai harus setelah waktu mulai")
        }
        now := time.Now().UTC()
        banner := &domain.Banner{ID: id, Title: strings.TrimSpace(input.Title), ImageURL: input.ImageURL, Link: input.Link, ProductSlug: strings.TrimSpace(input.ProductSlug), Position: input.Position, Placement: input.Placement, Active: input.Active, StartsAt: startsAt, EndsAt: endsAt, UpdatedAt: now}
        if id == "" {
                banner.ID = uuid.NewString()
                banner.CreatedAt = now
        } else {
                existing, err := s.repo.FindBanner(id)
                if err != nil {
                        return nil, err
                }
                banner.CreatedAt = existing.CreatedAt
        }
        return banner, s.repo.SaveBanner(banner)
}
func validHTTPURL(value string) bool {
        parsed, err := url.Parse(value)
        if err != nil {
                return false
        }
        return parsed.Scheme == "http" || parsed.Scheme == "https"
}

// normalizeFulfillmentMode memastikan hanya nilai valid yang tersimpan.
func normalizeFulfillmentMode(mode string) string {
        if strings.EqualFold(strings.TrimSpace(mode), domain.FulfillmentManual) {
                return domain.FulfillmentManual
        }
        return domain.FulfillmentAuto
}
