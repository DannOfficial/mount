package service

import (
	"errors"
)

var (
	ErrWebhookSignature = errors.New("invalid webhook signature")
	ErrWebhookPayload   = errors.New("invalid webhook payload")
)
