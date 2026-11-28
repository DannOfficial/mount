package kasera

import (
        "bytes"
        "context"
        "crypto/hmac"
        "crypto/sha256"
        "crypto/subtle"
        "encoding/hex"
        "encoding/json"
        "errors"
        "fmt"
        "io"
        "net/http"
        "net/url"
        "strconv"
        "strings"
        "time"
)

var (
        ErrInvalidSignature      = errors.New("invalid webhook signature")
        ErrTimestampOutside      = errors.New("webhook timestamp outside tolerance")
        ErrInvalidWebhookPayload = errors.New("invalid webhook payload")
        // ErrUnverifiedAccount menandakan akun Kasera belum menyelesaikan
        // verifikasi di dashboard (HTTP 429 "unverified_count_cap"). Ini kondisi
        // permanen — retry tidak akan mengubah apa pun, jadi error ini langsung
        // dikembalikan tanpa percobaan ulang.
        ErrUnverifiedAccount = errors.New("kasera account unverified")
)

type Kasera struct {
        apiKey  string
        baseURL string
        client  *http.Client

        // mu serializes outgoing requests and enforces a minimum interval so
        // the supplier never returns 429 (too many requests / unverified login
        // bursts). Retries with exponential backoff keep the gateway "always
        // on" even when the supplier throttles us.
        mu       chan struct{}
        lastReq  time.Time
        minSpace time.Duration
}

const (
        kaseraMaxRetries   = 3
        kaseraMinInterval  = 400 * time.Millisecond
)

func New(apiKey, baseURL string, client *http.Client) *Kasera {
        if baseURL == "" {
                baseURL = "https://pay.kasera.id/v1"
        }
        if client == nil {
                client = &http.Client{Timeout: 20 * time.Second}
        }
        return &Kasera{apiKey: apiKey, baseURL: strings.TrimRight(baseURL, "/"), client: client, mu: make(chan struct{}, 1), minSpace: kaseraMinInterval}
}

func (k *Kasera) Configured() bool { return k.apiKey != "" && k.baseURL != "" }

// throttle blocks until the request is allowed, keeping a minimum spacing
// between calls to the supplier API.
func (k *Kasera) throttle() {
        k.mu <- struct{}{}
        wait := k.minSpace - time.Since(k.lastReq)
        if wait > 0 {
                time.Sleep(wait)
        }
        k.lastReq = time.Now()
        <-k.mu
}

// retryDelay computes how long to wait before attempt n (0-based) for a
// throttled/failed response, honoring the supplier's Retry-After header.
func retryDelay(attempt int, retryAfter string) time.Duration {
        delay := time.Duration(1<<attempt) * time.Second // 1s, 2s, 4s
        if after, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && after > 0 {
                if d := time.Duration(after) * time.Second; d > delay {
                        delay = d
                }
                if delay > 10*time.Second {
                        delay = 10 * time.Second
                }
        }
        return delay
}

func (k *Kasera) do(ctx context.Context, method, path, idempotency string, payload interface{}, target interface{}) ([]byte, error) {
        var encoded []byte
        if payload != nil {
                var err error
                if encoded, err = json.Marshal(payload); err != nil {
                        return nil, err
                }
        }
        var lastErr error
        for attempt := 0; attempt <= kaseraMaxRetries; attempt++ {
                if attempt > 0 {
                        select {
                        case <-ctx.Done():
                                return nil, ctx.Err()
                        case <-time.After(retryDelay(attempt-1, retryAfterOf(lastErr))):
                        }
                }
                k.throttle()
                bodyReader := io.Reader(nil)
                if payload != nil {
                        bodyReader = bytes.NewReader(encoded)
                }
                req, err := http.NewRequestWithContext(ctx, method, k.baseURL+path, bodyReader)
                if err != nil {
                        return nil, err
                }
                req.Header.Set("Authorization", "Bearer "+k.apiKey)
                req.Header.Set("Accept", "application/json")
                if payload != nil {
                        req.Header.Set("Content-Type", "application/json")
                }
                if idempotency != "" {
                        req.Header.Set("Idempotency-Key", idempotency)
                }
                resp, err := k.client.Do(req)
                if err != nil {
                        // Transport errors are retried: the supplier may be
                        // briefly unreachable; keep the gateway alive.
                        lastErr = &retryableError{err: fmt.Errorf("kasera transport: %w", err)}
                        continue
                }
                rawRead, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
                _ = resp.Body.Close()
                if readErr != nil {
                        lastErr = &retryableError{err: readErr}
                        continue
                }
                if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
                        bodyText := errorOf(rawRead)
                        // 429 karena akun belum terverifikasi bersifat permanen:
                        // hentikan retry segera agar pembeli tidak menunggu backoff
                        // 1s+2s+4s untuk error yang tidak akan pernah sukses.
                        if resp.StatusCode == http.StatusTooManyRequests &&
                                (strings.Contains(bodyText, "unverified_count_cap") || strings.Contains(bodyText, "unverified account")) {
                                return nil, fmt.Errorf("%w: %s", ErrUnverifiedAccount, bodyText)
                        }
                        lastErr = &retryableError{err: fmt.Errorf("kasera HTTP %d: %s", resp.StatusCode, bodyText), retryAfter: resp.Header.Get("Retry-After")}
                        continue
                }
                raw := rawRead
                if resp.StatusCode < 200 || resp.StatusCode >= 300 {
                        var errBody struct {
                                Error struct {
                                        Code    string `json:"code"`
                                        Message string `json:"message"`
                                } `json:"error"`
                        }
                        _ = json.Unmarshal(raw, &errBody)
                        if errBody.Error.Message != "" {
                                return nil, fmt.Errorf("kasera HTTP %d: %s", resp.StatusCode, errBody.Error.Message)
                        }
                        return nil, fmt.Errorf("kasera HTTP %d", resp.StatusCode)
                }
                if target != nil {
                        if err := json.Unmarshal(raw, target); err != nil {
                                return raw, fmt.Errorf("kasera JSON: %w", err)
                        }
                }
                return raw, nil
        }
        return nil, unwrapRetryable(lastErr)
}

func errorOf(raw []byte) string {
        var errBody struct {
                Error struct {
                        Message string `json:"message"`
                } `json:"error"`
        }
        _ = json.Unmarshal(raw, &errBody)
        return errBody.Error.Message
}

type retryableError struct {
        err        error
        retryAfter string
}

func (r *retryableError) Error() string { return r.err.Error() }
func (r *retryableError) Unwrap() error { return r.err }

func retryAfterOf(err error) string {
        if e, ok := err.(*retryableError); ok {
                return e.retryAfter
        }
        return ""
}

func unwrapRetryable(err error) error {
        if e, ok := err.(*retryableError); ok {
                return e.Unwrap()
        }
        return err
}

type Customer struct {
        Name  string `json:"name,omitempty"`
        Email string `json:"email,omitempty"`
        Phone string `json:"phone,omitempty"`
}

type CreatePaymentRequest struct {
        Amount             int64    `json:"amount"`
        Description        string   `json:"description"`
        ExternalID         string   `json:"external_id"`
        MerchantRef        string   `json:"merchant_ref"`
        Customer           Customer `json:"customer"`
        ReturnURL          string   `json:"return_url"`
        ExpiresInMinutes   int      `json:"expires_in_minutes"`
        DeliveryDate       string   `json:"delivery_date,omitempty"`
        DeliveryTermsShown bool     `json:"delivery_terms_shown,omitempty"`
}

type PaymentResult struct {
        ID           string          `json:"id"`
        Status       string          `json:"status"`
        Amount       int64           `json:"amount"`
        Currency     string          `json:"currency"`
        ExternalID   string          `json:"external_id"`
        MerchantRef  string          `json:"merchant_ref"`
        LiveMode     *bool           `json:"livemode"`
        Fee          int64           `json:"fee"`
        Net          int64           `json:"net"`
        CheckoutURL  string          `json:"checkout_url"`
        Payment      json.RawMessage `json:"payment"`
        Instructions json.RawMessage `json:"instructions"`
        ExpiresAt    string          `json:"expires_at"`
        PaidAt       string          `json:"paid_at"`
}

func (k *Kasera) CreatePayment(ctx context.Context, request CreatePaymentRequest, idempotencyKey string) (PaymentResult, error) {
        if !k.Configured() {
                return PaymentResult{}, errors.New("kasera is not configured")
        }
        if request.ExpiresInMinutes <= 0 {
                request.ExpiresInMinutes = 60
        }
        if request.ExpiresInMinutes > 1440 {
                request.ExpiresInMinutes = 1440
        }
        if request.Amount > 1000000 {
                if len(request.Description) < 10 || request.Customer.Name == "" || (request.Customer.Email == "" && request.Customer.Phone == "") || request.DeliveryDate == "" || !request.DeliveryTermsShown {
                        return PaymentResult{}, errors.New("Kasera requires delivery fields for payments above Rp1.000.000")
                }
        }
        var response PaymentResult
        _, err := k.do(ctx, http.MethodPost, "/transactions", idempotencyKey, request, &response)
        return response, err
}

func (k *Kasera) GetPayment(ctx context.Context, id string) (PaymentResult, error) {
        if id == "" {
                return PaymentResult{}, errors.New("kasera transaction id is required")
        }
        var response PaymentResult
        _, err := k.do(ctx, http.MethodGet, "/transactions/"+url.PathEscape(id), "", nil, &response)
        return response, err
}

func (k *Kasera) HealthCheck(ctx context.Context) (bool, error) {
        if !k.Configured() {
                return false, errors.New("kasera is not configured")
        }
        var response json.RawMessage
        _, err := k.do(ctx, http.MethodGet, "/payment_methods", "", nil, &response)
        return err == nil, err
}

type WebhookEvent struct {
        ID        string `json:"id"`
        Type      string `json:"type"`
        LiveMode  *bool  `json:"livemode"`
        CreatedAt string `json:"created_at"`
        Data      struct {
                PaymentRequestID string `json:"payment_request_id"`
                ExternalID       string `json:"external_id"`
                MerchantRef      string `json:"merchant_ref"`
                Amount           int64  `json:"amount"`
                Currency         string `json:"currency"`
                Status           string `json:"status"`
                PaidAt           string `json:"paid_at"`
        } `json:"data"`
}

func VerifyWebhook(raw []byte, signatureHeader, secret string, now time.Time) (WebhookEvent, error) {
        var event WebhookEvent
        if secret == "" || signatureHeader == "" {
                return event, ErrInvalidSignature
        }
        var timestampText string
        var signatures []string
        for _, part := range strings.Split(signatureHeader, ",") {
                part = strings.TrimSpace(part)
                switch {
                case strings.HasPrefix(part, "t="):
                        if timestampText != "" {
                                return event, ErrInvalidSignature
                        }
                        timestampText = strings.TrimPrefix(part, "t=")
                case strings.HasPrefix(part, "v1="):
                        signatures = append(signatures, strings.TrimPrefix(part, "v1="))
                }
        }
        if timestampText == "" || len(signatures) == 0 {
                return event, ErrInvalidSignature
        }
        for _, digit := range timestampText {
                if digit < '0' || digit > '9' {
                        return event, ErrInvalidSignature
                }
        }
        timestamp, err := strconv.ParseInt(timestampText, 10, 64)
        if err != nil || timestamp <= 0 {
                return event, ErrInvalidSignature
        }
        mac := hmac.New(sha256.New, []byte(secret))
        _, _ = mac.Write([]byte(timestampText + "."))
        _, _ = mac.Write(raw)
        expected := mac.Sum(nil)
        matched := false
        for _, signatureText := range signatures {
                provided, err := hex.DecodeString(signatureText)
                if err != nil || len(provided) != sha256.Size {
                        continue
                }
                if subtle.ConstantTimeCompare(provided, expected) == 1 {
                        matched = true
                        break
                }
        }
        if !matched {
                return event, ErrInvalidSignature
        }
        if now.Unix()-timestamp > 300 || timestamp-now.Unix() > 300 {
                return event, ErrTimestampOutside
        }
        if err := json.Unmarshal(raw, &event); err != nil {
                return event, ErrInvalidWebhookPayload
        }
        if event.ID == "" || event.Type == "" || event.LiveMode == nil {
                return event, ErrInvalidWebhookPayload
        }
        if _, err := time.Parse(time.RFC3339, event.CreatedAt); err != nil {
                return event, ErrInvalidWebhookPayload
        }
        return event, nil
}

type RefundRequest struct {
        TransactionID  string `json:"transaction_id"`
        Amount         int64  `json:"amount,omitempty"`
        Reason         string `json:"reason,omitempty"`
        IdempotencyKey string `json:"-"`
}

func (k *Kasera) Refund(ctx context.Context, request RefundRequest) (json.RawMessage, error) {
        if !k.Configured() {
                return nil, errors.New("kasera is not configured")
        }
        var response json.RawMessage
        _, err := k.do(ctx, http.MethodPost, "/refunds", request.IdempotencyKey, request, &response)
        return response, err
}
