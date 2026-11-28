package payment

import "context"

type Gateway interface {
	Configured() bool
	Create(ctx context.Context, req CreateRequest) (Result, error)
	Status(ctx context.Context, id string) (Result, error)
}

type CreateRequest struct {
	Amount             int64
	Description        string
	ExternalID         string
	MerchantRef        string
	CustomerName       string
	CustomerEmail      string
	CustomerPhone      string
	ReturnURL          string
	ExpiresInMinutes   int
	DeliveryDate       string
	DeliveryTermsShown bool
	IdempotencyKey     string
}

type Result struct {
	ID           string
	Status       string
	Amount       int64
	Currency     string
	ExternalID   string
	MerchantRef  string
	LiveMode     *bool
	CheckoutURL  string
	Instructions string
	ExpiresAt    string
	PaidAt       string
}
