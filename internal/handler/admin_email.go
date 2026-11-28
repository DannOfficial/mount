package handler

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"mountstore/internal/domain"
	"mountstore/internal/email"
	"mountstore/internal/middleware"
	"mountstore/internal/repository"
)

func (h *Handler) adminEmailTemplates(c *gin.Context) {
	templates, err := h.emails.ListTemplates()
	if err != nil {
		h.errorPage(c, http.StatusInternalServerError, "Template email tidak dapat dimuat.")
		return
	}
	h.render(c, "admin/email_templates.html", pageData{
		"Title": "Template Email", "PageClass": "admin-page", "Templates": templates,
		"Error": c.Query("error"), "Success": c.Query("success"),
	})
}

func (h *Handler) renderEmailTemplateForm(c *gin.Context, emailTemplate *domain.EmailTemplate, data pageData) {
	data["Title"] = "Edit Template Email"
	data["PageClass"] = "admin-page"
	data["Template"] = emailTemplate
	h.render(c, "admin/email_template_form.html", data)
}

func (h *Handler) adminEmailTemplateForm(c *gin.Context) {
	emailTemplate, err := h.emails.FindTemplate(c.Param("code"))
	if err != nil {
		h.redirect(c, "/admin/email-templates?error="+url.QueryEscape("Template email tidak ditemukan"))
		return
	}
	h.renderEmailTemplateForm(c, emailTemplate, pageData{"Error": c.Query("error"), "Success": c.Query("success")})
}

func (h *Handler) adminEmailTemplatePreview(c *gin.Context) {
	code := c.Param("code")
	subject := c.PostForm("subject")
	body := c.PostForm("body")
	renderedSubject, renderedBody, err := h.emails.RenderDraft(code, subject, body, email.TemplatePreviewData(code))
	if err != nil {
		emailTemplate, findErr := h.emails.FindTemplate(code)
		if findErr != nil {
			h.redirect(c, "/admin/email-templates?error="+url.QueryEscape("Template email tidak ditemukan"))
			return
		}
		h.renderEmailTemplateForm(c, emailTemplate, pageData{
			"HasDraft": true, "DraftSubject": subject, "DraftBody": body, "Error": err.Error(),
		})
		return
	}
	emailTemplate, err := h.emails.FindTemplate(code)
	if err != nil {
		h.redirect(c, "/admin/email-templates?error="+url.QueryEscape("Template email tidak ditemukan"))
		return
	}
	h.renderEmailTemplateForm(c, emailTemplate, pageData{
		"HasDraft": true, "DraftSubject": subject, "DraftBody": body,
		"PreviewSubject": renderedSubject, "PreviewBody": renderedBody,
	})
}

func (h *Handler) adminEmailTemplateSave(c *gin.Context) {
	if c.PostForm("action") == "preview" {
		h.adminEmailTemplatePreview(c)
		return
	}
	code := c.Param("code")
	subject := c.PostForm("subject")
	body := c.PostForm("body")
	emailTemplate, err := h.emails.SaveTemplate(code, subject, body)
	if err != nil {
		if existing, findErr := h.emails.FindTemplate(code); findErr == nil {
			h.renderEmailTemplateForm(c, existing, pageData{
				"HasDraft": true, "DraftSubject": subject, "DraftBody": body, "Error": err.Error(),
			})
			return
		}
		h.redirect(c, "/admin/email-templates?error="+url.QueryEscape("Template email tidak ditemukan"))
		return
	}
	user := middleware.CurrentUser(c)
	h.admin.Audit(user.ID, "email_template.update", "email_templates", emailTemplate.Code, "", middleware.ClientIP(c))
	h.redirect(c, "/admin/email-templates/"+url.PathEscape(code)+"?success=Template+email+berhasil+disimpan")
}

func (h *Handler) adminEmailDeliveries(c *gin.Context) {
	page := pageNumber(c.Query("page"), 1)
	status := strings.TrimSpace(c.Query("status"))
	switch status {
	case "", "queued", "smtp_accepted", "failed":
	default:
		status = ""
	}
	search := strings.TrimSpace(c.Query("q"))
	if runes := []rune(search); len(runes) > 190 {
		search = string(runes[:190])
	}
	filter := repository.EmailDeliveryFilter{Search: search, Status: status, TemplateCode: strings.TrimSpace(c.Query("template"))}
	logs, total, err := h.repo.ListEmailDeliveryLogs(filter, 50, (page-1)*50)
	if err != nil {
		h.errorPage(c, http.StatusInternalServerError, "Log pengiriman email tidak dapat dimuat.")
		return
	}
	templates, _ := h.emails.ListTemplates()
	data := pageData{
		"Title": "Log Pengiriman Email", "PageClass": "admin-page", "Deliveries": logs,
		"Templates": templates, "Total": total, "Page": page, "Search": search,
		"Status": status, "TemplateCode": filter.TemplateCode,
	}
	h.render(c, "admin/email_deliveries.html", paginate(c, data, page, total, 50))
}

func (h *Handler) adminEmailDeliveryRetry(c *gin.Context) {
	if err := h.repo.RetryEmailDelivery(c.Param("id")); err != nil {
		message := "Pengiriman gagal tidak dapat diulang"
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			message = err.Error()
		}
		h.redirect(c, "/admin/email-deliveries?error="+url.QueryEscape(message))
		return
	}
	user := middleware.CurrentUser(c)
	h.admin.Audit(user.ID, "email_delivery.retry", "email_delivery_logs", c.Param("id"), "", middleware.ClientIP(c))
	h.redirect(c, "/admin/email-deliveries?success=Pengiriman+dimasukkan+kembali+ke+antrean")
}
