package handler

import (
        "errors"
        "fmt"
        "github.com/gin-gonic/gin"
        "github.com/google/uuid"
        "gorm.io/gorm"
        "mountstore/internal/domain"
        "mountstore/internal/middleware"
        "mountstore/internal/payment/qrisv2"
        "mountstore/internal/security"
        "mountstore/internal/service"
        "net/http"
        "net/mail"
        "strings"
        "time"
)

type orderView struct {
        ID            string     `json:"id"`
        OrderNumber   string     `json:"order_number"`
        UserID        string     `json:"user_id"`
        UserName      string     `json:"user_name"`
        ProductID     string     `json:"product_id"`
        ProductName   string     `json:"product_name"`
        ProductSlug   string     `json:"product_slug"`
        Quantity      int        `json:"quantity"`
        UnitPrice     int64      `json:"unit_price"`
        Total         int64      `json:"total"`
        Status        string     `json:"status"`
        PaymentStatus string     `json:"payment_status"`
        CustomerData  string     `json:"customer_data"`
        Destination   string     `json:"destination"`
        ExpiresAt     *time.Time `json:"expires_at,omitempty"`
        PaidAt        *time.Time `json:"paid_at,omitempty"`
        CreatedAt     time.Time  `json:"created_at"`
        UpdatedAt     time.Time  `json:"updated_at"`
}

func (h *Handler) dashboard(c *gin.Context) {
        user := middleware.CurrentUser(c)
        orders, _, _ := h.repo.ListOrders(user.ID, "", 6, 0)
        views := h.orderViews(orders)
        notifications, _ := h.repo.ListNotifications(user.ID, 5)
        stats := struct {
                Total     int64
                Completed int64
                Pending   int64
                Spent     int64
        }{}
        _ = h.repo.DB.Model(&domain.Order{}).Where("user_id = ?", user.ID).Count(&stats.Total).Error
        _ = h.repo.DB.Model(&domain.Order{}).Where("user_id = ? AND status = ?", user.ID, domain.OrderCompleted).Count(&stats.Completed).Error
        _ = h.repo.DB.Model(&domain.Order{}).Where("user_id = ? AND status IN ?", user.ID, []string{domain.OrderPendingPayment, domain.OrderPaid, domain.OrderProcessing}).Count(&stats.Pending).Error
        _ = h.repo.DB.Model(&domain.Order{}).Where("user_id = ? AND payment_status = ?", user.ID, domain.PaymentPaid).Select("COALESCE(SUM(total), 0)").Scan(&stats.Spent).Error
        balance, _ := h.repo.WalletBalance(user.ID)
        h.render(c, "customer/dashboard.html", pageData{
                "Title": "Dashboard", "PageClass": "dashboard-page", "Stats": stats,
                "Orders": views, "Notifications": notifications, "Welcome": c.Query("welcome") == "1",
                "Balance": balance, "HasPIN": user.PINHash != "",
        })
}
func (h *Handler) orders(c *gin.Context) {
        user := middleware.CurrentUser(c)
        page := pageNumber(c.Query("page"), 1)
        orders, total, err := h.repo.ListOrders(user.ID, c.Query("status"), 20, (page-1)*20)
        if err != nil {
                h.errorPage(c, http.StatusInternalServerError, "Riwayat pesanan tidak dapat dimuat.")
                return
        }
        data := pageData{
                "Title": "Pesanan Saya", "PageClass": "dashboard-page", "Orders": h.orderViews(orders),
                "Total": total, "Page": page, "Status": c.Query("status"),
        }
        h.render(c, "customer/orders.html", paginate(c, data, page, total, 20))
}
func toOrderView(order domain.Order, productName, productSlug string) orderView {
        return orderView{
                ID: order.ID, OrderNumber: order.OrderNumber, UserID: order.UserID, ProductID: order.ProductID,
                ProductName: productName, ProductSlug: productSlug,
                Quantity: order.Quantity, UnitPrice: order.UnitPrice, Total: order.Total,
                Status: order.Status, PaymentStatus: order.PaymentStatus, CustomerData: order.CustomerData,
                Destination: order.Destination, ExpiresAt: order.ExpiresAt, PaidAt: order.PaidAt,
                CreatedAt: order.CreatedAt, UpdatedAt: order.UpdatedAt,
        }
}
func (h *Handler) orderViews(orders []domain.Order) []orderView {
        views := make([]orderView, 0, len(orders))
        for _, order := range orders {
                productName, productSlug := "", ""
                if product, err := h.repo.FindProductIncludingDeleted(order.ProductID); err == nil {
                        productName, productSlug = product.Name, product.Slug
                }
                view := toOrderView(order, productName, productSlug)
                if user, err := h.repo.FindUserByID(order.UserID); err == nil {
                        view.UserName = user.Name
                }
                views = append(views, view)
        }
        return views
}
func customerOrder(order domain.Order) domain.Order {
        order.AssignedSupplier = nil
        order.SupplierReference = ""
        order.SupplierStatus = ""
        order.SupplierAttemptID = ""
        order.SupplierTransactionID = ""
        order.NextStatusCheckAt = nil
        order.Version = 0
        order.AdminNote = "" // catatan internal admin tidak boleh terlihat pelanggan
        order.ReviewedBy = ""
        order.ReviewedAt = nil
        if order.Status == domain.OrderFailed {
                order.FailureReason = "Pesanan belum dapat diselesaikan. Hubungi dukungan MOUNT STORE untuk bantuan."
        } else {
                order.FailureReason = ""
        }
        return order
}
func customerPayment(payment domain.Payment) domain.Payment {
        payment.LiveMode = nil
        payment.ProviderRef = ""
        payment.ResponseRedacted = ""
        return payment
}
func (h *Handler) findAccessibleOrder(c *gin.Context) (*domain.Order, bool) {
        user := middleware.CurrentUser(c)
        id := c.Param("id")
        var order *domain.Order
        var err error
        for attempt := 0; attempt < 3; attempt++ {
                order, err = h.repo.FindOrder(id, "")
                if err == nil {
                        break
                }

                if errors.Is(err, gorm.ErrRecordNotFound) {
                        break
                }
                if attempt < 2 {
                        time.Sleep(250 * time.Millisecond)
                }
        }
        if err != nil {
                h.errorPage(c, http.StatusNotFound, "Pesanan tidak ditemukan. Bila kamu baru saja checkout, tunggu beberapa detik lalu muat ulang halaman.")
                return nil, false
        }
        // Admin boleh membuka pesanan siapa pun (verifikasi manual / tampilkan QRIS);
        // pelanggan lain hanya pesanan miliknya sendiri.
        if order.UserID != "" && (user == nil || (user.ID != order.UserID && user.Role != domain.RoleAdmin)) {
                h.errorPage(c, http.StatusNotFound, "Pesanan tidak ditemukan.")
                return nil, false
        }
        return order, true
}
func (h *Handler) orderDetail(c *gin.Context) {
        order, ok := h.findAccessibleOrder(c)
        if !ok {
                return
        }
        product, _ := h.repo.FindProductIncludingDeleted(order.ProductID)
        payment, _ := h.repo.FindPaymentByOrder(order.ID)
        // Timeline untuk pelanggan: tanpa catatan internal admin.
        var timeline []domain.OrderEvent
        if events, err := h.repo.ListOrderEvents(order.ID, 50); err == nil {
                timeline = make([]domain.OrderEvent, 0, len(events))
                for _, event := range events {
                        if event.Event == "note" || event.Event == "refund_review" {
                                continue
                        }
                        timeline = append(timeline, event)
                }
        }
        h.render(c, "customer/order_detail.html", pageData{
                "Title": order.OrderNumber, "PageClass": "dashboard-page", "Order": customerOrder(*order),
                "Product": toPublicDomainProduct(*product), "Payment": customerPayment(*payment), "Timeline": timeline,
        })
}
func (h *Handler) paymentPage(c *gin.Context) {
        order, ok := h.findAccessibleOrder(c)
        if !ok {
                return
        }
        payment, _ := h.repo.FindPaymentByOrder(order.ID)
        paymentError := ""

        if payment != nil && payment.Provider != "wallet" && paymentOrderRetryable(order) && qrisPaymentStale(payment) {
                if err := h.commerce.EnsurePayment(c.Request.Context(), order, payment); err != nil && !errors.Is(err, service.ErrPaymentDisabled) {
                        paymentError = err.Error()
                }
                payment, _ = h.repo.FindPaymentByOrder(order.ID)
        }
        methods := h.activeMethodViews()
        qrisString := strings.TrimSpace(h.settings.String("qris_v2_string", ""))
        chosen := (*domain.PaymentMethod)(nil)
        if payment != nil && payment.Provider != "" && payment.Provider != "manual" && payment.Provider != "qris" && payment.Provider != "wallet" {
                if method, err := h.repo.FindPaymentMethod(payment.Provider); err == nil {
                        chosen = method
                }
        }
        fee := int64(0)
        amountDue := order.Total
        if payment != nil && payment.Amount > 0 && payment.Provider != "manual" {
                amountDue = payment.Amount
                fee = amountDue - order.Total
        }
        methodsWithFee := make([]methodView, 0, len(methods))
        for _, method := range methods {
                methodsWithFee = append(methodsWithFee, methodView{PaymentMethod: method, Fee: method.FeeFor(order.Total), Total: order.Total + method.FeeFor(order.Total)})
        }
        product, _ := h.repo.FindProductIncludingDeleted(order.ProductID)
        qrisMerchant := h.settings.String("qris_v2_merchant_name", "")
        if qrisMerchant == "" && qrisString != "" {
                if name, _ := qrisv2.MerchantName(qrisString); name != "" {
                        qrisMerchant = name
                }
        }
        uniqueCode := ""
        if payment != nil && payment.Provider == "qris" && payment.Amount > order.Total {
                uniqueCode = fmt.Sprintf("%03d", payment.Amount%1000)
        }
        h.render(c, "customer/payment.html", pageData{
                "Title": "Pembayaran " + order.OrderNumber, "PageClass": "dashboard-page",
                "Order": customerOrder(*order), "Payment": customerPayment(*payment), "Notice": c.Query("notice"), "Error": paymentError,
                "Methods": methodsWithFee, "Chosen": chosen, "Fee": fee, "AmountDue": amountDue, "UniqueCode": uniqueCode,
                "QRISConfigured": qrisString != "", "QRISMerchant": qrisMerchant,
                "Product": toPublicDomainProduct(*product),
        })
}
func (h *Handler) retryPayment(c *gin.Context) {
        order, ok := h.findAccessibleOrder(c)
        if !ok {
                return
        }
        if order.PaymentStatus == domain.PaymentPaid {
                h.redirect(c, "/orders/"+order.ID)
                return
        }
        payment, _ := h.repo.FindPaymentByOrder(order.ID)
        if method := strings.TrimSpace(c.PostForm("method")); method != "" {
                if _, err := h.attachPaymentMethod(order, method); err != nil {
                        h.redirect(c, "/orders/"+order.ID+"/payment?error="+sanitizeURLMessage(err.Error()))
                        return
                }
                h.redirect(c, "/orders/"+order.ID+"/payment?notice=method-selected")
                return
        }
        if payment != nil && qrisPaymentStale(payment) {
                if err := h.commerce.EnsurePayment(c.Request.Context(), order, payment); err != nil && !errors.Is(err, service.ErrPaymentDisabled) {
                        h.render(c, "customer/payment.html", pageData{"Title": "Pembayaran", "PageClass": "dashboard-page", "Order": customerOrder(*order), "Payment": customerPayment(*payment), "Error": err.Error()})
                        return
                }
        }
        h.redirect(c, "/orders/"+order.ID+"/payment?notice=updated")
}

func qrisPaymentStale(payment *domain.Payment) bool {
        if payment == nil {
                return false
        }
        if payment.QRString == "" && payment.InvoiceID == "" {
                return true
        }
        switch payment.Status {
        case domain.PaymentExpired, domain.PaymentFailed, domain.PaymentCancelled:
                return true
        }
        return false
}

func paymentOrderRetryable(order *domain.Order) bool {
        if order == nil {
                return false
        }
        switch order.PaymentStatus {
        case domain.PaymentPaid, domain.PaymentRefunded:
                return false
        }
        switch order.Status {
        case domain.OrderCompleted, domain.OrderCancelled:
                return false
        }
        return true
}
func (h *Handler) checkoutPage(c *gin.Context) {
        slug := c.Param("slug")
        brand := h.loadBrandDetail(c, slug)
        if brand == nil {
                h.errorPage(c, http.StatusNotFound, "Produk tidak tersedia.")
                return
        }
        if len(brand.data) == 0 {
                return
        }
        h.render(c, "customer/checkout.html", brand.data)
}
func (h *Handler) checkout(c *gin.Context) {
        user := middleware.CurrentUser(c)
        _ = c.Request.ParseForm()
        values := make(map[string]string)
        for key, list := range c.Request.PostForm {
                switch key {
                case "product_id", "idempotency_key", "_csrf", "confirm", "guest_email", "guest_phone", "voucher_code", "payment_method", "pin", "pay_method_choice", "denomination", "contact_name", "contact_channel", "contact_consent":
                        continue
                }
                if len(list) > 0 {
                        values[key] = list[0]
                }
        }
        idempotency := strings.TrimSpace(c.PostForm("idempotency_key"))
        if idempotency == "" {
                idempotency = uuid.NewString()
        }
        input := service.CheckoutInput{
                ProductID: c.PostForm("product_id"), CustomerData: values, IdempotencyKey: idempotency, Confirmed: formBool(c, "confirm"),
                VoucherCode: strings.TrimSpace(c.PostForm("voucher_code")), PaymentMethod: c.PostForm("payment_method"), PIN: strings.TrimSpace(c.PostForm("pin")),
                ContactName: strings.TrimSpace(c.PostForm("contact_name")), ContactChannel: c.PostForm("contact_channel"), ContactConsent: formBool(c, "contact_consent"),
        }
        if user == nil {
                input.GuestEmail = strings.TrimSpace(c.PostForm("guest_email"))
                input.GuestPhone = strings.TrimSpace(c.PostForm("guest_phone"))
                if input.GuestEmail == "" {
                        input.GuestEmail = strings.TrimSpace(c.PostForm("email"))
                }
                if input.GuestPhone == "" {
                        input.GuestPhone = strings.TrimSpace(c.PostForm("phone"))
                }
                if _, err := mail.ParseAddress(input.GuestEmail); err != nil {
                        product, _ := h.repo.FindProduct(c.PostForm("product_id"))
                        fields := []map[string]interface{}{}
                        var view interface{}
                        basePrice := int64(0)
                        if product != nil {
                                fields = parseProductFields(product.RequiredFields)
                                view = toPublicDomainProduct(*product)
                                basePrice = product.SellingPrice
                        }
                        h.render(c, "customer/checkout.html", pageData{
                                "Title": "Checkout", "PageClass": "dashboard-page", "Product": view,
                                "Fields": fields, "Error": "Alamat email tidak valid. Email dipakai untuk bukti dan status pesanan.", "IdempotencyKey": idempotency, "IsGuest": true,
                                "PayMethods": h.checkoutMethodViews(basePrice),
                        })
                        return
                }
        }
        order, paymentRecord, err := h.commerce.Checkout(c.Request.Context(), user, input)
        if err != nil {
                product, _ := h.repo.FindProduct(c.PostForm("product_id"))
                fields := []map[string]interface{}{}
                var view interface{}
                basePrice := int64(0)
                if product != nil {
                        fields = parseProductFields(product.RequiredFields)
                        view = toPublicDomainProduct(*product)
                        basePrice = product.SellingPrice
                }
                data := pageData{
                        "Title": "Checkout", "PageClass": "dashboard-page", "Product": view,
                        "Fields": fields, "Error": err.Error(), "IdempotencyKey": idempotency,
                        "WalletTopupEnabled": h.settings.Bool("wallet_topup_enabled", true),
                        "PaymentConfigured":  h.settings.MapValue("payment_configured"),
                        "VoucherCode":        strings.TrimSpace(c.PostForm("voucher_code")),
                        "PayMethods": h.checkoutMethodViews(basePrice),
                }
                if user == nil {
                        data["IsGuest"] = true
                } else {
                        data["UserEmail"] = user.Email
                        data["UserBalance"], _ = h.repo.WalletBalance(user.ID)
                        data["HasPIN"] = user.PINHash != ""
                        data["ShowWallet"] = true
                }
                h.render(c, "customer/checkout.html", data)
                return
        }
        notice := ""
        if paymentRecord != nil && paymentRecord.Status == domain.PaymentDisabled {
                notice = "?notice=payment-disabled"
        }
        if chosen := strings.TrimSpace(input.PaymentMethod); chosen != "" && chosen != "wallet" && chosen != "gateway" &&
                paymentRecord != nil && paymentRecord.Provider == "manual" && paymentRecord.Status == domain.PaymentPending {
                if _, attachErr := h.attachPaymentMethod(order, chosen); attachErr == nil {
                        notice = "?notice=method-selected"
                }
        }
        h.redirect(c, "/orders/"+order.ID+"/payment"+notice)
}
func (h *Handler) notificationsPage(c *gin.Context) {
        user := middleware.CurrentUser(c)
        notifications, _ := h.repo.ListNotifications(user.ID, 100)
        h.render(c, "customer/notifications.html", pageData{"Title": "Notifikasi", "PageClass": "dashboard-page", "Notifications": notifications})
}
func (h *Handler) markNotificationRead(c *gin.Context) {
        user := middleware.CurrentUser(c)
        _ = h.repo.MarkNotificationRead(c.Param("id"), user.ID)
        c.JSON(http.StatusOK, gin.H{"ok": true})
}
func (h *Handler) markAllNotificationsRead(c *gin.Context) {
        user := middleware.CurrentUser(c)
        if err := h.repo.MarkAllNotificationsRead(user.ID); err != nil {
                c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal memperbarui notifikasi"})
                return
        }
        c.JSON(http.StatusOK, gin.H{"ok": true})
}
func (h *Handler) profilePage(c *gin.Context) {
        user := middleware.CurrentUser(c)
        preference, _ := h.repo.NotificationPreference(user.ID)
        referrals, _ := h.repo.CountReferrals(user.ID)
        balance, _ := h.repo.WalletBalance(user.ID)
        h.render(c, "customer/profile.html", pageData{
                "Title": "Profil", "PageClass": "dashboard-page", "Preference": preference,
                "Success": successMessage(c.Query("success")), "ReferralCode": user.ReferralCode,
                "Referrals": referrals, "Balance": balance, "HasPIN": user.PINHash != "",
        })
}
func (h *Handler) updateProfile(c *gin.Context) {
        user := middleware.CurrentUser(c)
        name := strings.TrimSpace(c.PostForm("name"))
        phone := strings.TrimSpace(c.PostForm("phone"))
        preference, _ := h.repo.NotificationPreference(user.ID)
        if len(name) < 2 || len(name) > 120 {
                h.render(c, "customer/profile.html", pageData{"Title": "Profil", "PageClass": "dashboard-page", "Preference": preference, "Phone": phone, "Error": "Nama harus 2-120 karakter."})
                return
        }
        if phone != "" {
                normalized, err := security.NormalizePhone(phone)
                if err != nil {
                        h.render(c, "customer/profile.html", pageData{"Title": "Profil", "PageClass": "dashboard-page", "Preference": preference, "Phone": phone, "Error": err.Error()})
                        return
                }
                phone = normalized
        }
        user.Name = name
        user.Phone = phone
        user.UpdatedAt = time.Now().UTC()
        preference.PromotionalEmailDisabled = formBool(c, "promotional_email_disabled")
        if err := h.repo.UpdateUser(user); err != nil {
                h.errorPage(c, http.StatusInternalServerError, "Profil gagal disimpan.")
                return
        }
        if err := h.repo.SaveNotificationPreference(preference); err != nil {
                h.errorPage(c, http.StatusInternalServerError, "Preferensi notifikasi gagal disimpan.")
                return
        }
        h.admin.Audit(user.ID, "profile.update", "user", user.ID, "", middleware.ClientIP(c))
        h.redirect(c, "/profile?success=1")
}
func (h *Handler) unsubscribePage(c *gin.Context) {
        token := c.Query("token")
        userID, err := h.notify.UnsubscribeUserID(token, time.Now().UTC())
        if err != nil {
                h.errorPage(c, http.StatusBadRequest, err.Error())
                return
        }
        if _, err := h.repo.FindUserByID(userID); err != nil {
                h.errorPage(c, http.StatusBadRequest, "Akun unsubscribe tidak ditemukan.")
                return
        }
        c.Header("Cache-Control", "no-store")
        h.render(c, "unsubscribe.html", pageData{"Title": "Preferensi Email", "Token": token})
}
func (h *Handler) unsubscribe(c *gin.Context) {
        token := c.PostForm("token")
        userID, err := h.notify.UnsubscribeUserID(token, time.Now().UTC())
        if err != nil {
                h.errorPage(c, http.StatusBadRequest, err.Error())
                return
        }
        preference, err := h.repo.NotificationPreference(userID)
        if err != nil {
                h.errorPage(c, http.StatusInternalServerError, "Preferensi email gagal dimuat.")
                return
        }
        preference.PromotionalEmailDisabled = true
        if err := h.repo.SaveNotificationPreference(preference); err != nil {
                h.errorPage(c, http.StatusInternalServerError, "Preferensi email gagal disimpan.")
                return
        }
        h.admin.Audit(userID, "notification.unsubscribe", "user", userID, "", middleware.ClientIP(c))
        c.Header("Cache-Control", "no-store")
        h.render(c, "unsubscribe.html", pageData{"Title": "Preferensi Email", "Done": true})
}
func (h *Handler) securityPage(c *gin.Context) {
        user := middleware.CurrentUser(c)
        sessions, _ := h.repo.ListSessions(user.ID)
        history, _ := h.repo.LoginHistory(user.ID, 20)
        h.render(c, "customer/security.html", pageData{
                "Title": "Keamanan Akun", "PageClass": "dashboard-page", "Sessions": sessions, "History": history,
                "Success": successMessage(c.Query("success")), "Error": c.Query("error"),
                "HasPIN": user.PINHash != "", "MaxSessions": h.settings.Int("max_active_sessions", 2),
        })
}
func (h *Handler) changePassword(c *gin.Context) {
        user := middleware.CurrentUser(c)
        current := c.PostForm("current_password")
        next := c.PostForm("new_password")
        confirm := c.PostForm("confirm_password")
        if next != confirm {
                h.render(c, "customer/security.html", pageData{"Title": "Keamanan Akun", "PageClass": "dashboard-page", "Error": "Konfirmasi password tidak sama."})
                return
        }
        if err := h.auth.ChangePassword(user.ID, current, next); err != nil {
                h.render(c, "customer/security.html", pageData{"Title": "Keamanan Akun", "PageClass": "dashboard-page", "Error": err.Error()})
                return
        }
        h.admin.Audit(user.ID, "password.change", "user", user.ID, "", middleware.ClientIP(c))
        h.redirect(c, "/security?success=1")
}
func (h *Handler) revokeSession(c *gin.Context) {
        user := middleware.CurrentUser(c)
        sessions, _ := h.repo.ListSessions(user.ID)
        for _, session := range sessions {
                if session.ID == c.Param("id") {
                        _ = h.repo.RevokeSession(session.ID)
                        break
                }
        }
        if middleware.CurrentSession(c).ID == c.Param("id") {
                middleware.ClearSessionCookie(c, h.cfg.AppEnv == "production")
                h.redirect(c, "/login")
                return
        }
        c.JSON(http.StatusOK, gin.H{"ok": true})
}
func (h *Handler) me(c *gin.Context) {
        c.JSON(http.StatusOK, gin.H{"data": middleware.CurrentUser(c)})
}
func (h *Handler) apiOrders(c *gin.Context) {
        user := middleware.CurrentUser(c)
        orders, total, err := h.repo.ListOrders(user.ID, c.Query("status"), 50, 0)
        if err != nil {
                c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal memuat pesanan"})
                return
        }
        c.JSON(http.StatusOK, gin.H{"data": h.orderViews(orders), "total": total})
}
func (h *Handler) apiNotifications(c *gin.Context) {
        user := middleware.CurrentUser(c)
        notifications, _ := h.repo.ListNotifications(user.ID, 50)
        c.JSON(http.StatusOK, gin.H{"data": notifications})
}
func (h *Handler) events(c *gin.Context) {
        user := middleware.CurrentUser(c)
        c.Writer.Header().Set("Content-Type", "text/event-stream")
        c.Writer.Header().Set("Cache-Control", "no-cache")
        c.Writer.Header().Set("Connection", "keep-alive")
        c.Writer.Header().Set("X-Accel-Buffering", "no")
        channel, unsubscribe := h.hub.Subscribe(user.ID)
        defer unsubscribe()
        flusher, ok := c.Writer.(http.Flusher)
        if !ok {
                c.JSON(http.StatusInternalServerError, gin.H{"error": "SSE tidak didukung"})
                return
        }
        _, _ = fmt.Fprint(c.Writer, "event: connected\ndata: {\"status\":\"connected\"}\n\n")
        flusher.Flush()
        middleware.ReleaseDatabaseGate(c)
        heartbeat := time.NewTicker(25 * time.Second)
        defer heartbeat.Stop()
        for {
                select {
                case <-c.Request.Context().Done():
                        return
                case payload := <-channel:
                        _, _ = fmt.Fprintf(c.Writer, "event: update\ndata: %s\n\n", payload)
                        flusher.Flush()
                case <-heartbeat.C:
                        _, _ = fmt.Fprint(c.Writer, ": heartbeat\n\n")
                        flusher.Flush()
                }
        }
}
