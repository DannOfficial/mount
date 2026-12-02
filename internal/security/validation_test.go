package security

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNormalizePhoneValid(t *testing.T) {
	cases := []struct{ in, want string }{
		{"081234567890", "+6281234567890"},
		{"6281234567890", "+6281234567890"},
		{"+6281234567890", "+6281234567890"},
		{" 0812-3456-7890 ", "+6281234567890"},
		{"(0812) 3456 7890", "+6281234567890"},
	}
	for _, tc := range cases {
		got, err := NormalizePhone(tc.in)
		if err != nil {
			t.Fatalf("NormalizePhone(%q) err: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("NormalizePhone(%q) = %q, ingin %q", tc.in, got, tc.want)
		}
	}
}

func TestNormalizePhoneInvalid(t *testing.T) {
	for _, in := range []string{"", "abc", "12345", "08123456789012345678901234567890", "+62-abc"} {
		if _, err := NormalizePhone(in); err == nil {
			t.Fatalf("NormalizePhone(%q) harusnya error", in)
		}
	}
}

func serveTurnstile(t *testing.T, payload map[string]interface{}) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(payload)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestVerifyTurnstileSuccess(t *testing.T) {
	ts := time.Now().UTC().Format(time.RFC3339)
	server := serveTurnstile(t, map[string]interface{}{
		"success": true, "hostname": "www.mountstore.my.id", "action": "homepage", "challenge_ts": ts,
	})
	original := TurnstileVerifyURL
	TurnstileVerifyURL = server.URL
	t.Cleanup(func() { TurnstileVerifyURL = original })

	if err := VerifyTurnstile(context.Background(), "secret", "tok", "1.2.3.4", "www.mountstore.my.id", "homepage"); err != nil {
		t.Fatalf("verify sukses harus lolos: %v", err)
	}
}

func TestVerifyTurnstileRejectsUnverified(t *testing.T) {
	server := serveTurnstile(t, map[string]interface{}{"success": false, "error-codes": []string{"invalid-input-response"}})
	original := TurnstileVerifyURL
	TurnstileVerifyURL = server.URL
	t.Cleanup(func() { TurnstileVerifyURL = original })

	if err := VerifyTurnstile(context.Background(), "secret", "tok", "", "", ""); err == nil {
		t.Fatalf("token yang gagal verifikasi tidak boleh dianggap valid")
	}
}

func TestVerifyTurnstileRejectsExpired(t *testing.T) {
	ts := time.Now().UTC().Add(-10 * time.Minute).Format(time.RFC3339)
	server := serveTurnstile(t, map[string]interface{}{
		"success": true, "hostname": "www.mountstore.my.id", "action": "homepage", "challenge_ts": ts,
	})
	original := TurnstileVerifyURL
	TurnstileVerifyURL = server.URL
	t.Cleanup(func() { TurnstileVerifyURL = original })

	if err := VerifyTurnstile(context.Background(), "secret", "tok", "", "", ""); err == nil {
		t.Fatalf("token kedaluwarsa harus ditolak")
	}
}

func TestVerifyTurnstileHostnameMismatch(t *testing.T) {
	ts := time.Now().UTC().Format(time.RFC3339)
	server := serveTurnstile(t, map[string]interface{}{
		"success": true, "hostname": "evil.example.com", "action": "homepage", "challenge_ts": ts,
	})
	original := TurnstileVerifyURL
	TurnstileVerifyURL = server.URL
	t.Cleanup(func() { TurnstileVerifyURL = original })

	if err := VerifyTurnstile(context.Background(), "secret", "tok", "", "www.mountstore.my.id", "homepage"); err == nil {
		t.Fatalf("hostname tidak cocok harus ditolak")
	}
}

func TestVerifyTurnstileRejectsEmptyToken(t *testing.T) {
	if err := VerifyTurnstile(context.Background(), "secret", "   ", "", "", ""); err == nil {
		t.Fatalf("token kosong tidak boleh dianggap valid")
	}
}
