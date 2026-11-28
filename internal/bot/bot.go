// Package bot menggabungkan bot WhatsApp (mount-bot) ke dalam server
// MOUNT STORE: satu proses, satu database store, notifikasi pembayaran
// real-time, dan perintah admin store langsung dari WhatsApp.
package bot

import (
        "context"
        "fmt"
        "log"
        "os"
        "path/filepath"
        "strings"
        "time"

        "mountstore/internal/bot/bridge"
        botcommands "mountstore/internal/bot/commands"
        botcore "mountstore/internal/bot/core"
        botdatabase "mountstore/internal/bot/database"
        botplugins "mountstore/internal/bot/plugins"

        // Driver SQLite murni Go (tanpa CGO) — wajib untuk build serverless
        // (Vercel); sqlstore dibuka dengan dialect "sqlite" sehingga
        // whatsmeow memakai driver pure-Go yang sama.
        _ "github.com/glebarez/go-sqlite"
        "github.com/polymorfa/hypermeow/store/sqlstore"
        waLog "github.com/polymorfa/hypermeow/util/log"
)

// Options adalah konfigurasi bot yang dibaca dari environment (.env).
type Options struct {
        Name              string
        Prefix            string
        Timezone          string
        AuthMode          string
        PhoneNumber       string
        OwnerNumbers      []string
        AdminNumbers      []string
        Currency          string
        BotDBPath         string
        WADBPath          string
        StoreDBPath       string
        AutoReconnect     bool
        AutoRead          bool
        DownloaderEnabled bool
        MaxFileMB         int
        Enabled           bool
}

// OptionsFromEnv membaca konfigurasi BOT_* dari environment variables.
func OptionsFromEnv(storeDBPath string) Options {
        return Options{
                Name:              envOr("BOT_NAME", "Mount Store"),
                Prefix:            envOr("BOT_PREFIX", "^[./!#$%&?]"),
                Timezone:          envOr("BOT_TIMEZONE", "Asia/Jakarta"),
                AuthMode:          strings.ToLower(envOr("BOT_AUTH_MODE", "pairing")),
                PhoneNumber:       envOr("BOT_PHONE_NUMBER", ""),
                OwnerNumbers:      envCSV("BOT_OWNER_NUMBERS"),
                AdminNumbers:      envCSV("BOT_ADMIN_NUMBERS"),
                Currency:          envOr("BOT_CURRENCY", "IDR"),
                BotDBPath:         envOr("BOT_DB", "storage/bot.db"),
                WADBPath:          envOr("BOT_WA_DB", "storage/whatsapp.db"),
                StoreDBPath:       storeDBPath,
                AutoReconnect:     envBool("BOT_AUTO_RECONNECT", true),
                AutoRead:          envBool("BOT_AUTOREAD", false),
                DownloaderEnabled: envBool("BOT_DOWNLOADER_ENABLED", false),
                MaxFileMB:         envInt("BOT_MAX_FILE_MB", 20),
                Enabled:           envBool("BOT_ENABLED", true),
        }
}

// Start menjalankan bot WhatsApp di dalam proses server MOUNT STORE.
// Bridge selalu dikembalikan (meski koneksi WhatsApp gagal) supaya admin
// panel tetap bisa menampilkan status dan pengaturan bot. Jangan mematikan
// web server saat bot gagal connect — bot akan terus mencoba ulang.
func Start(ctx context.Context, opts Options) *bridge.Bridge {
        if !opts.Enabled {
                br, err := bridge.Open(opts.StoreDBPath)
                if err != nil {
                        log.Printf("[BOT] dinonaktifkan; bridge tidak tersedia: %v", err)
                        return nil
                }
                br.SetStatus(func(s *bridge.Status) {
                        s.Enabled = false
                        s.BotName = opts.Name
                        s.LastError = "bot dinonaktifkan lewat BOT_ENABLED=false"
                })
                return br
        }

        br, err := bridge.Open(opts.StoreDBPath)
        if err != nil {
                log.Printf("[BOT] gagal membuka store db untuk bridge: %v", err)
                return nil
        }
        br.SetStatus(func(s *bridge.Status) {
                s.Enabled = true
                s.BotName = opts.Name
                s.Prefix = opts.Prefix
                s.Timezone = opts.Timezone
                s.AuthMode = opts.AuthMode
                s.NotifyAdmins = true
                s.LastError = "menyiapkan bot..."
        })

        go run(ctx, opts, br)
        return br
}

func run(ctx context.Context, opts Options, br *bridge.Bridge) {
        logger := waLog.Stdout("BOT", "ERROR", true)

        if err := os.MkdirAll(filepath.Dir(opts.BotDBPath), 0755); err != nil {
                br.SetStatus(func(s *bridge.Status) { s.LastError = err.Error() })
                log.Printf("[BOT] siapkan folder database bot gagal: %v", err)
                return
        }
        if err := os.MkdirAll(filepath.Dir(opts.WADBPath), 0755); err != nil {
                br.SetStatus(func(s *bridge.Status) { s.LastError = err.Error() })
                log.Printf("[BOT] siapkan folder sesi WhatsApp gagal: %v", err)
                return
        }

        appDB, err := botdatabase.OpenApp(opts.BotDBPath)
        if err != nil {
                br.SetStatus(func(s *bridge.Status) { s.LastError = err.Error() })
                log.Printf("[BOT] buka database bot gagal: %v", err)
                return
        }
        if err := botdatabase.Migrate(appDB); err != nil {
                br.SetStatus(func(s *bridge.Status) { s.LastError = err.Error() })
                log.Printf("[BOT] migrasi database bot gagal: %v", err)
                return
        }

        waContainer, err := sqlstore.New(context.Background(), "sqlite",
                "file:"+strings.ReplaceAll(opts.WADBPath, "\\", "/")+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)", logger)
        if err != nil {
                br.SetStatus(func(s *bridge.Status) { s.LastError = err.Error() })
                log.Printf("[BOT] buka database sesi WhatsApp gagal: %v", err)
                return
        }
        device, err := waContainer.GetFirstDevice(context.Background())
        if err != nil {
                br.SetStatus(func(s *bridge.Status) { s.LastError = err.Error() })
                log.Printf("[BOT] ambil perangkat sesi gagal: %v", err)
                return
        }

        registry := botcommands.NewRegistry(opts.Prefix)
        app := botcore.New(opts.Name, opts.Prefix, device, logger, appDB, registry, opts.OwnerNumbers, opts.AdminNumbers, opts.Currency)
        if err := app.LoadPersistedOwners(); err != nil {
                log.Printf("[BOT] muat owner tersimpan gagal: %v", err)
        }
        app.AutoReconnect = opts.AutoReconnect
        app.AutoRead = opts.AutoRead
        if err := app.LoadSettings(); err != nil {
                log.Printf("[BOT] muat pengaturan bot gagal: %v", err)
        }
        if opts.Timezone != "" {
                app.Timezone = opts.Timezone
        }

        // Bridge store harus terpasang SEBELUM plugin dimuat agar perintah
        // !produk/!order memakai data mount_store.db.
        botplugins.SetMountStore(br)
        br.Attach(app)

        manager := botplugins.NewManager(app, registry, opts.DownloaderEnabled, opts.MaxFileMB)
        if err := manager.Reload(); err != nil {
                br.SetStatus(func(s *bridge.Status) { s.LastError = err.Error() })
                log.Printf("[BOT] muat plugin gagal: %v", err)
                return
        }
        if err := app.LoadCustomCommands(); err != nil {
                log.Printf("[BOT] muat custom command gagal: %v", err)
        }
        app.RegisterEvents()
        app.StartPollCleanup()

        br.SetStatus(func(s *bridge.Status) {
                s.Started = true
                s.StartedAt = time.Now()
                s.Commands = len(registry.List())
                s.LastError = ""
        })

        // Sinkronkan daftar nomor admin dari settings store (bot_admin_numbers)
        // sebelum koneksi dimulai, lalu periodik.
        syncAdminNumbers(br)
        go adminNumbersLoop(ctx, br)

        // Koneksi WhatsApp: gunakan sesi lama bila ada, jika belum pairing.
        connect := func() error {
                if device.ID == nil {
                        mode := opts.AuthMode
                        if mode != "qr" && mode != "pairing" {
                                mode = "pairing"
                        }
                        if mode == "pairing" && opts.PhoneNumber == "" {
                                return fmt.Errorf("BOT_PHONE_NUMBER belum diisi (isi di .env untuk mode pairing)")
                        }
                        if mode == "pairing" {
                                return app.ConnectPairing(ctx, opts.PhoneNumber)
                        }
                        return app.ConnectQR(ctx)
                }
                return app.ConnectExisting()
        }

        if err := connect(); err != nil {
                br.SetStatus(func(s *bridge.Status) { s.LastError = err.Error() })
                log.Printf("[BOT] koneksi WhatsApp gagal (akan dicoba ulang): %v", err)
                go retryLoop(ctx, connect, br)
        }

        // Pemantau status untuk admin panel.
        go statusLoop(ctx, app, br, app.DevicePhone())
}

func retryLoop(ctx context.Context, connect func() error, br *bridge.Bridge) {
        backoff := 15 * time.Second
        for {
                select {
                case <-ctx.Done():
                        return
                case <-time.After(backoff):
                }
                if err := connect(); err == nil {
                        return
                } else {
                        br.SetStatus(func(s *bridge.Status) { s.LastError = err.Error() })
                        if backoff < 2*time.Minute {
                                backoff *= 2
                        }
                }
        }
}

func statusLoop(ctx context.Context, app *botcore.App, br *bridge.Bridge, phone string) {
        ticker := time.NewTicker(5 * time.Second)
        defer ticker.Stop()
        for {
                select {
                case <-ctx.Done():
                        return
                case <-ticker.C:
                        connected := app.WA != nil && app.WA.IsConnected()
                        br.SetStatus(func(s *bridge.Status) {
                                s.Connected = connected
                                s.Commands = len(app.Registry.List())
                                if connected {
                                        s.Phone = phone
                                        s.LastError = ""
                                }
                                if pairing := app.LastPairing(); pairing != nil {
                                        if time.Since(pairing.ExpiresAt) < 0 {
                                                s.PairingCode = pairing.Code
                                                s.PairingKind = pairing.Kind
                                        } else if !connected {
                                                s.PairingCode = "(kedaluwarsa — restart untuk kode baru)"
                                        }
                                }
                                s.LastChecked = time.Now()
                        })
                }
        }
}

// syncAdminNumbers membaca daftar nomor admin bot dari settings store.
func syncAdminNumbers(br *bridge.Bridge) {
        if br == nil {
                return
        }
        numbers := br.SettingsAdminNumbers()
        if len(numbers) > 0 {
                br.SetExtraAdmins(numbers)
        }
}

func adminNumbersLoop(ctx context.Context, br *bridge.Bridge) {
        ticker := time.NewTicker(60 * time.Second)
        defer ticker.Stop()
        for {
                select {
                case <-ctx.Done():
                        return
                case <-ticker.C:
                        syncAdminNumbers(br)
                        if enabled, ok := br.SettingsNotifications(); ok {
                                br.SetNotifications(enabled)
                        }
                }
        }
}

func envOr(key, fallback string) string {
        if v := strings.TrimSpace(os.Getenv(key)); v != "" {
                return v
        }
        return fallback
}

func envBool(key string, fallback bool) bool {
        switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
        case "1", "true", "yes", "on":
                return true
        case "0", "false", "no", "off":
                return false
        }
        return fallback
}

func envInt(key string, fallback int) int {
        v := strings.TrimSpace(os.Getenv(key))
        if v == "" {
                return fallback
        }
        n := 0
        for _, r := range v {
                if r < '0' || r > '9' {
                        return fallback
                }
                n = n*10 + int(r-'0')
        }
        if n <= 0 {
                return fallback
        }
        return n
}

func envCSV(key string) []string {
        raw := strings.TrimSpace(os.Getenv(key))
        if raw == "" {
                return nil
        }
        var out []string
        for _, part := range strings.Split(raw, ",") {
                if part = strings.TrimSpace(part); part != "" {
                        out = append(out, part)
                }
        }
        return out
}
