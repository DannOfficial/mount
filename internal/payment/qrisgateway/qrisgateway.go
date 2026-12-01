// Package qrisgateway mengintegrasikan gateway QRIS otomatis (self-hosted
// orderkuota / orkut-compatible) supaya pembayaran QRIS statis terverifikasi
// OTOMATIS — tanpa tekan "Saya Sudah Bayar" dan tanpa verifikasi manual admin.
//
// Provider "orderkuota":
//   - POST {base}/api/qris/generate {username, token, amount, qris_static}
//     → data.qris_string (QRIS dinamis, sudah menanam kode unik)
//   - POST {base}/api/qris/check {username, token, transaction_id}
//     → data.status == "paid" bila lunas
package qrisgateway

import (
        "bytes"
        "context"
        "encoding/json"
        "fmt"
        "io"
        "net/http"
        "strings"
        "time"
)

// Config sumber konfigurasi gateway (dibaca dari setting admin, bukan .env).
type Config struct {
        Provider   string // "" (nonaktif) | "orderkuota"
        BaseURL    string
        Username   string
        Token      string
        QRISStatic string
}

// SettingsStore akses setting (hanya baca) untuk konfigurasi gateway.
type SettingsStore interface {
        String(key, fallback string) string
}

// ConfigFromSettings memuat konfigurasi gateway dari setting admin.
func ConfigFromSettings(s SettingsStore) Config {
        return Config{
                Provider:   strings.ToLower(strings.TrimSpace(s.String("qris_gateway_provider", ""))),
                BaseURL:    strings.TrimSuffix(strings.TrimSpace(s.String("qris_gateway_base_url", "")), "/"),
                Username:   strings.TrimSpace(s.String("qris_gateway_username", "")),
                Token:      strings.TrimSpace(s.String("qris_gateway_token", "")),
                QRISStatic: strings.TrimSpace(s.String("qris_v2_string", "")),
        }
}

// Active melaporkan apakah gateway otomatis siap dipakai.
func (c Config) Active() bool {
        return c.Provider != "" && c.BaseURL != "" && c.Username != "" && c.Token != ""
}

// Result hasil generate QRIS dinamis.
type Result struct {
        Reference    string
        QRISString   string
        BaseAmount   int64
        FinalAmount  int64
        UniqueSuffix int64
        ExpiresAt    time.Time
}

type generateResponse struct {
        Success bool `json:"success"`
        Data    struct {
                TransactionID string    `json:"transaction_id"`
                BaseAmount    int64     `json:"base_amount"`
                UniqueSuffix  int64     `json:"unique_suffix"`
                FinalAmount   int64     `json:"final_amount"`
                QRISString    string    `json:"qris_string"`
                ExpiresAt     int64     `json:"expires_at"`
                ExpiredAt     int64     `json:"expired_at"`
                Expires       time.Time `json:"expires_at_time"`
        } `json:"data"`
        Message string `json:"message"`
        Error   string `json:"error"`
}

type checkResponse struct {
        Success bool `json:"success"`
        Data    struct {
                Status      string `json:"status"`
                FinalAmount int64  `json:"final_amount"`
                PaidAt      int64  `json:"paid_at"`
        } `json:"data"`
        Message string `json:"message"`
        Error   string `json:"error"`
}

// Generate membuat QRIS dinamis ber-kode unik via gateway.
func Generate(ctx context.Context, cfg Config, amount int64) (*Result, error) {
        if !cfg.Active() {
                return nil, fmt.Errorf("gateway QRIS otomatis belum dikonfigurasi")
        }
        if amount <= 0 {
                return nil, fmt.Errorf("nominal tidak valid")
        }
        payload := map[string]interface{}{
                "username":    cfg.Username,
                "token":       cfg.Token,
                "amount":      amount,
                "qris_static": cfg.QRISStatic,
        }
        var response generateResponse
        if err := call(ctx, cfg.BaseURL+"/api/qris/generate", payload, &response); err != nil {
                return nil, err
        }
        if !response.Success {
                return nil, fmt.Errorf("gateway menolak: %s", firstText(response.Error, response.Message, "generate gagal"))
        }
        result := &Result{
                Reference:    response.Data.TransactionID,
                QRISString:   response.Data.QRISString,
                BaseAmount:   response.Data.BaseAmount,
                FinalAmount:  response.Data.FinalAmount,
                UniqueSuffix: response.Data.UniqueSuffix,
        }
        if result.QRISString == "" {
                return nil, fmt.Errorf("gateway tidak mengembalikan string QRIS")
        }
        expires := response.Data.ExpiresAt
        if expires == 0 {
                expires = response.Data.ExpiredAt
        }
        if expires > 0 {
                result.ExpiresAt = time.Unix(expires, 0)
        } else if !response.Data.Expires.IsZero() {
                result.ExpiresAt = response.Data.Expires
        } else {
                result.ExpiresAt = time.Now().Add(10 * time.Minute)
        }
        return result, nil
}

// Check menanyakan status pembayaran satu transaksi ke gateway.
// paid=true bila gateway melaporkan lunas.
func Check(ctx context.Context, cfg Config, reference string) (bool, int64, error) {
        if !cfg.Active() {
                return false, 0, fmt.Errorf("gateway QRIS otomatis belum dikonfigurasi")
        }
        reference = strings.TrimSpace(reference)
        if reference == "" {
                return false, 0, fmt.Errorf("referensi transaksi kosong")
        }
        payload := map[string]interface{}{
                "username":       cfg.Username,
                "token":          cfg.Token,
                "transaction_id": reference,
        }
        var response checkResponse
        if err := call(ctx, cfg.BaseURL+"/api/qris/check", payload, &response); err != nil {
                return false, 0, err
        }
        if !response.Success {
                return false, 0, fmt.Errorf("gateway menolak: %s", firstText(response.Error, response.Message, "check gagal"))
        }
        status := strings.ToLower(strings.TrimSpace(response.Data.Status))
        paid := status == "paid" || status == "success" || status == "settlement" || status == "lunas"
        return paid, response.Data.FinalAmount, nil
}

func call(ctx context.Context, endpoint string, payload map[string]interface{}, out interface{}) error {
        body, err := json.Marshal(payload)
        if err != nil {
                return err
        }
        req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
        if err != nil {
                return err
        }
        req.Header.Set("Content-Type", "application/json")
        req.Header.Set("Accept", "application/json")
        req.Header.Set("User-Agent", "MountStore/1.0 (+qris-gateway)")
        client := &http.Client{Timeout: 25 * time.Second}
        resp, err := client.Do(req)
        if err != nil {
                return fmt.Errorf("gateway tidak dapat dihubungi: %w", err)
        }
        defer resp.Body.Close()
        raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
        if err != nil {
                return err
        }
        if resp.StatusCode >= 400 {
                return fmt.Errorf("gateway HTTP %d: %s", resp.StatusCode, truncate(string(raw), 160))
        }
        if err := json.Unmarshal(raw, out); err != nil {
                return fmt.Errorf("respons gateway tidak valid: %s", truncate(string(raw), 160))
        }
        return nil
}

func firstText(values ...string) string {
        for _, value := range values {
                if strings.TrimSpace(value) != "" {
                        return value
                }
        }
        return ""
}

func truncate(value string, limit int) string {
        if len(value) <= limit {
                return value
        }
        return value[:limit]
}
