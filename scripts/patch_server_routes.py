#!/usr/bin/env python3
path = '/home/z/my-project/mount-store/internal/handler/server.go'
src = open(path).read()

SP = ' '

# 1. Rate limiter fix
old = '''        rateLimit := middleware.NewRateLimiter(h.settings.Int("rate_limit_per_minute", 120))
        authRateLimit := middleware.NewRateLimiter(10)
        router.Use(middleware.DatabaseGate(h.repo, h.httpError))
        router.Use(func(c *gin.Context) {
                if strings.HasPrefix(c.Request.URL.Path, "/static/") || strings.HasPrefix(c.Request.URL.Path, "/healthz") || strings.HasPrefix(c.Request.URL.Path, "/readyz") {
                        c.Next()
                        return
                }
                rateLimit.Middleware(h.httpError)(c)
        })'''
new = '''        rateLimit := middleware.NewRateLimiter(h.settings.Int("rate_limit_per_minute", 300))
        authRateLimit := middleware.NewRateLimiter(30)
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
        })'''
assert old in src, 'rate limit block not found'
src = src.replace(old, new, 1)

# 2. New public routes
old = '''        router.GET("/check-username", h.checkUsernamePage)
        router.POST("/api/v1/check-username", h.apiCheckUsername)'''
new = '''        router.GET("/check-username", h.checkUsernamePage)
        router.POST("/api/v1/check-username", h.apiCheckUsername)
        router.GET("/transactions", h.transactionsPage)
        router.POST("/transactions/track", h.trackOrderByNumber)
        router.POST("/api/v1/voucher/preview", h.voucherPreview)'''
assert old in src, 'public routes not found'
src = src.replace(old, new, 1)

# 3. auth group routes
old = '''                authGroup.POST("/security/password", h.changePassword)
                authGroup.POST("/security/sessions/:id/revoke", h.revokeSession)'''
new = '''                authGroup.POST("/security/password", h.changePassword)
                authGroup.POST("/security/sessions/:id/revoke", h.revokeSession)
                authGroup.GET("/wallet", h.walletPage)
                authGroup.POST("/wallet/topup", h.walletTopup)
                authGroup.POST("/security/pin", h.pinSetup)
                authGroup.POST("/security/pin/disable", h.pinDisable)'''
assert old in src, 'auth routes not found'
src = src.replace(old, new, 1)

# 4. admin group routes
old = '''                adminGroup.GET("/logs", h.adminLogs)
                adminGroup.POST("/jobs/:id/retry", h.adminJobRetry)'''
new = '''                adminGroup.GET("/vouchers", h.adminVouchers)
                adminGroup.POST("/vouchers", h.adminVoucherSave)
                adminGroup.POST("/vouchers/:id", h.adminVoucherSave)
                adminGroup.POST("/vouchers/:id/delete", h.adminVoucherDelete)
                adminGroup.GET("/wallet", h.adminWallet)
                adminGroup.POST("/wallet/send", h.adminSendBalance)
                adminGroup.POST("/customers/:id/balance", h.adminSendBalanceForCustomer)
                adminGroup.GET("/logs", h.adminLogs)
                adminGroup.POST("/jobs/:id/retry", h.adminJobRetry)'''
assert old in src, 'admin routes not found'
src = src.replace(old, new, 1)

open(path, 'w').write(src)
print('server.go routes patched OK')
