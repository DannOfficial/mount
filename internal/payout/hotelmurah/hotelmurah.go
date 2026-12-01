package hotelmurah

import (
        "context"
        "encoding/json"
        "errors"
        "fmt"
        "io"
        "net/http"
        "net/url"
        "strings"
        "time"
)

type Client struct {
        baseURL string
        session string
        http    *http.Client
}

type Product struct {
        ID        string `json:"id"`
        Name      string `json:"name"`
        Price     int64  `json:"price"`
        AdminFee  int64  `json:"admin_fee"`
        Enabled   bool   `json:"enabled"`
        Provider  string `json:"provider"`
}

type OrderResult struct {
        Reference string
        Note      string
        Raw       string
}

type csrfResponse struct {
        CSRF string `json:"csrf"`
}

type productsResponse struct {
        Status string `json:"status"`
        Data   struct {
                Products []struct {
                        ID          string `json:"id"`
                        Price       string `json:"harga_jual"`
                        AdminFee    string `json:"harga_admin"`
                        Name        string `json:"nama_produk"`
                        Provider    string `json:"provider_aktif"`
                        Enable      string `json:"enable"`
                } `json:"daftar_product"`
        } `json:"data"`
        CSRF string `json:"csrf"`
}

var ErrUnauthorized = errors.New("sesi hotelmurah belum login — isi cookie sesi di pengaturan pencairan")
var ErrBlocked = errors.New("permintaan diblokir hotelmurah (Cloudflare/Turnstile) — coba lagi atau isi cookie sesi")

func New(baseURL, session string) *Client {
        baseURL = strings.TrimSuffix(strings.TrimSpace(baseURL), "/")
        if baseURL == "" {
                baseURL = "https://www.hotelmurah.com/pulsa"
        }
        return &Client{
                baseURL: baseURL,
                session: strings.TrimSpace(session),
                http:    &http.Client{Timeout: 25 * time.Second},
        }
}

func (c *Client) applyHeaders(req *http.Request, referer string) {
        req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
        req.Header.Set("Accept", "application/json, text/plain, */*")
        req.Header.Set("X-Requested-With", "XMLHttpRequest")
        req.Header.Set("Origin", "https://www.hotelmurah.com")
        req.Header.Set("Referer", referer)
        if c.session != "" {
                req.Header.Set("Cookie", c.session)
        }
}

func (c *Client) csrf(ctx context.Context) (string, error) {
        req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/ewallet/getCsrf", nil)
        if err != nil {
                return "", err
        }
        c.applyHeaders(req, c.baseURL+"/top-up-gopay")
        resp, err := c.http.Do(req)
        if err != nil {
                return "", err
        }
        defer resp.Body.Close()
        body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
        if err != nil {
                return "", err
        }
        if resp.StatusCode == http.StatusForbidden {
                return "", ErrBlocked
        }
        var parsed csrfResponse
        if err := json.Unmarshal(body, &parsed); err != nil || parsed.CSRF == "" {
                return "", fmt.Errorf("token CSRF hotelmurah tidak terbaca")
        }
        return parsed.CSRF, nil
}

func (c *Client) Products(ctx context.Context, tipeProduk int) ([]Product, error) {
        if tipeProduk <= 0 {
                tipeProduk = 12
        }
        token, err := c.csrf(ctx)
        if err != nil {
                return nil, err
        }
        form := url.Values{}
        form.Set("tipe_produk", fmt.Sprintf("%d", tipeProduk))
        form.Set("hm_csrf_hash_name", token)
        req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/index.php/ewallet/getProductEwallet", strings.NewReader(form.Encode()))
        if err != nil {
                return nil, err
        }
        req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
        c.applyHeaders(req, c.baseURL+"/top-up-gopay")
        resp, err := c.http.Do(req)
        if err != nil {
                return nil, err
        }
        defer resp.Body.Close()
        body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
        if err != nil {
                return nil, err
        }
        if resp.StatusCode == http.StatusForbidden {
                return nil, ErrBlocked
        }
        var parsed productsResponse
        if err := json.Unmarshal(body, &parsed); err != nil {
                return nil, fmt.Errorf("respons produk hotelmurah tidak valid")
        }
        if parsed.Status != "1" {
                return nil, fmt.Errorf("hotelmurah menolak permintaan produk (status %s)", parsed.Status)
        }
        products := make([]Product, 0, len(parsed.Data.Products))
        for _, item := range parsed.Data.Products {
                products = append(products, Product{
                        ID: item.ID, Name: item.Name,
                        Price: parseInt(item.Price), AdminFee: parseInt(item.AdminFee),
                        Enabled: item.Enable == "1", Provider: item.Provider,
                })
        }
        return products, nil
}

func (c *Client) CreateGoPayOrder(ctx context.Context, phone, productID string, tipeProduk int) (*OrderResult, error) {
        if tipeProduk <= 0 {
                tipeProduk = 12
        }
        token, err := c.csrf(ctx)
        if err != nil {
                return nil, err
        }
        data, _ := json.Marshal(map[string]interface{}{
                "nomer":  phone,
                "produk": productID,
                "tipe":   tipeProduk,
        })
        form := url.Values{}
        form.Set("hm_csrf_hash_name", token)
        form.Set("data", string(data))
        req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/Ewallet/detailOrder", strings.NewReader(form.Encode()))
        if err != nil {
                return nil, err
        }
        req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
        c.applyHeaders(req, c.baseURL+"/top-up-gopay")
        resp, err := c.http.Do(req)
        if err != nil {
                return nil, err
        }
        defer resp.Body.Close()
        body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
        if err != nil {
                return nil, err
        }
        if resp.StatusCode == http.StatusForbidden {
                return nil, ErrBlocked
        }
        text := string(body)
        if strings.Contains(strings.ToLower(text), "csrf") && strings.Contains(strings.ToLower(text), "expired") {
                return nil, fmt.Errorf("token CSRF kedaluwarsa — coba lagi")
        }
        if !strings.Contains(text, "payment-form") && !strings.Contains(text, "Detail Pembayaran") {
                if strings.Contains(text, "Masuk") || strings.Contains(strings.ToLower(text), "login") {
                        return nil, ErrUnauthorized
                }
                return nil, fmt.Errorf("nomor tujuan atau produk ditolak hotelmurah — periksa kembali nomor HP GoPay")
        }
        reference := extractHiddenValue(text, "id_ord")
        if reference == "" {
                reference = extractHiddenValue(text, "idorder")
        }
        note := "Order dibuat di hotelmurah — selesaikan pembayaran (Midtrans/transfer) dari perangkat kamu agar saldo GoPay terkirim."
        if reference != "" {
                note = "Order hotelmurah " + reference + " dibuat — selesaikan pembayaran agar saldo GoPay terkirim."
        }
        return &OrderResult{Reference: reference, Note: note, Raw: truncate(text, 400)}, nil
}

func extractHiddenValue(html, name string) string {
        for _, attr := range []string{"name=\"" + name + "\"", "id=\"" + name + "\""} {
                idx := strings.Index(html, attr)
                if idx < 0 {
                        continue
                }
                segment := html[idx:idx+500]
                valueIdx := strings.Index(segment, "value=\"")
                if valueIdx < 0 {
                        continue
                }
                rest := segment[valueIdx+7:]
                end := strings.Index(rest, "\"")
                if end > 0 {
                        value := rest[:end]
                        if isPrintableASCII(value) && !strings.Contains(value, "/") {
                                return value
                        }
                }
        }
        return ""
}

func isPrintableASCII(value string) bool {
        for _, r := range value {
                if r < 0x20 || r > 0x7e {
                        return false
                }
        }
        return true
}

func parseInt(value string) int64 {
        clean := strings.TrimSpace(value)
        if clean == "" {
                return 0
        }
        var result int64
        for _, r := range clean {
                if r < '0' || r > '9' {
                        return 0
                }
                result = result*10 + int64(r-'0')
        }
        return result
}

func truncate(value string, limit int) string {
        if len(value) <= limit {
                return value
        }
        return value[:limit]
}
