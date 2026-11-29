package handler
import (
        "context"
        "log"
        mountstore "mountstore"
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
        "net/http"
        "os"
        "strings"
        "sync"
)
var (
        bootOnce sync.Once
        engine   http.Handler
        bootErr  error
)
func Handler(w http.ResponseWriter, r *http.Request) {
        // Vercel rewrites every application URL to this single Go function.
        // Restore the original URL path before passing the request to Gin.
        if originalPath := strings.TrimSpace(r.URL.Query().Get("__mount_path")); originalPath != "" {
                if !strings.HasPrefix(originalPath, "/") || strings.Contains(originalPath, "\\") {
                        http.Error(w, "invalid route", http.StatusBadRequest)
                        return
                }
                query := r.URL.Query()
                query.Del("__mount_path")
                r.URL.Path = originalPath
                r.URL.RawPath = ""
                r.URL.RawQuery = query.Encode()
        }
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
        app, err := handler.New(&cfg, repo, auth, settings, commerce, admin, notifications, emails, hub, nil, adapters)
        if err != nil {
                bootErr = err
                return
        }
        app.SyncResellerPricing()
        worker.New(repo, &cfg, commerce, emails, notifications).Start(context.Background())
        engine = stripTrailingSlash(app.Router())
        log.Printf("[serverless] siap: db=%s seed=%dKB", cfg.DBPath, seed.Size()/1024)
}
func applyServerlessDefaults() {
        setDefault := func(key, value string) {
                if strings.TrimSpace(os.Getenv(key)) == "" {
                        os.Setenv(key, value)
                }
        }
        setDefault("DB_PATH", "/tmp/mountstore/mount_store.db")
        setDefault("UPLOADS_DIR", "/tmp/mountstore/uploads")
        setDefault("SYNC_INTERVAL_MINUTES", "525600")
        setDefault("BOT_ENABLED", "false")
        if os.Getenv("TRUST_PROXY") == "" {
                os.Setenv("TRUST_PROXY", "true")
                os.Setenv("TRUSTED_PROXY_CIDRS", "10.0.0.0/8,100.64.0.0/10,172.16.0.0/12,192.168.0.0/16,169.254.0.0/16")
        }
}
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
