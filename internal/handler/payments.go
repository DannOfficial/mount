package handler

import (
        "fmt"
        "io"
        "mime/multipart"
        "net/http"
        "os"
        "path/filepath"
        "strconv"
        "strings"

        "github.com/gin-gonic/gin"
        "github.com/google/uuid"
        qrcode "github.com/skip2/go-qrcode"

        "mountstore/internal/domain"
        "mountstore/internal/middleware"
        "mountstore/internal/payment/qrisv2"
)

type methodView struct {
        domain.PaymentMethod
        Fee   int64
        Total int64
}

func (h *Handler) activeMethodViews() []domain.PaymentMethod {
        methods, _ := h.repo.ListPaymentMethods(true)
        return methods
}

// paymentMethodsPage is the public "Metode Pembayaran" list: every active
// method with its fee, powered by real data from /admin/payments.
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

// orderQRImage renders the dynamic QRIS v2 QR code for an invoice. The QRIS
// base string is configured by the admin; the amount is the invoice total
// (product price + method fee) so buyers scan-and-pay the exact amount.
func (h *Handler) orderQRImage(c *gin.Context) {
        order, ok := h.findAccessibleOrder(c)
        if !ok {
                return
        }
        payment, _ := h.repo.FindPaymentByOrder(order.ID)
        amount := order.Total
        if payment != nil && payment.Amount > 0 {
                amount = payment.Amount
        }
        qrisString := strings.TrimSpace(h.settings.String("qris_v2_string", ""))
        if qrisString == "" {
                c.String(http.StatusNotFound, "QRIS belum dikonfigurasi admin")
                return
        }
        payload, err := qrisv2.BuildDynamic(qrisString, amount)
        if err != nil {
                c.String(http.StatusBadRequest, err.Error())
                return
        }
        png, err := qrcode.Encode(payload, qrcode.Medium, 460)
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

// attachPaymentMethod binds the chosen local payment method to the order and
// returns the fee-inclusive amount.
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

// ---- Admin: payment methods management ----

func (h *Handler) adminPayments(c *gin.Context) {
        methods, _ := h.repo.ListPaymentMethods(false)
        var edit *domain.PaymentMethod
        if id := c.Query("edit"); id != "" {
                if found, err := h.repo.FindPaymentMethod(id); err == nil {
                        edit = found
                }
        }
        qrisString := h.settings.String("qris_v2_string", "")
        h.render(c, "admin/payments.html", pageData{
                "Title": "Metode Pembayaran", "PageClass": "admin-page",
                "Methods": methods, "Edit": edit, "QRISString": qrisString,
                "Error": c.Query("error"), "Success": successMessage(c.Query("success")),
        })
}

func (h *Handler) adminPaymentSave(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        _ = c.Request.ParseMultipartForm(1 << 20)
        method := &domain.PaymentMethod{
                ID: c.Param("id"), Code: strings.ToLower(strings.TrimSpace(c.PostForm("code"))),
                Name: strings.TrimSpace(c.PostForm("name")), Type: c.PostForm("type"),
                Logo: strings.TrimSpace(c.PostForm("logo")),
                AccountNumber: strings.TrimSpace(c.PostForm("account_number")),
                AccountName:   strings.TrimSpace(c.PostForm("account_name")),
                Instructions: strings.TrimSpace(c.PostForm("instructions")),
                FeeFlat:       formInt64(c, "fee_flat", 0),
                FeePercent:    formFloat(c, "fee_percent", 0),
                MinAmount:     formInt64(c, "min_amount", 0),
                MaxAmount:     formInt64(c, "max_amount", 0),
                SortOrder:     formInt(c, "sort_order", 0),
                Active:        formBool(c, "active"),
        }
        if method.ID == "" {
                // Saat membuat "baru", jika kode sudah dipakai (mis. baris seed qris)
                // perlakukan sebagai update agar tidak bentrok dengan unique code.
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

func (h *Handler) adminPaymentDelete(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        if err := h.repo.DeletePaymentMethod(c.Param("id")); err != nil {
                h.redirect(c, "/admin/payments?error="+sanitizeURLMessage(err.Error()))
                return
        }
        h.admin.Audit(admin.ID, "payment_method.delete", "payment_method", c.Param("id"), "", middleware.ClientIP(c))
        h.redirect(c, "/admin/payments?success=1")
}

// adminConfirmPayment lets the admin verify a manual (bank/e-wallet/QRIS)
// transfer and move the order into the paid pipeline.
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

// adminSettingsLogo uploads the site logo (multipart) and stores it in
// settings as site_logo_url. Bila opsi "logo jadi favicon" dicentang, logo
// yang diunggah sekaligus dipakai sebagai favicon situs.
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

// adminSettingsFavicon mengunggah favicon khusus (png/jpg/webp/gif/svg).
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

// adminSettingsOGImage mengunggah gambar pratinjau (og:image) untuk
// tautan WhatsApp/Instagram/X (1200x630px idealnya).
func (h *Handler) adminSettingsOGImage(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        ogURL, err := h.saveUploadFile(c, "og_upload", "branding")
        if err != nil {
                h.redirect(c, "/admin/settings?error="+sanitizeURLMessage(err.Error()))
                return
        }
        if ogURL == "" {
                h.redirect(c, "/admin/settings?error=Tidak+ada+gambar+yang+diunggah")
                return
        }
        _ = h.settings.Set("og_image_url", ogURL)
        h.admin.Audit(admin.ID, "settings.ogimage", "settings", "", ogURL, middleware.ClientIP(c))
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

// saveUploadFile stores an uploaded image under storage/uploads/<subdir> and
// returns the public /media/... URL. Returns "" when no file was submitted.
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
                // SVG diterima untuk logo/favicon: konten disanitasi (skrip &
                // event handler dibuang) agar aman disajikan ke publik.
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

// sanitizeSVGUpload membaca seluruh isi file dan membuang elemen/script
// berbahaya dari SVG. File direset ke posisi awal setelah dibaca bila
// proses sukses; error menghentikan upload.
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
