// Package dongtube mengintegrasikan Dongtube Payment (dongtube.us.ci)
// sebagai sumber invoice QRIS otomatis + kanal pencairan saldo.
//
// Dokumentasi resmi (https://dongtube.us.ci/docs):
//   - GET  /api/v1/balance                      → {balance}
//   - GET  /api/v1/invoice?amount={amount}      → {invoice_id, amount, fee, total,
//     qris_image (path relatif), expired_at} — batas 30 invoice/menit
//   - GET  /api/v1/invoice/status?invoice_id=   → {status: pending|paid|expired}
//   - Webhook: POST JSON {event:"invoice.paid", invoice_id, amount, fee, total,
//     status:"paid", paid_at} dengan header X-Signature: sha256=HMAC-SHA256(body
//     mentah, API Key).
//   - Pencairan: GET /api/v1/topup/methods (DANA/GOPAY/OVO/LINKAJA/SHOPEEPAY +
//     kode bank), GET /api/v1/topup/inquiry, POST /api/v1/topup.
//
// Autentikasi memakai header X-API-Key yang disimpan di setting admin (bukan .env).
package dongtube

import (
        "context"
        "crypto/hmac"
        "crypto/sha256"
        "encoding/hex"
        "encoding/json"
        "fmt"
        "io"
        "net/http"
        "net/url"
        "strconv"
        "strings"
        "time"
)

const DefaultBaseURL = "https://dongtube.us.ci"

// Config konfigurasi gateway yang dibaca dari setting admin.
type Config struct {
        BaseURL string
        APIKey  string
}

// SettingsStore akses setting (hanya baca) untuk konfigurasi gateway.
type SettingsStore interface {
        String(key, fallback string) string
}

// ConfigFromSettings memuat konfigurasi dari setting admin.
func ConfigFromSettings(s SettingsStore) Config {
        return Config{
                BaseURL: strings.TrimSuffix(strings.TrimSpace(s.String("dongtube_base_url", DefaultBaseURL)), "/"),
                APIKey:  strings.TrimSpace(s.String("dongtube_api_key", "")),
        }
}

// Active melaporkan kesiapan gateway.
func (c Config) Active() bool {
        return c.APIKey != ""
}

// Result hasil pembuatan invoice QRIS.
type Result struct {
        Reference  string
        QRImageURL string // URL absolut gambar QR
        Amount     int64
        Total      int64
        ExpiresAt  time.Time
}

type invoiceResponse struct {
        Success   bool   `json:"success"`
        InvoiceID string `json:"invoice_id"`
        Amount    int64  `json:"amount"`
        Fee       int64  `json:"fee"`
        Total     int64  `json:"total"`
        QRISImage string `json:"qris_image"`
        ExpiredAt int64  `json:"expired_at"`
        Message   string `json:"message"`
        Error     string `json:"error"`
}

type statusResponse struct {
        InvoiceID string `json:"invoice_id"`
        Amount    int64  `json:"amount"`
        Fee       int64  `json:"fee"`
        Total     int64  `json:"total"`
        Status    string `json:"status"`
        Message   string `json:"message"`
        Error     string `json:"error"`
}

// Invoice membuat invoice QRIS dinamis sebesar amount.
func Invoice(ctx context.Context, cfg Config, amount int64) (*Result, error) {
        if cfg.BaseURL == "" {
                cfg.BaseURL = DefaultBaseURL
        }
        endpoint := cfg.BaseURL + "/api/v1/invoice?amount=" + strconv.FormatInt(amount, 10)
        req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
        if err != nil {
                return nil, err
        }
        req.Header.Set("X-API-Key", cfg.APIKey)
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
        var parsed invoiceResponse
        if err := json.Unmarshal(raw, &parsed); err != nil {
                return nil, fmt.Errorf("respons Dongtube tidak valid (HTTP %d)", resp.StatusCode)
        }
        if resp.StatusCode >= 400 || parsed.InvoiceID == "" {
                msg := firstNonEmpty(parsed.Error, parsed.Message, fmt.Sprintf("HTTP %d", resp.StatusCode))
                return nil, fmt.Errorf("dongtube invoice gagal: %s", msg)
        }
        result := &Result{
                Reference: parsed.InvoiceID,
                Amount:    parsed.Amount,
                Total:     firstPositive(parsed.Total, amount),
        }
        if parsed.QRISImage != "" {
                if strings.HasPrefix(parsed.QRISImage, "http://") || strings.HasPrefix(parsed.QRISImage, "https://") {
                        result.QRImageURL = parsed.QRISImage
                } else {
                        result.QRImageURL = cfg.BaseURL + parsed.QRISImage
                }
        }
        if parsed.ExpiredAt > 0 {
                result.ExpiresAt = time.Unix(parsed.ExpiredAt, 0).UTC()
        }
        return result, nil
}

// Check memeriksa status invoice; true bila sudah dibayar.
func Check(ctx context.Context, cfg Config, reference string) (bool, int64, error) {
        if cfg.BaseURL == "" {
                cfg.BaseURL = DefaultBaseURL
        }
        endpoint := cfg.BaseURL + "/api/v1/invoice/status?invoice_id=" + url.QueryEscape(reference)
        req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
        if err != nil {
                return false, 0, err
        }
        req.Header.Set("X-API-Key", cfg.APIKey)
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
                return false, 0, fmt.Errorf("respons status Dongtube tidak valid")
        }
        if resp.StatusCode >= 400 {
                return false, 0, fmt.Errorf("dongtube status gagal: %s", firstNonEmpty(parsed.Error, parsed.Message))
        }
        return strings.EqualFold(strings.TrimSpace(parsed.Status), "paid"), firstPositive(parsed.Total, parsed.Amount), nil
}

// Balance mengambil saldo akun Dongtube.
func Balance(ctx context.Context, cfg Config) (int64, error) {
        if cfg.BaseURL == "" {
                cfg.BaseURL = DefaultBaseURL
        }
        req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.BaseURL+"/api/v1/balance", nil)
        if err != nil {
                return 0, err
        }
        req.Header.Set("X-API-Key", cfg.APIKey)
        resp, err := http.DefaultClient.Do(req)
        if err != nil {
                return 0, err
        }
        defer resp.Body.Close()
        raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<18))
        if err != nil {
                return 0, err
        }
        var parsed struct {
                Balance  int64  `json:"balance"`
                Message  string `json:"message"`
                Error    string `json:"error"`
        }
        if err := json.Unmarshal(raw, &parsed); err != nil {
                return 0, fmt.Errorf("respons saldo Dongtube tidak valid")
        }
        if resp.StatusCode >= 400 {
                return 0, fmt.Errorf("dongtube saldo gagal: %s", firstNonEmpty(parsed.Error, parsed.Message))
        }
        return parsed.Balance, nil
}

// VerifyWebhook memverifikasi header X-Signature: sha256=HMAC-SHA256(body, apiKey).
func VerifyWebhook(apiKey string, raw []byte, signature string) bool {
        provided := strings.TrimSpace(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(signature)), "sha256="))
        if provided == "" || apiKey == "" {
                return false
        }
        mac := hmac.New(sha256.New, []byte(apiKey))
        _, _ = mac.Write(raw)
        expected := hex.EncodeToString(mac.Sum(nil))
        return hmac.Equal([]byte(provided), []byte(expected))
}

// WebhookPayload body webhook invoice lunas dari Dongtube.
type WebhookPayload struct {
        Event     string `json:"event"`
        InvoiceID string `json:"invoice_id"`
        Amount    int64  `json:"amount"`
        Fee       int64  `json:"fee"`
        Total     int64  `json:"total"`
        Status    string `json:"status"`
        PaidAt    int64  `json:"paid_at"`
}

// ParseWebhook mengubah body webhook menjadi payload terstruktur.
func ParseWebhook(raw []byte) (*WebhookPayload, error) {
        var payload WebhookPayload
        if err := json.Unmarshal(raw, &payload); err != nil {
                return nil, fmt.Errorf("payload webhook dongtube tidak valid")
        }
        if payload.InvoiceID == "" {
                return nil, fmt.Errorf("invoice_id webhook dongtube kosong")
        }
        return &payload, nil
}

// FetchQRImage mengunduh gambar QR invoice (dipakai untuk proxy di endpoint QR).
func FetchQRImage(ctx context.Context, cfg Config, imageURL string) ([]byte, string, error) {
        if imageURL == "" {
                return nil, "", fmt.Errorf("URL gambar QR kosong")
        }
        req, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL, nil)
        if err != nil {
                return nil, "", err
        }
        req.Header.Set("X-API-Key", cfg.APIKey)
        resp, err := http.DefaultClient.Do(req)
        if err != nil {
                return nil, "", err
        }
        defer resp.Body.Close()
        if resp.StatusCode >= 400 {
                return nil, "", fmt.Errorf("gagal mengambil gambar QR (HTTP %d)", resp.StatusCode)
        }
        data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
        if err != nil {
                return nil, "", err
        }
        if len(data) == 0 {
                return nil, "", fmt.Errorf("gambar QR kosong")
        }
        contentType := resp.Header.Get("Content-Type")
        if contentType == "" || !strings.Contains(contentType, "image") {
                contentType = "image/png"
        }
        return data, contentType, nil
}

func firstNonEmpty(values ...string) string {
        for _, v := range values {
                if strings.TrimSpace(v) != "" {
                        return strings.TrimSpace(v)
                }
        }
        return ""
}

func firstPositive(values ...int64) int64 {
        for _, v := range values {
                if v > 0 {
                        return v
                }
        }
        return 0
}
