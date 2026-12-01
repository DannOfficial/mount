#!/usr/bin/env python3
path = '/home/z/my-project/mount-store/internal/handler/account.go'
src = open(path).read()

# 1. checkoutPage: pass wallet context
old = '''        data := pageData{
                "Title": "Checkout " + product.Name, "PageClass": "dashboard-page", "Product": view,
                "Fields": fields, "IdempotencyKey": uuid.NewString(),
                "PaymentConfigured": h.settings.MapValue("payment_configured"), "CheckerType": view.CheckerType,
        }
        if user == nil {
                data["IsGuest"] = true
        } else {
                data["UserEmail"] = user.Email
                data["UserPhone"] = user.Phone
        }
        h.render(c, "customer/checkout.html", data)
}'''
new = '''        data := pageData{
                "Title": "Checkout " + product.Name, "PageClass": "dashboard-page", "Product": view,
                "Fields": fields, "IdempotencyKey": uuid.NewString(),
                "PaymentConfigured": h.settings.MapValue("payment_configured"), "CheckerType": view.CheckerType,
                "WalletTopupEnabled": h.settings.Bool("wallet_topup_enabled", true),
        }
        if user == nil {
                data["IsGuest"] = true
        } else {
                data["UserEmail"] = user.Email
                data["UserPhone"] = user.Phone
                data["UserBalance"], _ = h.repo.WalletBalance(user.ID)
                data["HasPIN"] = user.PINHash != ""
        }
        h.render(c, "customer/checkout.html", data)
}'''
assert old in src, 'checkoutPage block not found'
src = src.replace(old, new, 1)

# 2. checkout POST: pass voucher + payment method + pin; skip these keys from customer data
old = '''        for key, list := range c.Request.PostForm {
                switch key {
                case "product_id", "idempotency_key", "_csrf", "confirm", "guest_email", "guest_phone":
                        continue
                }'''
new = '''        for key, list := range c.Request.PostForm {
                switch key {
                case "product_id", "idempotency_key", "_csrf", "confirm", "guest_email", "guest_phone", "voucher_code", "payment_method", "pin":
                        continue
                }'''
assert old in src, 'postform filter not found'
src = src.replace(old, new, 1)

old = '''        input := service.CheckoutInput{
                ProductID: c.PostForm("product_id"), CustomerData: values, IdempotencyKey: idempotency, Confirmed: formBool(c, "confirm"),
        }'''
new = '''        input := service.CheckoutInput{
                ProductID: c.PostForm("product_id"), CustomerData: values, IdempotencyKey: idempotency, Confirmed: formBool(c, "confirm"),
                VoucherCode: strings.TrimSpace(c.PostForm("voucher_code")), PaymentMethod: c.PostForm("payment_method"), PIN: strings.TrimSpace(c.PostForm("pin")),
        }'''
assert old in src, 'checkout input not found'
src = src.replace(old, new, 1)

# 3. checkout POST error re-render: add wallet context so template renders correctly
old = '''                data := pageData{
                        "Title": "Checkout", "PageClass": "dashboard-page", "Product": view,
                        "Fields": fields, "Error": err.Error(), "IdempotencyKey": idempotency,
                }
                if user == nil {
                        data["IsGuest"] = true
                }
                h.render(c, "customer/checkout.html", data)
                return'''
new = '''                data := pageData{
                        "Title": "Checkout", "PageClass": "dashboard-page", "Product": view,
                        "Fields": fields, "Error": err.Error(), "IdempotencyKey": idempotency,
                        "WalletTopupEnabled": h.settings.Bool("wallet_topup_enabled", true),
                        "VoucherCode": strings.TrimSpace(c.PostForm("voucher_code")),
                }
                if user == nil {
                        data["IsGuest"] = true
                } else {
                        data["UserEmail"] = user.Email
                        data["UserBalance"], _ = h.repo.WalletBalance(user.ID)
                        data["HasPIN"] = user.PINHash != ""
                }
                h.render(c, "customer/checkout.html", data)
                return'''
assert old in src, 'checkout error render not found'
src = src.replace(old, new, 1)

# 4. dashboard: add balance + referral info
old = '''        h.render(c, "customer/dashboard.html", pageData{
                "Title": "Dashboard", "PageClass": "dashboard-page", "Stats": stats,
                "Orders": views, "Notifications": notifications, "Welcome": c.Query("welcome") == "1",
        })
}'''
new = '''        balance, _ := h.repo.WalletBalance(user.ID)
        h.render(c, "customer/dashboard.html", pageData{
                "Title": "Dashboard", "PageClass": "dashboard-page", "Stats": stats,
                "Orders": views, "Notifications": notifications, "Welcome": c.Query("welcome") == "1",
                "Balance": balance, "HasPIN": user.PINHash != "",
        })
}'''
assert old in src, 'dashboard render not found'
src = src.replace(old, new, 1)

# 5. securityPage: pass PIN state + session limit
old = '''func (h *Handler) securityPage(c *gin.Context) {
        user := middleware.CurrentUser(c)
        sessions, _ := h.repo.ListSessions(user.ID)
        history, _ := h.repo.LoginHistory(user.ID, 20)
        h.render(c, "customer/security.html", pageData{"Title": "Keamanan", "PageClass": "dashboard-page", "Sessions": sessions, "History": history})
}'''
if old in src:
    new = '''func (h *Handler) securityPage(c *gin.Context) {
        user := middleware.CurrentUser(c)
        sessions, _ := h.repo.ListSessions(user.ID)
        history, _ := h.repo.LoginHistory(user.ID, 20)
        h.render(c, "customer/security.html", pageData{
                "Title": "Keamanan", "PageClass": "dashboard-page", "Sessions": sessions, "History": history,
                "HasPIN": user.PINHash != "", "MaxSessions": h.settings.Int("max_active_sessions", 2),
                "Success": successMessage(c.Query("success")), "Error": c.Query("error"),
        })
}'''
    src = src.replace(old, new, 1)
    print('securityPage patched')
else:
    print('securityPage block differs, checking...')
    import re
    m = re.search(r'func \(h \*Handler\) securityPage.*?\n}', src, re.S)
    print(m.group(0) if m else 'NOT FOUND')

# 6. profilePage: referral code
old = '''func (h *Handler) profilePage(c *gin.Context) {
        user := middleware.CurrentUser(c)
        preference, _ := h.repo.NotificationPreference(user.ID)
        h.render(c, "customer/profile.html", pageData{"Title": "Profil", "PageClass": "dashboard-page", "Preference": preference, "Success": successMessage(c.Query("success"))})
}'''
if old in src:
    new = '''func (h *Handler) profilePage(c *gin.Context) {
        user := middleware.CurrentUser(c)
        preference, _ := h.repo.NotificationPreference(user.ID)
        referrals, _ := h.repo.CountReferrals(user.ID)
        balance, _ := h.repo.WalletBalance(user.ID)
        h.render(c, "customer/profile.html", pageData{
                "Title": "Profil", "PageClass": "dashboard-page", "Preference": preference,
                "Success": successMessage(c.Query("success")), "ReferralCode": user.ReferralCode,
                "Referrals": referrals, "Balance": balance, "HasPIN": user.PINHash != "",
        })
}'''
    src = src.replace(old, new, 1)
    print('profilePage patched')
else:
    print('profilePage block differs')

open(path, 'w').write(src)
print('account.go patched OK')
