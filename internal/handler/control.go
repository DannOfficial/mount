package handler

import (
        "crypto/hmac"
        "crypto/sha256"
        "encoding/hex"
        "encoding/json"
        "fmt"
        "github.com/gin-gonic/gin"
        "mountstore/internal/middleware"
        "net/http"
        "os"
        "strings"
        "time"
)

type controlRequest struct {
        Action    string `json:"action"`
        Phone     string `json:"phone"`
        ProductID string `json:"product_id"`
}

func (h *Handler) controlToken() string {
        mac := hmac.New(sha256.New, []byte(h.cfg.AppSecret))
        _, _ = mac.Write([]byte("mountctl"))
        return hex.EncodeToString(mac.Sum(nil))
}
func (h *Handler) controlAuthorized(c *gin.Context) bool {
        header := strings.TrimSpace(c.GetHeader("Authorization"))
        if !strings.HasPrefix(header, "Bearer ") {
                return false
        }
        provided := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
        expected := h.controlToken()
        providedBytes := []byte(provided)
        expectedBytes := []byte(expected)
        if len(providedBytes) != len(expectedBytes) {
                return false
        }
        return hmac.Equal(providedBytes, expectedBytes)
}
func (h *Handler) controlStatus(c *gin.Context) {
        if !h.controlAuthorized(c) {
                c.JSON(http.StatusUnauthorized, gin.H{"ok": false, "error": "token tidak valid"})
                return
        }
        payload := gin.H{
                "ok":           true,
                "app_env":      h.cfg.AppEnv,
                "app_url":      h.cfg.AppURL,
                "payment_mode": h.cfg.PaymentMode,
                "gate": gin.H{
                        "active":  h.siteGateActive(),
                        "setting": h.settings.Bool("turnstile_required", false),
                },
                "payment_provider": h.settings.String("payment_provider", "qris"),
                "maintenance":      h.settings.Bool("maintenance_mode", false),
                "time":             time.Now().UTC().Format(time.RFC3339),
        }
        if h.botManager != nil {
                status := h.botManager.RuntimeStatus()
                payload["bot"] = gin.H{
                        "enabled": status.Enabled, "running": status.Running,
                        "started_at": status.StartedAt, "last_action": status.LastAction,
                        "last_error": status.LastError,
                }
        }
        if info, err := os.Stat(h.cfg.DBPath); err == nil {
                payload["database"] = gin.H{"path": h.cfg.DBPath, "size_bytes": info.Size()}
        }
        c.JSON(http.StatusOK, payload)
}
func (h *Handler) controlAction(c *gin.Context) {
        if !h.controlAuthorized(c) {
                c.JSON(http.StatusUnauthorized, gin.H{"ok": false, "error": "token tidak valid"})
                return
        }
        var request controlRequest
        if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.Action) == "" {
                c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": "field action wajib diisi"})
                return
        }
        switch request.Action {
        case "bot.start", "bot.stop", "bot.restart":
                if h.botManager == nil {
                        c.JSON(http.StatusServiceUnavailable, gin.H{"ok": false, "error": "bot manager tidak tersedia"})
                        return
                }
                var err error
                switch request.Action {
                case "bot.start":
                        err = h.botManager.Start()
                case "bot.stop":
                        err = h.botManager.Stop()
                case "bot.restart":
                        err = h.botManager.Restart()
                }
                if err != nil {
                        c.JSON(http.StatusOK, gin.H{"ok": false, "action": request.Action, "error": err.Error()})
                        return
                }
                status := h.botManager.RuntimeStatus()
                c.JSON(http.StatusOK, gin.H{"ok": true, "action": request.Action, "running": status.Running, "last_error": status.LastError})
        case "gate.on", "gate.off":
                value := request.Action == "gate.on"
                if value && (h.settings.TurnstileSiteKey() == "" || h.settings.TurnstileSecretKey() == "") {
                        c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": "Site Key & Secret Key Turnstile belum diisi di Pengaturan Admin (Keamanan) atau environment server"})
                        return
                }
                if err := h.settings.Set("turnstile_required", value); err != nil {
                        c.JSON(http.StatusInternalServerError, gin.H{"ok": false, "error": err.Error()})
                        return
                }
                h.admin.Audit("system", "settings.turnstile_required", "settings", "", fmt.Sprintf("mountctl: %t", value), middleware.ClientIP(c))
                c.JSON(http.StatusOK, gin.H{"ok": true, "action": request.Action, "gate_active": h.siteGateActive()})
        case "maintenance.on", "maintenance.off":
                value := request.Action == "maintenance.on"
                if err := h.settings.Set("maintenance_mode", value); err != nil {
                        c.JSON(http.StatusInternalServerError, gin.H{"ok": false, "error": err.Error()})
                        return
                }
                h.admin.Audit("system", "settings.maintenance_mode", "settings", "", fmt.Sprintf("mountctl: %t", value), middleware.ClientIP(c))
                c.JSON(http.StatusOK, gin.H{"ok": true, "action": request.Action, "maintenance": value})
        case "payment.qris", "payment.local":
                value := "qris"
                if request.Action == "payment.local" {
                        value = "local"
                }
                if err := h.settings.Set("payment_provider", value); err != nil {
                        c.JSON(http.StatusInternalServerError, gin.H{"ok": false, "error": err.Error()})
                        return
                }
                c.JSON(http.StatusOK, gin.H{"ok": true, "action": request.Action, "payment_provider": value})
        case "payout.products":
                products, err := h.commerce.PayoutProducts(c.Request.Context(), "gopay")
                if err != nil {
                        c.JSON(http.StatusBadGateway, gin.H{"ok": false, "action": request.Action, "error": err.Error()})
                        return
                }
                c.JSON(http.StatusOK, gin.H{"ok": true, "action": request.Action, "products": products})
        case "payout.list":
                payouts, err := h.commerce.ListPayouts(25)
                if err != nil {
                        c.JSON(http.StatusInternalServerError, gin.H{"ok": false, "action": request.Action, "error": err.Error()})
                        return
                }
                c.JSON(http.StatusOK, gin.H{"ok": true, "action": request.Action, "payouts": payouts})
        case "payout.create":
                admin := h.repo.FirstAdmin()
                if admin == nil {
                        c.JSON(http.StatusServiceUnavailable, gin.H{"ok": false, "action": request.Action, "error": "admin utama tidak ditemukan"})
                        return
                }
                payout, err := h.commerce.WithdrawToGoPay(c.Request.Context(), admin, request.Phone, request.ProductID)
                if err != nil {
                        c.JSON(http.StatusBadRequest, gin.H{"ok": false, "action": request.Action, "error": err.Error()})
                        return
                }
                c.JSON(http.StatusOK, gin.H{"ok": true, "action": request.Action, "payout": payout})
        default:
                c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": "aksi tidak dikenal: " + request.Action})
        }
}
func (h *Handler) controlWebhook(c *gin.Context) {
        if !h.controlAuthorized(c) {
                c.JSON(http.StatusUnauthorized, gin.H{"ok": false, "error": "token tidak valid"})
                return
        }
        raw, err := c.GetRawData()
        if err != nil {
                c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": "payload tidak valid"})
                return
        }
        event := gin.H{}
        if json.Unmarshal(raw, &event) == nil {
                c.JSON(http.StatusOK, gin.H{"ok": true, "echo": event})
                return
        }
        c.JSON(http.StatusOK, gin.H{"ok": true, "bytes": len(raw)})
}
