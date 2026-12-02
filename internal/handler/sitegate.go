package handler

import (
        "crypto/hmac"
        "crypto/sha256"
        "encoding/hex"
        "net/http"
        "net/url"
        "strconv"
        "strings"
        "time"

        "github.com/gin-gonic/gin"
        "mountstore/internal/middleware"
        "mountstore/internal/security"
)

// siteGate adalah gerbang verifikasi keamanan TINGKAT APLIKASI berbasis
// Cloudflare Turnstile (widget asli + Siteverify server-side). Ini BUKAN
// pengganti Cloudflare Managed Challenge tingkat edge: tantangan edge yang
// sebenenarnya (halaman interstitial "Just a moment..." milik Cloudflare,
// token __cf_*, Ray ID asli) dikonfigurasi dari dashboard Cloudflare oleh
// pemilik domain — lihat docs/CLOUDFLARE.md.
//
// Cookie bertanda tangan HMAC (ms_cf_gate) menandai pengunjung yang sudah
// terverifikasi selama 30 hari. Bila pengunjung sudah lolos tantangan edge
// Cloudflare (cookie cf_clearance), gerbang aplikasi dilewati agar tidak
// terjadi tantangan ganda / loop.
const siteGateCookieName = "ms_cf_gate"
const siteGateDuration = 30 * 24 * time.Hour

func (h *Handler) siteGateActive() bool {
        return h.settings.Bool("turnstile_required", false) && h.settings.TurnstileSiteKey() != "" && h.settings.TurnstileSecretKey() != ""
}
func (h *Handler) siteGateSign(expiry int64) string {
        mac := hmac.New(sha256.New, []byte(h.cfg.AppSecret))
        _, _ = mac.Write([]byte("cf-gate:" + strconv.FormatInt(expiry, 10)))
        return hex.EncodeToString(mac.Sum(nil))
}
func (h *Handler) siteGateCookieValid(c *gin.Context) bool {
        raw, err := c.Cookie(siteGateCookieName)
        if err != nil || raw == "" {
                return false
        }
        expiryText, signature, ok := strings.Cut(raw, ".")
        if !ok {
                return false
        }
        expiry, err := strconv.ParseInt(expiryText, 10, 64)
        if err != nil || expiry < time.Now().Unix() {
                return false
        }
        expected := h.siteGateSign(expiry)
        provided, err := hex.DecodeString(signature)
        if err != nil {
                return false
        }
        expectedBytes, _ := hex.DecodeString(expected)
        return hmac.Equal(provided, expectedBytes)
}
func (h *Handler) setSiteGateCookie(c *gin.Context) {
        expiry := time.Now().Add(siteGateDuration).Unix()
        c.SetCookie(siteGateCookieName, strconv.FormatInt(expiry, 10)+"."+h.siteGateSign(expiry), int(siteGateDuration.Seconds()), "/", "", h.cfg.AppEnv == "production", true)
}

// edgeChallengePassed mendeteksi cookie cf_clearance yang dipasang Cloudflare
// setelah pengunjung lolos Managed Challenge / JS Challenge di edge.
func edgeChallengePassed(c *gin.Context) bool {
        raw, err := c.Cookie("cf_clearance")
        return err == nil && strings.TrimSpace(raw) != ""
}

func (h *Handler) siteGate() gin.HandlerFunc {
        return func(c *gin.Context) {
                if !h.siteGateActive() {
                        c.Next()
                        return
                }
                path := c.Request.URL.Path
                if path == "/cf" || path == "/cf/verify" || path == "/healthz" || path == "/readyz" || path == "/maintenance" ||
                        strings.HasPrefix(path, "/static/") || strings.HasPrefix(path, "/media/") || strings.HasPrefix(path, "/webhooks/") ||
                        path == "/favicon.ico" || path == "/robots.txt" || strings.HasPrefix(path, "/api/v1/system/control") {
                        c.Next()
                        return
                }
                if h.siteGateCookieValid(c) || edgeChallengePassed(c) {
                        c.Next()
                        return
                }
                if c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead {
                        accept := c.GetHeader("Accept")
                        if strings.Contains(accept, "text/html") || !strings.HasPrefix(path, "/api/") {
                                // Rute jujur milik aplikasi: /cf?next=<tujuan>.
                                target := "/cf?next=" + url.QueryEscape(c.Request.URL.RequestURI())
                                c.Redirect(http.StatusFound, target)
                                c.Abort()
                                return
                        }
                }
                c.JSON(http.StatusForbidden, gin.H{"error": "Lewati verifikasi keamanan di /cf sebelum mengakses halaman ini."})
                c.Abort()
        }
}
func (h *Handler) cfGatePage(c *gin.Context) {
        if !h.siteGateActive() || h.siteGateCookieValid(c) {
                h.redirect(c, cleanRedirect(c.Query("next"), "/"))
                return
        }
        page, ok := h.templates["cf_gate.html"]
        if !ok {
                c.String(http.StatusInternalServerError, "halaman verifikasi tidak tersedia")
                return
        }
        next := cleanRedirect(c.Query("next"), "/")
        storeName := h.settings.String("store_name", "MOUNT STORE")
        data := gin.H{
                "SiteKey":   h.settings.TurnstileSiteKey(),
                "StoreName": storeName,
                "Host":      c.Request.Host,
                "Next":      next,
        }
        c.Header("Cache-Control", "no-store, private")
        c.Header("Content-Type", "text/html; charset=utf-8")
        if err := page.ExecuteTemplate(c.Writer, "cf_gate.html", data); err != nil {
                _ = c.Error(err)
        }
}

func (h *Handler) cfGateVerify(c *gin.Context) {
        if !h.siteGateActive() {
                c.JSON(http.StatusOK, gin.H{"ok": true, "redirect": "/"})
                return
        }
        token := strings.TrimSpace(c.PostForm("cf-turnstile-response"))
        next := cleanRedirect(c.PostForm("next"), "/")
        if token == "" {
                c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": "Selesaikan verifikasi keamanan terlebih dahulu."})
                return
        }
        if err := security.VerifyTurnstile(c.Request.Context(), h.settings.TurnstileSecretKey(), token, middleware.ClientIP(c), h.turnstileExpectedHost(c), "homepage"); err != nil {
                c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": err.Error()})
                return
        }
        h.setSiteGateCookie(c)
        c.JSON(http.StatusOK, gin.H{"ok": true, "redirect": next})
}
