// Package telegram menyediakan bot Telegram MOUNT STORE yang paralel dengan
// bot WhatsApp: perintah store lengkap, banner /start bergaya slide (carousel),
// callback query/button, poll, grup, inline query, dan notifikasi realtime
// order ke owner/admin. Token diambil dari environment (TELEGRAM_BOT_TOKEN /
// BOT_TOKEN) — tidak ada input token di Control Center agar .env tetap satu
// sumber kebenaran dan tidak pernah diubah oleh aplikasi.
package telegram

import (
        "context"
        "fmt"
        "log"
        "os"
        "strings"
        "sync"
        "time"

        "github.com/go-telegram/bot"
        "github.com/go-telegram/bot/models"
        "mountstore/internal/bot/bridge"
)

// Options konfigurasi runtime bot Telegram.
type Options struct {
        Token    string
        AppURL   string
        OwnerID  int64
        AdminIDs []int64
        Name     string
}

type LogEntry struct {
        Time    time.Time
        Level   string
        Message string
}

// Status tampilan Control Center.
type Status struct {
        HasToken     bool
        Running      bool
        BotUsername  string
        OwnerID      string
        AdminIDs     []string
        Commands     int
        Enabled      bool
        StartedAt    time.Time
        LastAction   string
        LastActionAt time.Time
        LastError    string
}

// Manager mengelola siklus hidup bot Telegram (start/stop/restart) dan
// notifikasi outbound ke owner/admin.
type Manager struct {
        opts         Options
        bridge       *bridge.Bridge
        settings     SettingsStore
        mu           sync.Mutex
        actionMu     sync.Mutex
        bot          *bot.Bot
        botUsername  string
        commandsRegistered int
        cancel       context.CancelFunc
        running      bool
        startedAt    time.Time
        lastError    string
        lastAction   string
        lastActionAt time.Time
        enabled      bool
        logMu        sync.Mutex
        logs         []LogEntry
        adminMu      sync.RWMutex
        ownerID      int64
        adminIDs     []int64
}

// SettingsStore akses setting persisten (database store) tanpa import loop.
type SettingsStore interface {
        String(key, fallback string) string
        Set(key string, value interface{}) error
}

// NewManager membuat manager Telegram dari environment. Manager tetap valid
// walau token kosong (status menampilkan "token belum diisi").
func NewManager(br *bridge.Bridge, appURL string, settings SettingsStore) *Manager {
        opts := OptionsFromEnv(appURL)
        m := &Manager{opts: opts, bridge: br, settings: settings, enabled: false}
        m.adminMu.Lock()
        m.ownerID = opts.OwnerID
        m.adminIDs = append([]int64(nil), opts.AdminIDs...)
        m.adminMu.Unlock()
        // Override dari setting Control Center (tanpa menyentuh .env).
        if settings != nil {
                if v := settings.String("telegram_owner_id", ""); v != "" {
                        if id := parseID(v); id > 0 {
                                m.ownerID = id
                        }
                }
                if v := settings.String("telegram_admin_ids", ""); v != "" {
                        m.adminIDs = parseIDList(v)
                }
                m.enabled = settings.String("telegram_enabled", "false") == "true"
        }
        m.record("info", "manager Telegram siap (token "+m.tokenState()+")")
        return m
}

// OptionsFromEnv membaca konfigurasi Telegram dari environment.
func OptionsFromEnv(appURL string) Options {
        token := strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN"))
        if token == "" {
                token = strings.TrimSpace(os.Getenv("TELEGRAM_TOKEN"))
        }
        if token == "" {
                token = strings.TrimSpace(os.Getenv("BOT_TOKEN"))
        }
        return Options{
                Token:    token,
                AppURL:   strings.TrimSuffix(strings.TrimSpace(appURL), "/"),
                OwnerID:  parseID(strings.TrimSpace(os.Getenv("TELEGRAM_OWNER_ID"))),
                AdminIDs: parseIDList(strings.TrimSpace(os.Getenv("TELEGRAM_ADMIN_IDS"))),
                Name:     strings.TrimSpace(envFallback("BOT_NAME", "Mount Store")),
        }
}

func envFallback(key, fallback string) string {
        if v := strings.TrimSpace(os.Getenv(key)); v != "" {
                return v
        }
        return fallback
}

func parseID(raw string) int64 {
        raw = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "@"))
        if raw == "" {
                return 0
        }
        var id int64
        for _, r := range raw {
                if r < '0' || r > '9' {
                        return 0
                }
                id = id*10 + int64(r-'0')
        }
        return id
}

func parseIDList(raw string) []int64 {
        out := make([]int64, 0, 4)
        for _, part := range strings.Split(raw, ",") {
                if id := parseID(part); id > 0 {
                        out = append(out, id)
                }
        }
        return out
}

func (m *Manager) tokenState() string {
        if m.opts.Token == "" {
                return "belum diisi"
        }
        return "terdeteksi"
}

// HasToken melaporkan ketersediaan token di environment.
func (m *Manager) HasToken() bool { return m.opts.Token != "" }

// Enabled melaporkan flag on/off dari Control Center.
func (m *Manager) Enabled() bool {
        m.mu.Lock()
        defer m.mu.Unlock()
        return m.enabled
}

// SetEnabled mengubah flag runtime + menyimpan setting.
func (m *Manager) SetEnabled(enabled bool) {
        m.mu.Lock()
        m.enabled = enabled
        m.mu.Unlock()
        if m.settings != nil {
                value := "false"
                if enabled {
                        value = "true"
                }
                _ = m.settings.Set("telegram_enabled", value)
        }
        m.record("info", "bot Telegram "+map[bool]string{true: "diaktifkan", false: "dinonaktifkan"}[enabled]+" dari Control Center")
}

// SetOwnerID menyimpan chat ID owner (dari Control Center atau command /id).
func (m *Manager) SetOwnerID(id int64) {
        m.adminMu.Lock()
        m.ownerID = id
        m.adminMu.Unlock()
        if m.settings != nil && id > 0 {
                _ = m.settings.Set("telegram_owner_id", fmt.Sprintf("%d", id))
        }
        m.record("info", fmt.Sprintf("owner Telegram disimpan: %d", id))
}

// SetAdminIDs mengganti daftar admin chat ID.
func (m *Manager) SetAdminIDs(ids []int64) {
        m.adminMu.Lock()
        m.adminIDs = append([]int64(nil), ids...)
        m.adminMu.Unlock()
        if m.settings != nil {
                texts := make([]string, 0, len(ids))
                for _, id := range ids {
                        texts = append(texts, fmt.Sprintf("%d", id))
                }
                _ = m.settings.Set("telegram_admin_ids", strings.Join(texts, ","))
        }
        m.record("info", fmt.Sprintf("admin Telegram diperbarui: %d akun", len(ids)))
}

// OwnerID mengembalikan chat ID owner aktif.
func (m *Manager) OwnerID() int64 {
        m.adminMu.RLock()
        defer m.adminMu.RUnlock()
        return m.ownerID
}

// AdminIDs mengembalikan salinan daftar admin chat ID.
func (m *Manager) AdminIDs() []int64 {
        m.adminMu.RLock()
        defer m.adminMu.RUnlock()
        return append([]int64(nil), m.adminIDs...)
}

// IsAdmin memeriksa apakah chat ID adalah owner/admin.
func (m *Manager) IsAdmin(chatID int64) bool {
        m.adminMu.RLock()
        defer m.adminMu.RUnlock()
        if m.ownerID > 0 && chatID == m.ownerID {
                return true
        }
        for _, id := range m.adminIDs {
                if id == chatID {
                        return true
                }
        }
        return false
}

// Start menjalankan long polling Telegram. Memerlukan token di environment.
func (m *Manager) Start() error {
        m.mu.Lock()
        if m.running {
                m.mu.Unlock()
                return fmt.Errorf("bot Telegram sudah berjalan")
        }
        if m.opts.Token == "" {
                m.lastError = "TELEGRAM_BOT_TOKEN belum diisi di .env"
                m.mu.Unlock()
                return fmt.Errorf("%s", m.lastError)
        }
        if m.bridge == nil {
                m.lastError = "bridge database toko tidak tersedia"
                m.mu.Unlock()
                return fmt.Errorf("%s", m.lastError)
        }
        ctx, cancel := context.WithCancel(context.Background())
        app, err := bot.New(m.opts.Token, bot.WithSkipGetMe())
        if err != nil {
                m.lastError = "token Telegram tidak valid: " + err.Error()
                m.mu.Unlock()
                cancel()
                return fmt.Errorf("%s", m.lastError)
        }
        registerHandlers(app, m)
        m.bot = app
        m.cancel = cancel
        m.running = true
        m.startedAt = time.Now()
        m.mu.Unlock()
        go m.run(ctx, app)
        m.markAction("start")
        m.record("info", "bot Telegram dijalankan (long polling)")
        return nil
}

func (m *Manager) run(ctx context.Context, app *bot.Bot) {
        defer func() {
                m.mu.Lock()
                m.running = false
                m.mu.Unlock()
                m.record("info", "bot Telegram berhenti")
        }()
        // Siapkan daftar perintah + scope (private, grup, default).
        m.setupCommands(ctx, app)
        if me, err := app.GetMe(ctx); err == nil {
                m.mu.Lock()
                m.botUsername = me.Username
                m.lastError = ""
                m.mu.Unlock()
                m.record("info", "terhubung sebagai @"+me.Username)
        } else {
                m.mu.Lock()
                m.lastError = "GetMe gagal: " + err.Error()
                m.mu.Unlock()
                m.record("error", m.lastError)
        }
        app.Start(ctx)
}

// Stop menghentikan long polling.
func (m *Manager) Stop() error {
        m.mu.Lock()
        cancel := m.cancel
        running := m.running
        if !running {
                m.mu.Unlock()
                return fmt.Errorf("bot Telegram sedang tidak berjalan")
        }
        m.running = false
        m.cancel = nil
        m.mu.Unlock()
        if cancel != nil {
                cancel()
        }
        m.markAction("stop")
        m.record("info", "bot Telegram dihentikan dari Control Center")
        return nil
}

// Restart = Stop + Start.
func (m *Manager) Restart() error {
        if err := m.Stop(); err != nil {
                // diabaikan: mungkin memang tidak berjalan
                _ = err
        }
        time.Sleep(400 * time.Millisecond)
        if err := m.Start(); err != nil {
                return err
        }
        m.markAction("restart")
        return nil
}

// RuntimeStatus untuk Control Center.
func (m *Manager) RuntimeStatus() Status {
        m.mu.Lock()
        defer m.mu.Unlock()
        status := Status{
                HasToken:    m.opts.Token != "",
                Running:     m.running,
                BotUsername: m.botUsername,
                StartedAt:   m.startedAt,
                LastError:   m.lastError,
                Enabled:     m.enabled,
                Commands:    m.commandsRegistered,
        }
        m.adminMu.RLock()
        status.OwnerID = fmt.Sprintf("%d", m.ownerID)
        for _, id := range m.adminIDs {
                status.AdminIDs = append(status.AdminIDs, fmt.Sprintf("%d", id))
        }
        m.adminMu.RUnlock()
        m.actionMu.Lock()
        status.LastAction = m.lastAction
        status.LastActionAt = m.lastActionAt
        m.actionMu.Unlock()
        return status
}

// markAction mencatat aksi manual terakhir.
func (m *Manager) markAction(action string) {
        m.mu.Lock()
        m.lastAction = action
        m.lastActionAt = time.Now()
        m.mu.Unlock()
}

func (m *Manager) record(level, message string) {
        entry := LogEntry{Time: time.Now(), Level: level, Message: strings.TrimSpace(message)}
        m.logMu.Lock()
        m.logs = append(m.logs, entry)
        if len(m.logs) > 300 {
                m.logs = m.logs[len(m.logs)-300:]
        }
        m.logMu.Unlock()
        if level == "error" {
                log.Printf("[TG][%s] %s", strings.ToUpper(level), entry.Message)
        }
}

// RecentLogs untuk halaman admin.
func (m *Manager) RecentLogs(limit int) []LogEntry {
        if limit <= 0 || limit > 300 {
                limit = 60
        }
        m.logMu.Lock()
        defer m.logMu.Unlock()
        if len(m.logs) == 0 {
                return nil
        }
        start := len(m.logs) - limit
        if start < 0 {
                start = 0
        }
        out := make([]LogEntry, 0, len(m.logs)-start)
        for i := len(m.logs) - 1; i >= start; i-- {
                out = append(out, m.logs[i])
        }
        return out
}

// Notify mengirim teks ke owner + seluruh admin Telegram.
func (m *Manager) Notify(text string) {
        targets := m.notifyTargets()
        if len(targets) == 0 {
                m.record("warn", "tidak ada chat tujuan notifikasi (isi Owner/Admin Chat ID)")
                return
        }
        for _, chatID := range targets {
                m.sendText(chatID, text)
        }
}

func (m *Manager) notifyTargets() []int64 {
        seen := map[int64]bool{}
        out := make([]int64, 0, 4)
        add := func(id int64) {
                if id > 0 && !seen[id] {
                        seen[id] = true
                        out = append(out, id)
                }
        }
        m.adminMu.RLock()
        add(m.ownerID)
        for _, id := range m.adminIDs {
                add(id)
        }
        m.adminMu.RUnlock()
        return out
}

// OrderEvent dipanggil untuk setiap event order — mengirim ringkasan ke
// owner/admin Telegram secara realtime (paralel dengan notifikasi WhatsApp).
func (m *Manager) OrderEvent(event, orderID string) {
        if m == nil || m.bridge == nil {
                return
        }
        title, icon := eventTitle(event)
        if title == "" {
                return
        }
        order, err := m.bridge.OrderDetailByID(orderID)
        if err != nil || order == nil {
                m.record("warn", "OrderEvent "+event+": order "+orderID+" tidak terbaca")
                return
        }
        product := order.Product
        if product == "" {
                product = "(produk dihapus)"
        }
        var msg strings.Builder
        fmt.Fprintf(&msg, "%s <b>%s</b>\n", icon, escapeHTML(title))
        fmt.Fprintf(&msg, "Order: <b>%s</b>\n", escapeHTML(order.Number))
        fmt.Fprintf(&msg, "Produk: %s", escapeHTML(product))
        if order.Quantity > 1 {
                fmt.Fprintf(&msg, " x%d", order.Quantity)
        }
        fmt.Fprintf(&msg, "\nTotal: Rp %s\n", formatMoney(order.Total))
        if order.Destination != "" {
                fmt.Fprintf(&msg, "Tujuan: %s\n", escapeHTML(order.Destination))
        }
        // Detail joki: kirim data login ke owner bot sesuai permintaan.
        if strings.Contains(strings.ToLower(product), "joki") {
                if detail := jokiDetails(order.CustomerData); detail != "" {
                        msg.WriteString(detail)
                }
        }
        if order.PaymentStatus != "" {
                fmt.Fprintf(&msg, "Pembayaran: %s\n", escapeHTML(strings.ToUpper(order.PaymentStatus)))
        }
        if order.Status != "" {
                fmt.Fprintf(&msg, "Status order: %s\n", escapeHTML(strings.ToUpper(order.Status)))
        }
        if order.FailureReason != "" {
                fmt.Fprintf(&msg, "Catatan: %s\n", escapeHTML(order.FailureReason))
        }
        msg.WriteString("\n<i>MOUNT STORE — notifikasi realtime Telegram</i>")
        m.Notify(msg.String())
}

func (m *Manager) sendText(chatID int64, text string) {
        m.mu.Lock()
        app := m.bot
        m.mu.Unlock()
        if app == nil {
                return
        }
        ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
        defer cancel()
        _, err := app.SendMessage(ctx, &bot.SendMessageParams{
                ChatID:             chatID,
                Text:               text,
                ParseMode:          models.ParseModeHTML,
                LinkPreviewOptions: &models.LinkPreviewOptions{IsDisabled: boolPtr(true)},
        })
        if err != nil {
                m.record("error", fmt.Sprintf("kirim ke %d gagal: %v", chatID, err))
        }
}
