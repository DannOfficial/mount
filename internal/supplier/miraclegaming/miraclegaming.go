package miraclegaming

import (
        "bytes"
        "context"
        "encoding/json"
        "fmt"
        "io"
        "net/http"
        "strconv"
        "strings"
        "time"

        "github.com/google/uuid"

        "mountstore/internal/supplier"
)

type MiracleGaming struct {
        apiKey  string
        baseURL string
        client  *http.Client
}

func New(apiKey, baseURL string, client *http.Client) *MiracleGaming {
        if baseURL == "" {
                baseURL = "https://a-api.miraclegaming.store"
        }
        if client == nil {
                client = &http.Client{Timeout: 20 * time.Second}
        }
        return &MiracleGaming{apiKey: apiKey, baseURL: strings.TrimRight(baseURL, "/"), client: client}
}

func (m *MiracleGaming) Code() string     { return "miraclegaming" }
func (m *MiracleGaming) Configured() bool { return m.apiKey != "" && m.baseURL != "" }

func (m *MiracleGaming) secretToken(ctx context.Context) (string, error) {
        requestUUID := uuid.NewString()
        req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.baseURL+"/v3/user/secretToken?uuid="+requestUUID, nil)
        if err != nil {
                return "", err
        }
        req.Header.Set("Accept", "application/json")
        req.Header.Set("Referer", "https://miraclegaming.store/")
        req.Header.Set("Origin", "https://miraclegaming.store")
        req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
        resp, err := m.client.Do(req)
        if err != nil {
                return "", fmt.Errorf("miraclegaming secret token: %w", err)
        }
        defer resp.Body.Close()
        raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
        if err != nil {
                return "", err
        }
        if resp.StatusCode < 200 || resp.StatusCode >= 300 {
                return "", fmt.Errorf("miraclegaming secret token HTTP %d", resp.StatusCode)
        }
        var tokenResponse struct {
                TempSecret string `json:"temp_secret"`
        }
        if err := json.Unmarshal(raw, &tokenResponse); err != nil {
                return "", fmt.Errorf("miraclegaming secret token JSON: %w", err)
        }
        if tokenResponse.TempSecret == "" {
                return "", fmt.Errorf("miraclegaming secret token kosong")
        }
        return tokenResponse.TempSecret, nil
}

func (m *MiracleGaming) get(ctx context.Context, path, token string, target interface{}) ([]byte, error) {
        req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.baseURL+path, nil)
        if err != nil {
                return nil, err
        }
        req.Header.Set("Accept", "application/json")
        req.Header.Set("Referer", "https://miraclegaming.store/")
        req.Header.Set("Origin", "https://miraclegaming.store")
        req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
        if token != "" {
                req.Header.Set("Token", token)
        }
        resp, err := m.client.Do(req)
        if err != nil {
                return nil, fmt.Errorf("miraclegaming transport: %w", err)
        }
        defer resp.Body.Close()
        raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
        if err != nil {
                return nil, err
        }
        if resp.StatusCode < 200 || resp.StatusCode >= 300 {
                return raw, fmt.Errorf("miraclegaming HTTP %d", resp.StatusCode)
        }
        if target != nil {
                if err := json.Unmarshal(raw, target); err != nil {
                        return raw, fmt.Errorf("miraclegaming JSON: %w", err)
                }
        }
        return raw, nil
}

func (m *MiracleGaming) post(ctx context.Context, path string, payload map[string]interface{}, target interface{}) ([]byte, error) {
        payload["api_key"] = m.apiKey
        body, err := json.Marshal(payload)
        if err != nil {
                return nil, err
        }
        req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.baseURL+path, bytes.NewReader(body))
        if err != nil {
                return nil, err
        }
        req.Header.Set("Content-Type", "application/json")
        req.Header.Set("Accept", "application/json")
        resp, err := m.client.Do(req)
        if err != nil {
                return nil, fmt.Errorf("miracle transport: %w", err)
        }
        defer resp.Body.Close()
        raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
        if err != nil {
                return nil, err
        }
        if resp.StatusCode < 200 || resp.StatusCode >= 300 {
                return raw, fmt.Errorf("miracle HTTP %d", resp.StatusCode)
        }
        if target != nil {
                if err := json.Unmarshal(raw, target); err != nil {
                        return raw, fmt.Errorf("miracle JSON: %w", err)
                }
        }
        return raw, nil
}

type envelope struct {
        Status bool            `json:"status"`
        Msg    string          `json:"msg"`
        Data   json.RawMessage `json:"data"`
}

type kategoriResponse struct {
        Msg  string          `json:"msg"`
        Data json.RawMessage `json:"data"`
}

func (m *MiracleGaming) GetProducts(ctx context.Context, _ string) ([]supplier.Product, error) {
        if !m.Configured() {
                return nil, supplier.ErrNotConfigured
        }
        token, err := m.secretToken(ctx)
        if err != nil {
                return nil, err
        }
        var response kategoriResponse
        if _, err := m.get(ctx, "/v3/user/kategori", token, &response); err != nil {
                return nil, err
        }
        var groups []struct {
                Jenis     string `json:"jenis"`
                Kategori  []struct {
                        Nama        string `json:"nama"`
                        IDKategori  string `json:"id_kategori"`
                        SubNama     string `json:"sub_nama"`
                        Gambar      string `json:"gambar"`
                        Slug        string `json:"slug"`
                        IsJoki      string `json:"is_joki"`
                } `json:"kategori"`
        }
        if err := json.Unmarshal(response.Data, &groups); err != nil {
                return nil, fmt.Errorf("miraclegaming kategori data: %w", err)
        }
        products := make([]supplier.Product, 0)
        for _, group := range groups {
                for _, game := range group.Kategori {
                        isJoki := game.IsJoki == "1"
                        categoryName := "Game"
                        if isJoki {
                                categoryName = "Joki"
                        }
                        products = append(products, supplier.Product{
                                SKU: game.Slug, Name: game.Nama, Category: categoryName,
                                Brand: game.SubNama, Description: game.Gambar,
                                Price: 0, Available: true,
                        })
                }
        }
        if len(products) == 0 {
                return nil, fmt.Errorf("miraclegaming kategori kosong")
        }
        return products, nil
}

type balanceResponse struct {
        Status bool            `json:"status"`
        Msg    string          `json:"msg"`
        Data   json.RawMessage `json:"data"`
}

func (m *MiracleGaming) CheckBalance(ctx context.Context) (int64, error) {
        if !m.Configured() {
                return 0, supplier.ErrNotConfigured
        }
        var response balanceResponse
        if _, err := m.post(ctx, "/saldo", map[string]interface{}{}, &response); err != nil {
                return 0, err
        }
        if !response.Status {
                return 0, fmt.Errorf("miracle balance rejected: %s", response.Msg)
        }
        var data struct {
                Balance json.RawMessage `json:"saldo"`
        }
        if err := json.Unmarshal(response.Data, &data); err != nil {
                return 0, fmt.Errorf("miracle balance data: %w", err)
        }
        return parseInteger(data.Balance), nil
}

type orderResponse struct {
        Status bool            `json:"status"`
        Msg    string          `json:"msg"`
        Data   json.RawMessage `json:"data"`
}

type orderData struct {
        OrderID   string          `json:"id"`
        RefID     string          `json:"idtrx"`
        Status    string          `json:"status"`
        Serial    string          `json:"keterangan"`
        ServiceID string          `json:"service_id"`
        Target    string          `json:"target"`
        Price     json.RawMessage `json:"harga"`
}

func (m *MiracleGaming) CreateTransaction(ctx context.Context, request supplier.TransactionRequest) (supplier.TransactionResult, error) {
        if !m.Configured() {
                return supplier.TransactionResult{}, supplier.ErrNotConfigured
        }
        payload := map[string]interface{}{
                "service_id": request.SKU, "target": request.CustomerNo,
                "idtrx": request.ReferenceID,
        }
        if request.Contact != "" {
                payload["kontak"] = request.Contact
        }
        if request.CallbackURL != "" {
                payload["callback"] = request.CallbackURL
        }
        var response orderResponse
        raw, err := m.post(ctx, "/order", payload, &response)
        var data orderData
        if err == nil && response.Status {
                if decodeErr := json.Unmarshal(response.Data, &data); decodeErr != nil {
                        err = fmt.Errorf("miracle order data: %w", decodeErr)
                }
        }
        result := supplier.TransactionResult{
                ReferenceID: firstNonEmpty(data.RefID, request.ReferenceID), CustomerNo: firstNonEmpty(data.Target, request.CustomerNo), TransactionID: data.OrderID, SupplierCode: firstNonEmpty(data.ServiceID, request.SKU),
                Status: normalizeMiracleStatus(data.Status), Message: response.Msg,
                Code: strconv.FormatBool(response.Status), Raw: raw, MayHaveProcessed: true,
        }
        if data.OrderID != "" {
                result.SerialNumber = data.Serial
                if result.SerialNumber == "" {
                        result.SerialNumber = data.OrderID
                }
        }
        result.Price = parseInteger(data.Price)
        if err != nil {
                return result, err
        }
        if strings.Contains(strings.ToLower(response.Msg), "duplicate") || strings.Contains(strings.ToLower(response.Msg), "idtrx sudah ada") {
                return result, fmt.Errorf("duplicate Miracle IDTRX: %s", response.Msg)
        }
        if !response.Status {
                return result, fmt.Errorf("miracle order rejected: %s", response.Msg)
        }
        return result, nil
}

func (m *MiracleGaming) CanCheckStatus() bool { return true }

func (m *MiracleGaming) CheckTransactionStatus(ctx context.Context, request supplier.TransactionRequest) (supplier.TransactionResult, error) {
        if !m.Configured() {
                return supplier.TransactionResult{}, supplier.ErrNotConfigured
        }
        var response orderResponse
        raw, err := m.post(ctx, "/status", map[string]interface{}{"order_id": request.OrderID}, &response)
        var data orderData
        if err == nil && response.Status {
                if decodeErr := json.Unmarshal(response.Data, &data); decodeErr != nil {
                        err = fmt.Errorf("miracle status data: %w", decodeErr)
                }
        }
        result := supplier.TransactionResult{
                ReferenceID: firstNonEmpty(data.RefID, request.ReferenceID), CustomerNo: firstNonEmpty(data.Target, request.CustomerNo), TransactionID: data.OrderID, SupplierCode: firstNonEmpty(data.ServiceID, request.SKU),
                Status: normalizeMiracleStatus(data.Status), Message: response.Msg,
                Code: strconv.FormatBool(response.Status), Price: parseInteger(data.Price), SerialNumber: data.Serial, Raw: raw,
                MayHaveProcessed: true,
        }
        if err != nil {
                return result, err
        }
        if !response.Status {
                return result, fmt.Errorf("miracle status rejected: %s", response.Msg)
        }
        return result, nil
}

func (m *MiracleGaming) HealthCheck(ctx context.Context) (supplier.Health, error) {
        start := time.Now()
        balance, err := m.CheckBalance(ctx)
        return supplier.Health{Available: err == nil, Balance: balance, LatencyMS: supplier.Latency(start), Message: errorText(err)}, err
}

func normalizeMiracleStatus(status string) string {
        switch strings.ToLower(status) {
        case "success":
                return "success"
        case "pending", "processing":
                return "pending"
        case "refund":
                return "refunded"
        case "cancel", "cancelled":
                return "cancelled"
        default:
                return "unknown"
        }
}

func firstNonEmpty(values ...string) string {
        for _, value := range values {
                if value != "" {
                        return value
                }
        }
        return ""
}

func parseInteger(raw json.RawMessage) int64 {
        if len(raw) == 0 || string(raw) == "null" {
                return 0
        }
        var number json.Number
        if err := json.Unmarshal(raw, &number); err != nil {
                var text string
                if err := json.Unmarshal(raw, &text); err != nil {
                        return 0
                }
                value, _ := strconv.ParseInt(strings.ReplaceAll(text, ".", ""), 10, 64)
                return value
        }
        value, _ := strconv.ParseInt(number.String(), 10, 64)
        return value
}

func errorText(err error) string {
        if err == nil {
                return ""
        }
        return err.Error()
}

var _ supplier.Adapter = (*MiracleGaming)(nil)
