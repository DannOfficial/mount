package digiflazz

import (
        "bytes"
        "context"
        "crypto/hmac"
        "crypto/md5"
        "crypto/sha1"
        "crypto/subtle"
        "encoding/hex"
        "encoding/json"
        "fmt"
        "io"
        "net/http"
        "strconv"
        "strings"
        "time"

        "mountstore/internal/supplier"
)

type Digiflazz struct {
        username string
        apiKey   string
        baseURL  string
        client   *http.Client

        // throttle serializes supplier calls with a minimum spacing so the
        // API never answers 429 (rate limit); retries keep it always on.
        mu       chan struct{}
        lastReq  time.Time
        minSpace time.Duration
}

func New(username, apiKey, baseURL string, client *http.Client) *Digiflazz {
        if baseURL == "" {
                baseURL = "https://api.digiflazz.com/v1"
        }
        if client == nil {
                client = &http.Client{Timeout: 20 * time.Second}
        }
        return &Digiflazz{username: username, apiKey: apiKey, baseURL: strings.TrimRight(baseURL, "/"), client: client, mu: make(chan struct{}, 1), minSpace: 300 * time.Millisecond}
}

func (d *Digiflazz) Code() string { return "digiflazz" }

func (d *Digiflazz) Configured() bool {
        return d.username != "" && d.apiKey != "" && d.baseURL != ""
}

func (d *Digiflazz) signature(suffix string) string {
        sum := md5.Sum([]byte(d.username + d.apiKey + suffix))
        return hex.EncodeToString(sum[:])
}

func (d *Digiflazz) throttle() {
        d.mu <- struct{}{}
        if wait := d.minSpace - time.Since(d.lastReq); wait > 0 {
                time.Sleep(wait)
        }
        d.lastReq = time.Now()
        <-d.mu
}

// post issues a supplier POST with throttling plus up to 3 retries (with
// exponential backoff) on 429/5xx/transport errors, so a busy supplier
// never kills a sync or an order flow.
func (d *Digiflazz) post(ctx context.Context, path string, payload interface{}, target interface{}) ([]byte, error) {
        body, err := json.Marshal(payload)
        if err != nil {
                return nil, err
        }
        var lastErr error
        for attempt := 0; attempt <= 3; attempt++ {
                if attempt > 0 {
                        select {
                        case <-ctx.Done():
                                return nil, ctx.Err()
                        case <-time.After(time.Duration(1<<attempt) * 500 * time.Millisecond):
                        }
                }
                d.throttle()
                req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.baseURL+path, bytes.NewReader(body))
                if err != nil {
                        return nil, err
                }
                req.Header.Set("Content-Type", "application/json")
                req.Header.Set("Accept", "application/json")
                resp, err := d.client.Do(req)
                if err != nil {
                        lastErr = fmt.Errorf("digiflazz transport: %w", err)
                        continue
                }
                raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
                _ = resp.Body.Close()
                if readErr != nil {
                        lastErr = fmt.Errorf("digiflazz response: %w", readErr)
                        continue
                }
                if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
                        lastErr = fmt.Errorf("digiflazz HTTP %d", resp.StatusCode)
                        continue
                }
                if resp.StatusCode < 200 || resp.StatusCode >= 300 {
                        return raw, fmt.Errorf("digiflazz HTTP %d", resp.StatusCode)
                }
                if target != nil {
                        if err := json.Unmarshal(raw, target); err != nil {
                                return raw, fmt.Errorf("digiflazz JSON: %w", err)
                        }
                }
                return raw, nil
        }
        return nil, lastErr
}

type priceListItem struct {
        ProductName         string      `json:"product_name"`
        Category            string      `json:"category"`
        Brand               string      `json:"brand"`
        Type                string      `json:"type"`
        Price               json.Number `json:"price"`
        BuyerSKUCode        string      `json:"buyer_sku_code"`
        BuyerProductStatus  bool        `json:"buyer_product_status"`
        SellerProductStatus bool        `json:"seller_product_status"`
        UnlimitedStock      bool        `json:"unlimited_stock"`
        Stock               json.Number `json:"stock"`
        Description         string      `json:"desc"`
}

type priceListResponse struct {
        Data json.RawMessage `json:"data"`
}

func (d *Digiflazz) GetProducts(ctx context.Context, kind string) ([]supplier.Product, error) {
        if !d.Configured() {
                return nil, supplier.ErrNotConfigured
        }
        if kind == "" {
                kind = "prepaid"
        }
        var response priceListResponse
        _, err := d.post(ctx, "/price-list", map[string]interface{}{
                "cmd": kind, "username": d.username, "sign": d.signature("pricelist"),
        }, &response)
        if err != nil {
                return nil, err
        }
        var apiError struct {
                RC      string `json:"rc"`
                Message string `json:"message"`
        }
        if err := json.Unmarshal(response.Data, &apiError); err == nil && apiError.RC != "" {
                return nil, fmt.Errorf("digiflazz price list: %s", apiError.Message)
        }
        var items []priceListItem
        if err := json.Unmarshal(response.Data, &items); err != nil {
                return nil, fmt.Errorf("digiflazz price list data: %w", err)
        }
        products := make([]supplier.Product, 0, len(items))
        for _, item := range items {
                price, _ := strconv.ParseInt(item.Price.String(), 10, 64)
                stock := 0
                if !item.UnlimitedStock {
                        stock, _ = strconv.Atoi(item.Stock.String())
                }
                products = append(products, supplier.Product{
                        SKU: item.BuyerSKUCode, Name: item.ProductName, Category: item.Category,
                        Brand: item.Brand, Type: item.Type, Description: item.Description,
                        Price: price, Stock: stock, UnlimitedStock: item.UnlimitedStock, StockKnown: true,
                        Available: item.BuyerProductStatus && item.SellerProductStatus,
                })
        }
        return products, nil
}

type balanceResponse struct {
        Data struct {
                Deposit json.Number `json:"deposit"`
        } `json:"data"`
}

func (d *Digiflazz) CheckBalance(ctx context.Context) (int64, error) {
        if !d.Configured() {
                return 0, supplier.ErrNotConfigured
        }
        var response balanceResponse
        _, err := d.post(ctx, "/cek-saldo", map[string]interface{}{
                "cmd": "deposit", "username": d.username, "sign": d.signature("depo"),
        }, &response)
        if err != nil {
                return 0, err
        }
        value, err := strconv.ParseFloat(response.Data.Deposit.String(), 64)
        if err != nil {
                return 0, fmt.Errorf("invalid deposit value")
        }
        return int64(value), nil
}

type transactionResponse struct {
        Data struct {
                RefID          string      `json:"ref_id"`
                CustomerNo     string      `json:"customer_no"`
                BuyerSKUCode   string      `json:"buyer_sku_code"`
                Message        string      `json:"message"`
                Status         string      `json:"status"`
                RC             string      `json:"rc"`
                Price          json.Number `json:"price"`
                SN             string      `json:"sn"`
                BuyerLastSaldo json.Number `json:"buyer_last_saldo"`
        } `json:"data"`
}

func (d *Digiflazz) transaction(ctx context.Context, request supplier.TransactionRequest) (supplier.TransactionResult, error) {
        if !d.Configured() {
                return supplier.TransactionResult{}, supplier.ErrNotConfigured
        }
        payload := map[string]interface{}{
                "username": d.username, "buyer_sku_code": request.SKU,
                "customer_no": request.CustomerNo, "ref_id": request.ReferenceID,
                "sign": d.signature(request.ReferenceID),
        }
        if request.MaxPrice > 0 {
                payload["max_price"] = request.MaxPrice
        }
        if request.CallbackURL != "" {
                payload["cb_url"] = request.CallbackURL
        }
        if request.Testing {
                payload["testing"] = true
        }
        var response transactionResponse
        raw, err := d.post(ctx, "/transaction", payload, &response)
        result := supplier.TransactionResult{
                ReferenceID: firstNonEmpty(response.Data.RefID, request.ReferenceID), CustomerNo: firstNonEmpty(response.Data.CustomerNo, request.CustomerNo), SupplierCode: firstNonEmpty(response.Data.BuyerSKUCode, request.SKU),
                TransactionID: response.Data.RefID,
                Status:        supplier.NormalizeStatus(response.Data.Status, response.Data.RC),
                Message:       response.Data.Message, Code: response.Data.RC, SerialNumber: response.Data.SN,
                Raw: raw, MayHaveProcessed: supplier.MayHaveProcessed(response.Data.RC),
        }
        if response.Data.Price.String() != "" {
                result.Price, _ = strconv.ParseInt(response.Data.Price.String(), 10, 64)
        }
        if err != nil {
                result.MayHaveProcessed = true
        }
        return result, err
}

func (d *Digiflazz) CreateTransaction(ctx context.Context, request supplier.TransactionRequest) (supplier.TransactionResult, error) {
        return d.transaction(ctx, request)
}

func (d *Digiflazz) CanCheckStatus() bool { return false }

func (d *Digiflazz) CheckTransactionStatus(ctx context.Context, request supplier.TransactionRequest) (supplier.TransactionResult, error) {
        return supplier.TransactionResult{ReferenceID: request.ReferenceID, Status: "unknown", MayHaveProcessed: true}, supplier.ErrUnverified
}

func firstNonEmpty(values ...string) string {
        for _, value := range values {
                if value != "" {
                        return value
                }
        }
        return ""
}

func (d *Digiflazz) HealthCheck(ctx context.Context) (supplier.Health, error) {
        start := time.Now()
        balance, err := d.CheckBalance(ctx)
        return supplier.Health{Available: err == nil, Balance: balance, LatencyMS: supplier.Latency(start), Message: errorMessage(err)}, err
}

func VerifyWebhook(raw []byte, signature, secret string) bool {
        if secret == "" || signature == "" {
                return false
        }
        if !strings.HasPrefix(signature, "sha1=") {
                return false
        }
        provided, err := hex.DecodeString(strings.TrimPrefix(signature, "sha1="))
        if err != nil {
                return false
        }
        mac := hmacSHA1(secret, raw)
        return subtle.ConstantTimeCompare(provided, mac) == 1
}

func hmacSHA1(secret string, raw []byte) []byte {
        mac := hmac.New(sha1.New, []byte(secret))
        _, _ = mac.Write(raw)
        return mac.Sum(nil)
}

func errorMessage(err error) string {
        if err == nil {
                return ""
        }
        return err.Error()
}

type gameFeaturesResponse struct {
        Data struct {
                Username string `json:"username"`
                Status   string `json:"status"`
        } `json:"data"`
}

// GameFeatureNickname resolves a game account nickname through the DigiFlazz
// game-features endpoint (works for every game in their catalogue, e.g.
// "mobile-legend", "free-fire", "genshin-impact", "honor-of-kings").
func (d *Digiflazz) GameFeatureNickname(ctx context.Context, game, userID string) (string, error) {
        if !d.Configured() {
                return "", supplier.ErrNotConfigured
        }
        var response gameFeaturesResponse
        raw, err := d.post(ctx, "/game-features", map[string]interface{}{
                "username": d.username,
                "user_id":  userID,
                "game":     game,
                "sign":     d.signature(userID),
        }, &response)
        if err != nil {
                if strings.Contains(err.Error(), "HTTP 404") {
                        return "", fmt.Errorf("checker nickname game ini belum tersedia di supplier")
                }
                var failure gameFeaturesResponse
                if json.Unmarshal(raw, &failure) == nil && failure.Data.Username != "" {
                        return failure.Data.Username, nil
                }
                return "", err
        }
        if response.Data.Username == "" || strings.EqualFold(response.Data.Status, "failed") {
                if response.Data.Username != "" {
                        return response.Data.Username, nil
                }
                return "", fmt.Errorf("akun tidak ditemukan")
        }
        return response.Data.Username, nil
}

type inquiryPascaResponse struct {
        Data struct {
                SubscriberID string `json:"subscriber_id"`
                CustomerName string `json:"customer_name"`
                CustomerNo   string `json:"customer_no"`
                Denom        string `json:"denom"`
                Admin        int64  `json:"admin"`
                Message      string `json:"message"`
                Status       string `json:"status"`
                RC           string `json:"rc"`
        } `json:"data"`
}

// PPOBInquiry validates a PLN customer/meter number through the documented
// DigiFlazz endpoint /v1/inquiry-pln (sign = md5(username + apiKey +
// customer_no)) and returns the subscriber data on success.
func (d *Digiflazz) PPOBInquiry(ctx context.Context, buyerSKU, customerNo string) (*inquiryPascaResponse, error) {
        if !d.Configured() {
                return nil, supplier.ErrNotConfigured
        }
        _ = buyerSKU
        var response inquiryPascaResponse
        raw, err := d.post(ctx, "/inquiry-pln", map[string]interface{}{
                "username":    d.username,
                "customer_no": customerNo,
                "sign":        d.signature(customerNo),
        }, &response)
        if err != nil {
                // DigiFlazz mengirim HTTP 400 + JSON untuk nomor tidak valid:
                // pesan di body lebih ramah daripada kode HTTP.
                var failure inquiryPascaResponse
                if json.Unmarshal(raw, &failure) == nil && failure.Data.Message != "" {
                        return nil, fmt.Errorf("%s", failure.Data.Message)
                }
                return nil, err
        }
        if response.Data.RC != "" && response.Data.RC != "00" {
                return nil, fmt.Errorf("%s", firstNonEmpty(response.Data.Message, "nomor pelanggan tidak valid"))
        }
        if response.Data.CustomerName == "" {
                return nil, fmt.Errorf("nomor pelanggan tidak ditemukan")
        }
        return &response, nil
}
