path = "/home/z/my-project/mount-repo/internal/handler/account.go"
s = open(path).read()

replacements = [
    (
        '''                        "PayMethods": h.checkoutMethodViews(basePrice), "KaseraAuto": h.kaseraAutoMode(), "KaseraMethods": h.kaseraCheckoutMethodViews(c, h.kaseraCheckoutPrice(user, basePrice)),''',
        '''                        "PayMethods": h.checkoutMethodViews(basePrice),''',
    ),
    (
        '''                        "PayMethods": h.checkoutMethodViews(basePrice), "KaseraAuto": h.kaseraAutoMode(), "KaseraMethods": h.kaseraCheckoutMethodViews(c, basePrice),''',
        '''                        "PayMethods": h.checkoutMethodViews(basePrice),''',
    ),
    (
        '''                        data["ShowWallet"] = user.Role == domain.RoleAdmin''',
        '''                        data["ShowWallet"] = true''',
    ),
]
for old, new in replacements:
    if old not in s:
        raise SystemExit("MISSING: " + old[:80])
    s = s.replace(old, new)
open(path, "w").write(s)
print("account.go checkout patched")
