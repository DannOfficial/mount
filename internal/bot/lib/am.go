package lib

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// AlightShareResult holds the metadata scraped from an Alight Motion share
// detail page (https://alightcreative.com/am/share/u/{user}/p/{project}). The
// share page is a static HTML card with OpenGraph meta + Firebase thumbnail
// variants; ScrapeAlightShare fetches it via the UA-rotating bypass and extracts
// every field the page exposes, turning the detail URL into a search-style result.
type AlightShareResult struct {
	URL           string `json:"url"`
	User          string `json:"user"`
	ProjectID     string `json:"project_id"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	SiteName      string `json:"site_name"`
	Thumbnail     string `json:"thumbnail"`
	ThumbnailMed  string `json:"thumbnail_med"`
	ThumbnailTiny string `json:"thumbnail_tiny"`
	ProjectCount  string `json:"project_count,omitempty"`
	PackageSize   string `json:"package_size,omitempty"`
	ImportURL     string `json:"import_url,omitempty"`
	FetchedAt     string `json:"fetched_at"`
	Source        string `json:"source"`
}

// alightShareRe extracts the user id and project id from a share URL. The /u/
// segment is an opaque user string; /p/ is a UUID.
var alightShareRe = regexp.MustCompile(`alight(?:creative|motion)\.com/am/share/u/([A-Za-z0-9_-]+)/p/([0-9a-fA-F-]+)`)

// ogRe captures the content of an OpenGraph / meta tag by property or name.
var ogRe = regexp.MustCompile(`(?i)<meta\s+[^>]*(?:property|name)=["']og:([a-z_:]+)["']\s+[^>]*content=["']([^"']*)["']`)

// thumbVariantRe finds the firebase thumbnail variants (med / tiny). The capture
// group yields only "med" or "tiny" so callers can switch on it directly.
// Firebase encodes the object path with %2F, so accept either "/" or "%2F"
// before the variant filename.
var thumbVariantRe = regexp.MustCompile(`https://firebasestorage\.googleapis\.com/v0/b/[^"'\s]+?(?:/|%2F)thumb-(med|tiny)\.jpg[^"'\s]*`)

// alightDescRe parses "contains N project(s), total X MB" from the description.
var alightDescRe = regexp.MustCompile(`(?i)contains\s+(\d+)\s+project(?:s)?,\s+total\s+([0-9.]+\s*[KMG]?B)`)

// AlightShareURLPattern returns the regex describing a valid Alight share URL.
func AlightShareURLPattern() *regexp.Regexp { return alightShareRe }

// AlightNormalizeShareURL accepts a share URL (or a bare /u/.../p/... path) and
// returns the canonical https://alightcreative.com/am/share/u/{user}/p/{project}
// URL, or an error if it does not match.
func AlightNormalizeShareURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("url kosong")
	}
	m := alightShareRe.FindStringSubmatch(raw)
	if m == nil {
		return "", fmt.Errorf("bukan URL share Alight Motion yang valid (harus berisi /am/share/u/{user}/p/{project})")
	}
	return "https://alightcreative.com/am/share/u/" + m[1] + "/p/" + m[2], nil
}

// ScrapeAlightShare fetches an Alight Motion share detail page through the
// UA-rotating bypass (lib.BypassFetch) and extracts its OpenGraph metadata +
// thumbnail variants. The detail URL thus works as a search result.
func ScrapeAlightShare(ctx context.Context, rawURL string) (*AlightShareResult, error) {
	canonical, err := AlightNormalizeShareURL(rawURL)
	if err != nil {
		return nil, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	res, err := BypassFetch(ctx, canonical)
	if err != nil {
		return nil, fmt.Errorf("fetch alight share: %w", err)
	}
	if res.Status != 0 && (res.Status < 200 || res.Status >= 300) {
		return nil, fmt.Errorf("alight share HTTP %d (coba ulang, situs membatasi bot)", res.Status)
	}
	body := string(res.Body)
	if strings.TrimSpace(body) == "" {
		return nil, fmt.Errorf("halaman alight kosong")
	}

	return parseAlightBody(body, canonical), nil
}

// parseAlightBody extracts AlightShareResult fields from the share page HTML.
// Split out from ScrapeAlightShare so the parser can be unit-tested offline
// (against a saved share page) without hitting the network.
func parseAlightBody(body, canonical string) *AlightShareResult {
	m := alightShareRe.FindStringSubmatch(canonical)
	user, project := "", ""
	if len(m) >= 3 {
		user, project = m[1], m[2]
	}
	result := &AlightShareResult{
		URL:       canonical,
		User:      user,
		ProjectID: project,
		SiteName:  "Alight Motion",
		FetchedAt: time.Now().UTC().Format(time.RFC3339),
		Source:    "alight_og_bypass",
	}

	// OpenGraph meta tags.
	for _, match := range ogRe.FindAllStringSubmatch(body, -1) {
		key := strings.ToLower(strings.TrimSpace(match[1]))
		val := strings.TrimSpace(match[2])
		if val == "" {
			continue
		}
		switch key {
		case "title":
			result.Title = val
		case "description":
			result.Description = val
		case "image":
			result.Thumbnail = val
		case "site_name":
			result.SiteName = val
		case "url":
			if result.URL == "" {
				result.URL = val
			}
		}
	}

	// <title> fallback (e.g. "<emoji> - Alight Motion Project"). After emoji
	// stripping the title may start with "- "; skip it so the title stays empty
	// (matching the og:title fallback expectation) instead of inheriting the
	// emoji placeholder text.
	if result.Title == "" {
		if t := findHTMLTitle(body); t != "" && !strings.HasPrefix(strings.TrimSpace(t), "-") {
			result.Title = t
		}
	}

	// Thumbnail variants (med / tiny) from the firebase storage URLs.
	seen := map[string]bool{}
	for _, match := range thumbVariantRe.FindAllStringSubmatch(body, -1) {
		full := match[0]
		variant := match[1]
		if seen[variant] {
			continue
		}
		seen[variant] = true
		switch variant {
		case "med":
			result.ThumbnailMed = full
		case "tiny":
			result.ThumbnailTiny = full
		}
	}
	if result.Thumbnail == "" && result.ThumbnailMed != "" {
		result.Thumbnail = result.ThumbnailMed
	}

	// Description -> project count + package size.
	if dm := alightDescRe.FindStringSubmatch(result.Description); dm != nil {
		result.ProjectCount = dm[1]
		result.PackageSize = dm[2]
	}

	// Import button href (often the share URL itself; recorded for completeness).
	if href := findImportHref(body); href != "" {
		result.ImportURL = href
	}

	return result
}

// FormatAlightShare renders an AlightShareResult as a WhatsApp-friendly card.
func FormatAlightShare(r *AlightShareResult) string {
	if r == nil {
		return "Alight Motion: tidak ada data."
	}
	var b strings.Builder
	b.WriteString("*ALIGHT MOTION PROJECT*\n")
	if r.Title != "" {
		b.WriteString("Judul: " + r.Title + "\n")
	}
	if r.SiteName != "" {
		b.WriteString("Sumber: " + r.SiteName + "\n")
	}
	if r.User != "" {
		b.WriteString("User: " + r.User + "\n")
	}
	if r.ProjectID != "" {
		b.WriteString("Project ID: " + r.ProjectID + "\n")
	}
	if r.ProjectCount != "" || r.PackageSize != "" {
		b.WriteString("Isi: " + nonEmptyStr(r.ProjectCount, "?") + " project · " + nonEmptyStr(r.PackageSize, "?") + "\n")
	}
	if r.Description != "" {
		b.WriteString("Deskripsi: " + r.Description + "\n")
	}
	if r.Thumbnail != "" {
		b.WriteString("Thumbnail: " + r.Thumbnail + "\n")
	}
	if r.ImportURL != "" && r.ImportURL != r.URL {
		b.WriteString("Import: " + r.ImportURL + "\n")
	}
	b.WriteString("URL: " + r.URL + "\n")
	b.WriteString("Catatan: paket .alight diimpor lewat aplikasi Alight Motion (tombol Import Package pada halaman).")
	return b.String()
}

func nonEmptyStr(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}

var (
	htmlTitleRe  = regexp.MustCompile(`(?is)<title>(.*?)</title>`)
	importHrefRe = regexp.MustCompile(`(?i)<a[^>]*class=["']button["'][^>]*href=["']([^"']+)["']`)
)

func findHTMLTitle(body string) string {
	m := htmlTitleRe.FindStringSubmatch(body)
	if len(m) < 2 {
		return ""
	}
	t := strings.TrimSpace(m[1])
	// Strip the " - Alight Motion Project" suffix to keep the real name.
	if i := strings.Index(t, " - Alight Motion"); i >= 0 {
		t = strings.TrimSpace(t[:i])
	}
	return t
}

func findImportHref(body string) string {
	m := importHrefRe.FindStringSubmatch(body)
	if len(m) < 2 {
		return ""
	}
	return strings.TrimSpace(m[1])
}
