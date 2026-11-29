package handler
import (
        "context"
        "crypto/hmac"
        "crypto/sha256"
        "crypto/subtle"
        "encoding/base64"
        "fmt"
        "github.com/gin-gonic/gin"
        "golang.org/x/oauth2"
        "mountstore/internal/domain"
        "mountstore/internal/middleware"
        "mountstore/internal/security"
        "net/http"
        "net/url"
        "strconv"
        "strings"
        "time"
)
func (h *Handler) loginPage(c *gin.Context) {
        if middleware.CurrentUser(c) != nil {
                h.redirect(c, "/dashboard")
                return
        }
        success := ""
        if c.Query("reset") == "1" {
                success = "Password berhasil diubah. Silakan masuk kembali."
        }
        h.render(c, "auth/login.html", pageData{
                "Title": "Masuk", "PageClass": "auth-page", "Success": success,
                "Next": cleanRedirect(c.Query("next"), "/dashboard"),
        })
}
func (h *Handler) login(c *gin.Context) {
        _ = c.Request.ParseForm()
        input := struct {
                Email     string
                Password  string
                Turnstile string
                Next      string
        }{
                Email: c.PostForm("email"), Password: c.PostForm("password"),
                Turnstile: c.PostForm("cf-turnstile-response"), Next: cleanRedirect(c.PostForm("next"), "/dashboard"),
        }
        pinStage := strings.TrimSpace(c.PostForm("pin_stage"))
        pinValue := strings.TrimSpace(c.PostForm("pin"))
        if pinStage != "" && pinValue != "" {
                email := strings.ToLower(strings.TrimSpace(c.PostForm("email")))
                user, err := h.repo.FindUserByEmail(email)
                if err != nil || user.PINHash == "" || !h.verifyPinStage(pinStage, email) {
                        h.render(c, "auth/login.html", pageData{"Title": "Masuk", "PageClass": "auth-page", "Error": "Sesi verifikasi PIN tidak valid. Masuk ulang.", "Next": input.Next})
                        return
                }
                if !security.VerifyPassword(pinValue, user.PINHash) {
                        h.render(c, "auth/login.html", pageData{"Title": "Masuk", "PageClass": "auth-page", "PinRequired": true, "PinStage": h.pinStageToken(user.Email), "Error": "PIN salah. Coba lagi.", "Email": user.Email, "Next": input.Next})
                        return
                }
                if user.Status != domain.UserActive {
                        h.render(c, "auth/login.html", pageData{"Title": "Masuk", "PageClass": "auth-page", "Error": "akun ditangguhkan", "Next": input.Next})
                        return
                }
                now := time.Now().UTC()
                user.LastLoginAt = &now
                _ = h.repo.UpdateUser(user)
                if !h.startSession(c, user.ID) {
                        return
                }
                h.redirect(c, input.Next)
                return
        }
        if strings.TrimSpace(input.Email) == "" || input.Password == "" {
                h.render(c, "auth/login.html", pageData{"Title": "Masuk", "PageClass": "auth-page", "Error": "Email dan password wajib diisi.", "Email": input.Email, "Next": input.Next})
                return
        }
        if err := h.verifyTurnstile(c, input.Turnstile, "login"); err != nil {
                h.render(c, "auth/login.html", pageData{"Title": "Masuk", "PageClass": "auth-page", "Error": err.Error(), "Email": input.Email, "Next": input.Next})
                return
        }
        user, err := h.auth.Login(input.Email, input.Password, middleware.ClientIP(c), c.Request.UserAgent())
        if err != nil {
                h.render(c, "auth/login.html", pageData{"Title": "Masuk", "PageClass": "auth-page", "Error": err.Error(), "Email": input.Email, "Next": input.Next})
                return
        }
        if user.PINHash != "" && pinValue == "" {
                h.render(c, "auth/login.html", pageData{"Title": "Masuk", "PageClass": "auth-page", "PinRequired": true, "PinStage": h.pinStageToken(user.Email), "Email": input.Email, "Next": input.Next})
                return
        }
        if !h.startSession(c, user.ID) {
                return
        }
        h.redirect(c, input.Next)
}
func (h *Handler) registerPage(c *gin.Context) {
        if middleware.CurrentUser(c) != nil {
                h.redirect(c, "/dashboard")
                return
        }
        data := pageData{"Title": "Daftar", "PageClass": "auth-page", "Next": cleanRedirect(c.Query("next"), "/dashboard?welcome=1")}
        if !h.settings.Bool("registration_enabled", true) {
                data["Error"] = "Registrasi sedang ditutup. Silakan hubungi dukungan."
        }
        h.render(c, "auth/register.html", data)
}
func (h *Handler) register(c *gin.Context) {
        _ = c.Request.ParseForm()
        input := struct {
                Name      string
                Email     string
                Phone     string
                Password  string
                Confirm   string
                Terms     bool
                Referral  string
                Turnstile string
                Next      string
        }{
                Name: c.PostForm("name"), Email: c.PostForm("email"), Phone: c.PostForm("phone"),
                Password: c.PostForm("password"), Confirm: c.PostForm("confirm_password"), Terms: c.PostForm("terms") == "on",
                Referral: c.PostForm("referral_code"), Turnstile: c.PostForm("cf-turnstile-response"), Next: cleanRedirect(c.PostForm("next"), "/dashboard?welcome=1"),
        }
        data := func(message string) pageData {
                return pageData{
                        "Title": "Daftar", "PageClass": "auth-page", "Error": message,
                        "Name": input.Name, "Email": input.Email, "Phone": input.Phone, "Terms": input.Terms, "Referral": input.Referral, "Next": input.Next,
                }
        }
        if input.Password != input.Confirm {
                h.render(c, "auth/register.html", data("Konfirmasi password tidak sama."))
                return
        }
        if !input.Terms {
                h.render(c, "auth/register.html", data("Syarat dan ketentuan harus disetujui."))
                return
        }
        if err := h.verifyTurnstile(c, input.Turnstile, "register"); err != nil {
                h.render(c, "auth/register.html", data(err.Error()))
                return
        }
        user, err := h.auth.Register(input.Name, input.Email, input.Phone, input.Password, input.Terms, input.Referral, middleware.ClientIP(c), c.Request.UserAgent())
        if err != nil {
                h.render(c, "auth/register.html", data(err.Error()))
                return
        }
        if !h.startSession(c, user.ID) {
                return
        }
        h.redirect(c, input.Next)
}
func (h *Handler) startSession(c *gin.Context, userID string) bool {
        token, csrf, expires, err := h.auth.CreateSession(userID, middleware.ClientIP(c), c.Request.UserAgent())
        if err != nil {
                h.errorPage(c, http.StatusInternalServerError, "Gagal membuat sesi.")
                return false
        }
        middleware.SetSignedSessionCookie(c, h.cfg.AppSecret, token, userID, csrf, expires, h.cfg.AppEnv == "production")
        return true
}
func (h *Handler) logout(c *gin.Context) {
        if session := middleware.CurrentSession(c); session != nil {
                _ = h.auth.Logout(session.ID)
        }
        middleware.ClearSessionCookie(c, h.cfg.AppEnv == "production")
        h.redirect(c, "/")
}
func (h *Handler) forgotPage(c *gin.Context) {
        h.render(c, "auth/forgot.html", pageData{"Title": "Lupa password", "PageClass": "auth-page"})
}
func (h *Handler) forgot(c *gin.Context) {
        _ = c.Request.ParseForm()
        email := c.PostForm("email")
        if err := h.verifyTurnstile(c, c.PostForm("cf-turnstile-response"), "forgot"); err != nil {
                h.render(c, "auth/forgot.html", pageData{"Title": "Lupa password", "PageClass": "auth-page", "Error": err.Error(), "Email": email})
                return
        }
        _ = h.auth.RequestPasswordReset(email, middleware.ClientIP(c))
        h.render(c, "auth/forgot.html", pageData{"Title": "Lupa password", "PageClass": "auth-page", "Success": "Jika email terdaftar, tautan reset akan dikirim melalui email."})
}
func (h *Handler) resetPage(c *gin.Context) {
        token := c.Query("token")
        if token == "" {
                h.errorPage(c, http.StatusBadRequest, "Token reset tidak ditemukan.")
                return
        }
        h.render(c, "auth/reset.html", pageData{"Title": "Reset password", "PageClass": "auth-page", "Token": token})
}
func (h *Handler) reset(c *gin.Context) {
        _ = c.Request.ParseForm()
        token, password, confirm := c.PostForm("token"), c.PostForm("password"), c.PostForm("confirm")
        if password != confirm {
                h.render(c, "auth/reset.html", pageData{"Title": "Reset password", "PageClass": "auth-page", "Token": token, "Error": "Konfirmasi password tidak sama."})
                return
        }
        if err := h.auth.ResetPassword(token, password); err != nil {
                h.render(c, "auth/reset.html", pageData{"Title": "Reset password", "PageClass": "auth-page", "Token": token, "Error": err.Error()})
                return
        }
        h.redirect(c, "/login?reset=1")
}
func (h *Handler) verifyEmail(c *gin.Context) {
        token := c.Query("token")
        if err := h.auth.VerifyEmail(token); err != nil {
                h.render(c, "auth/verify.html", pageData{"Title": "Verifikasi email", "PageClass": "auth-page", "Error": err.Error()})
                return
        }
        h.render(c, "auth/verify.html", pageData{"Title": "Verifikasi email", "PageClass": "auth-page", "Success": "Email berhasil diverifikasi. Silakan masuk."})
}
func (h *Handler) verifyTurnstile(c *gin.Context, token, action string) error {
        if !h.settings.Bool("turnstile_required", false) {
                return nil
        }
        if h.cfg.TurnstileSiteKey == "" || h.cfg.TurnstileSecretKey == "" {
                return fmt.Errorf("verifikasi Cloudflare belum dikonfigurasi")
        }
        if strings.TrimSpace(token) == "" {
                return fmt.Errorf("selesaikan verifikasi Cloudflare terlebih dahulu")
        }
        expectedHost := h.turnstileExpectedHost()
        return security.VerifyTurnstile(c.Request.Context(), h.cfg.TurnstileSecretKey, token, middleware.ClientIP(c), expectedHost, action)
}
func (h *Handler) turnstileExpectedHost() string {
        hosts := []string{}
        for _, entry := range strings.Split(h.cfg.TurnstileExpectedHost, ",") {
                if entry = strings.TrimSpace(entry); entry != "" {
                        hosts = append(hosts, entry)
                }
        }
        if parsed, err := url.Parse(strings.TrimSpace(h.cfg.AppURL)); err == nil && parsed.Hostname() != "" {
                if parsed.Hostname() != "localhost" && parsed.Hostname() != "127.0.0.1" {
                        hosts = append(hosts, parsed.Hostname())
                }
        }
        return strings.Join(hosts, ",")
}
func (h *Handler) googleLogin(c *gin.Context) {
        if !h.settings.GoogleLoginEnabled() {
                h.errorPage(c, http.StatusServiceUnavailable, "Login Google sedang dinonaktifkan.")
                return
        }
        state, err := security.RandomToken(24)
        if err != nil {
                h.errorPage(c, http.StatusInternalServerError, "Gagal menyiapkan OAuth.")
                return
        }
        nonce, err := security.RandomToken(24)
        if err != nil {
                h.errorPage(c, http.StatusInternalServerError, "Gagal menyiapkan OAuth.")
                return
        }
        verifier, err := security.RandomToken(32)
        if err != nil {
                h.errorPage(c, http.StatusInternalServerError, "Gagal menyiapkan OAuth.")
                return
        }
        challengeSum := sha256.Sum256([]byte(verifier))
        challenge := base64.RawURLEncoding.EncodeToString(challengeSum[:])
        h.setOAuthCookie(c, "mount_oauth_state", state)
        h.setOAuthCookie(c, "mount_oauth_nonce", nonce)
        h.setOAuthCookie(c, "mount_oauth_pkce", verifier)
        c.Redirect(http.StatusTemporaryRedirect, h.google.AuthCodeURL(state,
                oauth2.SetAuthURLParam("nonce", nonce),
                oauth2.SetAuthURLParam("code_challenge", challenge),
                oauth2.SetAuthURLParam("code_challenge_method", "S256"),
        ))
}
func (h *Handler) googleCallback(c *gin.Context) {
        if !h.settings.GoogleLoginEnabled() {
                h.errorPage(c, http.StatusServiceUnavailable, "Login Google sedang dinonaktifkan.")
                return
        }
        state, _ := c.Cookie("mount_oauth_state")
        nonce, _ := c.Cookie("mount_oauth_nonce")
        verifier, _ := c.Cookie("mount_oauth_pkce")
        h.clearOAuthCookies(c)
        if state == "" || subtle.ConstantTimeCompare([]byte(state), []byte(c.Query("state"))) != 1 {
                h.errorPage(c, http.StatusBadRequest, "State OAuth tidak valid.")
                return
        }
        if nonce == "" || verifier == "" {
                h.errorPage(c, http.StatusBadRequest, "Transaksi OAuth tidak lengkap.")
                return
        }
        code := c.Query("code")
        if code == "" {
                h.errorPage(c, http.StatusBadRequest, "OAuth dibatalkan.")
                return
        }
        ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
        defer cancel()
        token, err := h.google.Exchange(ctx, code, oauth2.VerifierOption(verifier))
        if err != nil {
                h.errorPage(c, http.StatusBadGateway, "Gagal menukar kode OAuth.")
                return
        }
        rawIDToken, ok := token.Extra("id_token").(string)
        if !ok || rawIDToken == "" {
                h.errorPage(c, http.StatusBadGateway, "ID token Google tidak tersedia.")
                return
        }
        tokenVerifier, err := h.googleVerifier(ctx)
        if err != nil {
                h.errorPage(c, http.StatusBadGateway, "Verifier Google tidak dapat dimuat.")
                return
        }
        identity, err := tokenVerifier.Verify(ctx, rawIDToken)
        if err != nil || identity.Subject == "" || subtle.ConstantTimeCompare([]byte(identity.Nonce), []byte(nonce)) != 1 {
                h.errorPage(c, http.StatusUnauthorized, "ID token Google tidak valid.")
                return
        }
        if identity.Email == "" || !identity.EmailVerified {
                h.errorPage(c, http.StatusUnauthorized, "Email Google belum terverifikasi.")
                return
        }
        user, err := h.auth.LoginWithGoogle(identity.Subject, identity.Email, identity.Name, identity.Picture, true, middleware.ClientIP(c), c.Request.UserAgent())
        if err != nil {
                h.errorPage(c, http.StatusForbidden, err.Error())
                return
        }
        if !h.startSession(c, user.ID) {
                return
        }
        h.redirect(c, "/dashboard")
}
func (h *Handler) setOAuthCookie(c *gin.Context, name, value string) {
        c.SetSameSite(http.SameSiteLaxMode)
        c.SetCookie(name, value, 600, "/", "", h.cfg.AppEnv == "production", true)
}
func (h *Handler) clearOAuthCookies(c *gin.Context) {
        c.SetSameSite(http.SameSiteLaxMode)
        for _, name := range []string{"mount_oauth_state", "mount_oauth_nonce", "mount_oauth_pkce"} {
                c.SetCookie(name, "", -1, "/", "", h.cfg.AppEnv == "production", true)
        }
}
func (h *Handler) health(c *gin.Context) {
        c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "mount-store", "time": time.Now().UTC()})
}
func (h *Handler) ready(c *gin.Context) {
        integrity, err := h.admin.DatabaseIntegrity(c.Request.Context())
        if err != nil || integrity != "ok" {
                c.JSON(http.StatusServiceUnavailable, gin.H{"status": "not_ready", "database": integrity, "error": fmt.Sprint(err)})
                return
        }
        c.JSON(http.StatusOK, gin.H{"status": "ready", "database": integrity, "workers": true})
}
func (h *Handler) notFound(c *gin.Context) {
        // temporary diagnostic: reveal the path the edge delivered (remove after debugging)
        dbg := fmt.Sprintf("<!--dbg path=%q rawpath=%q query=%q host=%q xfwdhost=%q-->",
                c.Request.URL.Path, c.Request.URL.RawPath, c.Request.URL.RawQuery,
                c.Request.Host, c.Request.Header.Get("x-forwarded-host"))
        _, _ = c.Writer.WriteString(dbg)
        h.errorPage(c, http.StatusNotFound, "Halaman yang Anda cari tidak ditemukan.")
}
func cleanRedirect(value, fallback string) string {
        if strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") {
                return value
        }
        return fallback
}
func (h *Handler) pinStageToken(email string) string {
        secret := h.cfg.AppSecret
        if secret == "" {
                secret = "mount-store-dev-secret"
        }
        ts := strconv.FormatInt(time.Now().Unix(), 10)
        mac := hmac.New(sha256.New, []byte(secret))
        mac.Write([]byte(email + "|" + ts))
        return ts + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
func (h *Handler) verifyPinStage(token, email string) bool {
        parts := strings.SplitN(token, ".", 2)
        if len(parts) != 2 {
                return false
        }
        ts, err := strconv.ParseInt(parts[0], 10, 64)
        if err != nil || time.Now().Unix()-ts > 600 {
                return false
        }
        secret := h.cfg.AppSecret
        if secret == "" {
                secret = "mount-store-dev-secret"
        }
        mac := hmac.New(sha256.New, []byte(secret))
        mac.Write([]byte(email + "|" + parts[0]))
        expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
        return hmac.Equal([]byte(expected), []byte(parts[1]))
}
