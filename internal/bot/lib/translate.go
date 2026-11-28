package lib

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Translate translates text through Google's public web translation endpoint.
// It does not require or accept user credentials. Keep input bounded because
// the endpoint is intended for short interactive bot messages.
func Translate(ctx context.Context, text, source, target string) (string, error) {
	text = strings.TrimSpace(text)
	source, target = strings.TrimSpace(source), strings.TrimSpace(target)
	if text == "" {
		return "", fmt.Errorf("teks tidak boleh kosong")
	}
	if target == "" {
		return "", fmt.Errorf("bahasa tujuan wajib diisi")
	}
	if len([]rune(text)) > 4500 {
		return "", fmt.Errorf("teks terlalu panjang (maksimal 4500 karakter)")
	}
	if source == "" {
		source = "auto"
	}
	q := url.Values{}
	q.Set("client", "gtx")
	q.Set("sl", source)
	q.Set("tl", target)
	q.Set("dt", "t")
	q.Set("q", text)
	endpoint := "https://translate.googleapis.com/translate_a/single?" + q.Encode()
	if ctx == nil {
		ctx = context.Background()
	}
	req, err := newRequest(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("translation endpoint HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", err
	}
	var payload []any
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", fmt.Errorf("format respons translation tidak valid: %w", err)
	}
	if len(payload) == 0 {
		return "", fmt.Errorf("hasil terjemahan kosong")
	}
	segments, ok := payload[0].([]any)
	if !ok {
		return "", fmt.Errorf("segmen terjemahan tidak ditemukan")
	}
	var out strings.Builder
	for _, item := range segments {
		segment, ok := item.([]any)
		if !ok || len(segment) == 0 {
			continue
		}
		if part, ok := segment[0].(string); ok {
			out.WriteString(part)
		}
	}
	result := strings.TrimSpace(out.String())
	if result == "" {
		return "", fmt.Errorf("hasil terjemahan kosong")
	}
	return result, nil
}
