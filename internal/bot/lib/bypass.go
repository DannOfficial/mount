package lib

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var bypassUserAgents = []string{
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Safari/605.1.15",
	"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/123.0.0.0 Safari/537.36",
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:124.0) Gecko/20100101 Firefox/124.0",
	"Mozilla/5.0 (iPhone; CPU iPhone OS 17_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Mobile/15E148 Safari/604.1",
	"Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Mobile Safari/537.36",
}
var bypassHeaders = map[string]string{
	"Accept":                    "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8",
	"Accept-Language":           "en-US,en;q=0.9,id;q=0.8",
	"Cache-Control":             "no-cache",
	"Pragma":                    "no-cache",
	"Sec-Fetch-Dest":            "document",
	"Sec-Fetch-Mode":            "navigate",
	"Sec-Fetch-Site":            "none",
	"Sec-Fetch-User":            "?1",
	"Upgrade-Insecure-Requests": "1",
}

type BypassResult struct {
	Body     []byte
	Status   int
	FinalURL string
	UA       string
	Attempts int
}

func BypassFetch(ctx context.Context, targetURL string) (*BypassResult, error) {
	targetURL = strings.TrimSpace(targetURL)
	if targetURL == "" {
		return nil, fmt.Errorf("url kosong")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	referer := ""
	if i := strings.Index(targetURL, "://"); i > 0 {
		referer = targetURL[:i+3]
		if j := strings.Index(targetURL[i+3:], "/"); j >= 0 {
			referer += targetURL[i+3 : i+3+j]
		} else {
			referer = targetURL
		}
	}
	client := &http.Client{Timeout: 30 * time.Second}
	var last *BypassResult
	for i, ua := range bypassUserAgents {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", ua)
		for k, v := range bypassHeaders {
			req.Header.Set(k, v)
		}
		if referer != "" {
			req.Header.Set("Referer", referer)
		}
		resp, err := client.Do(req)
		if err != nil {
			last = &BypassResult{Status: 0, UA: ua, Attempts: i + 1}
			continue
		}
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		_ = resp.Body.Close()
		res := &BypassResult{Body: data, Status: resp.StatusCode, FinalURL: resp.Request.URL.String(), UA: ua, Attempts: i + 1}
		last = res
		if resp.StatusCode == http.StatusOK {
			return res, nil
		}
	}
	if last == nil {
		return nil, fmt.Errorf("semua upaya bypass gagal")
	}
	return last, nil
}
