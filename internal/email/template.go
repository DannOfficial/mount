package email

import (
	"encoding/json"
	"fmt"
	htmltemplate "html/template"
	"strings"
	texttemplate "text/template"
	"time"

	"mountstore/internal/domain"
)

func (s *Service) ListTemplates() ([]domain.EmailTemplate, error) {
	return s.repo.ListEmailTemplates()
}

func (s *Service) FindTemplate(code string) (*domain.EmailTemplate, error) {
	return s.repo.FindEmailTemplate(code)
}

func templateVariables(template domain.EmailTemplate) ([]string, error) {
	var variables []string
	if err := json.Unmarshal([]byte(template.Variables), &variables); err != nil || variables == nil {
		return nil, fmt.Errorf("variabel template tidak valid")
	}
	return variables, nil
}

func filterTemplateData(template domain.EmailTemplate, data map[string]string) (map[string]string, error) {
	variables, err := templateVariables(template)
	if err != nil {
		return nil, err
	}
	filtered := make(map[string]string, len(variables))
	for _, variable := range variables {
		value, exists := data[variable]
		if !exists {
			return nil, fmt.Errorf("variabel template tidak disediakan: %s", variable)
		}
		filtered[variable] = value
	}
	return filtered, nil
}

func renderEmailSubject(code, source string, data map[string]string) (string, error) {
	parsed, err := texttemplate.New(code).Option("missingkey=error").Parse(source)
	if err != nil {
		return "", fmt.Errorf("sintaks subject template: %w", err)
	}
	var output strings.Builder
	if err := parsed.Execute(&output, data); err != nil {
		return "", fmt.Errorf("render subject template: %w", err)
	}
	subject := strings.TrimSpace(output.String())
	if subject == "" || len([]rune(subject)) > 300 || strings.ContainsAny(subject, "\r\n") {
		return "", fmt.Errorf("subject template tidak valid")
	}
	return subject, nil
}

func renderEmailBody(code, source string, data map[string]string) (string, error) {
	parsed, err := htmltemplate.New(code).Option("missingkey=error").Parse(source)
	if err != nil {
		return "", fmt.Errorf("sintaks body template: %w", err)
	}
	var output strings.Builder
	if err := parsed.Execute(&output, data); err != nil {
		return "", fmt.Errorf("render body template: %w", err)
	}
	if strings.TrimSpace(output.String()) == "" || output.Len() > 100000 {
		return "", fmt.Errorf("body template tidak valid atau terlalu besar")
	}
	return output.String(), nil
}

func renderTemplateDraft(template domain.EmailTemplate, subject, body string, data map[string]string) (string, string, error) {
	filtered, err := filterTemplateData(template, data)
	if err != nil {
		return "", "", err
	}
	renderedSubject, err := renderEmailSubject(template.Code, subject, filtered)
	if err != nil {
		return "", "", err
	}
	renderedBody, err := renderEmailBody(template.Code, body, filtered)
	if err != nil {
		return "", "", err
	}
	return renderedSubject, renderedBody, nil
}

func (s *Service) RenderTemplate(code string, data map[string]string) (string, string, error) {
	template, err := s.repo.FindEmailTemplate(code)
	if err != nil {
		return "", "", err
	}
	return renderTemplateDraft(*template, template.Subject, template.Body, data)
}

func (s *Service) RenderDraft(code, subject, body string, data map[string]string) (string, string, error) {
	template, err := s.repo.FindEmailTemplate(code)
	if err != nil {
		return "", "", err
	}
	return renderTemplateDraft(*template, subject, body, data)
}

func TemplatePreviewData(code string) map[string]string {
	data := map[string]string{
		"name": "Pelanggan Preview", "url": "https://mount.test/dashboard",
		"title": "Judul Broadcast Preview", "message": "Contoh pesan broadcast untuk preview.\nBaris kedua tetap aman dan otomatis di-escape.",
		"unsubscribe_url": "https://mount.test/unsubscribe?token=preview-only",
	}
	switch code {
	case "auth.verify_email":
		data["url"] = "https://mount.test/verify-email?token=preview-only"
	case "auth.password_reset":
		data["url"] = "https://mount.test/reset-password?token=preview-only"
	case "broadcast.default":
		data["unsubscribe_url"] = ""
	}
	return data
}

func (s *Service) SaveTemplate(code, subject, body string) (*domain.EmailTemplate, error) {
	template, err := s.repo.FindEmailTemplate(code)
	if err != nil {
		return nil, err
	}
	subject = strings.TrimSpace(subject)
	if subject == "" || len([]rune(subject)) > 300 || strings.ContainsAny(subject, "\r\n") {
		return nil, fmt.Errorf("subject harus 1-300 karakter tanpa newline")
	}
	if strings.TrimSpace(body) == "" || len([]rune(body)) > 100000 {
		return nil, fmt.Errorf("body harus 1-100000 karakter")
	}
	if _, _, err := s.RenderDraft(code, subject, body, TemplatePreviewData(code)); err != nil {
		return nil, err
	}
	template.Subject = subject
	template.Body = body
	template.UpdatedAt = time.Now().UTC()
	if err := s.repo.SaveEmailTemplate(template); err != nil {
		return nil, err
	}
	return template, nil
}
