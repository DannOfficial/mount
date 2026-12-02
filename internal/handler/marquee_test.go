package handler

import (
	"io/fs"
	"strings"
	"testing"

	"mountstore/web"
)

// TestBaseTemplateSingleMarqueePerPosition: base.html harus merender TEPAT
// SATU bar marquee header dan SATU footer — regresi untuk bug "marquee
// double" (duplikasi container/range menyebabkan teks tampil dua kali).
func TestBaseTemplateSingleMarqueePerPosition(t *testing.T) {
	raw, err := fs.ReadFile(web.FS, "templates/base.html")
	if err != nil {
		t.Fatalf("baca base.html: %v", err)
	}
	html := string(raw)

	// Satu bar header (announcement-bar tanpa footer-marquee).
	headerBars := strings.Count(html, `<div class="announcement-bar" role="marquee">`)
	if headerBars != 1 {
		t.Fatalf("bar marquee header = %d, ingin 1", headerBars)
	}
	// Satu bar footer.
	footerBars := strings.Count(html, `<div class="announcement-bar footer-marquee">`)
	if footerBars != 1 {
		t.Fatalf("bar marquee footer = %d, ingin 1", footerBars)
	}
	// Header merender set sekali saja (tidak ada pengulangan server-side).
	if strings.Count(html, "{{range .HeaderMarquees}}") != 1 {
		t.Fatalf("range HeaderMarquees harus tepat satu")
	}
	if strings.Count(html, "{{range .FooterMarquees}}") != 1 {
		t.Fatalf("range FooterMarquees harus tepat satu")
	}
	// Penanda inisialisasi JS tunggal per bar.
	if strings.Count(html, `data-marquee-track`) != 2 {
		t.Fatalf("data-marquee-track = %d, ingin 2 (header+footer)", strings.Count(html, `data-marquee-track`))
	}
}

// TestAppJsLoadsMarqueeCore: app.js memakai modul teruji MSMarqueeCore dan
// memasang penanda idempoten (data-marquee-ready) agar inisialisasi tidak
// dobel saat navigasi/refresh.
func TestAppJsLoadsMarqueeCore(t *testing.T) {
	raw, err := fs.ReadFile(web.FS, "static/js/app.js")
	if err != nil {
		t.Fatalf("baca app.js: %v", err)
	}
	js := string(raw)
	for _, marker := range []string{"MSMarqueeCore", "marqueeReady", "prefers-reduced-motion"} {
		if !strings.Contains(js, marker) {
			t.Fatalf("app.js kehilangan marker %s", marker)
		}
	}
	// Tidak boleh ada lagi loop penggandaan lama berbasis scrollWidth.
	if strings.Contains(js, "track.scrollWidth") {
		t.Fatalf("app.js masih memakai scrollWidth yang menipu (akar bug marquee double)")
	}
}

// TestRealtimeJsStripsFlashParams: realtime.js wajib membersihkan parameter
// flash (?success/?error/?notice) sebelum auto-reload agar alert tidak
// muncul dua kali (regresi bug "alert dobel" di Control Center).
func TestRealtimeJsStripsFlashParams(t *testing.T) {
	raw, err := fs.ReadFile(web.FS, "static/js/realtime.js")
	if err != nil {
		t.Fatalf("baca realtime.js: %v", err)
	}
	js := string(raw)
	for _, marker := range []string{"stripFlashParams", "lastToast", "safeToRefresh"} {
		if !strings.Contains(js, marker) {
			t.Fatalf("realtime.js kehilangan marker %s", marker)
		}
	}
}

// TestMarqueeFallbackItems: fallback header selalu tersedia dan tidak kosong.
func TestMarqueeFallbackItems(t *testing.T) {
	if len(marqueeFallbackItems) == 0 {
		t.Fatalf("fallback marquee kosong")
	}
	for _, item := range marqueeFallbackItems {
		if strings.TrimSpace(item.Text) == "" {
			t.Fatalf("fallback marquee berisi teks kosong")
		}
	}
}
