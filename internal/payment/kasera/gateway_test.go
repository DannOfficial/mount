package kasera

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"mountstore/internal/payment"
)

func TestCreateForwardsSelectedPaymentMethod(t *testing.T) {
	var received CreatePaymentRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/transactions" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"payreq_test","status":"pending","amount":10000,"currency":"IDR","external_id":"order-1","merchant_ref":"INV-1","livemode":true,"payment_method":"qris","payment":{"type":"qr","qr_string":"000201"},"checkout_url":"https://pay.kasera.id/p/test"}`))
	}))
	defer server.Close()

	gateway := New("test-key", server.URL, server.Client())
	live := true
	result, err := gateway.Create(context.Background(), payment.CreateRequest{
		Amount: 10000, ExternalID: "order-1", MerchantRef: "INV-1",
		PaymentMethods: []string{"qris"}, IdempotencyKey: "order-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(received.PaymentMethods) != 1 || received.PaymentMethods[0] != "qris" {
		t.Fatalf("payment_methods not forwarded: %#v", received.PaymentMethods)
	}
	if result.QRString != "000201" || result.ChannelType != "qr" {
		t.Fatalf("unexpected QR result: %#v", result)
	}
	_ = live
}

func TestListMethodsMapsKaseraCatalog(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/payment_methods" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"code":"qris","display_name":"QRIS","type":"qr","min_amount":1000,"max_amount":10000000},{"code":"va_bri","display_name":"BRI Virtual Account","type":"payment_code","min_amount":10000,"max_amount":50000000}]}`))
	}))
	defer server.Close()

	gateway := New("test-key", server.URL, server.Client())
	methods, err := gateway.ListMethods(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(methods) != 2 || methods[0].Code != "qris" || methods[1].Code != "va_bri" || methods[0].MinAmount != 1000 || methods[1].MaxAmount != 50000000 {
		t.Fatalf("unexpected method catalog: %#v", methods)
	}
}


func TestCreateUsesQRCodeWhenQRStringIsAbsent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"payreq_qr_code","status":"pending","amount":10000,"currency":"IDR","external_id":"order-2","merchant_ref":"INV-2","livemode":true,"payment_method":"qris","payment":{"type":"qr","qr_code":"000201010212"},"checkout_url":"https://pay.kasera.id/p/test"}`))
	}))
	defer server.Close()
	gateway := New("test-key", server.URL, server.Client())
	result, err := gateway.Create(context.Background(), payment.CreateRequest{
		Amount: 10000, ExternalID: "order-2", MerchantRef: "INV-2",
		PaymentMethods: []string{"qris"}, IdempotencyKey: "order-2",
	})
	if err != nil { t.Fatal(err) }
	if result.QRString != "000201010212" || result.ChannelType != "qr" {
		t.Fatalf("qr_code was not mapped: %#v", result)
	}
}

func TestListMethodsSupportsPaymentMethodsEnvelopeAndNameField(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"payment_methods":[{"code":"dana","name":"DANA","type":"ewallet"},{"code":"gopay","name":"GoPay","type":"ewallet"}]}`))
	}))
	defer server.Close()
	gateway := New("test-key", server.URL, server.Client())
	methods, err := gateway.ListMethods(context.Background())
	if err != nil { t.Fatal(err) }
	if len(methods) != 2 || methods[0].Name != "DANA" || methods[1].Code != "gopay" {
		t.Fatalf("alternate catalog envelope was not mapped: %#v", methods)
	}
}


func TestCreateMapsVirtualAccountPaymentCodeAndDisplayName(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"payreq_va","status":"pending","amount":25000,"currency":"IDR","external_id":"order-va","merchant_ref":"INV-VA","livemode":true,"payment_method":"va_bri","payment":{"type":"payment_code","payment_code":"8808123456789012","display_name":"BRI Virtual Account"},"checkout_url":"https://pay.kasera.id/p/va"}`))
	}))
	defer server.Close()
	gateway := New("test-key", server.URL, server.Client())
	result, err := gateway.Create(context.Background(), payment.CreateRequest{
		Amount: 25000, ExternalID: "order-va", MerchantRef: "INV-VA",
		PaymentMethods: []string{"va_bri"}, IdempotencyKey: "order-va",
	})
	if err != nil { t.Fatal(err) }
	if result.ChannelType != "payment_code" || result.ChannelCode != "8808123456789012" || result.ChannelName != "BRI Virtual Account" {
		t.Fatalf("Virtual Account payload was not mapped: %#v", result)
	}
}

func TestCreateMapsRedirectPaymentURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"payreq_redirect","status":"pending","amount":25000,"currency":"IDR","external_id":"order-redirect","merchant_ref":"INV-REDIRECT","livemode":true,"payment_method":"dana","payment":{"type":"redirect","redirect_url":"https://wallet.example/pay","display_name":"DANA"},"checkout_url":"https://pay.kasera.id/p/redirect"}`))
	}))
	defer server.Close()
	gateway := New("test-key", server.URL, server.Client())
	result, err := gateway.Create(context.Background(), payment.CreateRequest{
		Amount: 25000, ExternalID: "order-redirect", MerchantRef: "INV-REDIRECT",
		PaymentMethods: []string{"dana"}, IdempotencyKey: "order-redirect",
	})
	if err != nil { t.Fatal(err) }
	if result.ChannelType != "redirect" || result.ChannelName != "DANA" || result.CheckoutURL != "https://wallet.example/pay" {
		t.Fatalf("redirect payload was not mapped: %#v", result)
	}
}
