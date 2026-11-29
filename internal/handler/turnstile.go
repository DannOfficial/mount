package handler

import "github.com/gin-gonic/gin"

func (h *Handler) siteChallenge(c *gin.Context) {
	if !h.settings.Bool("turnstile_required", false) {
		c.JSON(200, gin.H{"ok": true, "message": "Verifikasi tidak diwajibkan."})
		return
	}
	if err := h.verifyTurnstile(c, c.PostForm("cf-turnstile-response"), "homepage"); err != nil {
		c.JSON(400, gin.H{"ok": false, "error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"ok": true, "message": "Verifikasi keamanan berhasil."})
}
