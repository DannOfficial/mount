// Package handler mengekspos MOUNT STORE sebagai fungsi serverless Vercel.
//
// Vercel memanggil Handler untuk SETIAP request HTTP. Semua perilaku sama
// dengan cmd/server/main.go, kecuali:
//   - bot WhatsApp tidak dijalankan (butuh koneksi persisten + file sesi;
//     hanya aktif di server/VPS),
//   - worker berjalan tanpa sync supplier otomatis (supaya banyak instance
//     tidak memanggil API supplier bersamaan dan memicu 429; sync tetap
//     bisa dipicu manual dari admin panel),
//   - database & folder upload diletakkan di partisi /tmp yang bisa
//     ditulis, dengan snapshot katalog disalin otomatis saat cold start.
//
// File ini hanya dipakai Vercel; cmd/server/main.go (server/VPS) tidak
// berubah sama sekali.
package handler

import (
        "context"
        "log"
        "net/http"
        "os"
        "strings"
        "sync"

        "mountstore/internal/config"
        "mountstore/internal/database"
        "mountstore/internal/email"
        "mountstore/internal/handler"
        "mountstore/internal/payment"
        "mountstore/internal/payment/kasera"
        "mountstore/internal/repository"
        "mountstore/internal/seed"
        "mountstore/internal/service"
        "mountstore/internal/supplier"
        "mountstore/internal/supplier/digiflazz"
        "mountstore/internal/supplier/miraclegaming"
        "mountstore/internal/worker"

        mountstore "mountstore"
)

var (
        bootOnce sync.Once
        engine   http.Handler
        bootErr  error
)

// Handler adalah pintu masuk semua request HTTP di Vercel.
func Handler(w http.ResponseWriter, r *http.Request) {
        bootOnce.Do(boot)
        if bootErr != nil {
                log.Printf("[serverless] inisialisasi gagal: %v", bootErr)
                http.Error(w, "MOUNT STORE belum siap: "+bootErr.Error(), http.StatusInternalServerError)
                return
        }
        engine.ServeHTTP(w, r)
}

func boot() {
        applyServerlessDefaults()

        cfg, err := config.Load(mountstore.EmbeddedEnv)
        if err != nil {
                bootErr = err
                return
        }
        // Cold start instance baru: /tmp kosong, jadi salin snapshot katalog
        // (produk, kategori, metode pembayaran, settings, akun) dulu.
        if _, err := seed.WriteTo(cfg.DBPath); err != nil {
                bootErr = err
                return
        }
        db, err := database.Open(cfg.DBPath)
        if err != nil {
                bootErr = err
                return
        }
        repo := repository.New(db)
        hub := service.NewHub()
        settings := service.NewSettingsService(repo, &cfg)
        var sender email.Sender
        if cfg.SMTPEnabled {
                sender = email.NewSMTPSender(&cfg)
        }
        emails := email.NewService(repo, sender)
        notifications := service.NewNotificationService(repo, hub, emails)
        notifications.Configure(cfg.AppURL, cfg.AppSecret)
        auth := service.NewAuthService(repo, &cfg, settings, emails)
        if err := auth.BootstrapAdmin(); err != nil {
                bootErr = err
                return
        }
        adapters := map[string]supplier.Adapter{
                "digiflazz":     digiflazz.New(cfg.DigiflazzUsername, cfg.DigiflazzAPIKey, cfg.DigiflazzBaseURL, nil),
                "miraclegaming": miraclegaming.New(cfg.MiracleAPIKey, cfg.MiracleBaseURL, nil),
        }
        var gateway payment.Gateway
        if cfg.PaymentMode != "disabled" {
                gateway = kasera.New(cfg.KaseraAPIKey, cfg.KaseraBaseURL, nil)
        }
        commerce := service.NewCommerceService(repo, &cfg, settings, notifications, adapters, gateway)
        admin := service.NewAdminService(repo, &cfg, hub, settings)

        // bot WhatsApp sengaja tidak dijalankan di serverless (botBridge=nil):
        // whatsmeow butuh proses hidup terus-menerus + file sesi; itu tugas
        // deployment server/VPS.
        app, err := handler.New(&cfg, repo, auth, settings, commerce, admin, notifications, emails, hub, nil, adapters)
        if err != nil {
                bootErr = err
                return
        }

        // Worker memproses order/email/broadcast selama instance tetap hangat
        // (Fluid compute); sync supplier otomatis dimatikan lewat default env.
        worker.New(repo, &cfg, commerce, emails, notifications).Start(context.Background())

        engine = stripTrailingSlash(app.Router())
        log.Printf("[serverless] siap: db=%s seed=%dKB", cfg.DBPath, seed.Size()/1024)
}

// applyServerlessDefaults menyiapkan environment khas serverless. Nilai
// yang sudah diatur lewat dashboard Vercel (env vars) SELALU menang.
func applyServerlessDefaults() {
        setDefault := func(key, value string) {
                if strings.TrimSpace(os.Getenv(key)) == "" {
                        os.Setenv(key, value)
                }
        }
        setDefault("DB_PATH", "/tmp/mountstore/mount_store.db")
        setDefault("UPLOADS_DIR", "/tmp/mountstore/uploads")
        // 525600 menit = 1 tahun: menonaktifkan sync supplier otomatis agar
        // setiap cold start instance tidak memanggil API supplier (429); sync
        // manual dari admin panel tetap bisa.
        setDefault("SYNC_INTERVAL_MINUTES", "525600")
        setDefault("BOT_ENABLED", "false")
        if os.Getenv("TRUST_PROXY") == "" {
                // Edge/router Vercel berada di jaringan internal; dipercaya supaya
                // ClientIP() membaca X-Forwarded-For dan rate limiter per-IP akurat.
                os.Setenv("TRUST_PROXY", "true")
                os.Setenv("TRUSTED_PROXY_CIDRS", "10.0.0.0/8,100.64.0.0/10,172.16.0.0/12,192.168.0.0/16,169.254.0.0/16")
        }
}

// stripTrailingSlash identik dengan normalizePath di cmd/server/main.go:
// buang trailing slash sebelum request masuk gin agar tidak pernah terjadi
// redirect loop.
func stripTrailingSlash(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
                if path := r.URL.Path; len(path) > 1 && strings.HasSuffix(path, "/") {
                        r.URL.Path = strings.TrimRight(path, "/")
                        if r.URL.Path == "" {
                                r.URL.Path = "/"
                        }
                        r.URL.RawPath = ""
                }
                next.ServeHTTP(w, r)
        })
}
