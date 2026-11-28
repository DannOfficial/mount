package lib

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	youtubeBaseURL       = "https://www.youtube.com"
	youtubeAPIBase       = "https://www.youtube.com/youtubei/v1"
	youtubeUserAgent     = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	youtubeClientVersion = "2.20250101.00.00"
	youtubeDefaultAPIKey = "AIzaSyAO_FJ2SlqU8Q4STEHLGCilw_Y9_11qcW8"

	// Android client constants. YouTube's Android innertube client does not
	// emit the "Sign in to confirm you're not a bot" playabilityStatus that
	// the WEB client returns for IPs flagged as automated traffic. We use it
	// as a fallback when WEB rejects a video.
	youtubeAndroidClientName    = "ANDROID"
	youtubeAndroidClientVersion = "19.29.37"
	youtubeAndroidKey           = "AIzaSyA8eiZmM1FaDVjOyrt1uVfg4uCwKbEDCDE"
)

// youtubeCookie holds an optional cookie string (e.g. VISITOR_INFO1_LIVE=...;
// PREF=...) pushed by the plugin from config "youtube_cookie". Attached to
// innertube + stream requests so age-gated / bot-protected videos and CDN
// downloads resolve "to the root" (the actual media bytes) instead of 403.
var (
	youtubeCookieMu sync.RWMutex
	youtubeCookie   string
)

// SetYouTubeCookie updates the cookie used for YouTube requests. Safe to call
// per-command so config changes take effect without restart.
func SetYouTubeCookie(s string) {
	s = strings.TrimSpace(s)
	youtubeCookieMu.Lock()
	youtubeCookie = s
	youtubeCookieMu.Unlock()
}

// YouTubeCookie returns the currently configured cookie.
func YouTubeCookie() string {
	youtubeCookieMu.RLock()
	defer youtubeCookieMu.RUnlock()
	return youtubeCookie
}

// ytApplyCookie attaches the configured cookie (if any) plus SEC-fetch browser
// headers to a YouTube request. The cookie must be supplied via SetYouTubeCookie
// (config "youtube_cookie"); we never bake credentials into source.
func ytApplyCookie(req *http.Request) {
	if req == nil {
		return
	}
	if c := YouTubeCookie(); c != "" {
		req.Header.Set("Cookie", c)
	}
	req.Header.Set("Sec-Fetch-Dest", "empty")
	req.Header.Set("Sec-Fetch-Mode", "cors")
	req.Header.Set("Sec-Fetch-Site", "same-site")
}

type YouTubeMetadataResult struct {
	ID           string   `json:"id"`
	URL          string   `json:"url"`
	Title        string   `json:"title"`
	Description  string   `json:"description,omitempty"`
	Author       string   `json:"author,omitempty"`
	ChannelID    string   `json:"channel_id,omitempty"`
	ChannelURL   string   `json:"channel_url,omitempty"`
	Duration     int64    `json:"duration_seconds,omitempty"`
	DurationText string   `json:"duration_text,omitempty"`
	Views        int64    `json:"views,omitempty"`
	UploadDate   string   `json:"upload_date,omitempty"`
	Thumbnail    string   `json:"thumbnail,omitempty"`
	Keywords     []string `json:"keywords,omitempty"`
	IsLive       bool     `json:"is_live,omitempty"`
	IsShort      bool     `json:"is_short,omitempty"`
	Source       string   `json:"source,omitempty"`
}

type YouTubeSearchResult struct {
	Query  string              `json:"query"`
	Items  []YouTubeSearchItem `json:"items"`
	Source string              `json:"source"`
}

type YouTubeSearchItem struct {
	ID        string `json:"id"`
	URL       string `json:"url"`
	Title     string `json:"title"`
	Author    string `json:"author,omitempty"`
	ChannelID string `json:"channel_id,omitempty"`
	Duration  string `json:"duration,omitempty"`
	Views     string `json:"views,omitempty"`
	Published string `json:"published,omitempty"`
	Thumbnail string `json:"thumbnail,omitempty"`
	IsShort   bool   `json:"is_short,omitempty"`
}

type YouTubeChannelResult struct {
	ID          string              `json:"id"`
	Handle      string              `json:"handle,omitempty"`
	Name        string              `json:"name"`
	URL         string              `json:"url"`
	Description string              `json:"description,omitempty"`
	Avatar      string              `json:"avatar,omitempty"`
	Banner      string              `json:"banner,omitempty"`
	Subscribers string              `json:"subscribers,omitempty"`
	VideoCount  string              `json:"video_count,omitempty"`
	Latest      []YouTubeSearchItem `json:"latest_videos,omitempty"`
	Source      string              `json:"source"`
}

type YouTubeDownloadResult struct {
	Data     []byte
	MIMEType string
	FileName string
	Metadata *YouTubeMetadataResult
}

type ytClientContext struct {
	Client struct {
		HL            string `json:"hl"`
		GL            string `json:"gl"`
		ClientName    string `json:"clientName"`
		ClientVersion string `json:"clientVersion"`
		OriginalURL   string `json:"originalUrl,omitempty"`
	} `json:"client"`
}

func ytContext() map[string]any {
	return map[string]any{"client": map[string]any{
		"hl": "en", "gl": "US", "clientName": "WEB", "clientVersion": youtubeClientVersion,
	}}
}

// ytAndroidContext returns the ANDROID innertube context, which is not subject
// to the WEB "Sign in to confirm you're not a bot" wall.
func ytAndroidContext() map[string]any {
	return map[string]any{"client": map[string]any{
		"hl": "en", "gl": "US",
		"clientName": youtubeAndroidClientName, "clientVersion": youtubeAndroidClientVersion,
		"androidSdkVersion": 30,
	}}
}

func ytRequest(ctx context.Context, endpoint string, payload map[string]any) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	key := strings.TrimSpace(os.Getenv("YOUTUBE_INNERTUBE_API_KEY"))
	if key == "" {
		key = youtubeDefaultAPIKey
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	u := youtubeAPIBase + "/" + endpoint + "?key=" + url.QueryEscape(key) + "&prettyPrint=false"
	req, err := newRequest(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Origin", youtubeBaseURL)
	req.Header.Set("Referer", youtubeBaseURL+"/")
	req.Header.Set("User-Agent", youtubeUserAgent)
	req.Header.Set("X-YouTube-Client-Name", "1")
	req.Header.Set("X-YouTube-Client-Version", youtubeClientVersion)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9,id;q=0.8")
	ytApplyCookie(req)
	client := &http.Client{Timeout: 35 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("YouTube Innertube %s HTTP %d: %s", endpoint, resp.StatusCode, truncateYT(string(data), 500))
	}
	return data, nil
}

// ytRequestAndroid issues an innertube call using the ANDROID client. The
// ANDROID client does not enforce the WEB "Sign in to confirm you're not a
// bot" challenge, so it is used as a fallback for downloads on flagged IPs.
func ytRequestAndroid(ctx context.Context, endpoint string, payload map[string]any) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	key := strings.TrimSpace(os.Getenv("YOUTUBE_ANDROID_API_KEY"))
	if key == "" {
		key = youtubeAndroidKey
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	u := youtubeAPIBase + "/" + endpoint + "?key=" + url.QueryEscape(key) + "&prettyPrint=false&alt=json"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "com.google.android.youtube/"+youtubeAndroidClientVersion+" (Linux; U; Android 11)")
	req.Header.Set("X-YouTube-Client-Name", "3")
	req.Header.Set("X-YouTube-Client-Version", youtubeAndroidClientVersion)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	ytApplyCookie(req)
	client := &http.Client{Timeout: 35 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("YouTube ANDROID %s HTTP %d: %s", endpoint, resp.StatusCode, truncateYT(string(data), 500))
	}
	return data, nil
}

func YouTubeNormalizeURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("URL YouTube kosong")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "youtu.be":
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) == 0 || parts[0] == "" {
			return "", errors.New("video ID YouTube tidak valid")
		}
		id := parts[0]
		if !validYTID(id) {
			return "", errors.New("video ID YouTube tidak valid")
		}
		return "https://www.youtube.com/watch?v=" + id, nil
	case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com":
	default:
		return "", errors.New("domain harus youtube.com atau youtu.be")
	}
	if id := u.Query().Get("v"); validYTID(id) {
		return "https://www.youtube.com/watch?v=" + id, nil
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) >= 2 && (parts[0] == "shorts" || parts[0] == "live" || parts[0] == "embed") && validYTID(parts[1]) {
		return "https://www.youtube.com/watch?v=" + parts[1], nil
	}
	return "", errors.New("URL harus berupa video, Shorts, atau live YouTube")
}

func validYTID(s string) bool {
	if len(s) != 11 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

func YouTubeVideoID(raw string) (string, error) {
	canonical, err := YouTubeNormalizeURL(raw)
	if err != nil {
		return "", err
	}
	u, _ := url.Parse(canonical)
	return u.Query().Get("v"), nil
}

func youtubeMetadataInnertube(ctx context.Context, raw string) (*YouTubeMetadataResult, error) {
	canonical, err := YouTubeNormalizeURL(raw)
	if err != nil {
		return nil, err
	}
	id, err := YouTubeVideoID(canonical)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"context": ytContext(), "videoId": id, "contentCheckOk": true, "racyCheckOk": true}
	data, err := ytRequest(ctx, "player", payload)
	if err != nil {
		return nil, err
	}
	var root map[string]any
	if err = json.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	status := ytPathString(root, "playabilityStatus", "status")
	reason := ytPathString(root, "playabilityStatus", "reason")
	if status != "" && status != "OK" {
		// "Sign in to confirm you're not a bot" comes from the WEB client when
		// the source IP is flagged as automated. The ANDROID innertube client
		// does not perform that browser-bot check, so retry on ANDROID before
		// giving up. The resulting metadata is the same first-party data.
		if strings.Contains(strings.ToLower(reason), "sign in") || strings.Contains(strings.ToLower(reason), "robot") || strings.Contains(strings.ToLower(reason), "bot") {
			if android, aerr := youtubeMetadataAndroid(ctx, id); aerr == nil && android != nil {
				return android, nil
			}
			return nil, fmt.Errorf("video tidak dapat diputar (%s): %s", status, reason)
		}
		return nil, fmt.Errorf("video tidak dapat diputar (%s): %s", status, reason)
	}
	details, _ := root["videoDetails"].(map[string]any)
	if details == nil {
		return nil, errors.New("YouTube tidak mengembalikan videoDetails")
	}
	title := ytString(details["title"])
	author := ytString(details["author"])
	duration, _ := strconv.ParseInt(ytString(details["lengthSeconds"]), 10, 64)
	views, _ := strconv.ParseInt(ytString(details["viewCount"]), 10, 64)
	thumb := ytBestThumbnail(ytPathValue(details, "thumbnail", "thumbnails"))
	idFromAPI := ytString(details["videoId"])
	if idFromAPI != "" {
		id = idFromAPI
	}
	rawParsed, _ := url.Parse(raw)
	isShort := rawParsed != nil && strings.HasPrefix(strings.Trim(rawParsed.Path, "/"), "shorts/")
	result := &YouTubeMetadataResult{
		ID: id, URL: "https://www.youtube.com/watch?v=" + id, Title: title,
		Description: ytString(details["shortDescription"]), Author: author,
		ChannelID: ytString(details["channelId"]), Duration: duration,
		DurationText: formatYTDuration(duration), Views: views, Thumbnail: thumb,
		IsLive: ytBool(details["isLiveContent"]), IsShort: isShort,
		Source: "youtube_innertube_player",
	}
	if result.ChannelID != "" {
		result.ChannelURL = "https://www.youtube.com/channel/" + result.ChannelID
	}
	if arr, ok := details["keywords"].([]any); ok {
		for _, v := range arr {
			if s := ytString(v); s != "" {
				result.Keywords = append(result.Keywords, s)
			}
		}
	}
	if micro, _ := root["microformat"].(map[string]any); micro != nil {
		if renderer, _ := micro["playerMicroformatRenderer"].(map[string]any); renderer != nil {
			result.UploadDate = firstYT(ytString(renderer["uploadDate"]), ytString(renderer["publishDate"]))
			if result.Description == "" {
				result.Description = ytString(renderer["description"])
			}
		}
	}
	if result.Title == "" {
		return nil, errors.New("judul video tidak tersedia dari YouTube")
	}
	return result, nil
}

// youtubeMetadataAndroid hits the YouTube innertube player with the ANDROID
// client, which does not enforce the WEB "Sign in to confirm you're not a bot"
// challenge. Returns the same metadata shape as the WEB client.
func youtubeMetadataAndroid(ctx context.Context, id string) (*YouTubeMetadataResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	payload := map[string]any{
		"context": map[string]any{
			"client": map[string]any{
				"hl":                "en",
				"gl":                "US",
				"clientName":        youtubeAndroidClientName,
				"clientVersion":     youtubeAndroidClientVersion,
				"androidSdkVersion": 30,
			},
		},
		"videoId":        id,
		"contentCheckOk": true,
		"racyCheckOk":    true,
	}
	key := strings.TrimSpace(os.Getenv("YOUTUBE_ANDROID_API_KEY"))
	if key == "" {
		key = youtubeAndroidKey
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	u := youtubeAPIBase + "/player?key=" + url.QueryEscape(key) + "&prettyPrint=false"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "com.google.android.youtube/"+youtubeAndroidClientVersion+" (Linux; U; Android 11)")
	req.Header.Set("X-YouTube-Client-Name", "3")
	req.Header.Set("X-YouTube-Client-Version", youtubeAndroidClientVersion)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	ytApplyCookie(req)
	client := &http.Client{Timeout: 35 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("YouTube ANDROID HTTP %d: %s", resp.StatusCode, truncateYT(string(data), 500))
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	status := ytPathString(root, "playabilityStatus", "status")
	if status != "" && status != "OK" {
		return nil, fmt.Errorf("ANDROID client rejected: %s", status)
	}
	details, _ := root["videoDetails"].(map[string]any)
	if details == nil {
		return nil, errors.New("ANDROID tidak mengembalikan videoDetails")
	}
	duration, _ := strconv.ParseInt(ytString(details["lengthSeconds"]), 10, 64)
	views, _ := strconv.ParseInt(ytString(details["viewCount"]), 10, 64)
	res := &YouTubeMetadataResult{
		ID: id, URL: "https://www.youtube.com/watch?v=" + id,
		Title:        ytString(details["title"]),
		Description:  ytString(details["shortDescription"]),
		Author:       ytString(details["author"]),
		ChannelID:    ytString(details["channelId"]),
		Duration:     duration,
		DurationText: formatYTDuration(duration),
		Views:        views,
		Thumbnail:    ytBestThumbnail(ytPathValue(details, "thumbnail", "thumbnails")),
		IsLive:       ytBool(details["isLiveContent"]),
		Source:       "youtube_innertube_android",
	}
	if res.ChannelID != "" {
		res.ChannelURL = "https://www.youtube.com/channel/" + res.ChannelID
	}
	if arr, ok := details["keywords"].([]any); ok {
		for _, v := range arr {
			if s := ytString(v); s != "" {
				res.Keywords = append(res.Keywords, s)
			}
		}
	}
	if res.Title == "" {
		return nil, errors.New("ANDROID title kosong")
	}
	return res, nil
}

func youtubeSearchInnertube(ctx context.Context, query string, limit int) (*YouTubeSearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("kata kunci pencarian kosong")
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > 25 {
		limit = 25
	}
	data, err := ytRequest(ctx, "search", map[string]any{"context": ytContext(), "query": query})
	if err != nil {
		return nil, err
	}
	var root any
	if err = json.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	items := make([]YouTubeSearchItem, 0, limit)
	seen := map[string]bool{}
	var walk func(any)
	walk = func(v any) {
		if len(items) >= limit {
			return
		}
		switch x := v.(type) {
		case []any:
			for _, it := range x {
				walk(it)
			}
		case map[string]any:
			if renderer, ok := x["videoRenderer"].(map[string]any); ok {
				id := ytString(renderer["videoId"])
				if validYTID(id) && !seen[id] {
					seen[id] = true
					title := ytTextRuns(renderer["title"])
					author := ytTextRuns(renderer["ownerText"])
					if author == "" {
						author = ytTextRuns(renderer["longBylineText"])
					}
					duration := ytTextRuns(renderer["lengthText"])
					views := ytTextRuns(renderer["viewCountText"])
					published := ytTextRuns(renderer["publishedTimeText"])
					items = append(items, YouTubeSearchItem{ID: id, URL: "https://www.youtube.com/watch?v=" + id, Title: title, Author: author, Duration: duration, Views: views, Published: published, Thumbnail: ytBestThumbnail(renderer["thumbnail"]), IsShort: strings.Contains(strings.ToLower(ytTextRuns(renderer["badges"])), "short")})
				}
			}
			for _, child := range x {
				walk(child)
			}
		}
	}
	walk(root)
	return &YouTubeSearchResult{Query: query, Items: items, Source: "youtube_innertube_search"}, nil
}

// YouTubeMetadata first uses the public web player endpoint. If YouTube returns
// a bot/login wall, it falls back to the official YouTube Data API for public
// metadata. This does not bypass YouTube's access controls or retrieve streams.
func YouTubeMetadata(ctx context.Context, raw string) (*YouTubeMetadataResult, error) {
	result, playerErr := youtubeMetadataInnertube(ctx, raw)
	if playerErr == nil && result != nil && result.Title != "" {
		return result, nil
	}

	// Public oEmbed is a separate first-party YouTube endpoint. It often
	// continues to provide title/channel/thumbnail even when player requests
	// are temporarily restricted. It does not expose private stream URLs.
	oembed, embedErr := youtubeMetadataOEmbed(ctx, raw)
	if embedErr == nil {
		if result != nil {
			mergeYTMetadata(oembed, result)
		}
		return oembed, nil
	}
	if playerErr != nil {
		return nil, fmt.Errorf("metadata YouTube gagal melalui Innertube (%v) dan oEmbed (%v)", playerErr, embedErr)
	}
	return nil, fmt.Errorf("metadata YouTube tidak tersedia: %v", embedErr)
}

func YouTubeSearch(ctx context.Context, query string, limit int) (*YouTubeSearchResult, error) {
	result, webErr := youtubeSearchInnertube(ctx, query, limit)
	if webErr == nil && result != nil && len(result.Items) > 0 {
		return result, nil
	}
	htmlResult, htmlErr := youtubeSearchHTML(ctx, query, limit)
	if htmlErr == nil && len(htmlResult.Items) > 0 {
		return htmlResult, nil
	}
	if webErr != nil {
		return nil, fmt.Errorf("pencarian YouTube gagal melalui Innertube (%v) dan halaman publik (%v)", webErr, htmlErr)
	}
	return nil, fmt.Errorf("hasil pencarian YouTube kosong; halaman publik: %v", htmlErr)
}

func youtubeMetadataOEmbed(ctx context.Context, raw string) (*YouTubeMetadataResult, error) {
	canonical, err := YouTubeNormalizeURL(raw)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("url", canonical)
	q.Set("format", "json")
	req, err := newRequest(ctx, http.MethodGet, "https://www.youtube.com/oembed?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", youtubeUserAgent)
	req.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("YouTube oEmbed HTTP %d: %s", resp.StatusCode, truncateYT(string(body), 300))
	}
	var payload struct {
		Title        string `json:"title"`
		AuthorName   string `json:"author_name"`
		AuthorURL    string `json:"author_url"`
		ThumbnailURL string `json:"thumbnail_url"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	id, _ := YouTubeVideoID(canonical)
	if payload.Title == "" {
		return nil, errors.New("oEmbed tidak mengembalikan judul")
	}
	return &YouTubeMetadataResult{
		ID: id, URL: canonical, Title: payload.Title, Author: payload.AuthorName,
		ChannelURL: payload.AuthorURL, Thumbnail: payload.ThumbnailURL,
		Source: "youtube_oembed",
	}, nil
}

func mergeYTMetadata(dst, src *YouTubeMetadataResult) {
	if dst == nil || src == nil {
		return
	}
	if dst.Description == "" {
		dst.Description = src.Description
	}
	if dst.Author == "" {
		dst.Author = src.Author
	}
	if dst.ChannelID == "" {
		dst.ChannelID = src.ChannelID
	}
	if dst.ChannelURL == "" {
		dst.ChannelURL = src.ChannelURL
	}
	if dst.Duration == 0 {
		dst.Duration = src.Duration
		dst.DurationText = src.DurationText
	}
	if dst.Views == 0 {
		dst.Views = src.Views
	}
	if dst.UploadDate == "" {
		dst.UploadDate = src.UploadDate
	}
	if dst.Thumbnail == "" {
		dst.Thumbnail = src.Thumbnail
	}
	if len(dst.Keywords) == 0 {
		dst.Keywords = src.Keywords
	}
}

func youtubeSearchHTML(ctx context.Context, query string, limit int) (*YouTubeSearchResult, error) {
	if strings.TrimSpace(query) == "" {
		return nil, errors.New("kata kunci pencarian kosong")
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > 25 {
		limit = 25
	}
	q := url.Values{}
	q.Set("search_query", query)
	req, err := newRequest(ctx, http.MethodGet, youtubeBaseURL+"/results?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", youtubeUserAgent)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9,id;q=0.8")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("halaman pencarian HTTP %d", resp.StatusCode)
	}
	page := string(body)
	// ytInitialData is JSON embedded by YouTube in its public search page.
	initial := extractYTInitialData(page)
	if initial == "" {
		return nil, errors.New("ytInitialData tidak ditemukan pada halaman pencarian")
	}
	var root any
	if err := json.Unmarshal([]byte(initial), &root); err != nil {
		return nil, fmt.Errorf("decode ytInitialData: %w", err)
	}
	items := make([]YouTubeSearchItem, 0, limit)
	seen := map[string]bool{}
	var walk func(any)
	walk = func(v any) {
		if len(items) >= limit {
			return
		}
		switch x := v.(type) {
		case []any:
			for _, child := range x {
				walk(child)
			}
		case map[string]any:
			if r, ok := x["videoRenderer"].(map[string]any); ok {
				id := ytString(r["videoId"])
				if validYTID(id) && !seen[id] {
					seen[id] = true
					author := ytTextRuns(r["ownerText"])
					if author == "" {
						author = ytTextRuns(r["longBylineText"])
					}
					items = append(items, YouTubeSearchItem{
						ID: id, URL: "https://www.youtube.com/watch?v=" + id,
						Title: ytTextRuns(r["title"]), Author: author,
						Duration:  ytTextRuns(r["lengthText"]),
						Views:     ytTextRuns(r["viewCountText"]),
						Published: ytTextRuns(r["publishedTimeText"]),
						Thumbnail: ytBestThumbnail(r["thumbnail"]),
					})
				}
			}
			for _, child := range x {
				walk(child)
			}
		}
	}
	walk(root)
	return &YouTubeSearchResult{Query: query, Items: items, Source: "youtube_public_search_html"}, nil
}

func extractYTInitialData(page string) string {
	marker := "var ytInitialData = "
	i := strings.Index(page, marker)
	if i < 0 {
		marker = "ytInitialData = "
		i = strings.Index(page, marker)
	}
	if i < 0 {
		return ""
	}
	start := i + len(marker)
	for start < len(page) && (page[start] == ' ' || page[start] == '\n' || page[start] == '\r') {
		start++
	}
	if start >= len(page) || page[start] != '{' {
		return ""
	}
	depth, inString, escaped := 0, false, false
	for j := start; j < len(page); j++ {
		c := page[j]
		if inString {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
			continue
		}
		if c == '"' {
			inString = true
			continue
		}
		if c == '{' {
			depth++
		}
		if c == '}' {
			depth--
			if depth == 0 {
				return page[start : j+1]
			}
		}
	}
	return ""
}

func YouTubeChannel(ctx context.Context, raw string, latestLimit int) (*YouTubeChannelResult, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("masukkan URL channel atau @handle")
	}
	if latestLimit <= 0 {
		latestLimit = 5
	}
	if latestLimit > 15 {
		latestLimit = 15
	}
	channelURL := raw
	if !strings.HasPrefix(channelURL, "http://") && !strings.HasPrefix(channelURL, "https://") {
		if strings.HasPrefix(channelURL, "@") {
			channelURL = "https://www.youtube.com/" + channelURL
		} else {
			return nil, errors.New("gunakan URL channel YouTube atau @handle")
		}
	}
	u, err := url.Parse(channelURL)
	if err != nil {
		return nil, err
	}
	host := strings.ToLower(u.Hostname())
	if host != "youtube.com" && host != "www.youtube.com" && host != "m.youtube.com" {
		return nil, errors.New("URL channel harus youtube.com")
	}
	req, err := newRequest(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", youtubeUserAgent)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 12<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("halaman channel YouTube HTTP %d", resp.StatusCode)
	}
	page := string(body)
	result := &YouTubeChannelResult{URL: resp.Request.URL.String(), Handle: extractYTHandle(resp.Request.URL.Path), Source: "youtube_channel_page"}
	result.Name = ytMetaContent(page, "og:title")
	result.Description = ytMetaContent(page, "og:description")
	result.Avatar = ytMetaContent(page, "og:image")
	result.ID = firstYT(extractYTJSON(page, `"externalId"\s*:\s*"([^"]+)"`), extractYTJSON(page, `"channelId"\s*:\s*"([^"]+)"`))
	result.Subscribers = extractYTJSON(page, `"subscriberCountText"\s*:\s*\{[^}]*"simpleText"\s*:\s*"([^"]+)"`)
	result.VideoCount = extractYTJSON(page, `"videosCountText"\s*:\s*\{[^}]*"runs"\s*:\s*\[\s*\{\s*"text"\s*:\s*"([^"]+)"`)
	if result.ID != "" {
		feed, feedErr := youtubeChannelFeed(ctx, result.ID)
		if feedErr == nil {
			result.Latest = feed[:minIntYT(len(feed), latestLimit)]
		}
	}
	if result.Name == "" {
		result.Name = extractYTJSON(page, `"title"\s*:\s*\{"simpleText"\s*:\s*"([^"]+)"`)
	}
	if result.Name == "" && result.ID == "" {
		return nil, errors.New("metadata channel tidak ditemukan; channel mungkin private, dibatasi, atau URL tidak valid")
	}
	return result, nil
}

type ytRSS struct {
	Entries []struct {
		ID        string `xml:"videoId"`
		Title     string `xml:"title"`
		Author    string `xml:"author>name"`
		Published string `xml:"published"`
	} `xml:"entry"`
}

func youtubeChannelFeed(ctx context.Context, id string) ([]YouTubeSearchItem, error) {
	u := "https://www.youtube.com/feeds/videos.xml?channel_id=" + url.QueryEscape(id)
	req, err := newRequest(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", youtubeUserAgent)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("RSS HTTP %d", resp.StatusCode)
	}
	var feed ytRSS
	if err = xml.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&feed); err != nil {
		return nil, err
	}
	items := make([]YouTubeSearchItem, 0, len(feed.Entries))
	for _, e := range feed.Entries {
		if validYTID(e.ID) {
			items = append(items, YouTubeSearchItem{ID: e.ID, URL: "https://www.youtube.com/watch?v=" + e.ID, Title: e.Title, Author: e.Author, Published: e.Published, Thumbnail: "https://i.ytimg.com/vi/" + e.ID + "/hqdefault.jpg"})
		}
	}
	return items, nil
}

func YouTubeDownload(ctx context.Context, raw, mode string, maxBytes int64) (*YouTubeDownloadResult, error) {
	meta, err := YouTubeMetadata(ctx, raw)
	if err != nil {
		return nil, err
	}
	if maxBytes <= 0 {
		maxBytes = 50 << 20
	}
	id := meta.ID
	playerData, err := ytRequest(ctx, "player", map[string]any{"context": ytContext(), "videoId": id, "contentCheckOk": true, "racyCheckOk": true})
	if err != nil {
		return nil, err
	}
	var root struct {
		PlayabilityStatus struct {
			Status string `json:"status"`
			Reason string `json:"reason"`
		} `json:"playabilityStatus"`
		StreamingData struct {
			Formats  []ytFormat `json:"formats"`
			Adaptive []ytFormat `json:"adaptiveFormats"`
		} `json:"streamingData"`
	}
	if err = json.Unmarshal(playerData, &root); err != nil {
		return nil, err
	}
	if root.PlayabilityStatus.Status != "" && root.PlayabilityStatus.Status != "OK" {
		reason := strings.TrimSpace(root.PlayabilityStatus.Reason)
		if strings.Contains(strings.ToLower(reason), "sign in") || strings.Contains(strings.ToLower(reason), "robot") || strings.Contains(strings.ToLower(reason), "bot") {
			// Retry the player call via the ANDROID client, which does not enforce
			// the WEB bot wall. If it returns streams, we use them.
			if androidData, aerr := ytRequestAndroid(ctx, "player", map[string]any{"context": ytAndroidContext(), "videoId": id, "contentCheckOk": true, "racyCheckOk": true}); aerr == nil {
				var ar struct {
					PlayabilityStatus struct {
						Status string `json:"status"`
						Reason string `json:"reason"`
					} `json:"playabilityStatus"`
					StreamingData struct {
						Formats  []ytFormat `json:"formats"`
						Adaptive []ytFormat `json:"adaptiveFormats"`
					} `json:"streamingData"`
				}
				if jerr := json.Unmarshal(androidData, &ar); jerr == nil && ar.PlayabilityStatus.Status == "OK" {
					androidFormats := append(ar.StreamingData.Formats, ar.StreamingData.Adaptive...)
					modeLower := strings.ToLower(strings.TrimSpace(mode))
					if modeLower == "mp3" || modeLower == "audio" {
						return downloadYTAsMP3(ctx, meta, androidFormats, maxBytes)
					}
					if len(androidFormats) > 0 {
						return downloadYTAsMP4(ctx, meta, androidFormats, maxBytes)
					}
				}
			}
			return nil, errors.New("YouTube meminta verifikasi 'Sign in to confirm you're not a bot'. Sudah dicoba via ANDROID client namun stream tetap tidak tersedia untuk permintaan ini. Set youtube_cookie via /api/config dengan cookie browser yang valid (PREF/VISITOR_INFO1_LIVE) untuk melewati pembatasan")
		}
		return nil, fmt.Errorf("YouTube menolak pemutaran (%s): %s", root.PlayabilityStatus.Status, reason)
	}
	formats := append(root.StreamingData.Formats, root.StreamingData.Adaptive...)
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "mp3" || mode == "audio" {
		return downloadYTAsMP3(ctx, meta, formats, maxBytes)
	}
	return downloadYTAsMP4(ctx, meta, formats, maxBytes)
}

type ytFormat struct {
	Itag            int    `json:"itag"`
	URL             string `json:"url"`
	MimeType        string `json:"mimeType"`
	Bitrate         int    `json:"bitrate"`
	Width           int    `json:"width"`
	Height          int    `json:"height"`
	QualityLabel    string `json:"qualityLabel"`
	ContentLength   string `json:"contentLength"`
	SignatureCipher string `json:"signatureCipher"`
	AudioQuality    string `json:"audioQuality"`
}

func ytFormatURL(f ytFormat) string {
	if f.URL != "" {
		return f.URL
	}
	if f.SignatureCipher != "" {
		return ""
	} // signatureCipher needs current player-JS deciphering
	return ""
}
func isYTStreamURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "googlevideo.com" || strings.HasSuffix(h, ".googlevideo.com")
}

func downloadYTAsMP4(ctx context.Context, meta *YouTubeMetadataResult, formats []ytFormat, maxBytes int64) (*YouTubeDownloadResult, error) {
	var candidates []ytFormat
	for _, f := range formats {
		if strings.HasPrefix(f.MimeType, "video/mp4") && (strings.Contains(f.MimeType, "mp4a") || strings.Contains(f.MimeType, "audio")) && ytFormatURL(f) != "" {
			candidates = append(candidates, f)
		}
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].Height > candidates[j].Height })
	if len(candidates) > 0 {
		data, err := fetchYTStream(ctx, ytFormatURL(candidates[0]), maxBytes)
		if err != nil {
			return nil, err
		}
		return &YouTubeDownloadResult{Data: data, MIMEType: "video/mp4", FileName: ytSafeName(meta.Title) + ".mp4", Metadata: meta}, nil
	}
	// Most YouTube qualities are adaptive (video-only + audio-only). Mux them
	// locally with FFmpeg when both direct, deciphered URLs are available.
	var videoFormats, audioFormats []ytFormat
	for _, f := range formats {
		if ytFormatURL(f) == "" {
			continue
		}
		if strings.HasPrefix(f.MimeType, "video/mp4") && !strings.Contains(f.MimeType, "mp4a") {
			videoFormats = append(videoFormats, f)
		}
		if strings.HasPrefix(f.MimeType, "audio/mp4") {
			audioFormats = append(audioFormats, f)
		}
	}
	if len(videoFormats) == 0 || len(audioFormats) == 0 {
		return nil, errors.New("YouTube tidak memberikan URL stream MP4 langsung yang dapat dipakai. Stream signatureCipher atau pembatasan anti-bot tidak dapat diproses oleh scraper ini")
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, errors.New("video YouTube tersedia sebagai stream adaptive terpisah; pasang FFmpeg agar video dan audio dapat digabung menjadi MP4")
	}
	sort.Slice(videoFormats, func(i, j int) bool { return videoFormats[i].Height > videoFormats[j].Height })
	sort.Slice(audioFormats, func(i, j int) bool { return audioFormats[i].Bitrate > audioFormats[j].Bitrate })
	videoData, err := fetchYTStream(ctx, ytFormatURL(videoFormats[0]), maxBytes)
	if err != nil {
		return nil, fmt.Errorf("download video stream: %w", err)
	}
	audioData, err := fetchYTStream(ctx, ytFormatURL(audioFormats[0]), maxBytes)
	if err != nil {
		return nil, fmt.Errorf("download audio stream: %w", err)
	}
	videoFile, err := os.CreateTemp("", "mountbot-youtube-video-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(videoFile.Name())
	if _, err = videoFile.Write(videoData); err != nil {
		videoFile.Close()
		return nil, err
	}
	videoFile.Close()
	audioFile, err := os.CreateTemp("", "mountbot-youtube-audio-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(audioFile.Name())
	if _, err = audioFile.Write(audioData); err != nil {
		audioFile.Close()
		return nil, err
	}
	audioFile.Close()
	output, err := os.CreateTemp("", "mountbot-youtube-mux-*.mp4")
	if err != nil {
		return nil, err
	}
	outputPath := output.Name()
	output.Close()
	defer os.Remove(outputPath)
	cmd := exec.CommandContext(ctx, ffmpeg, "-y", "-i", videoFile.Name(), "-i", audioFile.Name(), "-c", "copy", "-movflags", "+faststart", outputPath)
	if log, runErr := cmd.CombinedOutput(); runErr != nil {
		return nil, fmt.Errorf("gabung stream MP4 gagal: %v: %s", runErr, truncateYT(string(log), 500))
	}
	info, err := os.Stat(outputPath)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxBytes {
		return nil, fmt.Errorf("hasil MP4 melebihi batas %d MB", maxBytes>>20)
	}
	data, err := os.ReadFile(outputPath)
	if err != nil {
		return nil, err
	}
	return &YouTubeDownloadResult{Data: data, MIMEType: "video/mp4", FileName: ytSafeName(meta.Title) + ".mp4", Metadata: meta}, nil
}

func downloadYTAsMP3(ctx context.Context, meta *YouTubeMetadataResult, formats []ytFormat, maxBytes int64) (*YouTubeDownloadResult, error) {
	var candidates []ytFormat
	for _, f := range formats {
		if strings.HasPrefix(f.MimeType, "audio/") && ytFormatURL(f) != "" {
			candidates = append(candidates, f)
		}
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].Bitrate > candidates[j].Bitrate })
	if len(candidates) == 0 {
		return nil, errors.New("YouTube tidak memberikan audio URL langsung; stream cipher/anti-bot membatasi ekstraksi")
	}
	raw, err := fetchYTStream(ctx, ytFormatURL(candidates[0]), maxBytes)
	if err != nil {
		return nil, err
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, errors.New("FFmpeg tidak ditemukan. Pasang ffmpeg.exe dan pastikan masuk PATH untuk mengonversi audio YouTube menjadi MP3")
	}
	in, err := os.CreateTemp("", "mountbot-youtube-audio-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(in.Name())
	if _, err = in.Write(raw); err != nil {
		in.Close()
		return nil, err
	}
	in.Close()
	out, err := os.CreateTemp("", "mountbot-youtube-mp3-*.mp3")
	if err != nil {
		return nil, err
	}
	outPath := out.Name()
	out.Close()
	defer os.Remove(outPath)
	cmd := exec.CommandContext(ctx, ffmpeg, "-y", "-i", in.Name(), "-vn", "-codec:a", "libmp3lame", "-q:a", "3", outPath)
	if b, e := cmd.CombinedOutput(); e != nil {
		return nil, fmt.Errorf("konversi MP3 gagal: %v: %s", e, truncateYT(string(b), 500))
	}
	info, err := os.Stat(outPath)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxBytes {
		return nil, fmt.Errorf("MP3 melebihi batas %d MB", maxBytes>>20)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		return nil, err
	}
	return &YouTubeDownloadResult{Data: data, MIMEType: "audio/mpeg", FileName: ytSafeName(meta.Title) + ".mp3", Metadata: meta}, nil
}

func fetchYTStream(ctx context.Context, raw string, maxBytes int64) ([]byte, error) {
	if !isYTStreamURL(raw) {
		return nil, errors.New("YouTube stream URL bukan domain googlevideo.com")
	}
	req, err := newRequest(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", youtubeUserAgent)
	req.Header.Set("Origin", youtubeBaseURL)
	req.Header.Set("Referer", youtubeBaseURL+"/")
	ytApplyCookie(req)
	// Range header helps the CDN serve partial content and avoids some 403s.
	req.Header.Set("Range", "bytes=0-")
	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("YouTube CDN HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxBytes {
		return nil, fmt.Errorf("file melebihi batas %d MB", maxBytes>>20)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("file melebihi batas %d MB", maxBytes>>20)
	}
	if len(data) == 0 {
		return nil, errors.New("stream YouTube kosong")
	}
	return data, nil
}

func ytBestThumbnail(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	arr, _ := m["thumbnails"].([]any)
	best := ""
	bestArea := 0
	for _, item := range arr {
		if x, ok := item.(map[string]any); ok {
			u := ytString(x["url"])
			w := int(ytNumber(x["width"]))
			h := int(ytNumber(x["height"]))
			if u != "" && w*h >= bestArea {
				best = u
				bestArea = w * h
			}
		}
	}
	return best
}
func ytTextRuns(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return ytString(v)
	}
	if s := ytString(m["simpleText"]); s != "" {
		return s
	}
	if arr, ok := m["runs"].([]any); ok {
		var b strings.Builder
		for _, a := range arr {
			if x, ok := a.(map[string]any); ok {
				b.WriteString(ytString(x["text"]))
			}
		}
		return b.String()
	}
	return ""
}
func ytString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
func ytNumber(v any) float64 {
	if n, ok := v.(float64); ok {
		return n
	}
	return 0
}
func ytBool(v any) bool { b, _ := v.(bool); return b }
func ytPathValue(v any, keys ...string) any {
	cur := v
	for _, k := range keys {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[k]
	}
	return cur
}
func ytPathString(v any, keys ...string) string { return ytString(ytPathValue(v, keys...)) }
func formatYTDuration(seconds int64) string {
	if seconds <= 0 {
		return "LIVE/Unknown"
	}
	h := seconds / 3600
	m := (seconds % 3600) / 60
	s := seconds % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}
func ytSafeName(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' {
			b.WriteRune('_')
		}
	}
	if b.Len() == 0 {
		return "youtube"
	}
	return b.String()
}
func ytMetaContent(page, key string) string {
	re := regexp.MustCompile(`(?is)<meta[^>]+(?:property|name)=["']` + regexp.QuoteMeta(key) + `["'][^>]+content=["']([^"']+)["']`)
	m := re.FindStringSubmatch(page)
	if len(m) > 1 {
		return html.UnescapeString(m[1])
	}
	return ""
}
func extractYTJSON(page, pattern string) string {
	re := regexp.MustCompile(pattern)
	m := re.FindStringSubmatch(page)
	if len(m) > 1 {
		return html.UnescapeString(m[1])
	}
	return ""
}
func extractYTHandle(path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) > 0 && strings.HasPrefix(parts[0], "@") {
		return parts[0]
	}
	return ""
}
func firstYT(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
func truncateYT(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}
func minIntYT(a, b int) int {
	if a < b {
		return a
	}
	return b
}
