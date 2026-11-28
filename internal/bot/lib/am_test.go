package lib

import (
	"strings"
	"testing"
)

func TestParseAlightBody(t *testing.T) {
	const canonical = "https://alightcreative.com/am/share/u/UvCG6JO3HZdcPUFvLQERZCvcx4Z2/p/7ac85cc5-f3c0-4635-9449-78a9dd8964ef"
	// Fixture mirrors the real share page's <head> OG meta + thumbnail variants.
	body := `<!DOCTYPE html><html><head>
<title>- Alight Motion Project</title>
<meta property="og:title" content="" />
<meta property="og:type" content="website" />
<meta property="og:url" content="https://alightcreative.com/am/share/u/UvCG6JO3HZdcPUFvLQERZCvcx4Z2/p/7ac85cc5-f3c0-4635-9449-78a9dd8964ef" />
<meta property="og:image" content="https://firebasestorage.googleapis.com/v0/b/alight-creative.appspot.com/o/share%2Fu%2FUvCG6JO3HZdcPUFvLQERZCvcx4Z2%2Fp%2F7ac85cc5-f3c0-4635-9449-78a9dd8964ef%2Fthumb-small.jpg?alt=media&token=97b6139a" />
<meta property="og:description" content="This Alight Motion package contains 1 project, total 7.6 MB." />
<meta property="og:site_name" content="Alight Motion" />
<img src="https://firebasestorage.googleapis.com/v0/b/alight-creative.appspot.com/o/share%2Fu%2FUvCG6JO3HZdcPUFvLQERZCvcx4Z2%2Fp%2F7ac85cc5-f3c0-4635-9449-78a9dd8964ef%2Fthumb-med.jpg?alt=media&token=e1087e11">
<img src="https://firebasestorage.googleapis.com/v0/b/alight-creative.appspot.com/o/share%2Fu%2FUvCG6JO3HZdcPUFvLQERZCvcx4Z2%2Fp%2F7ac85cc5-f3c0-4635-9449-78a9dd8964ef%2Fthumb-tiny.jpg?alt=media&token=11707fd1">
<a class="button" href="https://alightcreative.com/am/share/u/UvCG6JO3HZdcPUFvLQERZCvcx4Z2/p/7ac85cc5-f3c0-4635-9449-78a9dd8964ef">Import Package</a>
</head><body></body></html>`

	r := parseAlightBody(body, canonical)
	if r.User != "UvCG6JO3HZdcPUFvLQERZCvcx4Z2" {
		t.Errorf("User = %q", r.User)
	}
	if r.ProjectID != "7ac85cc5-f3c0-4635-9449-78a9dd8964ef" {
		t.Errorf("ProjectID = %q", r.ProjectID)
	}
	if r.Title != "" {
		t.Errorf("Title = %q (want )", r.Title)
	}
	if r.PackageSize != "7.6 MB" {
		t.Errorf("PackageSize = %q (want 7.6 MB)", r.PackageSize)
	}
	if r.ProjectCount != "1" {
		t.Errorf("ProjectCount = %q (want 1)", r.ProjectCount)
	}
	if r.SiteName != "Alight Motion" {
		t.Errorf("SiteName = %q", r.SiteName)
	}
	if r.Thumbnail == "" || !strings.Contains(r.Thumbnail, "thumb-small.jpg") {
		t.Errorf("Thumbnail = %q", r.Thumbnail)
	}
	if !strings.Contains(r.ThumbnailMed, "thumb-med.jpg") {
		t.Errorf("ThumbnailMed = %q", r.ThumbnailMed)
	}
	if !strings.Contains(r.ThumbnailTiny, "thumb-tiny.jpg") {
		t.Errorf("ThumbnailTiny = %q", r.ThumbnailTiny)
	}
	if !strings.Contains(r.ImportURL, "alightcreative.com/am/share") {
		t.Errorf("ImportURL = %q", r.ImportURL)
	}
	t.Logf("parsed card:\n%s", FormatAlightShare(r))
}

func TestAlightNormalize(t *testing.T) {
	cases := []struct {
		in   string
		ok   bool
		want string
	}{
		{"https://alightcreative.com/am/share/u/UvCG6JO3HZdcPUFvLQERZCvcx4Z2/p/7ac85cc5-f3c0-4635-9449-78a9dd8964ef", true, "https://alightcreative.com/am/share/u/UvCG6JO3HZdcPUFvLQERZCvcx4Z2/p/7ac85cc5-f3c0-4635-9449-78a9dd8964ef"},
		{"alightmotion.com/am/share/u/ABC123/p/11111111-2222-3333-4444-555555555555", true, "https://alightcreative.com/am/share/u/ABC123/p/11111111-2222-3333-4444-555555555555"},
		{"https://example.com/foo", false, ""},
		{"", false, ""},
	}
	for _, tc := range cases {
		got, err := AlightNormalizeShareURL(tc.in)
		if tc.ok && err != nil {
			t.Errorf("normalize(%q) err: %v", tc.in, err)
			continue
		}
		if !tc.ok && err == nil {
			t.Errorf("normalize(%q) expected error, got %q", tc.in, got)
			continue
		}
		if tc.ok && got != tc.want {
			t.Errorf("normalize(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
