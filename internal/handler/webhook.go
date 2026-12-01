package handler

import (
        "errors"
        "github.com/gin-gonic/gin"
        "io"
        "mountstore/internal/repository"
        "mountstore/internal/service"
        "net/http"
)

func (h *Handler) qrisWebhook(c *gin.Context) {
        raw, ok := readWebhookBody(c)
        if !ok {
                c.JSON(http.StatusBadRequest, gin.H{"error": "payload tidak valid"})
                return
        }
        if err := h.commerce.HandleQRISWebhook(c.Request.Context(), raw, c.GetHeader("X-QRIS-Signature")); err != nil {
                c.JSON(webhookErrorStatus(err), gin.H{"error": "webhook tidak dapat diproses"})
                return
        }
        c.JSON(http.StatusOK, gin.H{"received": true})
}
func (h *Handler) casakuWebhook(c *gin.Context) {
        raw, ok := readWebhookBody(c)
        if !ok {
                c.JSON(http.StatusBadRequest, gin.H{"error": "payload tidak valid"})
                return
        }
        if err := h.commerce.HandleCasakuWebhook(c.Request.Context(), raw, c.GetHeader("X-Casaku-Signature")); err != nil {
                c.JSON(webhookErrorStatus(err), gin.H{"error": "webhook tidak dapat diproses"})
                return
        }
        c.JSON(http.StatusOK, gin.H{"received": true})
}
func (h *Handler) dongtubeWebhook(c *gin.Context) {
        raw, ok := readWebhookBody(c)
        if !ok {
                c.JSON(http.StatusBadRequest, gin.H{"error": "payload tidak valid"})
                return
        }
        if err := h.commerce.HandleDongtubeWebhook(c.Request.Context(), raw, c.GetHeader("X-Signature")); err != nil {
                c.JSON(webhookErrorStatus(err), gin.H{"error": "webhook tidak dapat diproses"})
                return
        }
        c.JSON(http.StatusOK, gin.H{"received": true})
}
func (h *Handler) digiflazzWebhook(c *gin.Context) {
        raw, ok := readWebhookBody(c)
        if !ok {
                c.JSON(http.StatusBadRequest, gin.H{"error": "payload tidak valid"})
                return
        }
        if err := h.commerce.HandleDigiflazzWebhook(raw, c.GetHeader("X-Hub-Signature")); err != nil {
                c.JSON(webhookErrorStatus(err), gin.H{"error": "webhook tidak dapat diproses"})
                return
        }
        c.JSON(http.StatusOK, gin.H{"received": true})
}
func readWebhookBody(c *gin.Context) ([]byte, bool) {
        raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 1024*1024+1))
        return raw, err == nil && len(raw) <= 1024*1024
}
func webhookErrorStatus(err error) int {
        switch {
        case errors.Is(err, service.ErrWebhookSignature):
                return http.StatusUnauthorized
        case errors.Is(err, service.ErrWebhookPayload):
                return http.StatusBadRequest
        case errors.Is(err, repository.ErrWebhookConflict), errors.Is(err, repository.ErrPaymentCorrelation):
                return http.StatusConflict
        case errors.Is(err, repository.ErrPaymentNotFound):
                return http.StatusNotFound
        default:
                return http.StatusServiceUnavailable
        }
}
