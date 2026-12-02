package handler

import (
        "bytes"
        "compress/gzip"
        "context"
        "encoding/base64"
        "encoding/json"
        "fmt"
        "github.com/coreos/go-oidc/v3/oidc"
        "github.com/gin-gonic/gin"
        "html/template"
        "io"
        "io/fs"
        "log"
        "mime"
        "mountstore/internal/bot/botview"
        "mountstore/internal/bot/bridge"
        "mountstore/internal/config"
        "mountstore/internal/domain"
        "mountstore/internal/email"
        "mountstore/internal/middleware"
        "mountstore/internal/repository"
        "mountstore/internal/service"
        "mountstore/internal/supplier"
        "mountstore/web"
        "net"
        "net/http"
        "net/url"
        "os"
        "strconv"
        "strings"
        "sync"
        "time"
)

type Handler struct {
        cfg          *config.Config
        repo         *repository.Repository
        auth         *service.AuthService
        settings     *service.SettingsService
        commerce     *service.CommerceService
        admin        *service.AdminService
        notify       *service.NotificationService
        emails       *email.Service
        hub          *service.Hub
        botBridge    *bridge.Bridge
        botManager   BotManagerControl
        tgManager    TelegramControl
        suppliers    map[string]supplier.Adapter
        oidcVerifier oidcTokenVerifier
        oidcClientID string
        oidcMu       sync.Mutex
        templates    map[string]*template.Template
}
type googleIdentity struct {
        Subject       string
        Nonce         string
        Email         string
        EmailVerified bool
        Name          string
        Picture       string
}
type oidcTokenVerifier interface {
        Verify(context.Context, string) (*googleIdentity, error)
}
type googleTokenVerifier struct {
        verifier *oidc.IDTokenVerifier
}

func (v *googleTokenVerifier) Verify(ctx context.Context, raw string) (*googleIdentity, error) {
        token, err := v.verifier.Verify(ctx, raw)
        if err != nil {
                return nil, err
        }
        var claims struct {
                Email         string `json:"email"`
                EmailVerified bool   `json:"email_verified"`
                Name          string `json:"name"`
                Picture       string `json:"picture"`
        }
        if err := token.Claims(&claims); err != nil {
                return nil, err
        }
        return &googleIdentity{
                Subject: token.Subject, Nonce: token.Nonce, Email: claims.Email,
                EmailVerified: claims.EmailVerified, Name: claims.Name, Picture: claims.Picture,
        }, nil
}
func New(cfg *config.Config, repo *repository.Repository, auth *service.AuthService, settings *service.SettingsService, commerce *service.CommerceService, admin *service.AdminService, notify *service.NotificationService, emails *email.Service, hub *service.Hub, botBridge *bridge.Bridge, suppliers map[string]supplier.Adapter) (*Handler, error) {
        funcs := template.FuncMap{
                "money": formatMoney,
                "recordValue": func(value interface{}) string {
                        if value == nil {
                                return ""
                        }
                        return fmt.Sprint(value)
                },
                "date":     formatDate,
                "datetime": formatDateTime,
                "localDateTime": func(value *time.Time) string {
                        if value == nil || value.IsZero() {
                                return ""
                        }
                        return value.In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02T15:04")
                },
                "status":      statusLabel,
                "statusClass": statusClass,
                "lower":       strings.ToLower,
                "title":       strings.Title,
                "add":         func(a, b int) int { return a + b },
                "sub":         func(a, b int) int { return a - b },
                "mul":         func(a, b int64) int64 { return a * b },
                "safeURL": func(value string) template.URL {
                        if validHTTPURL(value) && value != "" || validInternalURL(value) {
                                return template.URL(value)
                        }
                        return ""
                },
                "safeImageURL": func(value string) template.URL {
                        if validHTTPURL(value) && value != "" || validInternalURL(value) {
                                return template.URL(value)
                        }
                        if strings.HasPrefix(value, "data:image/") {
                                header, encoded, ok := strings.Cut(value, ",")
                                if ok && strings.HasSuffix(header, ";base64") {
                                        raw, err := base64.StdEncoding.DecodeString(encoded)
                                        declared := strings.TrimSuffix(strings.TrimPrefix(header, "data:"), ";base64")
                                        detected := http.DetectContentType(raw)
                                        if err == nil && len(raw) > 0 && len(raw) <= bannerMaxBytes && detected == declared &&
                                                (declared == "image/png" || declared == "image/jpeg" || declared == "image/gif" || declared == "image/webp") {
                                                return template.URL(value)
                                        }
                                }
                        }
                        return ""
                },
                "settingValue": func(value interface{}) string {
                        if text, ok := value.(string); ok {
                                var decoded string
                                if json.Unmarshal([]byte(text), &decoded) == nil {
                                        return decoded
                                }
                                return text
                        }
                        switch typed := value.(type) {
                        case float64:
                                return strconv.FormatFloat(typed, 'f', -1, 64)
                        case int64:
                                return strconv.FormatInt(typed, 10)
                        case bool:
                                return strconv.FormatBool(typed)
                        case nil:
                                return ""
                        default:
                                return fmt.Sprint(value)
                        }
                },
                "slice":       func(values ...string) []string { return values },
                "contactLink": func(kind, value string) string { return contactLink(kind, value) },
                "splitLines": func(value string) []string {
                        if value == "" {
                                return nil
                        }
                        return strings.Split(strings.ReplaceAll(value, "\r\n", "\n"), "\n")
                },
                "userIDList": func(value string) string {
                        var ids []string
                        if json.Unmarshal([]byte(value), &ids) != nil {
                                return value
                        }
                        return strings.Join(ids, ", ")
                },
                "catIcon":   categoryIcon,
                "navIcon":   navIconSVG,
                "hasPrefix": strings.HasPrefix,
                "hasSuffix": strings.HasSuffix,
                "contains":  strings.Contains,
        }
        shared, err := template.New("").Funcs(funcs).ParseFS(web.FS, "templates/base.html", "templates/components.html")
        if err != nil {
                return nil, fmt.Errorf("parse shared templates: %w", err)
        }
        templates := make(map[string]*template.Template)
        for _, pattern := range []string{"templates/*.html", "templates/admin/*.html", "templates/auth/*.html", "templates/customer/*.html"} {
                pages, err := fs.Glob(web.FS, pattern)
                if err != nil {
                        return nil, fmt.Errorf("find templates %s: %w", pattern, err)
                }
                for _, page := range pages {
                        if page == "templates/base.html" || page == "templates/components.html" {
                                continue
                        }
                        pageTemplate, err := shared.Clone()
                        if err != nil {
                                return nil, fmt.Errorf("clone templates: %w", err)
                        }
                        if _, err := pageTemplate.ParseFS(web.FS, page); err != nil {
                                return nil, fmt.Errorf("parse template %s: %w", page, err)
                        }
                        templates[strings.TrimPrefix(page, "templates/")] = pageTemplate
                }
        }
        return &Handler{cfg: cfg, repo: repo, auth: auth, settings: settings, commerce: commerce, admin: admin, notify: notify, emails: emails, hub: hub, botBridge: botBridge, suppliers: suppliers, templates: templates}, nil
}

type BotManagerControl interface {
        Start() error
        Stop() error
        Restart() error
        SetEnabled(enabled bool)
        SetPhoneNumber(phone string)
        RuntimeStatus() botview.ManagerStatus
        RecentLogs(limit int) []botview.LogEntry
        BotUsers(limit int) []botview.UserRow
        BotGroups(limit int) []botview.UserRow
}

func (h *Handler) SetBotManager(m BotManagerControl) {
        h.botManager = m
}
func (h *Handler) googleVerifier(ctx context.Context, clientID string) (oidcTokenVerifier, error) {
        h.oidcMu.Lock()
        defer h.oidcMu.Unlock()
        if h.oidcVerifier != nil && h.oidcClientID == clientID {
                return h.oidcVerifier, nil
        }
        provider, err := oidc.NewProvider(ctx, "https://accounts.google.com")
        if err != nil {
                return nil, err
        }
        h.oidcVerifier = &googleTokenVerifier{verifier: provider.Verifier(&oidc.Config{ClientID: clientID})}
        h.oidcClientID = clientID
        return h.oidcVerifier, nil
}
func (h *Handler) Router() *gin.Engine {
        if h.cfg.AppEnv == "production" {
                gin.SetMode(gin.ReleaseMode)
        } else {
                gin.SetMode(gin.DebugMode)
        }
        router := gin.New()
        router.RedirectTrailingSlash = false
        router.Use(gin.Recovery(), middleware.SecurityHeaders(), middleware.PublicFileGuard(), h.requestLogger(), h.canonicalOrigin())
        if h.cfg.TrustProxy {
                if err := router.SetTrustedProxies(h.cfg.TrustedProxies); err != nil {
                        log.Fatalf("trusted proxies: %v", err)
                }
        } else {
                router.SetTrustedProxies(nil)
        }
        rateLimit := middleware.NewRateLimiter(h.settings.Int("rate_limit_per_minute", 300))
        authRateLimit := middleware.NewRateLimiter(h.settings.Int("auth_rate_limit_per_minute", 60))
        router.Use(middleware.DatabaseGate(h.repo, h.httpError))
        router.Use(func(c *gin.Context) {
                if strings.HasPrefix(c.Request.URL.Path, "/static/") || strings.HasPrefix(c.Request.URL.Path, "/healthz") || strings.HasPrefix(c.Request.URL.Path, "/readyz") {
                        c.Next()
                        return
                }
                if c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead {
                        if c.Request.URL.Path == "/api/v1/events" || !strings.HasPrefix(c.Request.URL.Path, "/api/") {
                                c.Next()
                                return
                        }
                }
                rateLimit.Middleware(h.httpError)(c)
        })
        router.Use(middleware.OptionalAuth(h.repo, h.cfg.AppSecret))
        router.Use(h.sameOrigin())
        router.Use(h.siteGate())
        router.Use(h.maintenance())
        staticFS, err := fs.Sub(web.FS, "static")
        if err != nil {
                log.Fatalf("static assets: %v", err)
        }

        router.GET("/static/*asset", func(c *gin.Context) {
                name := strings.TrimPrefix(c.Param("asset"), "/")
                if name == "" || strings.Contains(name, "..") || strings.Contains(name, "\x00") {
                        c.Status(http.StatusNotFound)
                        return
                }
                source, readErr := fs.ReadFile(staticFS, name)
                if readErr != nil {
                        c.Status(http.StatusNotFound)
                        return
                }
                c.Header("Cache-Control", "public, max-age=86400")
                // Kompresi gzip: file .gz pra-kompressi dipakai HANYA bila
                // isinya identik dengan sumber (checksum). Jika .gz basi
                // (sumber berubah tanpa regenerasi), kompresi dilakukan
                // on-the-fly — mencegah browser menerima JS/CSS lama yang
                // mengalahkan cache-busting ?v=.
                contentType := staticContentType(name)
                compressible := strings.HasPrefix(contentType, "text/") ||
                        strings.Contains(contentType, "javascript") ||
                        strings.Contains(contentType, "json") ||
                        strings.HasSuffix(name, ".svg")
                if strings.Contains(c.GetHeader("Accept-Encoding"), "gzip") && compressible && len(source) > 512 {
                        var payload []byte
                        if data, err := fs.ReadFile(staticFS, name+".gz"); err == nil && gzipMatches(data, source) {
                                payload = data
                        } else {
                                payload = gzipCached(name, source)
                        }
                        c.Header("Content-Encoding", "gzip")
                        c.Header("Vary", AcceptEncodingHeader)
                        c.Data(http.StatusOK, contentType, payload)
                        return
                }
                c.Data(http.StatusOK, contentType, source)
        })
        _ = os.MkdirAll(uploadsRoot(), 0o755)
        router.Static("/media", uploadsRoot())
        router.GET("/healthz", h.health)
        router.GET("/readyz", h.ready)
        router.GET("/maintenance", h.maintenancePage)
        router.GET("/cf", h.cfGatePage)
        router.POST("/cf/verify", authRateLimit.Middleware(h.httpError), h.cfGateVerify)
        router.GET("/", h.home)
        router.GET("/products", h.catalog)
        router.GET("/products/:slug", h.productDetail)
        router.GET("/categories/:slug", h.category)
        router.GET("/contact", h.contact)
        router.POST("/contact", h.contact)
        router.GET("/faq", h.faq)
        router.GET("/terms", func(c *gin.Context) { h.legal(c, "terms") })
        router.GET("/privacy", func(c *gin.Context) { h.legal(c, "privacy") })
        router.GET("/unsubscribe", h.unsubscribePage)
        router.POST("/unsubscribe", h.unsubscribe)
        router.GET("/check-username", h.checkUsernamePage)
        router.POST("/api/v1/check-username", h.apiCheckUsername)
        router.GET("/payment-methods", h.paymentMethodsPage)
        router.GET("/reseller", h.resellerPage)
        router.GET("/transactions", h.transactionsPage)
        router.POST("/transactions/track", h.trackOrderByNumber)
        router.POST("/api/v1/voucher/preview", h.voucherPreview)
        router.GET("/api/v1/system/control", h.controlStatus)
        router.POST("/api/v1/system/control", h.controlAction)
        router.GET("/login", h.loginPage)
        router.POST("/login", authRateLimit.Middleware(h.httpError), h.login)
        router.GET("/register", h.registerPage)
        router.POST("/register", authRateLimit.Middleware(h.httpError), h.register)
        router.GET("/forgot-password", h.forgotPage)
        router.POST("/forgot-password", authRateLimit.Middleware(h.httpError), h.forgot)
        router.GET("/reset-password", h.resetPage)
        router.POST("/reset-password", authRateLimit.Middleware(h.httpError), h.reset)
        router.GET("/verify-email", h.verifyEmail)
        router.GET("/auth/google", h.googleLogin)
        router.GET("/auth/google/callback", h.googleCallback)
        router.GET("/api/v1/bootstrap", h.bootstrap)
        router.GET("/api/v1/products", h.apiProducts)
        router.GET("/api/v1/products/:slug", h.apiProduct)
        router.GET("/api/v1/categories", h.apiCategories)
        router.POST("/webhooks/qris", h.qrisWebhook)
        router.POST("/webhooks/casaku", h.casakuWebhook)
        router.POST("/webhooks/dongtube", h.dongtubeWebhook)
        router.POST("/webhooks/digiflazz", h.digiflazzWebhook)
        guestGroup := router.Group("/")
        guestGroup.Use(middleware.CSRF(h.httpError), middleware.NoStore())
        {
                guestGroup.GET("/checkout/:slug", h.checkoutPage)
                guestGroup.POST("/checkout", h.checkout)
                guestGroup.GET("/orders/:id", h.orderDetail)
                guestGroup.GET("/orders/:id/payment", h.paymentPage)
                guestGroup.GET("/orders/:id/pay", h.paymentPage)
                guestGroup.POST("/orders/:id/pay", h.retryPayment)
                guestGroup.POST("/orders/:id/declared", h.paymentDeclared)
                guestGroup.GET("/orders/:id/qr.png", h.orderQRImage)
                guestGroup.GET("/api/v1/orders/:id/events", h.orderEvents)
        }
        authGroup := router.Group("/")
        authGroup.Use(middleware.Auth(h.repo, h.cfg.AppSecret, h.httpError), middleware.CSRF(h.httpError), middleware.NoStore())
        {
                authGroup.POST("/logout", h.logout)
                authGroup.GET("/dashboard", h.dashboard)
                authGroup.POST("/reseller/join", h.resellerJoin)
                authGroup.GET("/orders", h.orders)
                authGroup.GET("/notifications", h.notificationsPage)
                authGroup.POST("/notifications/:id/read", h.markNotificationRead)
                authGroup.POST("/notifications/read-all", h.markAllNotificationsRead)
                authGroup.GET("/profile", h.profilePage)
                authGroup.POST("/profile", h.updateProfile)
                authGroup.GET("/security", h.securityPage)
                authGroup.POST("/security/password", h.changePassword)
                authGroup.POST("/security/sessions/:id/revoke", h.revokeSession)
                authGroup.GET("/wallet", h.walletPage)
                authGroup.POST("/wallet/topup", h.walletTopup)
                authGroup.POST("/security/pin", h.pinSetup)
                authGroup.POST("/security/pin/disable", h.pinDisable)
                authGroup.GET("/api/v1/me", h.me)
                authGroup.GET("/api/v1/orders", h.apiOrders)
                authGroup.GET("/api/v1/notifications", h.apiNotifications)
                authGroup.GET("/api/v1/events", h.events)
        }
        adminGroup := router.Group("/admin")
        adminGroup.Use(middleware.Auth(h.repo, h.cfg.AppSecret, h.httpError), middleware.Admin(h.repo, h.httpError), middleware.CSRF(h.httpError), middleware.NoStore())
        {
                adminGroup.GET("/api/events", h.adminEvents)
                adminGroup.GET("", h.adminOverview)
                adminGroup.GET("/products", h.adminProducts)
                adminGroup.GET("/products/import", h.adminProductsImport)
                adminGroup.GET("/products/import/template", h.adminProductsImportTemplate)
                adminGroup.POST("/products/import", h.adminProductsImportSave)
                adminGroup.GET("/products/export", h.adminProductsExport)
                adminGroup.GET("/products/new", h.adminProductForm)
                adminGroup.GET("/products/:id/edit", h.adminProductForm)
                adminGroup.POST("/products", h.adminProductSave)
                adminGroup.POST("/products/:id", h.adminProductSave)
                adminGroup.POST("/products/:id/delete", h.adminProductDelete)
                adminGroup.POST("/products/:id/quick", h.adminProductQuick)
                adminGroup.GET("/categories", h.adminCategories)
                adminGroup.POST("/categories", h.adminCategorySave)
                adminGroup.POST("/categories/:id/delete", h.adminCategoryDelete)
                adminGroup.GET("/suppliers", h.adminSuppliers)
                adminGroup.POST("/suppliers/:id", h.adminSupplierSave)
                adminGroup.POST("/suppliers/:id/test", h.adminSupplierTest)
                adminGroup.POST("/suppliers/:id/sync", h.adminSupplierSync)
                adminGroup.GET("/orders", h.adminOrders)
                adminGroup.GET("/orders/export", h.adminOrdersExport)
                adminGroup.GET("/orders/:id", h.adminOrderDetail)
                adminGroup.GET("/customers", h.adminCustomers)
                adminGroup.GET("/customers/:id", h.adminCustomerDetail)
                adminGroup.POST("/customers/:id", h.adminCustomerSave)
                adminGroup.GET("/settings", h.adminSettings)
                adminGroup.POST("/settings", h.adminSettingsSave)
                adminGroup.POST("/settings/quickbuttons", h.adminQuickButtonsSave)
                adminGroup.GET("/marquees", h.adminMarquees)
                adminGroup.POST("/marquees", h.adminMarqueeSave)
                adminGroup.POST("/marquees/:id", h.adminMarqueeSave)
                adminGroup.POST("/marquees/:id/delete", h.adminMarqueeDelete)
                adminGroup.GET("/banners", h.adminBanners)
                adminGroup.GET("/banner-studio", h.adminBannerStudio)
                adminGroup.POST("/banner-studio/save", h.adminBannerStudioSave)
                adminGroup.POST("/banners", h.adminBannerSave)
                adminGroup.POST("/banners/:id", h.adminBannerSave)
                adminGroup.POST("/banners/:id/delete", h.adminBannerDelete)
                adminGroup.GET("/payments", h.adminPayments)
                adminGroup.POST("/payments", h.adminPaymentSave)
                adminGroup.POST("/payments-gateway-test", h.adminQRISTest)
                adminGroup.POST("/payments/qris-webhook", h.adminQRISWebhookSave)
                adminGroup.POST("/payments/qris-gateway", h.adminQRISGatewaySave)
                adminGroup.POST("/payments/ewallet-gateway", h.adminEwalletGatewaySave)
                adminGroup.POST("/payments/ewallet-gateway-test", h.adminEwalletGatewayTest)
                adminGroup.GET("/payouts/products", h.adminPayoutProducts)
                adminGroup.POST("/payouts/withdraw", h.adminPayoutWithdraw)
                adminGroup.POST("/payouts/refresh", h.adminPayoutRefresh)
                adminGroup.GET("/payouts/status", h.adminPayoutStatus)
                adminGroup.GET("/payouts/qris/:id", h.adminPayoutQRIS)
                adminGroup.POST("/payments/:id", h.adminPaymentSave)
                adminGroup.POST("/payments/:id/delete", h.adminPaymentDelete)
                adminGroup.POST("/orders/:id/confirm-payment", h.adminConfirmPayment)
                adminGroup.POST("/orders/:id/approve", h.adminOrderApprove)
                adminGroup.POST("/orders/:id/reject", h.adminOrderReject)
                adminGroup.POST("/orders/:id/start", h.adminOrderStart)
                adminGroup.POST("/orders/:id/complete", h.adminOrderCompleteAction)
                adminGroup.POST("/orders/:id/cancel", h.adminOrderCancel)
                adminGroup.POST("/orders/:id/note", h.adminOrderNote)
                adminGroup.POST("/orders/:id/delivery", h.adminOrderDelivery)
                adminGroup.POST("/orders/:id/refund-review", h.adminOrderRefundReview)
                adminGroup.POST("/customers/:id/reseller", h.adminCustomerReseller)
                adminGroup.POST("/settings/logo", h.adminSettingsLogo)
                adminGroup.POST("/settings/navbar", h.adminNavbarSave)
                adminGroup.POST("/settings/favicon", h.adminSettingsFavicon)
                adminGroup.POST("/settings/ogimage", h.adminSettingsOGImage)
                adminGroup.GET("/broadcasts", h.adminBroadcasts)
                adminGroup.POST("/broadcasts", h.adminBroadcastSave)
                adminGroup.GET("/broadcasts/:id", h.adminBroadcastDetail)
                adminGroup.POST("/broadcasts/:id", h.adminBroadcastSave)
                adminGroup.POST("/broadcasts/:id/cancel", h.adminBroadcastCancel)
                adminGroup.POST("/broadcasts/:id/delete", h.adminBroadcastDelete)
                adminGroup.GET("/email-templates", h.adminEmailTemplates)
                adminGroup.GET("/email-templates/:code", h.adminEmailTemplateForm)
                adminGroup.POST("/email-templates/:code", h.adminEmailTemplateSave)
                adminGroup.GET("/email-deliveries", h.adminEmailDeliveries)
                adminGroup.POST("/email-deliveries/:id/retry", h.adminEmailDeliveryRetry)
                adminGroup.GET("/database", h.adminDatabase)
                adminGroup.POST("/database/backup", h.adminBackup)
                adminGroup.GET("/database/backup/:id/download", h.adminBackupDownload)
                adminGroup.POST("/database/restore", h.adminRestore)
                adminGroup.POST("/database/integrity", h.adminIntegrity)
                adminGroup.GET("/database/export", h.adminExport)
                adminGroup.GET("/vouchers", h.adminVouchers)
                adminGroup.POST("/vouchers", h.adminVoucherSave)
                adminGroup.POST("/vouchers/:id", h.adminVoucherSave)
                adminGroup.POST("/vouchers/:id/delete", h.adminVoucherDelete)
                adminGroup.GET("/wallet", h.adminWallet)
                adminGroup.POST("/wallet/send", h.adminSendBalance)
                adminGroup.POST("/customers/:id/balance", h.adminSendBalanceForCustomer)
                adminGroup.GET("/bot", h.adminBot)
                adminGroup.POST("/bot", h.adminBotSave)
                adminGroup.POST("/bot/test", h.adminBotTest)
                adminGroup.POST("/bot/start", h.adminBotStart)
                adminGroup.POST("/bot/stop", h.adminBotStop)
                adminGroup.POST("/bot/restart", h.adminBotRestart)
                adminGroup.POST("/bot/telegram", h.adminTelegramSave)
                adminGroup.POST("/bot/telegram/start", h.adminTelegramStart)
                adminGroup.POST("/bot/telegram/stop", h.adminTelegramStop)
                adminGroup.POST("/bot/telegram/restart", h.adminTelegramRestart)
                adminGroup.POST("/bot/telegram/test", h.adminTelegramTest)
                adminGroup.POST("/customers/:id/role", h.adminCustomerRole)
                adminGroup.GET("/logs", h.adminLogs)
                adminGroup.POST("/jobs/:id/retry", h.adminJobRetry)
        }
        router.NoRoute(h.notFound)
        return router
}
func (h *Handler) requestLogger() gin.HandlerFunc {
        return func(c *gin.Context) {
                start := time.Now()
                c.Next()
                entry := map[string]interface{}{
                        "method": c.Request.Method, "path": c.Request.URL.Path,
                        "status": c.Writer.Status(), "duration_ms": time.Since(start).Milliseconds(),
                        "ip": middleware.ClientIP(c),
                }
                if forwarded := c.GetHeader("X-Forwarded-For"); forwarded != "" {
                        entry["xff"] = forwarded
                }
                encoded, _ := json.Marshal(entry)
                log.Println(string(encoded))
        }
}
func (h *Handler) canonicalOrigin() gin.HandlerFunc {
        expected, err := url.Parse(h.cfg.AppURL)
        if err != nil || expected.Host == "" {
                return func(c *gin.Context) { c.Next() }
        }
        return func(c *gin.Context) {
                if h.cfg.AppEnv == "production" || (c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead) {
                        c.Next()
                        return
                }
                c.Next()
        }
}
func (h *Handler) sameOrigin() gin.HandlerFunc {
        expected, err := url.Parse(h.cfg.AppURL)
        if err != nil || expected.Host == "" {
                return func(c *gin.Context) { c.Next() }
        }
        unverifiableProxy := isLoopbackHost(expected.Host) || isPrivateHost(expected.Host)
        return func(c *gin.Context) {
                if unverifiableProxy {
                        c.Next()
                        return
                }
                if c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead || c.Request.Method == http.MethodOptions {
                        c.Next()
                        return
                }
                origin := c.GetHeader("Origin")
                if origin == "" {
                        if referer := c.GetHeader("Referer"); referer != "" {
                                if parsed, parseErr := url.Parse(referer); parseErr == nil {
                                        origin = parsed.Scheme + "://" + parsed.Host
                                }
                        }
                }
                if origin == "" {
                        c.Next()
                        return
                }
                parsed, parseErr := url.Parse(origin)
                if parseErr != nil {
                        h.httpError(c, http.StatusForbidden, "Permintaan dari origin lain ditolak. Buka aplikasi melalui alamat resmi.")
                        c.Abort()
                        return
                }
                valid := strings.EqualFold(parsed.Scheme, expected.Scheme) && strings.EqualFold(parsed.Host, expected.Host)
                if !valid {
                        requestHost := requestHostname(c.Request.Host)
                        originHost := requestHostname(parsed.Host)
                        requestPort := portOf(c.Request.Host)
                        originPort := portOf(parsed.Host)
                        if originHost != "" && requestHost != "" && strings.EqualFold(originHost, requestHost) && (originPort == "" || requestPort == "" || originPort == requestPort) {
                                valid = true
                        }
                }
                if !valid {
                        forwarded := c.GetHeader("X-Forwarded-Host")
                        if forwarded != "" {
                                forwardedHost := requestHostname(forwarded)
                                originHost := requestHostname(parsed.Host)
                                if forwardedHost != "" && originHost != "" && strings.EqualFold(forwardedHost, originHost) {
                                        valid = true
                                }
                        }
                }
                if !valid && h.cfg.AppEnv != "production" {
                        valid = true
                }
                if !valid {
                        h.httpError(c, http.StatusForbidden, "Permintaan dari origin lain ditolak. Buka aplikasi melalui alamat resmi.")
                        c.Abort()
                        return
                }
                c.Next()
        }
}
func requestHostname(host string) string {
        parsed, err := url.Parse("//" + host)
        if err != nil {
                return ""
        }
        return parsed.Hostname()
}
func portOf(host string) string {
        parsed, err := url.Parse("//" + host)
        if err != nil {
                return ""
        }
        return parsed.Port()
}
func isLoopbackHost(host string) bool {
        host = strings.Trim(strings.ToLower(host), "[]")
        if parsed, err := url.Parse("//" + host); err == nil && parsed.Hostname() != "" {
                host = parsed.Hostname()
        }
        if host == "localhost" {
                return true
        }
        ip := net.ParseIP(host)
        return ip != nil && ip.IsLoopback()
}
func isPrivateHost(host string) bool {
        host = strings.Trim(strings.ToLower(host), "[]")
        hostname := host
        if parsed, err := url.Parse("//" + host); err == nil && parsed.Hostname() != "" {
                hostname = parsed.Hostname()
        }
        if strings.HasSuffix(hostname, ".localhost") || strings.HasSuffix(hostname, ".internal") || strings.HasSuffix(hostname, ".local") {
                return true
        }
        if hostname == "localhost" {
                return true
        }
        ip := net.ParseIP(hostname)
        if ip == nil {
                return false
        }
        if ip.IsLoopback() || ip.IsLinkLocalUnicast() {
                return true
        }
        if ip4 := ip.To4(); ip4 != nil {
                return ip4[0] == 10 || (ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31) || (ip4[0] == 192 && ip4[1] == 168)
        }
        return false
}
func contactLink(kind, raw string) string {
        value := strings.TrimSpace(raw)
        if value == "" {
                return ""
        }
        lower := strings.ToLower(value)
        if strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "mailto:") {
                return value
        }
        for _, prefix := range []string{"wa.me/", "api.whatsapp.com/", "t.me/", "telegram.me/", "instagram.com/", "www.instagram.com/"} {
                if strings.HasPrefix(lower, prefix) {
                        return "https://" + value
                }
        }
        handle := strings.TrimPrefix(value, "@")
        switch kind {
        case "wa":
                digits := ""
                for _, r := range handle {
                        if r >= '0' && r <= '9' {
                                digits += string(r)
                        }
                }
                if digits == "" || len(digits) < 8 {
                        return ""
                }
                if strings.HasPrefix(digits, "0") {
                        digits = "62" + digits[1:]
                }
                return "https://wa.me/" + digits
        case "tg":
                name := strings.TrimSpace(strings.TrimPrefix(lower, "@"))
                if name == "" || strings.ContainsAny(name, " /@") || !isSocialHandle(name) {
                        return ""
                }
                return "https://t.me/" + name
        case "ig":
                name := strings.TrimSpace(strings.TrimPrefix(lower, "@"))
                if name == "" || strings.ContainsAny(name, " /@") || !isSocialHandle(name) {
                        return ""
                }
                return "https://instagram.com/" + name
        case "email":
                if strings.Contains(handle, "@") && !strings.ContainsAny(handle, " /") && len(handle) > 3 {
                        return "mailto:" + handle
                }
                return ""
        }
        return ""
}
func isSocialHandle(name string) bool {
        if len(name) < 3 || len(name) > 40 {
                return false
        }
        for _, r := range name {
                switch {
                case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_':
                default:
                        return false
                }
        }
        return true
}
func (h *Handler) maintenance() gin.HandlerFunc {
        return func(c *gin.Context) {
                if !h.settings.Bool("maintenance_mode", false) {
                        c.Next()
                        return
                }
                path := c.Request.URL.Path
                allowed := strings.HasPrefix(path, "/static") || strings.HasPrefix(path, "/media") || path == "/maintenance" || path == "/login" || path == "/logout" || path == "/healthz" || path == "/readyz" || strings.HasPrefix(path, "/webhooks") || strings.HasPrefix(path, "/api/v1") || strings.HasPrefix(path, "/admin") || strings.HasPrefix(path, "/auth/google")
                if user := middleware.CurrentUser(c); user != nil && user.Role == domain.RoleAdmin {
                        c.Next()
                        return
                }
                if allowed || path == "/" {
                        c.Next()
                        return
                }
                c.Redirect(http.StatusTemporaryRedirect, "/")
        }
}

type pageData map[string]interface{}

// marqueeFallbackItems dipakai bila belum ada marquee header yang dikonfigurasi.
var marqueeFallbackItems = []domain.Marquee{
        {Text: "INSTANT DELIVERY — proses otomatis 24 jam", Link: "/products"},
        {Text: "Pembayaran 100% terverifikasi & otomatis", Link: "/faq"},
}

func (h *Handler) render(c *gin.Context, name string, data pageData) {
        settings, _ := h.settings.Map()
        user := middleware.CurrentUser(c)
        session := middleware.CurrentSession(c)
        csrf := ""
        if session != nil {
                csrf = session.CSRFToken
        }
        unread := int64(0)
        if user != nil {
                unread, _ = h.repo.UnreadNotificationCount(user.ID)
        }
        categories, _ := h.repo.ListCategories(true)
        // Bar marquee selalu memakai item AKTIF saja (termasuk di halaman admin);
        // daftar lengkap untuk pengelolaan diambil sendiri oleh handler admin.
        marquees, _ := h.repo.ListActiveMarquees()
        headerMarquees := make([]domain.Marquee, 0, len(marquees))
        footerMarquees := make([]domain.Marquee, 0, len(marquees))
        for _, marquee := range marquees {
                if marquee.Position == "footer" {
                        footerMarquees = append(footerMarquees, marquee)
                } else {
                        headerMarquees = append(headerMarquees, marquee)
                }
        }
        if len(headerMarquees) == 0 {
                headerMarquees = marqueeFallbackItems
        }
        // Marquee dirender SATU set per posisi. Penggandaan konten untuk loop
        // mulus ditangani app.js (satu-satunya sumber kebenaran) dengan jaminan
        // lebar grup >= lebar bar sehingga teks tidak pernah tampak dobel.
        data["Settings"] = settings
        data["User"] = user
        data["CSRF"] = csrf
        data["Categories"] = categories
        data["HeaderMarquees"] = headerMarquees
        data["FooterMarquees"] = footerMarquees
        if _, exists := data["Marquees"]; !exists {
                data["Marquees"] = marquees
        }
        data["Unread"] = unread
        data["Now"] = time.Now()
        data["PageClass"] = data["PageClass"]
        data["MascotExpression"] = h.settings.String("mascot_expression", "greeting")
        data["IsReseller"] = user != nil && user.IsReseller()
        data["ResellerDiscountPercent"] = h.settings.Int("reseller_discount_percent", 11)
        data["ResellerEnabled"] = h.settings.Bool("reseller_enabled", true)
        data["PaymentMethods"] = h.activeMethodViews()
        data["LogoURL"] = h.settings.String("site_logo_url", "")
        data["FaviconURL"] = h.settings.String("favicon_url", "")
        data["OGImageURL"] = h.settings.String("og_image_url", "")
        data["AppURL"] = h.cfg.AppURL
        data["CanonicalPath"] = c.Request.URL.Path
        data["MaintenanceMode"] = h.settings.Bool("maintenance_mode", false)
        if _, exists := data["NavbarLinks"]; !exists {
                data["NavbarLinks"] = h.navbarLinkViews()
        }
        pages := h.settings.String("mascot_pages", "home,auth,error,empty")
        pageKey := strings.Split(name, ".")[0]
        data["ShowMascot"] = strings.Contains(","+pages+",", ","+pageKey+",") || strings.Contains(","+pages+",", ",auth,") && strings.Contains(name, "auth/")
        siteKey := h.settings.TurnstileSiteKey()
        secretKey := h.settings.TurnstileSecretKey()
        data["TurnstileSiteKey"] = siteKey
        data["TurnstileRequired"] = h.settings.Bool("turnstile_required", false) && siteKey != "" && secretKey != ""
        c.Header("Cache-Control", "no-store")
        tmpl, ok := h.templates[name]
        if !ok {
                log.Printf("render %s: template tidak ditemukan", name)
                c.Status(http.StatusInternalServerError)
                return
        }
        rootName := name[strings.LastIndex(name, "/")+1:]
        if err := tmpl.ExecuteTemplate(c.Writer, rootName, data); err != nil {
                log.Printf("render %s: %v", name, err)
        }
}
func (h *Handler) redirect(c *gin.Context, target string) {
        c.Redirect(http.StatusSeeOther, target)
}
func (h *Handler) httpError(c *gin.Context, status int, message string) {
        if strings.HasPrefix(c.Request.URL.Path, "/api/") || strings.HasPrefix(c.Request.URL.Path, "/webhooks/") {
                c.AbortWithStatusJSON(status, gin.H{"error": message})
                return
        }
        if status == http.StatusUnauthorized && (c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead) {
                c.Redirect(http.StatusSeeOther, "/login?next="+url.QueryEscape(c.Request.URL.RequestURI()))
                return
        }
        h.errorPage(c, status, message)
}
func (h *Handler) errorPage(c *gin.Context, status int, message string) {
        c.Status(status)
        h.render(c, "error.html", pageData{"Title": "Terjadi kesalahan", "Message": message, "StatusCode": status})
}
func formatMoney(value int64) string {
        negative := value < 0
        if negative {
                value = -value
        }
        digits := strconv.FormatInt(value, 10)
        var builder strings.Builder
        if negative {
                builder.WriteByte('-')
        }
        builder.WriteString("Rp")
        for i, digit := range digits {
                if i > 0 && (len(digits)-i)%3 == 0 {
                        builder.WriteByte('.')
                }
                builder.WriteRune(digit)
        }
        return builder.String()
}
func formatDate(value time.Time) string {
        if value.IsZero() {
                return "-"
        }
        return value.In(time.FixedZone("WIB", 7*3600)).Format("02 Jan 2006")
}
func formatDateTime(value time.Time) string {
        if value.IsZero() {
                return "-"
        }
        return value.In(time.FixedZone("WIB", 7*3600)).Format("02 Jan 2006, 15:04")
}
// AcceptEncodingHeader untuk Vary.
const AcceptEncodingHeader = "Accept-Encoding"

// gzipCache menyimpan hasil kompresi on-the-fly per path aset.
var (
	gzipCacheMu sync.RWMutex
	gzipCache   = map[string][]byte{}
)

// gzipCached mengompresi data (dengan cache in-memory per nama+ukuran aset)
// untuk menjaga respons tetap cepat tanpa file .gz yang bisa basi.
func gzipCached(name string, data []byte) []byte {
	key := name + "|" + strconv.Itoa(len(data))
	gzipCacheMu.RLock()
	cached, ok := gzipCache[key]
	gzipCacheMu.RUnlock()
	if ok {
		return cached
	}
	compressed := compressGzip(data)
	gzipCacheMu.Lock()
	if len(gzipCache) > 128 {
		gzipCache = map[string][]byte{}
	}
	gzipCache[key] = compressed
	gzipCacheMu.Unlock()
	return compressed
}

// compressGzip mengompresi data sekali.
func compressGzip(data []byte) []byte {
	buf := &bytes.Buffer{}
	writer, _ := gzip.NewWriterLevel(buf, gzip.BestSpeed)
	if _, err := writer.Write(data); err != nil {
		return data
	}
	if err := writer.Close(); err != nil {
		return data
	}
	return buf.Bytes()
}

// gzipMatches memverifikasi isi .gz identik dengan sumber (dekompresi dan
// bandingkan ukuran + hash cepat). Aset kecil dibandingkan langsung.
func gzipMatches(gz, source []byte) bool {
	reader, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return false
	}
	defer reader.Close()
	decompressed, err := io.ReadAll(io.LimitReader(reader, int64(len(source))+1))
	if err != nil && err != io.ErrUnexpectedEOF {
		return false
	}
	if len(decompressed) != len(source) {
		return false
	}
	return bytes.Equal(decompressed, source)
}

func statusLabel(status string) string {
        labels := map[string]string{
                "pending_payment": "Menunggu pembayaran", "pending_review": "Menunggu review", "approved": "Disetujui",
                "rejected": "Ditolak", "paid": "Dibayar", "processing": "Diproses",
                "note": "Catatan", "delivery_info": "Info kirim", "refund_review": "Tinjau refund",
                "order_created": "Dibuat", "order_approved": "Disetujui", "order_rejected": "Ditolak",
                "order_processing": "Diproses", "order_completed": "Selesai", "order_cancelled": "Dibatalkan",
                "completed": "Selesai", "failed": "Gagal", "cancelled": "Dibatalkan", "expired": "Kedaluwarsa",
                "pending": "Pending", "succeeded": "Berhasil", "canceled": "Dibatalkan", "refunded": "Direfund",
                "disabled": "Belum dikonfigurasi", "active": "Aktif", "inactive": "Nonaktif", "suspended": "Ditangguhkan",
                "unconfigured": "Belum dikonfigurasi", "connected": "Terhubung", "error": "Error", "draft": "Draft",
                "sent": "Terkirim", "scheduled": "Terjadwal", "queued": "Dalam antrean", "sending": "Sedang dikirim", "delivered": "Terkirim", "success": "Berhasil", "unknown": "Belum pasti",
        }
        if label, ok := labels[status]; ok {
                return label
        }
        return status
}
func statusClass(status string) string {
        switch status {
        case "completed", "paid", "succeeded", "success", "active", "connected", "sent", "delivered":
                return "success"
        case "failed", "error", "suspended", "cancelled", "canceled":
                return "danger"
        case "pending", "pending_payment", "pending_review", "processing", "scheduled", "sending", "unknown":
                return "warning"
        case "approved":
                return "success"
        case "expired":
                return "expired"
        default:
                return "muted"
        }
}
func pageNumber(value string, fallback int) int {
        number, err := strconv.Atoi(value)
        if err != nil || number < 1 {
                return fallback
        }
        return number
}
func paginate(c *gin.Context, data pageData, page int, total int64, perPage int) pageData {
        pages := int((total + int64(perPage) - 1) / int64(perPage))
        if pages < 1 {
                pages = 1
        }
        data["Pages"] = pages
        data["PrevURL"] = ""
        data["NextURL"] = ""
        link := func(target int) string {
                query := c.Request.URL.Query()
                query.Set("page", strconv.Itoa(target))
                return c.Request.URL.Path + "?" + query.Encode()
        }
        if page > pages {
                data["PrevURL"] = link(pages)
        } else if page > 1 {
                data["PrevURL"] = link(page - 1)
        }
        if page < pages {
                data["NextURL"] = link(page + 1)
        }
        return data
}
func init() {
        _ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
}
func staticContentType(name string) string {
        switch {
        case strings.HasSuffix(name, ".css"):
                return "text/css; charset=utf-8"
        case strings.HasSuffix(name, ".js"):
                return "text/javascript; charset=utf-8"
        case strings.HasSuffix(name, ".svg"):
                return "image/svg+xml"
        case strings.HasSuffix(name, ".png"):
                return "image/png"
        case strings.HasSuffix(name, ".webp"):
                return "image/webp"
        case strings.HasSuffix(name, ".jpg"), strings.HasSuffix(name, ".jpeg"):
                return "image/jpeg"
        case strings.HasSuffix(name, ".woff2"):
                return "font/woff2"
        case strings.HasSuffix(name, ".json"):
                return "application/json; charset=utf-8"
        case strings.HasSuffix(name, ".webmanifest"):
                return "application/manifest+json"
        case strings.HasSuffix(name, ".ico"):
                return "image/x-icon"
        default:
                return "application/octet-stream"
        }
}
