package security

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

type turnstileResponse struct {
	Success     bool     `json:"success"`
	Hostname    string   `json:"hostname"`
	Action      string   `json:"action"`
	ChallengeTS string   `json:"challenge_ts"`
	ErrorCodes  []string `json:"error-codes"`
}

// TurnstileVerifyURL endpoint siteverify — var agar dapat di-mock pada test.
var TurnstileVerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

// turnstileMaxAge: token Turnstile dianggap segar maksimal 5 menit sejak
// tantangan dibuat (Cloudflare sendiri menolak token replay/expired).
const turnstileMaxAge = 5 * time.Minute

func VerifyTurnstile(ctx context.Context, secret, token, remoteIP, expectedHost, expectedAction string) error {
	if secret == "" {
		return fmt.Errorf("turnstile is not configured")
	}
	form := url.Values{"secret": {secret}, "response": {token}}
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, TurnstileVerifyURL, nil)
	if err != nil {
		return err
	}
	req = req.WithContext(ctx)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	requestBody := strings.NewReader(form.Encode())
	req.Body = io.NopCloser(requestBody)
	req.ContentLength = int64(requestBody.Len())
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("verify turnstile: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("turnstile returned HTTP %d", resp.StatusCode)
	}
	var result turnstileResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("decode turnstile response: %w", err)
	}
	if !result.Success {
		return fmt.Errorf("turnstile rejected token: %v", result.ErrorCodes)
	}
	// Token kosong tidak pernah dianggap valid (defense in depth).
	if strings.TrimSpace(token) == "" {
		return fmt.Errorf("token verifikasi kosong")
	}
	// challenge_ts: tolak token kedaluwarsa (lebih tua dari turnstileMaxAge)
	// maupun bertimestamp jauh di masa depan.
	if ts, err := time.Parse(time.RFC3339, result.ChallengeTS); err == nil {
		skew := time.Since(ts)
		if skew > turnstileMaxAge {
			return fmt.Errorf("token verifikasi kedaluwarsa")
		}
		if skew < -turnstileMaxAge {
			return fmt.Errorf("timestamp verifikasi tidak wajar")
		}
	}
	if expectedHost != "" && !matchesExpectedHost(result.Hostname, expectedHost) {
		return fmt.Errorf("hostname verifikasi Cloudflare tidak cocok")
	}
	if expectedAction != "" && result.Action != expectedAction {
		return fmt.Errorf("action verifikasi Cloudflare tidak cocok")
	}
	return nil
}
func matchesExpectedHost(actual, expected string) bool {
	actual = strings.ToLower(strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(actual, "."), "")))
	if actual == "" {
		return false
	}
	if actual == "localhost" || actual == "127.0.0.1" || strings.HasSuffix(actual, ".localhost") {
		return true
	}
	for _, host := range strings.Split(expected, ",") {
		host = strings.ToLower(strings.TrimSpace(host))
		if host == "" {
			continue
		}
		if host == actual || strings.TrimPrefix(host, "www.") == strings.TrimPrefix(actual, "www.") {
			return true
		}
	}
	return false
}
