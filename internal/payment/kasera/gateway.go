package kasera

import (
	"context"
	"encoding/json"
	"mountstore/internal/payment"
	"strings"
	"time"
)

func (k *Kasera) Create(ctx context.Context, req payment.CreateRequest) (payment.Result, error) {
	result, err := k.CreatePayment(ctx, CreatePaymentRequest{
		Amount: req.Amount, Description: req.Description, ExternalID: req.ExternalID,
		MerchantRef: req.MerchantRef, ReturnURL: req.ReturnURL,
		ExpiresInMinutes:   req.ExpiresInMinutes,
		PaymentMethods: req.PaymentMethods,
		DeliveryDate:       req.DeliveryDate,
		DeliveryTermsShown: req.DeliveryTermsShown,
		Customer:           Customer{Name: req.CustomerName, Email: req.CustomerEmail, Phone: req.CustomerPhone},
	}, req.IdempotencyKey)
	return toGatewayResult(result), err
}
func (k *Kasera) Status(ctx context.Context, id string) (payment.Result, error) {
	result, err := k.GetPayment(ctx, id)
	return toGatewayResult(result), err
}
func toGatewayResult(result PaymentResult) payment.Result {
	instructions := ""
	var official struct {
		Title string   `json:"title"`
		Steps []string `json:"steps"`
	}
	if json.Unmarshal(result.Instructions, &official) == nil {
		parts := make([]string, 0, len(official.Steps)+1)
		if official.Title != "" {
			parts = append(parts, official.Title)
		}
		parts = append(parts, official.Steps...)
		instructions = strings.Join(parts, "\n")
	}
	channel := ParseChannel(result.Payment)
	channelCode := channel.PaymentCode
	if channelCode == "" { channelCode = channel.Code }
	if channelCode == "" { channelCode = channel.Number }
	channelName := channel.DisplayName
	if channelName == "" { channelName = channel.Name }
	if channelName == "" { channelName = channel.Bank }
	checkoutURL := result.CheckoutURL
	if channel.Type == "redirect" && channel.RedirectURL != "" {
		checkoutURL = channel.RedirectURL
	} else if channel.Type == "redirect" && channel.URL != "" {
		checkoutURL = channel.URL
	}
	return payment.Result{
		ID: result.ID, Status: result.Status, Amount: result.Amount, Currency: result.Currency,
		ExternalID: result.ExternalID, MerchantRef: result.MerchantRef, LiveMode: result.LiveMode,
		CheckoutURL: checkoutURL, Instructions: instructions, ExpiresAt: result.ExpiresAt, PaidAt: result.PaidAt,
		MethodCode: result.PaymentMethod, ChannelType: channel.Type, QRString: func() string { if channel.QRString != "" { return channel.QRString }; return channel.QRCode }(),
		ChannelCode: channelCode, ChannelName: channelName, Fee: result.Fee, Net: result.Net,
	}
}
func ParseTime(value string) *time.Time {
	if value == "" {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil
	}
	return &parsed
}

var _ payment.Gateway = (*Kasera)(nil)
var _ payment.MethodCatalog = (*Kasera)(nil)
