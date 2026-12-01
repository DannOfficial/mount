package handler

import (
        "context"
        "fmt"
        "github.com/gin-gonic/gin"
        "github.com/google/uuid"
        qrcode "github.com/skip2/go-qrcode"
        "io"
        "mime/multipart"
        "mountstore/internal/domain"
        "mountstore/internal/middleware"
        "mountstore/internal/payment/casaku"
        "mountstore/internal/payment/dongtube"
        "mountstore/internal/payment/qrisgateway"
        "mountstore/internal/payment/qrisv2"
        "net/http"
        "os"
        "path/filepath"
        "log"
        "strconv"
        "strings"
        "time"
)

type methodView struct {
        domain.PaymentMethod
        Fee   int64
        Total int64
}

func (h *Handler) activeMethodViews() []domain.PaymentMethod {
        methods, _ := h.repo.ListPaymentMethods(true)
        return h.filterUnusableMethods(methods)
}

func (h *Handler) filterUnusableMethods(methods []domain.PaymentMethod) []domain.PaymentMethod {
        qrisReady := strings.TrimSpace(h.settings.String("qris_v2_string", "")) != ""
        filtered := make([]domain.PaymentMethod, 0, len(methods))
        for _, method := range methods {
                if method.Type == "qris" && !qrisReady {
                        continue
                }
                filtered = append(filtered, method)
        }
        return filtered
}
func (h *Handler) paymentMethodsPage(c *gin.Context) {
        methods := h.activeMethodViews()
        qrisString := strings.TrimSpace(h.settings.String("qris_v2_string", ""))
        merchantName := h.settings.String("qris_v2_merchant_name", "")
        if merchantName == "" && qrisString != "" {
                if name, _ := qrisv2.MerchantName(qrisString); name != "" {
                        merchantName = name
                }
        }
        h.render(c, "payment_methods.html", pageData{
                "Title": "Metode Pembayaran", "Methods": methods,
                "QRISConfigured": qrisString != "", "QRISMerchant": merchantName,
        })
}
func (h *Handler) orderQRImage(c *gin.Context) {
        order, ok := h.findAccessibleOrder(c)
        if !ok {
                return
        }
        payment, _ := h.repo.FindPaymentByOrder(order.ID)
        payload := ""
        if payment != nil && payment.Status == domain.PaymentPending {
                // Gateway Dongtube: QR tersedia sebagai gambar di server gateway —
                // di-proxy lewat endpoint ini agar tetap satu domain.
                if strings.TrimSpace(payment.QRString) == "" && strings.HasPrefix(payment.ChannelCode, "dongtube:") {
                        imageURL := strings.TrimPrefix(payment.ChannelCode, "dongtube:")
                        if strings.TrimSpace(imageURL) != "" {
                                cfg := dongtube.ConfigFromSettings(h.settings)
                                ctx, cancel := context.WithTimeout(c.Request.Context(), 12*time.Second)
                                defer cancel()
                                data, contentType, err := dongtube.FetchQRImage(ctx, cfg, imageURL)
                                if err == nil {
                                        c.Header("Cache-Control", "no-store, private")
                                        c.Data(http.StatusOK, contentType, data)
                                        return
                                }
                                log.Printf("[qris] proxy gambar QR dongtube gagal: %v", err)
                        }
                }
                if strings.TrimSpace(payment.QRString) != "" {
                        payload = strings.TrimSpace(payment.QRString)
                }
        }
        if payload == "" {
                amount := order.Total
                if payment != nil && payment.Amount > 0 {
                        amount = payment.Amount
                }
                qrisString := strings.TrimSpace(h.settings.String("qris_v2_string", ""))
                if qrisString == "" {
                        c.String(http.StatusNotFound, "QRIS belum dikonfigurasi admin")
                        return
                }
                built, err := qrisv2.BuildDynamic(qrisString, amount)
                if err != nil {
                        c.String(http.StatusBadRequest, err.Error())
                        return
                }
                payload = built
        }
        png, err := qrcode.Encode(payload, qrcode.Medium, 520)
        if err != nil {
                c.String(http.StatusInternalServerError, "gagal membuat QR")
                return
        }
        c.Header("Cache-Control", "no-store, private")
        c.Data(http.StatusOK, "image/png", png)
}
func paymentMethodInstructions(method *domain.PaymentMethod, amountWithFee int64) string {
        amount := formatMoney(amountWithFee)
        switch method.Type {
        case "qris":
                return "Scan QR QRIS di atas memakai aplikasi bank atau e-wallet apa pun. Nominal " + amount + " sudah tertanam di QR. Setelah membayar, tekan tombol \u201cSaya Sudah Bayar\u201d."
        case "bank":
                number := method.AccountNumber
                if number == "" {
                        return "Transfer " + amount + " sesuai instruksi admin, lalu tekan tombol \u201cSaya Sudah Bayar\u201d."
                }
                holder := method.AccountName
                if holder == "" {
                        holder = "MOUNT STORE"
                }
                return "Transfer " + amount + " ke " + method.Name + " no. " + number + " a.n. " + holder + ". Setelah transfer, tekan tombol \u201cSaya Sudah Bayar\u201d."
        case "retail":
                return "Datang ke gerai " + method.Name + ", sebutkan kode " + method.AccountNumber + " dan bayar sebesar " + amount + ". Simpan struk sebagai bukti."
        default:
                number := method.AccountNumber
                if number == "" {
                        return "Transfer " + amount + " sesuai instruksi admin, lalu tekan tombol \u201cSaya Sudah Bayar\u201d."
                }
                holder := method.AccountName
                if holder == "" {
                        holder = "MOUNT STORE"
                }
                return "Kirim " + amount + " ke " + method.Name + " " + number + " a.n. " + holder + ". Setelah transfer, tekan tombol \u201cSaya Sudah Bayar\u201d."
        }
}
func (h *Handler) attachPaymentMethod(order *domain.Order, code string) (*domain.PaymentMethod, error) {
        method, err := h.repo.FindPaymentMethod(code)
        if err != nil || !method.Active {
                return nil, fmt.Errorf("metode pembayaran tidak tersedia")
        }
        if method.MinAmount > 0 && order.Total < method.MinAmount {
                return nil, fmt.Errorf("minimal %s untuk metode ini", formatMoney(method.MinAmount))
        }
        if method.MaxAmount > 0 && order.Total > method.MaxAmount {
                return nil, fmt.Errorf("maksimal %s untuk metode ini", formatMoney(method.MaxAmount))
        }
        if method.Type == "qris" && strings.TrimSpace(h.settings.String("qris_v2_string", "")) == "" {
                return nil, fmt.Errorf("QRIS belum dikonfigurasi admin")
        }
        fee := method.FeeFor(order.Total)
        amountWithFee := order.Total + fee
        instructions := paymentMethodInstructions(method, amountWithFee)
        if extra := strings.TrimSpace(method.Instructions); extra != "" {
                instructions = extra + "\n" + instructions
        }
        if err := h.repo.AttachPaymentMethod(order.ID, method, amountWithFee, instructions); err != nil {
                return nil, err
        }
        return method, nil
}
func (h *Handler) paymentDeclared(c *gin.Context) {
        order, ok := h.findAccessibleOrder(c)
        if !ok {
                return
        }
        if order.PaymentStatus != domain.PaymentPending {
                h.redirect(c, "/orders/"+order.ID+"/payment")
                return
        }
        h.admin.Audit(order.UserID, "payment.declared", "order", order.ID, "pembeli menyatakan sudah bayar", middleware.ClientIP(c))
        h.redirect(c, "/orders/"+order.ID+"/payment?notice=declared")
}
func (h *Handler) adminPayments(c *gin.Context) {
        methods, _ := h.repo.ListPaymentMethods(false)
        var edit *domain.PaymentMethod
        if id := c.Query("edit"); id != "" {
                if found, err := h.repo.FindPaymentMethod(id); err == nil {
                        edit = found
                }
        }
        qrisString := h.settings.String("qris_v2_string", "")
        qrisStatus := h.commerce.QRISGatewayStatus()
        casakuCfg := casaku.ConfigFromSettings(h.settings)
        dongtubeCfg := dongtube.ConfigFromSettings(h.settings)
        h.render(c, "admin/payments.html", pageData{
                "Title": "Metode Pembayaran", "PageClass": "admin-page",
                "Methods": methods, "Edit": edit, "QRISString": qrisString,
                "QRISStatus": qrisStatus, "QRISWebhookSecret": h.commerce.QRISWebhookSecret(),
                "QRISGateway": qrisgateway.ConfigFromSettings(h.settings),
                "CasakuGateway": EwalletGatewayView{
                        Provider: "casaku", Active: casakuCfg.Active(),
                        WebhookURL: strings.TrimSuffix(h.cfg.AppURL, "/") + "/webhooks/casaku",
                        LicenseKey: casakuCfg.LicenseKey, WebhookSecret: casakuCfg.WebhookSecret,
                        QRID: casakuCfg.QRID,
                        PackageIDs: strings.Join(casakuCfg.PackageIDs, ", "),
                        AccountID:  casakuCfg.EwalletAccountID, BaseURL: casakuCfg.BaseURL,
                },
                "DongtubeGateway": EwalletGatewayView{
                        Provider: "dongtube", Active: dongtubeCfg.Active(),
                        WebhookURL: strings.TrimSuffix(h.cfg.AppURL, "/") + "/webhooks/dongtube",
                        APIKey: dongtubeCfg.APIKey, BaseURL: dongtubeCfg.BaseURL,
                },
                "Error": c.Query("error"), "Success": successMessage(c.Query("success")),
        })
}
func (h *Handler) adminPaymentSave(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        _ = c.Request.ParseMultipartForm(1 << 20)
        method := &domain.PaymentMethod{
                ID: c.Param("id"), Code: strings.ToLower(strings.TrimSpace(c.PostForm("code"))),
                Name: strings.TrimSpace(c.PostForm("name")), Type: c.PostForm("type"),
                Logo:          strings.TrimSpace(c.PostForm("logo")),
                AccountNumber: strings.TrimSpace(c.PostForm("account_number")),
                AccountName:   strings.TrimSpace(c.PostForm("account_name")),
                Instructions:  strings.TrimSpace(c.PostForm("instructions")),
                FeeFlat:       formInt64(c, "fee_flat", 0),
                FeePercent:    formFloat(c, "fee_percent", 0),
                MinAmount:     formInt64(c, "min_amount", 0),
                MaxAmount:     formInt64(c, "max_amount", 0),
                SortOrder:     formInt(c, "sort_order", 0),
                Active:        formBool(c, "active"),
        }
        if method.ID == "" {
                if existing, err := h.repo.FindPaymentMethod(method.Code); err == nil {
                        method.ID = existing.ID
                        method.CreatedAt = existing.CreatedAt
                }
        } else if existing, err := h.repo.FindPaymentMethod(method.ID); err == nil {
                method.ID = existing.ID
                if method.Code == "" {
                        method.Code = existing.Code
                }
                method.CreatedAt = existing.CreatedAt
        }
        if method.Name == "" {
                h.redirect(c, "/admin/payments?error=Nama+metode+wajib+diisi")
                return
        }
        if method.Code == "" {
                h.redirect(c, "/admin/payments?error=Kode+metode+wajib+diisi")
                return
        }
        switch method.Type {
        case "qris", "ewallet", "bank", "retail":
        default:
                method.Type = "ewallet"
        }
        logoURL, err := h.saveUploadFile(c, "logo_upload", "payments")
        if err != nil {
                h.redirect(c, "/admin/payments?error="+sanitizeURLMessage(err.Error()))
                return
        }
        if logoURL != "" {
                method.Logo = logoURL
        }
        if err := h.repo.SavePaymentMethod(method); err != nil {
                h.redirect(c, "/admin/payments?error="+sanitizeURLMessage(err.Error()))
                return
        }
        if qrisString := strings.TrimSpace(c.PostForm("qris_v2_string")); qrisString != "" {
                if _, err := qrisv2.BuildDynamic(qrisString, 1000); err != nil {
                        h.redirect(c, "/admin/payments?error=String+QRIS+tidak+valid")
                        return
                }
                _ = h.settings.Set("qris_v2_string", qrisString)
        }
        h.admin.Audit(admin.ID, "payment_method.save", "payment_method", method.ID, method.Name, middleware.ClientIP(c))
        h.redirect(c, "/admin/payments?success=1")
}
func (h *Handler) adminQRISTest(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        status := h.commerce.QRISGatewayStatus()
        detail := "NONAKTIF — string QRIS belum ditempel"
        if status.Configured {
                if _, err := qrisv2.BuildDynamic(strings.TrimSpace(h.settings.String("qris_v2_string", "")), 1000); err != nil {
                    detail = "STRING TIDAK VALID — " + err.Error()
                } else {
                    detail = "AKTIF — merchant " + status.MerchantName + " · webhook " + status.WebhookURL
                    if status.UniqueAmount {
                            detail += " · kode unik aktif"
                    }
                }
        }
        h.admin.Audit(admin.ID, "payment.qris_test", "payment", "", detail, middleware.ClientIP(c))
        if strings.HasPrefix(detail, "AKTIF") {
                h.redirect(c, "/admin/payments?success="+sanitizeURLMessage("Tes QRIS: "+detail))
        } else {
                h.redirect(c, "/admin/payments?error="+sanitizeURLMessage("Tes QRIS: "+detail))
        }
}
func (h *Handler) adminQRISWebhookSave(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        action := strings.TrimSpace(c.PostForm("action"))
        switch action {
        case "regenerate_secret":
                secret, err := h.commerce.GenerateQRISWebhookSecret()
                if err != nil {
                        h.redirect(c, "/admin/payments?error="+sanitizeURLMessage(err.Error()))
                        return
                }
                h.admin.Audit(admin.ID, "payment.qris_webhook_secret", "settings", "", "diregenerasi", middleware.ClientIP(c))
                h.redirect(c, "/admin/payments?success="+sanitizeURLMessage("Secret webhook QRIS baru: "+secret))
        case "toggle_unique":
                enabled := !h.settings.Bool("qris_unique_amount", true)
                if err := h.settings.Set("qris_unique_amount", enabled); err != nil {
                        h.redirect(c, "/admin/payments?error="+sanitizeURLMessage(err.Error()))
                        return
                }
                h.admin.Audit(admin.ID, "payment.qris_unique_amount", "settings", "", fmt.Sprintf("%t", enabled), middleware.ClientIP(c))
                if enabled {
                        h.redirect(c, "/admin/payments?success=Kode+unik+nominal+QRIS+diaktifkan")
                } else {
                        h.redirect(c, "/admin/payments?success=Kode+unik+nominal+QRIS+dimatikan")
                }
        default:
                h.redirect(c, "/admin/payments?error=Aksi+tidak+dikenal")
        }
}
// adminQRISGatewaySave menyimpan/tes gateway QRIS otomatis (orderkuota).
// Verifikasi pembayaran menjadi OTOMATIS — tanpa tombol "Saya Sudah Bayar".
func (h *Handler) adminQRISGatewaySave(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        action := strings.TrimSpace(c.PostForm("action"))
        if action == "test" {
                cfg := qrisgateway.Config{
                        Provider:   strings.TrimSpace(c.PostForm("qris_gateway_provider")),
                        BaseURL:    strings.TrimSpace(c.PostForm("qris_gateway_base_url")),
                        Username:   strings.TrimSpace(c.PostForm("qris_gateway_username")),
                        Token:      strings.TrimSpace(c.PostForm("qris_gateway_token")),
                        QRISStatic: strings.TrimSpace(h.settings.String("qris_v2_string", "")),
                }
                if !cfg.Active() {
                        h.redirect(c, "/admin/payments?error=Gateway+belum+lengkap:+isi+provider,+base+URL,+username,+token")
                        return
                }
                ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
                defer cancel()
                result, err := qrisgateway.Generate(ctx, cfg, 10000)
                if err != nil {
                        h.redirect(c, "/admin/payments?error="+sanitizeURLMessage("Tes gateway gagal: "+err.Error()))
                        return
                }
                detail := "Tes gateway OK — QRIS dinamis Rp 10.000 dibuat (ref " + result.Reference + ", final Rp " + strconv.FormatInt(result.FinalAmount, 10) + ")"
                h.admin.Audit(admin.ID, "payment.qris_gateway_test", "payment", "", detail, middleware.ClientIP(c))
                h.redirect(c, "/admin/payments?success="+sanitizeURLMessage(detail))
                return
        }
        provider := strings.ToLower(strings.TrimSpace(c.PostForm("qris_gateway_provider")))
        if provider == "none" || provider == "" {
                _ = h.settings.Set("qris_gateway_provider", "")
                h.admin.Audit(admin.ID, "payment.qris_gateway", "payment", "", "dimatikan", middleware.ClientIP(c))
                h.redirect(c, "/admin/payments?success=Gateway+QRIS+otomatis+dimatikan")
                return
        }
        if provider != "orderkuota" {
                h.redirect(c, "/admin/payments?error=Provider+tidak+dikenal:+"+provider)
                return
        }
        baseURL := strings.TrimSpace(c.PostForm("qris_gateway_base_url"))
        username := strings.TrimSpace(c.PostForm("qris_gateway_username"))
        token := strings.TrimSpace(c.PostForm("qris_gateway_token"))
        if baseURL == "" || username == "" || token == "" {
                h.redirect(c, "/admin/payments?error=Base+URL,+username,+dan+token+gateway+wajib+diisi")
                return
        }
        if !strings.HasPrefix(baseURL, "https://") && !strings.HasPrefix(baseURL, "http://") {
                h.redirect(c, "/admin/payments?error=Base+URL+harus+diawali+http(s)://")
                return
        }
        for key, value := range map[string]string{
                "qris_gateway_provider": provider,
                "qris_gateway_base_url": strings.TrimSuffix(baseURL, "/"),
                "qris_gateway_username": username,
                "qris_gateway_token":    token,
        } {
                if err := h.settings.Set(key, value); err != nil {
                        h.redirect(c, "/admin/payments?error="+sanitizeURLMessage(err.Error()))
                        return
                }
        }
        h.admin.Audit(admin.ID, "payment.qris_gateway", "payment", "", "provider=orderkuota", middleware.ClientIP(c))
        h.redirect(c, "/admin/payments?success=Gateway+QRIS+otomatis+tersimpan+-+pembayaran+QRIS+sekarang+terverifikasi+otomatis")
}

// adminEwalletGatewaySave menyimpan konfigurasi gateway E-Wallet & Bank
// (Casaku untuk QRIS/E-Wallet otomatis, Dongtube untuk invoice QRIS otomatis).
// Kredensial disimpan di setting database — bukan .env.
func (h *Handler) adminEwalletGatewaySave(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        provider := strings.ToLower(strings.TrimSpace(c.PostForm("ewallet_gateway_provider")))
        if provider == "" {
                h.redirect(c, "/admin/payments?error=Provider+gateway+belum+dipilih")
                return
        }
        fields := map[string]string{}
        switch provider {
        case "casaku":
                license := strings.TrimSpace(c.PostForm("casaku_license_key"))
                secret := strings.TrimSpace(c.PostForm("casaku_webhook_secret"))
                qrID := strings.TrimSpace(c.PostForm("casaku_qr_id"))
                packages := strings.TrimSpace(c.PostForm("casaku_package_ids"))
                accountID := strings.TrimSpace(c.PostForm("casaku_ewallet_account_id"))
                baseURL := strings.TrimSpace(c.PostForm("casaku_base_url"))
                if license == "" || qrID == "" {
                        h.redirect(c, "/admin/payments?error=License+Key+dan+QR+ID+Casaku+wajib+diisi")
                        return
                }
                if secret == "" {
                        h.redirect(c, "/admin/payments?error=Webhook+Secret+Casaku+wajib+diisi+untuk+verifikasi+otomatis")
                        return
                }
                fields["casaku_license_key"] = license
                fields["casaku_webhook_secret"] = secret
                fields["casaku_qr_id"] = qrID
                fields["casaku_package_ids"] = packages
                fields["casaku_ewallet_account_id"] = accountID
                if baseURL != "" && (strings.HasPrefix(baseURL, "https://") || strings.HasPrefix(baseURL, "http://")) {
                        fields["casaku_base_url"] = strings.TrimSuffix(baseURL, "/")
                }
        case "dongtube":
                apiKey := strings.TrimSpace(c.PostForm("dongtube_api_key"))
                baseURL := strings.TrimSpace(c.PostForm("dongtube_base_url"))
                if apiKey == "" {
                        h.redirect(c, "/admin/payments?error=API+Key+Dongtube+wajib+diisi")
                        return
                }
                fields["dongtube_api_key"] = apiKey
                if baseURL != "" && (strings.HasPrefix(baseURL, "https://") || strings.HasPrefix(baseURL, "http://")) {
                        fields["dongtube_base_url"] = strings.TrimSuffix(baseURL, "/")
                }
        case "none":
                for _, key := range []string{"casaku_license_key", "casaku_webhook_secret", "casaku_qr_id", "casaku_ewallet_account_id", "dongtube_api_key"} {
                        _ = h.settings.Set(key, "")
                }
                h.admin.Audit(admin.ID, "payment.ewallet_gateway", "payment", "", "semua gateway e-wallet dimatikan", middleware.ClientIP(c))
                h.redirect(c, "/admin/payments?success=Gateway+E-Wallet+%2F+Bank+dimatikan")
                return
        default:
                h.redirect(c, "/admin/payments?error=Provider+gateway+tidak+dikenal:+"+provider)
                return
        }
        for key, value := range fields {
                if err := h.settings.Set(key, value); err != nil {
                        h.redirect(c, "/admin/payments?error="+sanitizeURLMessage(err.Error()))
                        return
                }
        }
        h.admin.Audit(admin.ID, "payment.ewallet_gateway", "payment", "", "provider="+provider, middleware.ClientIP(c))
        h.redirect(c, "/admin/payments?success=Gateway+E-Wallet+%2F+Bank+("+provider+")+tersimpan+-+invoice+otomatis+aktif")
}

// adminEwalletGatewayTest menjalankan tes sederhana: cek device listener Casaku
// atau saldo akun Dongtube untuk memastikan kredensial valid.
func (h *Handler) adminEwalletGatewayTest(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        provider := strings.ToLower(strings.TrimSpace(c.PostForm("ewallet_gateway_provider")))
        ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
        defer cancel()
        var detail string
        switch provider {
        case "casaku":
                cfg := casaku.ConfigFromSettings(h.settings)
                if cfg.LicenseKey == "" {
                        h.redirect(c, "/admin/payments?error=License+Key+Casaku+belum+diisi")
                        return
                }
                online, err := casaku.DeviceOnline(ctx, cfg)
                if err != nil {
                        h.redirect(c, "/admin/payments?error="+sanitizeURLMessage("Tes Casaku gagal: "+err.Error()))
                        return
                }
                detail = "Tes Casaku OK — listener " + map[bool]string{true: "ONLINE", false: "OFFLINE (jalankan aplikasi Casaku di HP)"}[online]
        case "dongtube":
                cfg := dongtube.ConfigFromSettings(h.settings)
                if cfg.APIKey == "" {
                        h.redirect(c, "/admin/payments?error=API+Key+Dongtube+belum+diisi")
                        return
                }
                balance, err := dongtube.Balance(ctx, cfg)
                if err != nil {
                        h.redirect(c, "/admin/payments?error="+sanitizeURLMessage("Tes Dongtube gagal: "+err.Error()))
                        return
                }
                detail = "Tes Dongtube OK — saldo Rp " + strconv.FormatInt(balance, 10)
        default:
                h.redirect(c, "/admin/payments?error=Provider+tes+tidak+dikenal")
                return
        }
        h.admin.Audit(admin.ID, "payment.ewallet_gateway_test", "payment", "", detail, middleware.ClientIP(c))
        h.redirect(c, "/admin/payments?success="+sanitizeURLMessage(detail))
}

// EwalletGatewayView data kartu gateway di halaman admin payments.
type EwalletGatewayView struct {
        Provider      string
        Active        bool
        WebhookURL    string
        LicenseKey    string
        WebhookSecret string
        QRID          string
        PackageIDs    string
        AccountID     string
        BaseURL       string
        APIKey        string
}

func (h *Handler) adminPayoutProducts(c *gin.Context) {
        method := strings.TrimSpace(c.Query("method"))
        products, err := h.commerce.PayoutProducts(c.Request.Context(), method)
        if err != nil {
                c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
                return
        }
        c.JSON(http.StatusOK, gin.H{"method": method, "products": products})
}
func (h *Handler) adminPayoutWithdraw(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        method := strings.TrimSpace(c.PostForm("method"))
        phone := strings.TrimSpace(c.PostForm("phone"))
        productID := strings.TrimSpace(c.PostForm("product_id"))
        payout, err := h.commerce.WithdrawToWallet(c.Request.Context(), admin, method, phone, productID)
        if err != nil {
                h.redirect(c, "/admin/wallet?error="+sanitizeURLMessage(err.Error()))
                return
        }
        h.admin.Audit(admin.ID, "wallet.payout", "payout", payout.ID, fmt.Sprintf("%s ke %s (Rp%d)", payout.ProductName, payout.TargetNumber, payout.Amount), middleware.ClientIP(c))
        message := "Pencairan " + payout.ProductName + " ke " + phone + " diproses — " + payout.Note
        if payout.ProviderRef != "" {
                message = "Pencairan " + payout.ProductName + " ke " + phone + " diproses (ref " + payout.ProviderRef + ") — " + payout.Note
        }
        h.redirect(c, "/admin/wallet?payout="+payout.ID+"&success="+sanitizeURLMessage(message))
}

// adminPayoutRefresh memeriksa ulang status satu pencairan ke hotelmurah.
func (h *Handler) adminPayoutRefresh(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        payout, err := h.commerce.RefreshPayout(c.Request.Context(), strings.TrimSpace(c.PostForm("payout_id")))
        if err != nil {
                h.redirect(c, "/admin/wallet?error="+sanitizeURLMessage(err.Error()))
                return
        }
        h.admin.Audit(admin.ID, "wallet.payout_refresh", "payout", payout.ID, payout.Status, middleware.ClientIP(c))
        h.redirect(c, "/admin/wallet?payout="+payout.ID+"&success=Payout+status:+"+payout.Status)
}

// adminPayoutStatus JSON daftar pencairan aktif untuk polling realtime JS.
func (h *Handler) adminPayoutStatus(c *gin.Context) {
        payouts, err := h.commerce.PendingPayouts(20)
        if err != nil {
                c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
                return
        }
        c.JSON(http.StatusOK, gin.H{"payouts": payouts})
}

// adminPayoutQRIS JSON detail QRIS pembayaran order hotelmurah untuk modal admin.
func (h *Handler) adminPayoutQRIS(c *gin.Context) {
        detail, err := h.commerce.PayoutPaymentDetails(c.Request.Context(), c.Param("id"))
        if err != nil {
                c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
                return
        }
        c.JSON(http.StatusOK, gin.H{"detail": detail})
}
func (h *Handler) adminPaymentDelete(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        if err := h.repo.DeletePaymentMethod(c.Param("id")); err != nil {
                h.redirect(c, "/admin/payments?error="+sanitizeURLMessage(err.Error()))
                return
        }
        h.admin.Audit(admin.ID, "payment_method.delete", "payment_method", c.Param("id"), "", middleware.ClientIP(c))
        h.redirect(c, "/admin/payments?success=1")
}
func (h *Handler) adminConfirmPayment(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        orderID := c.Param("id")
        order, err := h.repo.FindOrder(orderID, "")
        if err != nil {
                h.errorPage(c, http.StatusNotFound, "Pesanan tidak ditemukan.")
                return
        }
        if order.PaymentStatus == domain.PaymentPaid {
                h.redirect(c, "/admin/orders/"+order.ID)
                return
        }
        orderIDOut, err := h.commerce.ConfirmManualPayment(order.ID)
        if err != nil {
                h.redirect(c, "/admin/orders/"+order.ID+"?error="+sanitizeURLMessage(err.Error()))
                return
        }
        if orderIDOut != "" {
                if order.UserID != "" {
                        _ = h.notify.Notify(order.UserID, "payment_success", "Pembayaran diverifikasi", "Pembayaran "+order.OrderNumber+" sudah dikonfirmasi admin.")
                }
        }
        h.admin.Audit(admin.ID, "payment.confirm", "order", order.ID, "konfirmasi manual", middleware.ClientIP(c))
        h.redirect(c, "/admin/orders/"+order.ID+"?success=Pembayaran+dikonfirmasi")
}
func (h *Handler) adminSettingsLogo(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        logoURL, err := h.saveUploadFile(c, "logo_upload", "branding")
        if err != nil {
                h.redirect(c, "/admin/settings?error="+sanitizeURLMessage(err.Error()))
                return
        }
        if logoURL == "" {
                h.redirect(c, "/admin/settings?error=Tidak+ada+file+logo+yang+diunggah")
                return
        }
        _ = h.settings.Set("site_logo_url", logoURL)
        if c.PostForm("also_favicon") == "on" {
                _ = h.settings.Set("favicon_url", logoURL)
        }
        h.admin.Audit(admin.ID, "settings.logo", "settings", "", logoURL, middleware.ClientIP(c))
        h.redirect(c, "/admin/settings?success=Logo+tersimpan")
}
func (h *Handler) adminSettingsFavicon(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        faviconURL, err := h.saveUploadFile(c, "favicon_upload", "branding")
        if err != nil {
                h.redirect(c, "/admin/settings?error="+sanitizeURLMessage(err.Error()))
                return
        }
        if faviconURL == "" {
                h.redirect(c, "/admin/settings?error=Tidak+ada+file+favicon+yang+diunggah")
                return
        }
        _ = h.settings.Set("favicon_url", faviconURL)
        h.admin.Audit(admin.ID, "settings.favicon", "settings", "", faviconURL, middleware.ClientIP(c))
        h.redirect(c, "/admin/settings?success=Favicon+tersimpan")
}
func (h *Handler) adminSettingsOGImage(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        ogURL, err := h.saveUploadFile(c, "og_upload", "branding")
        if err != nil {
                h.redirect(c, "/admin/settings?error="+sanitizeURLMessage(err.Error()))
                return
        }
        if ogURL == "" {
                ogURL = strings.TrimSpace(c.PostForm("og_url"))
        }
        if ogURL == "" {
                h.redirect(c, "/admin/settings?error=Tidak+ada+gambar+yang+diunggah")
                return
        }
        _ = h.settings.Set("og_image_url", ogURL)
        h.admin.Audit(admin.ID, "settings.ogimage", "settings", "", ogURL, middleware.ClientIP(c))
        if strings.HasPrefix(c.PostForm("from"), "/admin/banners") {
                h.redirect(c, "/admin/banners?success=OG+image+utama+toko+diperbarui")
                return
        }
        h.redirect(c, "/admin/settings?success=Gambar+pratinjau+tersimpan")
}
func sanitizeURLMessage(message string) string {
        message = strings.ReplaceAll(message, "\n", " ")
        message = strings.ReplaceAll(message, "\r", " ")
        if len(message) > 180 {
                message = message[:180]
        }
        return message
}
func (h *Handler) saveUploadFile(c *gin.Context, field, subdir string) (string, error) {
        file, header, err := c.Request.FormFile(field)
        if err != nil {
                return "", nil
        }
        if header == nil {
                return "", nil
        }
        defer file.Close()
        if header.Size > 2<<20 {
                return "", fmt.Errorf("ukuran file maksimal 2MB")
        }
        ext := strings.ToLower(filepath.Ext(header.Filename))
        switch ext {
        case ".jpg", ".jpeg", ".png", ".webp", ".gif":
        case ".svg":
                if err := sanitizeSVGUpload(file); err != nil {
                        return "", err
                }
                if _, err := file.Seek(0, io.SeekStart); err != nil {
                        return "", err
                }
        default:
                return "", fmt.Errorf("hanya gambar jpg/png/webp/gif/svg yang didukung")
        }
        name := uuid.NewString()[:12] + ext
        dir := filepath.Join(uploadsRoot(), subdir)
        if err := os.MkdirAll(dir, 0o755); err != nil {
                return "", err
        }
        destination := filepath.Join(dir, name)
        destinationFile, err := os.Create(destination)
        if err != nil {
                return "", err
        }
        defer destinationFile.Close()
        if _, err := destinationFile.ReadFrom(file); err != nil {
                return "", err
        }
        return "/media/" + subdir + "/" + name, nil
}
func formFloat(c *gin.Context, key string, fallback float64) float64 {
        value, err := strconv.ParseFloat(strings.TrimSpace(c.PostForm(key)), 64)
        if err != nil {
                return fallback
        }
        return value
}
func sanitizeSVGUpload(file multipart.File) error {
        content, err := io.ReadAll(file)
        if err != nil {
                return err
        }
        text := string(content)
        lowered := strings.ToLower(text)
        for _, marker := range []string{"<script", "javascript:", "onload=", "onclick=", "onerror=", "<foreignobject", "onmouseover="} {
                if strings.Contains(lowered, marker) {
                        return fmt.Errorf("file SVG mengandung konten yang tidak diizinkan (%s)", marker)
                }
        }
        if _, err := file.Seek(0, io.SeekStart); err != nil {
                return err
        }
        return nil
}
