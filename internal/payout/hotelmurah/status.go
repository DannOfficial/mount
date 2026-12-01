package hotelmurah

import (
        "context"
        "encoding/json"
        "fmt"
        "io"
        "net/http"
        "net/url"
        "strconv"
        "strings"
)

// MethodType memetakan metode payout e-wallet ke tipe produk hotelmurah.
// Nilai tipe dapat dioverride admin lewat setting hotelmurah_<method>_type.
func MethodType(method string) int {
        switch strings.ToLower(strings.TrimSpace(method)) {
        case "gopay":
                return 12
        case "dana":
                return 13
        case "ovo":
                return 14
        case "shopeepay":
                return 15
        case "linkaja":
                return 16
        default:
                return 12
        }
}

// PaymentDetail informasi pembayaran order hotelmurah (QRIS Midtrans / VA).
type PaymentDetail struct {
        Reference    string
        Amount       int64
        QRISImageURL string
        QRISString   string
        Instructions string
        Raw          string
}

// StatusResult hasil pemeriksaan status order.
type StatusResult struct {
        Reference string
        Paid      bool
        Failed    bool
        Note      string
}

// CreateOrder membuat order top-up e-wallet di hotelmurah untuk metode apa pun.
// method: gopay/dana/ovo/shopeepay/linkaja (tipe produk via MethodType).
func (c *Client) CreateOrder(ctx context.Context, method, phone, productID string) (*OrderResult, error) {
        tipe := MethodType(method)
        method = strings.ToLower(strings.TrimSpace(method))
        if method == "" {
                method = "gopay"
        }
        token, err := c.csrf(ctx)
        if err != nil {
                return nil, err
        }
        data, _ := json.Marshal(map[string]interface{}{
                "nomer":  phone,
                "produk": productID,
                "tipe":   tipe,
        })
        form := url.Values{}
        form.Set("hm_csrf_hash_name", token)
        form.Set("data", string(data))
        req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/Ewallet/detailOrder", strings.NewReader(form.Encode()))
        if err != nil {
                return nil, err
        }
        req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
        c.applyHeaders(req, c.baseURL+"/top-up-"+method)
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
        lower := strings.ToLower(text)
        if strings.Contains(lower, "csrf") && strings.Contains(lower, "expired") {
                return nil, fmt.Errorf("token CSRF kedaluwarsa — coba lagi")
        }
        if !strings.Contains(text, "payment-form") && !strings.Contains(text, "Detail Pembayaran") && !strings.Contains(lower, "qris") {
                if strings.Contains(text, "Masuk") || strings.Contains(lower, "login") {
                        return nil, ErrUnauthorized
                }
                return nil, fmt.Errorf("nomor tujuan atau produk ditolak hotelmurah — periksa kembali nomor %s", method)
        }
        reference := extractHiddenValue(text, "id_ord")
        if reference == "" {
                reference = extractHiddenValue(text, "idorder")
        }
        note := "Order " + method + " dibuat di hotelmurah — pembayaran QRIS terdeteksi otomatis."
        if reference != "" {
                note = "Order hotelmurah " + reference + " (" + method + ") dibuat — selesaikan pembayaran QRIS agar saldo terkirim."
        }
        return &OrderResult{Reference: reference, Note: note, Raw: truncate(text, 800)}, nil
}

// PaymentDetails mengambil halaman pembayaran order dan mengekstrak QRIS.
func (c *Client) PaymentDetails(ctx context.Context, reference string) (*PaymentDetail, error) {
        reference = strings.TrimSpace(reference)
        if reference == "" {
                return nil, fmt.Errorf("referensi order kosong")
        }
        endpoint := c.baseURL + "/Home/Detail_pembelian?apps=native&data=" + url.QueryEscape(reference)
        req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
        if err != nil {
                return nil, err
        }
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
        detail := &PaymentDetail{Reference: reference, Raw: truncate(text, 800)}
        detail.Amount = extractAmount(text)
        detail.QRISImageURL = extractQRImageURL(text)
        detail.QRISString = extractQRISPayload(text)
        if detail.QRISImageURL != "" || detail.QRISString != "" {
                detail.Instructions = "Scan QRIS di bawah dari aplikasi bank/e-wallet apa pun. Sistem memantau status pembayaran otomatis."
        } else {
                detail.Instructions = "QRIS belum terbaca dari halaman hotelmurah — buka halaman pembayaran dari notifikasi hotelmurah untuk membayar."
        }
        return detail, nil
}

// OrderStatus memeriksa status pembayaran/top-up order hotelmurah.
func (c *Client) OrderStatus(ctx context.Context, reference string) (*StatusResult, error) {
        reference = strings.TrimSpace(reference)
        if reference == "" {
                return nil, fmt.Errorf("referensi order kosong")
        }
        endpoint := c.baseURL + "/Home/Detail_pembelian?apps=native&data=" + url.QueryEscape(reference)
        req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
        if err != nil {
                return nil, err
        }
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
        text := strings.ToLower(string(body))
        result := &StatusResult{Reference: reference}
        successMarkers := []string{"status sukses", "transaksi sukses", "pembayaran berhasil", "lunas", "berhasil", "success", "selesai"}
        failMarkers := []string{"gagal", "expired", "kadaluarsa", "kedaluwarsa", "dibatalkan", "failed", "canceled", "cancelled"}
        for _, marker := range failMarkers {
                if strings.Contains(text, marker) && !strings.Contains(text, "belum"+marker) {
                        result.Failed = true
                        result.Note = "Status hotelmurah: " + marker
                        break
                }
        }
        if !result.Failed {
                for _, marker := range successMarkers {
                        if strings.Contains(text, marker) {
                                result.Paid = true
                                result.Note = "Status hotelmurah: " + marker
                                break
                        }
                }
        }
        if !result.Paid && !result.Failed {
                result.Note = "Menunggu pembayaran di hotelmurah"
        }
        return result, nil
}

// extractAmount mencari nominal pembayaran dalam HTML (Rp, harga, data-amount).
func extractAmount(html string) int64 {
        for _, marker := range []string{"data-amount=\"", "data-price=\"", "name=\"amount\" value=\"", "total_bayar", "nominal"} {
                if value := extractNumeric(html, marker); value > 0 {
                        return value
                }
        }
        idx := strings.Index(html, "Rp")
        for idx >= 0 && idx+30 < len(html) {
                segment := html[idx : idx+30]
                if value := parseIndoNumber(segment); value > 0 {
                        return value
                }
                next := strings.Index(html[idx+1:], "Rp")
                if next < 0 {
                        break
                }
                idx += next + 1
        }
        return 0
}

func extractNumeric(html, marker string) int64 {
        idx := strings.Index(html, marker)
        if idx < 0 {
                return 0
        }
        start := idx + len(marker)
        end := strings.Index(html[start:], "\"")
        if end < 0 || end > 40 {
                return 0
        }
        return parseIndoNumber(html[start : start+end])
}

func parseIndoNumber(value string) int64 {
        var digits strings.Builder
        for _, r := range value {
                if r >= '0' && r <= '9' {
                        digits.WriteRune(r)
                } else if r != '.' && r != ',' && r != ' ' {
                        if digits.Len() == 0 {
                                continue
                        }
                        break
                }
        }
        if digits.Len() == 0 || digits.Len() > 12 {
                return 0
        }
        result, err := strconv.ParseInt(digits.String(), 10, 64)
        if err != nil {
                return 0
        }
        return result
}

// extractQRImageURL mencari URL gambar QR (Midtrans/bri/qris) di halaman.
func extractQRImageURL(html string) string {
        lower := strings.ToLower(html)
        for _, needle := range []string{"qris", "qrcode", "qr-code", "qr_image", "snap-midtrans"} {
                idx := 0
                for {
                        pos := strings.Index(lower[idx:], needle)
                        if pos < 0 {
                                break
                        }
                        pos += idx
                        segment := html[max(pos-120, 0):min(pos+240, len(html))]
                        if urlValue := extractImgSrc(segment); urlValue != "" {
                                return urlValue
                        }
                        idx = pos + len(needle)
                        if idx >= len(lower) {
                                break
                        }
                }
        }
        return ""
}

func extractImgSrc(segment string) string {
        idx := strings.Index(segment, "<img")
        if idx < 0 {
                return ""
        }
        srcIdx := strings.Index(segment[idx:], "src=\"")
        if srcIdx < 0 {
                return ""
        }
        start := idx + srcIdx + 5
        end := strings.Index(segment[start:], "\"")
        if end < 0 || end > 500 {
                return ""
        }
        value := strings.TrimSpace(segment[start : start+end])
        if strings.HasPrefix(value, "http") || strings.HasPrefix(value, "/") || strings.HasPrefix(value, "data:image") {
                return value
        }
        return ""
}

// extractQRISPayload mencari string EMV QRIS mentah (diawali 000201) dalam HTML/JS.
func extractQRISPayload(html string) string {
        idx := strings.Index(html, "000201")
        if idx < 0 {
                return ""
        }
        segment := html[idx : min(idx+600, len(html))]
        end := len(segment)
        for i := len(segment) - 1; i >= 0; i-- {
                r := segment[i]
                if !(r >= '0' && r <= '9') && !(r >= 'A' && r <= 'Z') && !(r >= 'a' && r <= 'z') {
                        end = i
                        break
                }
                if i == 0 {
                        end = len(segment)
                }
        }
        payload := segment[:end]
        if len(payload) < 40 {
                return ""
        }
        return payload
}

func max(a, b int) int {
        if a > b {
                return a
        }
        return b
}
