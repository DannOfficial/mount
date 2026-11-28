package lib

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// ScrapeResult is a normalized result shared by the lightweight public scrapers.
type ScrapeResult struct {
	Title     string `json:"title,omitempty"`
	URL       string `json:"url,omitempty"`
	Thumbnail string `json:"thumbnail,omitempty"`
	Author    string `json:"author,omitempty"`
	Quality   string `json:"quality,omitempty"`
	Size      string `json:"size,omitempty"`
}

// ScrapeTikTok is the Go replacement for the legacy JavaScript tiktok(url).
// It resolves public TikTok posts and uses the TikWM fallback when the embed changes.
func ScrapeTikTok(ctx context.Context, rawURL string) (*TikTokMetadataResult, error) {
	return TikTokMetadata(ctx, rawURL)
}

// ScrapeTikTokSearch searches public TikTok videos through the TikWM feed endpoint.
func ScrapeTikTokSearch(ctx context.Context, query string, count int) ([]ScrapeResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("query TikTok tidak boleh kosong")
	}
	if count < 1 || count > 20 {
		count = 10
	}
	form := url.Values{"keywords": {query}, "count": {fmt.Sprint(count)}, "cursor": {"0"}, "HD": {"1"}}
	req, err := newRequest(ctx, http.MethodPost, "https://tikwm.com/api/feed/search", bytes.NewBufferString(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	req.Header.Set("User-Agent", tiktokUserAgent)
	req.Header.Set("Cookie", "current_language=en")
	resp, err := scrapeHTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var payload struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			Videos []struct {
				Title  string `json:"title"`
				Cover  string `json:"cover"`
				Play   string `json:"play"`
				WMPlay string `json:"wmplay"`
				Author struct {
					UniqueID string `json:"unique_id"`
				} `json:"author"`
			} `json:"videos"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&payload); err != nil {
		return nil, fmt.Errorf("decode TikWM search: %w", err)
	}
	if payload.Code != 0 {
		return nil, fmt.Errorf("TikWM search: %s", payload.Msg)
	}
	out := make([]ScrapeResult, 0, len(payload.Data.Videos))
	for _, v := range payload.Data.Videos {
		link := v.Play
		if link == "" {
			link = v.WMPlay
		}
		out = append(out, ScrapeResult{Title: v.Title, URL: link, Thumbnail: v.Cover, Author: v.Author.UniqueID})
	}
	if len(out) == 0 {
		return nil, errors.New("video TikTok tidak ditemukan")
	}
	return out, nil
}

// ScrapeInstagram uses the public HTML endpoint from the legacy scraper.
// The endpoint is third-party and may change; no login cookie is embedded.
func ScrapeInstagram(ctx context.Context, rawURL string) ([]ScrapeResult, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme != "https" || (u.Hostname() != "instagram.com" && !strings.HasSuffix(u.Hostname(), ".instagram.com")) {
		return nil, errors.New("URL Instagram publik tidak valid")
	}
	form := url.Values{"recaptchaToken": {""}, "q": {rawURL}, "t": {"media"}, "lang": {"en"}}
	req, err := newRequest(ctx, http.MethodPost, "https://v3.igdownloader.app/api/ajaxSearch", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	req.Header.Set("User-Agent", tiktokUserAgent)
	resp, err := scrapeHTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var payload struct {
		Data string `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&payload); err != nil {
		return nil, err
	}
	if payload.Data == "" {
		return nil, errors.New("Instagram tidak mengembalikan media publik")
	}
	// HTML extraction is intentionally conservative; href/src are decoded from quoted attributes.
	links := regexp.MustCompile(`(?is)<a[^>]+href=["']([^"']+)["'][^>]*>`).FindAllStringSubmatch(payload.Data, 20)
	images := regexp.MustCompile(`(?is)<img[^>]+src=["']([^"']+)["']`).FindAllStringSubmatch(payload.Data, 20)
	out := make([]ScrapeResult, 0, len(links))
	for i, m := range links {
		item := ScrapeResult{URL: htmlUnescape(m[1])}
		if i < len(images) {
			item.Thumbnail = htmlUnescape(images[i][1])
		}
		if item.URL != "" {
			out = append(out, item)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("tautan unduhan Instagram tidak ditemukan; endpoint mungkin berubah")
	}
	return out, nil
}

// ScrapeYouTube returns downloadable quality rows from the public yt1d analyzer.
// Some providers require browser challenges; the function returns a clear error in that case.
func ScrapeYouTube(ctx context.Context, rawURL string) ([]ScrapeResult, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme != "https" || (u.Hostname() != "youtube.com" && u.Hostname() != "www.youtube.com" && u.Hostname() != "youtu.be") {
		return nil, errors.New("URL YouTube tidak valid")
	}
	form := url.Values{"url": {rawURL}, "ajax": {"1"}, "lang": {"en"}}
	req, err := newRequest(ctx, http.MethodPost, "https://yt1d.com/mates/en/analyze/ajax?retry=undefined&platform=youtube", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("User-Agent", tiktokUserAgent)
	resp, err := scrapeHTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var payload struct {
		Result string `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&payload); err != nil {
		return nil, err
	}
	if payload.Result == "" {
		return nil, errors.New("provider YouTube tidak mengembalikan hasil")
	}
	rows := regexp.MustCompile(`(?is)<tr[^>]*>(.*?)</tr>`).FindAllStringSubmatch(payload.Result, 50)
	cell := regexp.MustCompile(`(?is)<td[^>]*>(.*?)</td>`)
	anchor := regexp.MustCompile(`(?is)<a[^>]+href=["']([^"']+)["']`)
	tag := regexp.MustCompile(`(?s)<[^>]+>`)
	out := make([]ScrapeResult, 0, len(rows))
	for _, row := range rows {
		cells := cell.FindAllStringSubmatch(row[1], -1)
		if len(cells) < 3 {
			continue
		}
		links := anchor.FindStringSubmatch(cells[2][1])
		if len(links) < 2 {
			continue
		}
		out = append(out, ScrapeResult{
			Quality: strings.TrimSpace(tag.ReplaceAllString(cells[0][1], "")),
			Size:    strings.TrimSpace(tag.ReplaceAllString(cells[1][1], "")),
			URL:     htmlUnescape(links[1]),
		})
	}
	if len(out) == 0 {
		return nil, errors.New("tautan unduhan YouTube tidak ditemukan; provider mungkin berubah")
	}
	return out, nil
}

func scrapeHTTPClient() *http.Client {
	return &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 6 {
			return errors.New("redirect terlalu banyak")
		}
		if req.URL.Scheme != "https" {
			return errors.New("redirect non-HTTPS ditolak")
		}
		return nil
	}}
}

func htmlUnescape(s string) string {
	replacer := strings.NewReplacer("&amp;", "&", "&#39;", "'", "&quot;", `"`, "&lt;", "<", "&gt;", ">")
	return replacer.Replace(s)
}
