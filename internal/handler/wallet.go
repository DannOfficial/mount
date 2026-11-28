package handler

import (
        "fmt"
        "net/http"
        "net/url"
        "strconv"
        "strings"
        "time"

        "github.com/gin-gonic/gin"
        "github.com/google/uuid"

        "mountstore/internal/domain"
        "mountstore/internal/middleware"
        "mountstore/internal/service"
)

func (h *Handler) walletPage(c *gin.Context) {
        user := middleware.CurrentUser(c)
        // Saldo & mutasi kini khusus admin: pengguna biasa dialihkan ke
        // dashboard agar fitur saldo tidak muncul lagi untuk pelanggan.
        if user == nil || user.Role != domain.RoleAdmin {
                h.redirect(c, "/dashboard")
                return
        }
        balance, _ := h.repo.WalletBalance(user.ID)
        transactions, _ := h.repo.ListWalletTransactions(user.ID, 50)
        referrals, _ := h.repo.CountReferrals(user.ID)
        if user.ReferralCode == "" {
                _ = h.repo.EnsureReferralCode(user.ID, referralCode())
                user, _ = h.repo.FindUserByID(user.ID)
        }
        h.render(c, "customer/wallet.html", pageData{
                "Title": "Saldo Saya", "PageClass": "dashboard-page",
                "Balance": balance, "Transactions": transactions,
                "ReferralCode": user.ReferralCode, "Referrals": referrals,
                "ReferralEnabled": h.settings.Bool("referral_enabled", true),
                "ReferralBonus":   int64(h.settings.Int("referral_bonus", 5000)),
                "TopupMin":        int64(h.settings.Int("wallet_topup_min", 10000)),
                "TopupMax":        int64(h.settings.Int("wallet_topup_max", 10000000)),
                "TopupEnabled":    h.settings.Bool("wallet_topup_enabled", true),
                "Success":         successMessage(c.Query("success")),
                "Error":           c.Query("error"),
        })
}

func (h *Handler) walletTopup(c *gin.Context) {
        user := middleware.CurrentUser(c)
        if user == nil || user.Role != domain.RoleAdmin {
                h.redirect(c, "/dashboard")
                return
        }
        _ = c.Request.ParseForm()
        amount, err := strconv.ParseInt(strings.TrimSpace(c.PostForm("amount")), 10, 64)
        if err != nil || amount <= 0 {
                h.redirect(c, "/wallet?error=Nominal+top+up+tidak+valid")
                return
        }
        order, _, err := h.commerce.CreateTopup(c.Request.Context(), user, amount)
        if err != nil {
                h.redirect(c, "/wallet?error="+url.QueryEscape(err.Error()))
                return
        }
        h.redirect(c, "/orders/"+order.ID+"/payment")
}

func (h *Handler) transactionsPage(c *gin.Context) {
        user := middleware.CurrentUser(c)
        if user == nil {
                h.render(c, "customer/transactions.html", pageData{
                        "Title": "Transaksi", "PageClass": "dashboard-page", "IsGuest": true,
                })
                return
        }
        page := pageNumber(c.Query("page"), 1)
        status := c.Query("status")
        orders, total, err := h.repo.ListOrders(user.ID, status, 20, (page-1)*20)
        if err != nil {
                h.errorPage(c, http.StatusInternalServerError, "Riwayat transaksi tidak dapat dimuat.")
                return
        }
        data := pageData{
                "Title": "Transaksi", "PageClass": "dashboard-page", "IsGuest": false,
                "Orders": h.orderViews(orders), "Total": total, "Page": page, "Status": status,
        }
        h.render(c, "customer/transactions.html", paginate(c, data, page, total, 20))
}

func (h *Handler) trackOrderByNumber(c *gin.Context) {
        number := strings.TrimSpace(c.PostForm("order_number"))
        if number == "" {
                h.redirect(c, "/transactions")
                return
        }
        var order domain.Order
        if err := h.repo.DB.Where("order_number = ?", number).First(&order).Error; err != nil {
                h.redirect(c, "/transactions?error=Nomor+invoice+tidak+ditemukan")
                return
        }
        h.redirect(c, "/orders/"+order.ID)
}

func (h *Handler) voucherPreview(c *gin.Context) {
        code := strings.ToUpper(strings.TrimSpace(c.PostForm("code")))
        productID := strings.TrimSpace(c.PostForm("product_id"))
        user := middleware.CurrentUser(c)
        userID := ""
        if user != nil {
                userID = user.ID
        }
        if code == "" || productID == "" {
                c.JSON(http.StatusBadRequest, gin.H{"error": "kode voucher dan produk wajib diisi"})
                return
        }
        product, err := h.repo.FindProduct(productID)
        if err != nil {
                c.JSON(http.StatusNotFound, gin.H{"error": "produk tidak ditemukan"})
                return
        }
        _, discount, err := h.commerce.ResolveVoucher(code, product.SellingPrice, userID)
        if err != nil {
                c.JSON(http.StatusOK, gin.H{"valid": false, "error": fmt.Sprintf("%s", err.Error())})
                return
        }
        total := product.SellingPrice - discount
        if total < 1 {
                total = 1
        }
        c.JSON(http.StatusOK, gin.H{"valid": true, "discount": discount, "total": total})
}

func (h *Handler) pinSetup(c *gin.Context) {
        user := middleware.CurrentUser(c)
        _ = c.Request.ParseForm()
        pin := strings.TrimSpace(c.PostForm("new_pin"))
        confirm := strings.TrimSpace(c.PostForm("confirm_pin"))
        if pin != confirm {
                h.redirect(c, "/security?error=Konfirmasi+PIN+tidak+sama")
                return
        }
        var err error
        if user.PINHash != "" {
                current := strings.TrimSpace(c.PostForm("current_pin"))
                err = h.auth.ChangePIN(user.ID, current, pin)
        } else {
                err = h.auth.SetPIN(user.ID, pin)
        }
        if err != nil {
                h.redirect(c, "/security?error="+fmt.Sprintf("%s", err.Error()))
                return
        }
        h.redirect(c, "/security?success=PIN+transaksi+berhasil+disimpan")
}

func (h *Handler) pinDisable(c *gin.Context) {
        user := middleware.CurrentUser(c)
        _ = c.Request.ParseForm()
        current := strings.TrimSpace(c.PostForm("current_pin"))
        if err := h.auth.DisablePIN(user.ID, current); err != nil {
                h.redirect(c, "/security?error="+fmt.Sprintf("%s", err.Error()))
                return
        }
        h.redirect(c, "/security?success=PIN+transaksi+dinonaktifkan")
}

func referralCode() string {
        return strings.ToUpper(uuid.NewString()[:8])
}

func (h *Handler) adminVouchers(c *gin.Context) {
        vouchers, _ := h.repo.ListVouchers()
        var edit *domain.Voucher
        if id := c.Query("edit"); id != "" {
                for _, voucher := range vouchers {
                        if voucher.ID == id {
                                edit = &voucher
                                break
                        }
                }
        }
        h.render(c, "admin/vouchers.html", pageData{
                "Title": "Voucher Diskon", "PageClass": "admin-page", "Vouchers": vouchers, "Edit": edit,
                "Error": c.Query("error"), "Success": successMessage(c.Query("success")),
        })
}

func (h *Handler) adminVoucherSave(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        voucher := &domain.Voucher{
                ID: c.Param("id"), Code: strings.ToUpper(strings.TrimSpace(c.PostForm("code"))),
                Kind: c.PostForm("kind"), Value: formInt64(c, "value", 0),
                MaxDiscount: formInt64(c, "max_discount", 0), MinSpend: formInt64(c, "min_spend", 0),
                UsageLimit: formInt(c, "usage_limit", 0), PerUserLimit: formInt(c, "per_user_limit", 1),
                Active: formBool(c, "active"), Note: strings.TrimSpace(c.PostForm("note")),
        }
        if voucher.Code == "" || len(voucher.Code) > 40 {
                h.redirect(c, "/admin/vouchers?error=Kode+voucher+wajib+diisi+(maks+40+ karakter)")
                return
        }
        if voucher.Kind != "percent" && voucher.Kind != "fixed" {
                voucher.Kind = "percent"
        }
        if voucher.Value <= 0 {
                h.redirect(c, "/admin/vouchers?error=Nilai+diskon+harus+lebih+besar+dari+0")
                return
        }
        if voucher.Kind == "percent" && voucher.Value > 100 {
                h.redirect(c, "/admin/vouchers?error=Diskon+persen+maksimal+100")
                return
        }
        expiresAt := strings.TrimSpace(c.PostForm("expires_at"))
        if expiresAt != "" {
                if parsed, err := time.Parse("2006-01-02", expiresAt); err == nil {
                        voucher.ExpiresAt = &parsed
                }
        }
        if err := h.repo.SaveVoucher(voucher); err != nil {
                h.redirect(c, "/admin/vouchers?error="+url.QueryEscape(err.Error()))
                return
        }
        h.admin.Audit(admin.ID, "voucher.save", "voucher", voucher.ID, voucher.Code, middleware.ClientIP(c))
        h.redirect(c, "/admin/vouchers?success=1")
}

func (h *Handler) adminVoucherDelete(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        if c.PostForm("confirmation") != "HAPUS" {
                h.redirect(c, "/admin/vouchers?error=Ketik+HAPUS+untuk+mengonfirmasi")
                return
        }
        if err := h.repo.DeleteVoucher(c.Param("id")); err != nil {
                h.redirect(c, "/admin/vouchers?error="+url.QueryEscape(err.Error()))
                return
        }
        h.admin.Audit(admin.ID, "voucher.delete", "voucher", c.Param("id"), "", middleware.ClientIP(c))
        h.redirect(c, "/admin/vouchers?success=1")
}

func (h *Handler) adminWallet(c *gin.Context) {
        transactions, _ := h.repo.ListAllWalletTransactions(100)
        userIDs := make([]string, 0, len(transactions))
        for _, transaction := range transactions {
                userIDs = append(userIDs, transaction.UserID)
        }
        users := h.repo.UserNamesForIDs(userIDs)
        var outstanding int64
        _ = h.repo.DB.Model(&domain.User{}).Select("COALESCE(SUM(balance), 0)").Scan(&outstanding).Error
        var topups int64
        _ = h.repo.DB.Model(&domain.Order{}).Where("product_id = ?", service.WalletTopupProductID).Count(&topups).Error
        h.render(c, "admin/wallet.html", pageData{
                "Title": "Saldo & Mutasi", "PageClass": "admin-page",
                "Transactions": transactions, "Users": users, "Outstanding": outstanding, "Topups": topups,
                "Error": c.Query("error"), "Success": successMessage(c.Query("success")),
        })
}

func (h *Handler) adminSendBalance(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        _ = c.Request.ParseForm()
        email := strings.TrimSpace(c.PostForm("email"))
        amount := formInt64(c, "amount", 0)
        note := strings.TrimSpace(c.PostForm("note"))
        if email == "" || amount <= 0 {
                h.redirect(c, "/admin/wallet?error=Email+dan+nominal+saldo+wajib+valid")
                return
        }
        user, err := h.repo.FindUserByEmail(strings.ToLower(email))
        if err != nil {
                h.redirect(c, "/admin/wallet?error=Pengguna+tidak+ditemukan")
                return
        }
        if _, err := h.repo.CreditWallet(nil, user.ID, amount, domain.WalletKindAdminSend, "admin:"+admin.Email, note); err != nil {
                h.redirect(c, "/admin/wallet?error="+url.QueryEscape(err.Error()))
                return
        }
        _ = h.notify.Notify(user.ID, "wallet_admin_send", "Saldo diterima", "Admin mengirimkan saldo ke akunmu.")
        h.admin.Audit(admin.ID, "wallet.send", "user", user.ID, fmt.Sprintf("amount:%d", amount), middleware.ClientIP(c))
        h.redirect(c, "/admin/wallet?success=Saldo+berhasil+dikirim")
}

func (h *Handler) adminSendBalanceForCustomer(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        _ = c.Request.ParseForm()
        amount := formInt64(c, "amount", 0)
        note := strings.TrimSpace(c.PostForm("note"))
        customer, err := h.repo.FindUserByID(c.Param("id"))
        if err != nil || amount <= 0 {
                h.redirect(c, "/admin/customers?error=Pengguna+atau+nominal+tidak+valid")
                return
        }
        if _, err := h.repo.CreditWallet(nil, customer.ID, amount, domain.WalletKindAdminSend, "admin:"+admin.Email, note); err != nil {
                h.redirect(c, "/admin/customers/"+customer.ID+"?error="+url.QueryEscape(err.Error()))
                return
        }
        _ = h.notify.Notify(customer.ID, "wallet_admin_send", "Saldo diterima", "Admin mengirimkan saldo ke akunmu.")
        h.admin.Audit(admin.ID, "wallet.send", "user", customer.ID, fmt.Sprintf("amount:%d", amount), middleware.ClientIP(c))
        h.redirect(c, "/admin/customers/"+customer.ID+"?success=Saldo+berhasil+dikirim")
}
