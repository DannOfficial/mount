package handler

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"mountstore/internal/domain"
	"mountstore/internal/middleware"
	"mountstore/internal/repository"
	"mountstore/internal/service"
)

// Endpoint bukti penyelesaian & kredensial aman (admin + pelanggan).
// Semua akses bukti/kredensial melewati pemeriksaan kepemilikan + RBAC dan
// dicatat di audit log (khusus reveal kredensial).

// adminOrderEvidenceUpload: unggah bukti dari panel admin (alternatif bot TG).
func (h *Handler) adminOrderEvidenceUpload(c *gin.Context) {
	admin := middleware.CurrentUser(c)
	order, err := h.repo.FindOrder(c.Param("id"), "")
	if err != nil {
		h.errorPage(c, http.StatusNotFound, "Pesanan tidak ditemukan.")
		return
	}
	file, header, err := c.Request.FormFile("evidence")
	if err != nil {
		h.redirect(c, "/admin/orders/"+order.ID+"?error="+sanitizeURLMessage("pilih berkas bukti (JPG/PNG/WebP, maks 10 MB)"))
		return
	}
	defer file.Close()
	if header.Size > service.EvidenceMaxBytes {
		h.redirect(c, "/admin/orders/"+order.ID+"?error="+sanitizeURLMessage("ukuran berkas melebihi 10 MB"))
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, service.EvidenceMaxBytes+1))
	if err != nil || int64(len(data)) > service.EvidenceMaxBytes {
		h.redirect(c, "/admin/orders/"+order.ID+"?error="+sanitizeURLMessage("gagal membaca berkas (maks 10 MB)"))
		return
	}
	mimeType := header.Header.Get("Content-Type")
	if idx := strings.Index(mimeType, ";"); idx > 0 {
		mimeType = mimeType[:idx]
	}
	caption := strings.TrimSpace(c.PostForm("caption"))
	relative, err := service.SaveEvidenceFile(order.ID, data, mimeType)
	if err != nil {
		h.redirect(c, "/admin/orders/"+order.ID+"?error="+sanitizeURLMessage(err.Error()))
		return
	}
	if _, err := h.commerce.AttachOrderEvidence(order.ID, admin.ID, "admin", relative, "", mimeType, int64(len(data)), caption); err != nil && !errors.Is(err, repository.ErrDuplicateEvidence) {
		h.redirect(c, "/admin/orders/"+order.ID+"?error="+sanitizeURLMessage(err.Error()))
		return
	}
	h.admin.Audit(admin.ID, "order.evidence_upload", "order", order.ID, "Bukti penyelesaian diunggah (panel admin)", middleware.ClientIP(c))
	h.redirect(c, "/admin/orders/"+order.ID+"?success="+sanitizeURLMessage("Bukti penyelesaian tersimpan."))
}

// adminOrderCompleteException: selesaikan joki TANPA bukti — alasan wajib,
// tercatat di timeline + audit log.
func (h *Handler) adminOrderCompleteException(c *gin.Context) {
	h.adminOrderWorkflowAction(c, "order.complete_exception", func(order *domain.Order) (string, error) {
		res, err := h.commerce.CompleteOrderException(order.ID, middleware.CurrentUser(c).ID, c.PostForm("reason"))
		return res.Message, err
	})
}

// adminOrderRevealCredentials: buka kredensial tersegel (RBAC admin + audit).
func (h *Handler) adminOrderRevealCredentials(c *gin.Context) {
	admin := middleware.CurrentUser(c)
	order, err := h.repo.FindOrder(c.Param("id"), "")
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "pesanan tidak ditemukan"})
		return
	}
	credentials, err := h.commerce.RevealOrderCredentials(order.ID, admin.ID, admin.Name, middleware.ClientIP(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if len(credentials) == 0 {
		c.JSON(http.StatusNoContent, gin.H{"credentials": gin.H{}})
		return
	}
	h.admin.Audit(admin.ID, "order.credentials_reveal", "order", order.ID, "Kredensial akun dilihat", middleware.ClientIP(c))
	c.JSON(http.StatusOK, gin.H{"credentials": credentials})
}

// serveEvidenceFile menyajikan berkas bukti setelah pemeriksaan akses.
func (h *Handler) serveEvidenceFile(c *gin.Context, viewerUserID string, isAdmin bool) {
	evidence, err := h.repo.FindOrderEvidence(c.Param("evidenceId"))
	if err != nil {
		h.errorPage(c, http.StatusNotFound, "Bukti tidak ditemukan.")
		return
	}
	order, err := h.repo.FindOrder(evidence.OrderID, "")
	if err != nil {
		h.errorPage(c, http.StatusNotFound, "Pesanan tidak ditemukan.")
		return
	}
	if !isAdmin && order.UserID != viewerUserID {
		h.errorPage(c, http.StatusForbidden, "Bukti ini bukan milik pesananmu.")
		return
	}
	data, mimeType, err := service.ReadEvidenceFile(evidence.FilePath)
	if err != nil {
		h.errorPage(c, http.StatusNotFound, "Berkas bukti tidak tersedia.")
		return
	}
	c.Data(http.StatusOK, mimeType, data)
}

// adminEvidenceFile: admin melihat berkas bukti.
func (h *Handler) adminEvidenceFile(c *gin.Context) {
	h.serveEvidenceFile(c, middleware.CurrentUser(c).ID, true)
}

// customerEvidenceFile: pelanggan (pemilik pesanan) melihat berkas bukti.
func (h *Handler) customerEvidenceFile(c *gin.Context) {
	h.serveEvidenceFile(c, middleware.CurrentUser(c).ID, false)
}
