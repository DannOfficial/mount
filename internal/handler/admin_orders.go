package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"mountstore/internal/domain"
	"mountstore/internal/middleware"
)

// Aksi admin pada pesanan (alur manual). Semua aksi:
//  - hanya untuk admin (route dilindungi middleware Admin),
//  - memeriksa CSRF,
//  - divalidasi ulang di server (state machine repository),
//  - tercatat di audit log + timeline order_events,
//  - verifikasi pembayaran SELALU terpisah (confirm-payment sendiri).

func (h *Handler) adminOrderApprove(c *gin.Context) {
	h.adminOrderWorkflowAction(c, "order.approve", func(order *domain.Order) (string, error) {
		res, err := h.commerce.ApproveOrder(order.ID, middleware.CurrentUser(c).ID)
		return res.Message, err
	})
}

func (h *Handler) adminOrderReject(c *gin.Context) {
	h.adminOrderWorkflowAction(c, "order.reject", func(order *domain.Order) (string, error) {
		res, err := h.commerce.RejectOrder(order.ID, middleware.CurrentUser(c).ID, c.PostForm("reason"))
		return res.Message, err
	})
}

func (h *Handler) adminOrderStart(c *gin.Context) {
	h.adminOrderWorkflowAction(c, "order.start", func(order *domain.Order) (string, error) {
		res, err := h.commerce.StartOrderProcessing(order.ID, middleware.CurrentUser(c).ID)
		return res.Message, err
	})
}

func (h *Handler) adminOrderCompleteAction(c *gin.Context) {
	h.adminOrderWorkflowAction(c, "order.complete", func(order *domain.Order) (string, error) {
		res, err := h.commerce.CompleteOrder(order.ID, middleware.CurrentUser(c).ID, c.PostForm("delivery_info"))
		return res.Message, err
	})
}

func (h *Handler) adminOrderCancel(c *gin.Context) {
	h.adminOrderWorkflowAction(c, "order.cancel", func(order *domain.Order) (string, error) {
		res, err := h.commerce.CancelOrder(order.ID, middleware.CurrentUser(c).ID, c.PostForm("reason"))
		return res.Message, err
	})
}

func (h *Handler) adminOrderNote(c *gin.Context) {
	h.adminOrderWorkflowAction(c, "order.note", func(order *domain.Order) (string, error) {
		note := strings.TrimSpace(c.PostForm("note"))
		if note == "" {
			return "", errOrderNoteRequired
		}
		if len(note) > 2000 {
			note = note[:2000]
		}
		if err := h.commerce.SaveOrderNote(order.ID, middleware.CurrentUser(c).ID, note); err != nil {
			return "", err
		}
		return "Catatan internal disimpan.", nil
	})
}

func (h *Handler) adminOrderDelivery(c *gin.Context) {
	h.adminOrderWorkflowAction(c, "order.delivery", func(order *domain.Order) (string, error) {
		info := strings.TrimSpace(c.PostForm("delivery_info"))
		if info == "" {
			return "", errDeliveryInfoRequired
		}
		if len(info) > 2000 {
			info = info[:2000]
		}
		if err := h.commerce.SaveDeliveryInfo(order.ID, middleware.CurrentUser(c).ID, info); err != nil {
			return "", err
		}
		return "Info pengiriman disimpan.", nil
	})
}

func (h *Handler) adminOrderRefundReview(c *gin.Context) {
	h.adminOrderWorkflowAction(c, "order.refund_review", func(order *domain.Order) (string, error) {
		if err := h.commerce.RefundReview(order.ID, middleware.CurrentUser(c).ID); err != nil {
			return "", err
		}
		return "Tinjauan pengembalian dana dicatat.", nil
	})
}

var errOrderNoteRequired = &workflowError{"catatan tidak boleh kosong"}
var errDeliveryInfoRequired = &workflowError{"info pengiriman tidak boleh kosong"}

type workflowError struct{ msg string }

func (e *workflowError) Error() string { return e.msg }

// adminOrderWorkflowAction membungkus aksi admin: muat pesanan, jalankan
// aksi (dengan validasi server-side), audit, lalu kembali ke detail pesanan.
func (h *Handler) adminOrderWorkflowAction(c *gin.Context, auditAction string, action func(order *domain.Order) (string, error)) {
	admin := middleware.CurrentUser(c)
	order, err := h.repo.FindOrder(c.Param("id"), "")
	if err != nil {
		h.errorPage(c, http.StatusNotFound, "Pesanan tidak ditemukan.")
		return
	}
	message, err := action(order)
	if err != nil {
		h.redirect(c, "/admin/orders/"+order.ID+"?error="+sanitizeURLMessage(err.Error()))
		return
	}
	h.admin.Audit(admin.ID, auditAction, "order", order.ID, message, middleware.ClientIP(c))
	h.redirect(c, "/admin/orders/"+order.ID+"?success="+sanitizeURLMessage(message))
}
