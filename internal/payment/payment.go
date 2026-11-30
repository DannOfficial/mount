package payment

import "context"

type Gateway interface {
	Configured() bool
	Create(ctx context.Context, req CreateRequest) (Result, error)
	Status(ctx context.Context, id string) (Result, error)
	Probe(ctx context.Context) ProbeResult
}
type ProbeResult struct {
	OK     bool
	Detail string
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
	PaymentMethods     []string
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
	MethodCode   string
	ChannelType  string
	QRString     string
	ChannelCode  string
	ChannelName  string
	Fee          int64
	Net          int64
}

type MethodInfo struct {
	Code string
	Name string
	Type string
	MinAmount int64
	MaxAmount int64
}

type MethodCatalog interface {
	ListMethods(ctx context.Context) ([]MethodInfo, error)
}
