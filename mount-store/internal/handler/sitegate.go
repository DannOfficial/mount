package handler

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"github.com/gin-gonic/gin"
	"mountstore/internal/middleware"
	"mountstore/internal/security"
	"net/http"
	"strconv"
	"strings"
	"time"
)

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
		if h.siteGateCookieValid(c) {
			c.Next()
			return
		}
		if c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead {
			accept := c.GetHeader("Accept")
			if strings.Contains(accept, "text/html") || !strings.HasPrefix(path, "/api/") {
				next := path
				if c.Request.URL.RawQuery != "" {
					next += "?" + c.Request.URL.RawQuery
				}
				c.Redirect(http.StatusFound, "/cf?next="+next)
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
	storeName := h.settings.String("store_name", "MOUNT STORE")
	data := gin.H{"SiteKey": h.settings.TurnstileSiteKey(), "StoreName": storeName, "Next": cleanRedirect(c.Query("next"), "/")}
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
