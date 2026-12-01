package handler

import (
        "github.com/gin-gonic/gin"
        "github.com/google/uuid"
        "mountstore/internal/domain"
        "mountstore/internal/middleware"
        "mountstore/internal/service"
        "strconv"
        "strings"
        "time"
)

const resellerPlanProductID = "reseller-plan-product"

func (h *Handler) resellerPage(c *gin.Context) {
        user := middleware.CurrentUser(c)
        if user == nil {
                h.redirect(c, "/login?next=%2Freseller")
                return
        }
        enabled := h.settings.Bool("reseller_enabled", true)
        planPrice := int64(h.settings.Int("reseller_plan_price", 0))
        discount := int64(h.settings.Int("reseller_discount_percent", 11))
        days := h.settings.Int("reseller_plan_days", 30)
        balance, _ := h.repo.WalletBalance(user.ID)
        product, _ := h.repo.FindProduct(resellerPlanProductID)
        var planProduct interface{}
        if product != nil {
                planProduct = toPublicDomainProduct(*product)
        }
        h.render(c, "reseller.html", pageData{
                "Title": "Join Reseller", "PageClass": "dashboard-page",
                "Enabled": enabled, "PlanPrice": planPrice, "Discount": discount, "Days": days,
                "IsReseller": user.IsReseller(), "ResellerUntil": user.ResellerUntil,
                "Balance": balance, "PlanProduct": planProduct, "HasPIN": user.PINHash != "",
                "IsAdmin": user.Role == domain.RoleAdmin,
                "Success": successMessage(c.Query("success")), "Error": c.Query("error"),
        })
}
func (h *Handler) resellerJoin(c *gin.Context) {
        user := middleware.CurrentUser(c)
        if user == nil {
                h.redirect(c, "/login?next=%2Freseller")
                return
        }
        if !h.settings.Bool("reseller_enabled", true) {
                h.redirect(c, "/reseller?error=Program+reseller+sedang+ditutup")
                return
        }
        if user.IsReseller() {
                h.redirect(c, "/reseller?error=Kamu+sudah+reseller+aktif")
                return
        }
        planPrice := int64(h.settings.Int("reseller_plan_price", 0))
        if planPrice < 0 {
                h.redirect(c, "/reseller?error=Konfigurasi+harga+reseller+tidak+valid")
                return
        }
        if planPrice == 0 {
                days := h.settings.Int("reseller_plan_days", 30)
                if days <= 0 {
                        days = 30
                }
                now := time.Now().UTC()
                until := now.AddDate(0, 0, days)
                if err := h.repo.DB.Model(&domain.User{}).Where("id = ?", user.ID).Updates(map[string]interface{}{
                        "reseller_until": until,
                        "updated_at":     now,
                }).Error; err != nil {
                        h.redirect(c, "/reseller?error=Gagal+mengaktifkan+reseller")
                        return
                }
                _ = h.notify.Notify(user.ID, "reseller_active", "Reseller aktif", "Keanggotaan reseller MOUNT STORE kamu aktif. Nikmati harga khusus reseller.")
                h.admin.Audit(user.ID, "reseller.activate", "user", user.ID, "price=0", middleware.ClientIP(c))
                h.redirect(c, "/reseller?success=Reseller+berhasil+diaktifkan")
                return
        }
        payWith := strings.TrimSpace(c.PostForm("pay_method_choice"))
        if payWith != "wallet" && payWith != "invoice" {
                payWith = "invoice"
        }
        if payWith == "wallet" {
                balance, _ := h.repo.WalletBalance(user.ID)
                if balance < planPrice {
                        h.redirect(c, "/reseller?error=Saldo+kurang.+Top+up+saldo+dulu+atau+bayar+via+QRIS+di+bawah")
                        return
                }
        }
        input := service.CheckoutInput{
                ProductID:      resellerPlanProductID,
                IdempotencyKey: uuid.NewString(),
                Confirmed:      true,
                PaymentMethod:  "wallet",
                PIN:            strings.TrimSpace(c.PostForm("pin")),
        }
        if payWith == "invoice" {
                input.PaymentMethod = ""
        }
        order, payment, err := h.commerce.Checkout(c.Request.Context(), user, input)
        if err != nil {
                h.redirect(c, "/reseller?error="+sanitizeURLMessage(err.Error()))
                return
        }
        if (payment != nil && payment.Status == domain.PaymentPaid) || order.PaymentStatus == domain.PaymentPaid {
                h.redirect(c, "/reseller?success=Reseller+aktif.+Selamat+menjual")
                return
        }
        h.redirect(c, "/orders/"+order.ID+"/payment")
}
func (h *Handler) adminCustomerReseller(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        action := c.PostForm("action")
        customer, err := h.repo.FindUserByID(c.Param("id"))
        if err != nil {
                h.redirect(c, "/admin/customers?error=Pengguna+tidak+ditemukan")
                return
        }
        now := time.Now().UTC()
        if action == "revoke" {
                if err := h.repo.DB.Model(&domain.User{}).Where("id = ?", customer.ID).Updates(map[string]interface{}{"reseller_until": nil, "updated_at": now}).Error; err != nil {
                        h.redirect(c, "/admin/customers/"+customer.ID+"?error="+sanitizeURLMessage(err.Error()))
                        return
                }
                h.admin.Audit(admin.ID, "reseller.revoke", "user", customer.ID, "", middleware.ClientIP(c))
                h.redirect(c, "/admin/customers/"+customer.ID+"?success=Reseller+dicabut")
                return
        }
        days := h.settings.Int("reseller_plan_days", 30)
        if raw := strings.TrimSpace(c.PostForm("days")); raw != "" {
                if parsed, parseErr := strconv.Atoi(raw); parseErr == nil && parsed > 0 {
                        days = parsed
                }
        }
        base := now
        if customer.ResellerUntil != nil && customer.ResellerUntil.After(now) {
                base = *customer.ResellerUntil
        }
        until := base.AddDate(0, 0, days)
        if err := h.repo.DB.Model(&domain.User{}).Where("id = ?", customer.ID).Updates(map[string]interface{}{"reseller_until": until, "updated_at": now}).Error; err != nil {
                h.redirect(c, "/admin/customers/"+customer.ID+"?error="+sanitizeURLMessage(err.Error()))
                return
        }
        _ = h.notify.Notify(customer.ID, "reseller_active", "Reseller aktif", "Keanggotaan reseller MOUNT STORE kamu aktif. Nikmati harga khusus reseller.")
        h.admin.Audit(admin.ID, "reseller.grant", "user", customer.ID, "days", middleware.ClientIP(c))
        h.redirect(c, "/admin/customers/"+customer.ID+"?success=Reseller+diaktifkan")
}
