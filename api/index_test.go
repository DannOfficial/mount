package handler

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// TestServerlessHandlerBootsFromSeed mensimulasikan cold-start Vercel:
// VERCEL=1, database di folder kosong (tmp), lalu setiap request harus
// dilayani oleh Handler lengkap dengan katalog dari seed ter-embed.
func TestServerlessHandlerBootsFromSeed(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("VERCEL", "1")
	t.Setenv("DB_PATH", filepath.Join(dir, "mount_store.db"))
	t.Setenv("UPLOADS_DIR", filepath.Join(dir, "uploads"))
	t.Setenv("APP_ENV", "development")
	t.Setenv("ADMIN_EMAIL", "")
	t.Setenv("ADMIN_PASSWORD", "")
	t.Setenv("TRUST_PROXY", "")
	t.Setenv("TRUSTED_PROXY_CIDRS", "")

	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		Handler(rec, req)
		return rec
	}

	rec := get("/healthz")
	if rec.Code != http.StatusOK {
		t.Fatalf("/healthz = %d, body: %s", rec.Code, rec.Body.String())
	}

	rec = get("/api/v1/products?page=1&per_page=1")
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/v1/products = %d, body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"total":`) || strings.Contains(body, `"total":0`) {
		t.Fatalf("katalog dari seed tidak termuat: %s", firstN(body, 300))
	}

	rec = get("/products")
	if rec.Code != http.StatusOK {
		t.Fatalf("/products = %d", rec.Code)
	}
	rec = get("/login")
	if rec.Code != http.StatusOK {
		t.Fatalf("/login = %d", rec.Code)
	}
}

func firstN(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
