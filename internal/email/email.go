package email

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"mountstore/internal/config"
	"mountstore/internal/domain"
	"mountstore/internal/repository"
)

type Sender interface {
	Send(ctx context.Context, to, subject, body string) error
}

type Service struct {
	repo   *repository.Repository
	sender Sender
}

func NewService(repo *repository.Repository, sender Sender) *Service {
	return &Service{repo: repo, sender: sender}
}

func (s *Service) Configured() bool {
	return s.sender != nil
}

func validateRecipient(to string) error {
	if to == "" || strings.ContainsAny(to, "\r\n") {
		return fmt.Errorf("alamat email tidak valid")
	}
	parsed, err := mail.ParseAddress(to)
	if err != nil || parsed.Address != to {
		return fmt.Errorf("alamat email tidak valid")
	}
	return nil
}

func (s *Service) queueMessage(deliveryID, templateCode, to, subject, body, dedupeKey string, availableAt time.Time) error {
	if err := validateRecipient(to); err != nil {
		return err
	}
	if strings.ContainsAny(subject, "\r\n") {
		return fmt.Errorf("subject email tidak valid")
	}
	if dedupeKey == "" {
		dedupeKey = "email:" + uuid.NewString()
	}
	if len(dedupeKey) > 120 {
		return fmt.Errorf("dedupe key email terlalu panjang")
	}
	now := time.Now().UTC()
	jobID := uuid.NewString()
	logID := uuid.NewString()
	payload, _ := json.Marshal(map[string]string{
		"email_log_id": logID, "delivery_id": deliveryID,
		"to": to, "subject": subject, "body": body,
	})
	job := &domain.BackgroundJob{
		ID: jobID, Type: "email.send", Payload: string(payload), DedupeKey: dedupeKey,
		Status: "pending", MaxAttempts: 3, AvailableAt: availableAt, CreatedAt: now, UpdatedAt: now,
	}
	deliveryLog := &domain.EmailDeliveryLog{
		ID: logID, JobID: jobID, TemplateCode: templateCode, Recipient: to,
		Status: "queued", CreatedAt: now, UpdatedAt: now,
	}
	return s.repo.EnqueueEmailDelivery(deliveryLog, job)
}

func (s *Service) QueueTemplate(code, to string, data map[string]string, dedupeKey string) error {
	subject, body, err := s.RenderTemplate(code, data)
	if err != nil {
		return err
	}
	return s.queueMessage("", code, to, subject, body, dedupeKey, time.Now().UTC())
}

func (s *Service) QueueBroadcastTemplate(deliveryID, to string, data map[string]string, availableAt time.Time) error {
	if deliveryID == "" {
		return fmt.Errorf("delivery ID broadcast wajib diisi")
	}
	subject, body, err := s.RenderTemplate("broadcast.default", data)
	if err != nil {
		return err
	}
	return s.queueMessage(deliveryID, "broadcast.default", to, subject, body, "broadcast-delivery:"+deliveryID, availableAt)
}

func (s *Service) redactError(err error) string {
	message := err.Error()
	if sender, ok := s.sender.(*SMTPSender); ok {
		if sender.password != "" {
			message = strings.ReplaceAll(message, sender.password, "[redacted]")
		}
		if sender.username != "" {
			message = strings.ReplaceAll(message, sender.username, "[redacted]")
		}
	}
	runes := []rune(message)
	if len(runes) > 500 {
		message = string(runes[:500])
	}
	return message
}

func (s *Service) RecordResult(jobID string, attempts int, jobErr error) {
	status := "smtp_accepted"
	lastError := ""
	var acceptedAt *time.Time
	if jobErr != nil {
		status = "failed"
		lastError = s.redactError(jobErr)
	} else {
		now := time.Now().UTC()
		acceptedAt = &now
	}
	if err := s.repo.UpdateEmailDeliveryResult(jobID, attempts, status, lastError, acceptedAt); err != nil {
		log.Printf("email delivery log %s: %v", jobID, err)
	}
}

func (s *Service) Deliver(ctx context.Context, payload string) error {
	var message struct {
		EmailLogID string `json:"email_log_id"`
		DeliveryID string `json:"delivery_id"`
		To         string `json:"to"`
		Subject    string `json:"subject"`
		Body       string `json:"body"`
	}
	if err := json.Unmarshal([]byte(payload), &message); err != nil {
		return err
	}
	if err := validateRecipient(message.To); err != nil {
		return err
	}
	if s.sender == nil {
		err := fmt.Errorf("SMTP belum dikonfigurasi")
		if message.DeliveryID != "" {
			_ = s.repo.MarkBroadcastDelivery(message.DeliveryID, "failed", err)
		}
		return err
	}
	err := s.sender.Send(ctx, message.To, message.Subject, message.Body)
	if err != nil {
		err = errors.New(s.redactError(err))
	}
	if message.DeliveryID != "" {
		status := "delivered"
		if err != nil {
			status = "failed"
		}
		_ = s.repo.MarkBroadcastDelivery(message.DeliveryID, status, err)
	}
	return err
}

type SMTPSender struct {
	host      string
	port      int
	username  string
	password  string
	fromEmail string
	fromName  string
}

func NewSMTPSender(cfg *config.Config) *SMTPSender {
	return &SMTPSender{host: cfg.SMTPHost, port: cfg.SMTPPort, username: cfg.SMTPUsername, password: cfg.SMTPPassword, fromEmail: cfg.SMTPFromEmail, fromName: cfg.SMTPFromName}
}

func (s *SMTPSender) Send(ctx context.Context, to, subject, body string) error {
	if s.username == "" || s.password == "" || s.fromEmail == "" {
		return fmt.Errorf("SMTP belum dikonfigurasi")
	}
	if strings.ContainsAny(to, "\r\n") || strings.ContainsAny(subject, "\r\n") || strings.ContainsAny(s.fromName, "\r\n") || strings.ContainsAny(s.fromEmail, "\r\n") {
		return fmt.Errorf("header email tidak valid")
	}
	address := s.host + ":" + strconv.Itoa(s.port)
	headers := make(map[string]string)
	headers["From"] = s.fromName + " <" + s.fromEmail + ">"
	headers["To"] = to
	headers["Subject"] = subject
	headers["MIME-Version"] = "1.0"
	headers["Content-Type"] = "text/html; charset=UTF-8"
	var message strings.Builder
	for key, value := range headers {
		message.WriteString(key + ": " + value + "\r\n")
	}
	message.WriteString("\r\n" + body + "\r\n")
	auth := smtp.PlainAuth("", s.username, s.password, s.host)
	tlsConfig := &tls.Config{ServerName: s.host, MinVersion: tls.VersionTLS12}
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	client, err := smtp.NewClient(conn, s.host)
	if err != nil {
		return err
	}
	defer client.Close()
	if err := client.StartTLS(tlsConfig); err != nil {
		return err
	}
	if err := client.Auth(auth); err != nil {
		return err
	}
	if err := client.Mail(s.fromEmail); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write([]byte(message.String())); err != nil {
		_ = writer.Close()
		return err
	}
	return writer.Close()
}
