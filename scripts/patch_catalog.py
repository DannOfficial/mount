path = "/home/z/my-project/mount-repo/internal/handler/catalog.go"
s = open(path).read()

start = s.index("func (h *Handler) checkoutMethodViews(basePrice int64) []checkoutMethod {")
end = s.index("func (h *Handler) loadBrandDetail(c *gin.Context, slug string) *brandDetailData {")
s = s[:start] + '''func (h *Handler) checkoutMethodViews(basePrice int64) []checkoutMethod {
        methods, _ := h.repo.ListPaymentMethods(true)
        methods = h.filterUnusableMethods(methods)
        views := make([]checkoutMethod, 0, len(methods))
        for _, method := range methods {
                fee := method.FeeFor(basePrice)
                views = append(views, checkoutMethod{PaymentMethod: method, Fee: fee, Total: basePrice + fee})
        }
        return views
}

''' + s[end:]

s = s.replace('''kaseraPrice := h.kaseraCheckoutPrice(user, first.SellingPrice)
''', '''resellerPrice := first.SellingPrice
        if user != nil && user.IsReseller() && h.settings.Bool("reseller_enabled", true) {
                resellerPrice = first.SellingPrice - h.commerce.ResellerDiscount(first.SellingPrice)
                if resellerPrice < 1 {
                        resellerPrice = 1
                }
        }
''')
s = s.replace('''                "PayMethods": h.checkoutMethodViews(first.SellingPrice), "KaseraAuto": h.kaseraAutoMode(), "KaseraMethods": h.kaseraCheckoutMethodViews(c, kaseraPrice),
                "ShowWallet": user != nil && user.Role == domain.RoleAdmin,''',
'''                "PayMethods": h.checkoutMethodViews(resellerPrice),
                "ShowWallet": user != nil,''')
open(path, "w").write(s)
print("catalog.go patched")
