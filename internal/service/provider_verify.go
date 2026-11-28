package service

import (
	"errors"
	"time"

	"mountstore/internal/payment/kasera"
)

var (
	ErrWebhookSignature = errors.New("invalid webhook signature")
	ErrWebhookPayload   = errors.New("invalid webhook payload")
)

func verifyKasera(raw []byte, signature, secret string, now time.Time) (kasera.WebhookEvent, error) {
	event, err := kasera.VerifyWebhook(raw, signature, secret, now)
	if err != nil {
		switch {
		case errors.Is(err, kasera.ErrInvalidSignature), errors.Is(err, kasera.ErrTimestampOutside):
			return kasera.WebhookEvent{}, ErrWebhookSignature
		default:
			return kasera.WebhookEvent{}, ErrWebhookPayload
		}
	}
	if event.ID == "" {
		return kasera.WebhookEvent{}, ErrWebhookPayload
	}
	return event, nil
}
