// Package casaku mengintegrasikan Casaku Payment Gateway (api.casaku.id)
// sebagai sumber invoice QRIS dinamis + E-Wallet otomatis.
//
// Dokumentasi resmi (https://casaku.id/docs):
//   - POST /api/generate/v2/qris  → {paymentMethod:"qris"|"ewallet", qr_id|account_id,
//     amount, packageIds, expiredInMinutes} → data.transactionId, data.qr_string,
//     data.totalAmount
//   - POST /api/generate/check-status {transactionId} → pending|paid|cancel|expired
//   - GET  /api/device/check      → status perangkat listener Android
//   - Webhook: POST JSON {transactionId, amount, status:"paid", paidAt} dengan
//     header X-Casaku-Signature = HMAC-SHA256(body mentah, webhook secret).
//
// Autentikasi memakai header x-license-key yang disimpan di setting admin
// (bukan .env) supaya bisa diganti langsung dari Control Center.
package casaku

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const DefaultBaseURL = "https://api.casaku.id"

// Config konfigurasi gateway yang dibaca dari setting admin.
type Config struct {
	BaseURL          string
	LicenseKey       string
	WebhookSecret    string
	QRID             string
	PackageIDs       []string
	EwalletAccountID string
}

// SettingsStore akses setting (hanya baca) untuk konfigurasi gateway.
type SettingsStore interface {
	String(key, fallback string) string
}

// ConfigFromSettings memuat konfigurasi dari setting admin.
func ConfigFromSettings(s SettingsStore) Config {
	ids := strings.Split(strings.ReplaceAll(s.String("casaku_package_ids", "id.dana"), " ", ""), ",")
	packages := make([]string, 0, len(ids))
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" {
			packages = append(packages, id)
		}
	}
	if len(packages) == 0 {
		packages = []string{"id.dana"}
	}
	return Config{
		BaseURL:          strings.TrimSuffix(strings.TrimSpace(s.String("casaku_base_url", DefaultBaseURL)), "/"),
		LicenseKey:       strings.TrimSpace(s.String("casaku_license_key", "")),
		WebhookSecret:    strings.TrimSpace(s.String("casaku_webhook_secret", "")),
		QRID:             strings.TrimSpace(s.String("casaku_qr_id", "")),
		PackageIDs:       packages,
		EwalletAccountID: strings.TrimSpace(s.String("casaku_ewallet_account_id", "")),
	}
}

// Active melaporkan apakah gateway QRIS siap dipakai (license + qr_id).
func (c Config) Active() bool {
	return c.LicenseKey != "" && c.QRID != ""
}

// EwalletActive melaporkan kesiapan invoice E-Wallet (license + account_id).
func (c Config) EwalletActive() bool {
	return c.LicenseKey != "" && c.EwalletAccountID != ""
}

// Result hasil generate invoice.
type Result struct {
	Reference   string
	QRString    string
	QRImageURL  string
	CheckoutURL string
	Amount      int64
	Total       int64
	ExpiresAt   time.Time
}

type generateResponse struct {
	Status int    `json:"status"`
	Msg    string `json:"message"`
	Data   struct {
		TransactionID string `json:"transactionId"`
		TotalAmount   int64  `json:"totalAmount"`
		Amount        int64  `json:"amount"`
		QRString      string `json:"qr_string"`
		QRImage       string `json:"qr_image"`
		CheckoutURL   string `json:"checkout_url"`
		PaymentURL    string `json:"payment_url"`
		ExpiredAt     string `json:"expiredAt"`
		ExpiresAt     string `json:"expiresAt"`
	} `json:"data"`
}

type statusResponse struct {
	Status int    `json:"status"`
	Msg    string `json:"message"`
	Data   struct {
		TransactionID string `json:"transactionId"`
		Amount        int64  `json:"amount"`
		Status        string `json:"status"`
		PaidAt        string `json:"paidAt"`
	} `json:"data"`
}

// Generate membuat invoice via Casaku v2. method: "qris" atau "ewallet".
func Generate(ctx context.Context, cfg Config, amount int64, method string) (*Result, error) {
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	method = strings.ToLower(strings.TrimSpace(method))
	if method != "ewallet" {
		method = "qris"
	}
	payload := map[string]interface{}{
		"paymentMethod":    method,
		"amount":           amount,
		"packageIds":       cfg.PackageIDs,
		"useUniqueCode":    false,
		"qrType":           "dynamic",
		"useQris":          true,
		"expiredInMinutes": 15,
	}
	if method == "ewallet" {
		if cfg.EwalletAccountID == "" {
			return nil, fmt.Errorf("account_id E-Wallet Casaku belum diisi admin")
		}
		payload["account_id"] = cfg.EwalletAccountID
	} else {
		payload["qr_id"] = cfg.QRID
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.BaseURL+"/api/generate/v2/qris", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("x-license-key", cfg.LicenseKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var parsed generateResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("respons Casaku tidak valid (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode >= 400 || parsed.Data.TransactionID == "" {
		msg := parsed.Msg
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return nil, fmt.Errorf("casaku generate gagal: %s", msg)
	}
	result := &Result{
		Reference: parsed.Data.TransactionID,
		QRString:  parsed.Data.QRString,
		Amount:    parsed.Data.Amount,
		Total:     parsed.Data.TotalAmount,
	}
	if result.Total <= 0 {
		result.Total = amount
	}
	switch {
	case parsed.Data.CheckoutURL != "":
		result.CheckoutURL = parsed.Data.CheckoutURL
	case parsed.Data.PaymentURL != "":
		result.CheckoutURL = parsed.Data.PaymentURL
	}
	if result.QRString == "" && parsed.Data.QRImage != "" {
		result.QRImageURL = parsed.Data.QRImage
	}
	if ts := firstNonEmpty(parsed.Data.ExpiredAt, parsed.Data.ExpiresAt); ts != "" {
		for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05.000Z", "2006-01-02 15:04:05"} {
			if t, err := time.Parse(layout, ts); err == nil {
				result.ExpiresAt = t.UTC()
				break
			}
		}
	}
	return result, nil
}

// Check memeriksa status transaksi; mengembalikan true bila lunas.
func Check(ctx context.Context, cfg Config, reference string) (bool, int64, error) {
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	body, _ := json.Marshal(map[string]string{"transactionId": reference})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.BaseURL+"/api/generate/check-status", bytes.NewReader(body))
	if err != nil {
		return false, 0, err
	}
	req.Header.Set("x-license-key", cfg.LicenseKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false, 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return false, 0, err
	}
	var parsed statusResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return false, 0, fmt.Errorf("respons status Casaku tidak valid")
	}
	switch strings.ToLower(parsed.Data.Status) {
	case "paid":
		return true, parsed.Data.Amount, nil
	default: // pending, cancel, expired, kosong
		return false, parsed.Data.Amount, nil
	}
}

// DeviceOnline memeriksa apakah aplikasi listener Android aktif.
func DeviceOnline(ctx context.Context, cfg Config) (bool, error) {
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.BaseURL+"/api/device/check", nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("x-license-key", cfg.LicenseKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<18))
	if err != nil {
		return false, err
	}
	var parsed struct {
		Status int             `json:"status"`
		Data   json.RawMessage `json:"data"`
		Msg    string          `json:"message"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return false, err
	}
	if resp.StatusCode >= 400 {
		return false, fmt.Errorf("casaku device check: %s", parsed.Msg)
	}
	// Bentuk respons device bisa {data:{online:true}} atau {data:{devices:[...]}}.
	var probe struct {
		Online  bool `json:"online"`
		Devices []struct {
			Online bool `json:"online"`
		} `json:"devices"`
	}
	if err := json.Unmarshal(parsed.Data, &probe); err != nil {
		return parsed.Status == 200, nil
	}
	if len(probe.Devices) > 0 {
		for _, d := range probe.Devices {
			if d.Online {
				return true, nil
			}
		}
		return false, nil
	}
	return probe.Online || parsed.Status == 200, nil
}

// VerifyWebhook memverifikasi header X-Casaku-Signature terhadap body mentah.
func VerifyWebhook(secret string, raw []byte, signature string) bool {
	provided := strings.TrimSpace(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(signature)), "sha256="))
	if provided == "" || secret == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(raw)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(provided), []byte(expected))
}

// WebhookPayload payload webhook lunas dari Casaku.
type WebhookPayload struct {
	TransactionID string `json:"transactionId"`
	Amount        int64  `json:"amount"`
	PackageName   string `json:"packageName"`
	AppName       string `json:"appName"`
	Status        string `json:"status"`
	PaidAt        string `json:"paidAt"`
}

// ParseWebhook mengubah body webhook menjadi payload terstruktur.
func ParseWebhook(raw []byte) (*WebhookPayload, error) {
	var payload WebhookPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("payload webhook casaku tidak valid")
	}
	if payload.TransactionID == "" {
		return nil, fmt.Errorf("transactionId webhook casaku kosong")
	}
	return &payload, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
