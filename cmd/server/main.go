package main

import (
        "context"
        "errors"
        "log"
        mountstore "mountstore"
        "mountstore/internal/bot"
        "mountstore/internal/bot/bridge"
        "mountstore/internal/bot/telegram"
        "mountstore/internal/config"
        "mountstore/internal/database"
        "mountstore/internal/email"
        "mountstore/internal/handler"
        "mountstore/internal/repository"
        "mountstore/internal/seed"
        "mountstore/internal/service"
        "mountstore/internal/supplier"
        "mountstore/internal/supplier/digiflazz"
        "mountstore/internal/supplier/miraclegaming"
        "mountstore/internal/worker"
        "net/http"
        "os"
        "os/signal"
        "strconv"
        "strings"
        "syscall"
        "time"
)

// resolveOrderID menerjemahkan nomor order (MST-...) atau UUID ke UUID pesanan.
func resolveOrderID(bridgeAPI interface {
	OrderDetail(ref string) (*bridge.OrderRow, error)
	OrderDetailByID(id string) (*bridge.OrderRow, error)
}, ref string) string {
	if order, err := bridgeAPI.OrderDetail(ref); err == nil && order != nil {
		return order.ID
	}
	if order, err := bridgeAPI.OrderDetailByID(ref); err == nil && order != nil {
		return order.ID
	}
	return ref
}

func main() {
        applyServerlessDefaults()
        cfg, err := config.Load(mountstore.EmbeddedEnv)
        if err != nil {
                log.Fatalf("configuration: %v", err)
        }
        if _, err := seed.WriteTo(cfg.DBPath); err != nil {
                log.Fatalf("seed: %v", err)
        }
        db, err := database.Open(cfg.DBPath)
        if err != nil {
                log.Fatalf("database: %v", err)
        }
        defer database.Close(db)
        if err := database.SeedRemoteCatalog(db, seed.Bytes); err != nil {
                log.Fatalf("seed remote: %v", err)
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
                log.Fatalf("bootstrap admin: %v", err)
        }
        adapters := map[string]supplier.Adapter{
                "digiflazz":     digiflazz.New(cfg.DigiflazzUsername, cfg.DigiflazzAPIKey, cfg.DigiflazzBaseURL, nil),
                "miraclegaming": miraclegaming.New(cfg.MiracleAPIKey, cfg.MiracleBaseURL, nil),
        }
        commerce := service.NewCommerceService(repo, &cfg, settings, notifications, adapters)
        commerce.SetRealtimeHub(hub)
        admin := service.NewAdminService(repo, &cfg, hub, settings)
        ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
        defer stop()
        botManager := bot.NewManager(cfg.DBPath)
        botBridge := botManager.Bridge()
        // Bot Telegram: token dibaca dari .env (TELEGRAM_BOT_TOKEN / BOT_TOKEN)
        // oleh pengguna sendiri — aplikasi tidak pernah menulis .env.
        tgManager := telegram.NewManager(botBridge, cfg.AppURL, settings)
        app, err := handler.New(&cfg, repo, auth, settings, commerce, admin, notifications, emails, hub, botBridge, adapters)
        if err != nil {
                log.Fatalf("handler: %v", err)
        }
        app.SyncResellerPricing()
        app.SetBotManager(botManager)
        app.SetTelegramManager(tgManager)
        if botBridge != nil {
                // Notifikasi order realtime fan-out: WhatsApp + Telegram + Control Center.
                commerce.SetOrderNotifier(service.FanoutNotifier{
                        WhatsApp: botBridge,
                        Telegram: tgManager,
                })
                // Aksi order dari bot (WhatsApp & Telegram): setiap aksi
                // divalidasi ulang oleh state machine di CommerceService —
                // idempotent dan hanya dari admin terdaftar.
                botBridge.SetOrderActions(bridge.OrderActions{
                        Confirm: func(orderRef string) (string, error) {
                                return commerce.ConfirmManualPayment(orderRef)
                        },
                        Cancel: func(orderRef, reason string) (string, error) {
                                res, err := commerce.CancelOrder(resolveOrderID(botBridge, orderRef), "", reason)
                                if err != nil {
                                        // Fallback ke alur lama bila pesanan auto.
                                        return commerce.CancelManualOrder(orderRef)
                                }
                                return res.Message, nil
                        },
                        Complete: func(orderRef, deliveryInfo string) (string, error) {
                                res, err := commerce.CompleteOrder(resolveOrderID(botBridge, orderRef), "", deliveryInfo)
                                if err != nil {
                                        if _, jerr := commerce.CompleteJokiOrder(orderRef); jerr != nil {
                                                return "", err
                                        }
                                        return "Pesanan ditandai selesai.", nil
                                }
                                return res.Message, nil
                        },
                        Approve: func(orderRef string) (string, error) {
                                res, err := commerce.ApproveOrder(resolveOrderID(botBridge, orderRef), "")
                                return res.Message, err
                        },
                        Reject: func(orderRef, reason string) (string, error) {
                                if strings.TrimSpace(reason) == "" {
                                        reason = "ditolak dari bot"
                                }
                                res, err := commerce.RejectOrder(resolveOrderID(botBridge, orderRef), "", reason)
                                return res.Message, err
                        },
                        Start: func(orderRef string) (string, error) {
                                res, err := commerce.StartOrderProcessing(resolveOrderID(botBridge, orderRef), "")
                                return res.Message, err
                        },
                })
                if numbers := botBridge.SettingsAdminNumbers(); len(numbers) > 0 {
                        botBridge.SetExtraAdmins(numbers)
                }
                if enabled, ok := botBridge.SettingsNotifications(); ok {
                        botBridge.SetNotifications(enabled)
                }
        }
        // Bot bisa dinyalakan dari Control Center walau BOT_ENABLED=false di .env:
        // setting bot_runtime_enabled=true menyala lagi bot saat server boot.
        if botManager != nil {
                if savedPhone := settings.String("bot_phone_number", ""); savedPhone != "" {
                        botManager.SetPhoneNumber(savedPhone)
                }
                if v := settings.String("bot_runtime_enabled", ""); v == "true" {
                        botManager.SetEnabled(true)
                        go func() {
                                if err := botManager.Start(); err == nil {
                                        log.Printf("[BOT][BOT][info] bot diaktifkan otomatis dari setting bot_runtime_enabled")
                                }
                        }()
                }
        }
        // Bot Telegram auto-start bila token ada di .env dan setting telegram_enabled aktif.
        if tgManager.HasToken() && settings.String("telegram_enabled", "false") == "true" {
                go func() {
                        if err := tgManager.Start(); err != nil {
                                log.Printf("[TG] start otomatis gagal: %v", err)
                        }
                }()
        }
        worker.New(repo, &cfg, commerce, emails, notifications).Start(ctx)
        server := &http.Server{
                Addr:              ":" + strconv.Itoa(cfg.Port),
                Handler:           normalizePath(app.Router()),
                ReadHeaderTimeout: 10 * time.Second,
                IdleTimeout:       90 * time.Second,
                MaxHeaderBytes:    1 << 20,
        }
        go func() {
                <-ctx.Done()
                shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
                defer cancel()
                if err := server.Shutdown(shutdownCtx); err != nil {
                        log.Printf("shutdown: %v", err)
                }
        }()
        log.Printf("MOUNT STORE listening on http://localhost:%d env=%s database=%s", cfg.Port, cfg.AppEnv, cfg.DBPath)
        if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
                log.Fatalf("server: %v", err)
        }
}
func isServerless() bool {
        return os.Getenv("VERCEL") != "" || os.Getenv("SERVERLESS") == "1"
}
func applyServerlessDefaults() {
        if !isServerless() {
                return
        }
        setDefault := func(key, value string) {
                if strings.TrimSpace(os.Getenv(key)) == "" {
                        os.Setenv(key, value)
                }
        }
        setDefault("DB_PATH", "/tmp/mountstore/mount_store.db")
        setDefault("UPLOADS_DIR", "/tmp/mountstore/uploads")
        setDefault("BOT_DB", "/tmp/mountstore/bot.db")
        setDefault("BOT_WA_DB", "/tmp/mountstore/whatsapp.db")
        setDefault("BOT_ENABLED", "false")
        setDefault("SYNC_INTERVAL_MINUTES", "525600")
        if os.Getenv("TRUST_PROXY") == "" {
                os.Setenv("TRUST_PROXY", "true")
                os.Setenv("TRUSTED_PROXY_CIDRS", "10.0.0.0/8,100.64.0.0/10,172.16.0.0/12,192.168.0.0/16,169.254.0.0/16")
        }
}
func normalizePath(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
                if path := r.URL.Path; len(path) > 1 && strings.HasSuffix(path, "/") {
                        r.URL.Path = strings.TrimRight(path, "/")
                        if r.URL.Path == "" {
                                r.URL.Path = "/"
                        }
                        r.URL.RawPath = ""
                }

                if r.Method == http.MethodHead {
                        r.Method = http.MethodGet
                }
                next.ServeHTTP(w, r)
        })
}
