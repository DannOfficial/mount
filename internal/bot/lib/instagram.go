package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	instagramUserAgent    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	instagramPageLimit    = 16 << 20
	instagramJSONLimit    = 12 << 20
	instagramGraphLimit   = 4 << 20
	instagramGraphVersion = "v27.0"
	instagramWebAppID     = "936619743392459"
)

type InstagramMetadataResult struct {
	URL          string                 `json:"url"`
	CanonicalURL string                 `json:"canonical_url,omitempty"`
	Shortcode    string                 `json:"shortcode,omitempty"`
	MediaID      string                 `json:"media_id,omitempty"`
	Type         string                 `json:"type,omitempty"`
	Title        string                 `json:"title,omitempty"`
	Caption      string                 `json:"caption,omitempty"`
	Author       string                 `json:"author,omitempty"`
	AuthorURL    string                 `json:"author_url,omitempty"`
	Thumbnail    string                 `json:"thumbnail,omitempty"`
	Duration     float64                `json:"duration,omitempty"`
	UploadDate   string                 `json:"upload_date,omitempty"`
	Views        *int64                 `json:"views,omitempty"`
	Likes        *int64                 `json:"likes,omitempty"`
	Comments     *int64                 `json:"comments,omitempty"`
	Media        []InstagramMediaResult `json:"media,omitempty"`
	Source       string                 `json:"source,omitempty"`
	Status       string                 `json:"status,omitempty"`
	Warnings     []string               `json:"warnings,omitempty"`
}

type InstagramMediaResult struct {
	Type       string                 `json:"type,omitempty"`
	URL        string                 `json:"url,omitempty"`
	Thumbnail  string                 `json:"thumbnail,omitempty"`
	Download   string                 `json:"download,omitempty"`
	Resolution []InstagramMediaOption `json:"resolution_options,omitempty"`
}

type InstagramMediaOption struct {
	Resolution string `json:"resolution,omitempty"`
	URL        string `json:"url,omitempty"`
}

var (
	instagramShortcodeRE     = regexp.MustCompile(`/(?:p|reel|reels|tv)/([A-Za-z0-9_-]+)`)
	instagramMetaRE          = regexp.MustCompile(`(?is)<meta\b([^>]+)>`)
	instagramAttrRE          = regexp.MustCompile(`(?is)([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	instagramLinkRE          = regexp.MustCompile(`(?is)<link\b([^>]+)>`)
	instagramScriptRE        = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script\s*>`)
	instagramTagRE           = regexp.MustCompile(`(?is)<[^>]+>`)
	instagramVideoURLRE      = regexp.MustCompile(`"video_url"\s*:\s*"((?:\\.|[^"\\])*)"`)
	instagramDisplayURLRE    = regexp.MustCompile(`"display_url"\s*:\s*"((?:\\.|[^"\\])*)"`)
	instagramShortcodeTextRE = regexp.MustCompile(`"shortcode"\s*:\s*"([^"]+)"`)
	instagramIDTextRE        = regexp.MustCompile(`"(?:id|pk)"\s*:\s*"?([0-9]{8,})"?`)
	instagramUsernameRE      = regexp.MustCompile(`@([A-Za-z0-9._]{1,30})`)
)

type instagramPageResponse struct {
	body        []byte
	finalURL    string
	contentType string
	source      string
}

// InstagramNormalizeURL validates and canonicalizes public Instagram post URLs.
func InstagramNormalizeURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", fmt.Errorf("URL Instagram tidak valid: %w", err)
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if u.Scheme != "https" || (host != "instagram.com" && host != "www.instagram.com" && host != "m.instagram.com") {
		return "", errors.New("gunakan URL HTTPS instagram.com yang valid")
	}
	if u.User != nil || u.Port() != "" {
		return "", errors.New("URL Instagram tidak boleh berisi userinfo atau port khusus")
	}
	if !instagramShortcodeRE.MatchString(u.Path) {
		return "", errors.New("URL harus berupa post, reel, reels, atau IGTV Instagram")
	}
	u.Scheme, u.Host, u.RawQuery, u.Fragment = "https", "www.instagram.com", "", ""
	if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}
	return u.String(), nil
}

// InstagramMetadata reads public Instagram post metadata directly from Instagram.
// It tries the public HTML page, Instagram's JSON page representation, and the
// Instagram web media-info endpoint. It never calls third-party downloader sites.
func InstagramMetadata(ctx context.Context, rawURL string) (*InstagramMetadataResult, error) {
	canonical, err := InstagramNormalizeURL(rawURL)
	if err != nil {
		return nil, err
	}
	if ctx == nil {
		ctx = context.Background()
	}

	shortcodeMatch := instagramShortcodeRE.FindStringSubmatch(canonical)
	if len(shortcodeMatch) != 2 {
		return nil, errors.New("shortcode Instagram tidak ditemukan pada URL")
	}
	shortcode := shortcodeMatch[1]
	out := &InstagramMetadataResult{
		URL: canonical, CanonicalURL: canonical, Shortcode: shortcode,
		Status: "checking",
	}

	pageURLs := []struct {
		url    string
		source string
	}{
		{canonical, "instagram_page"},
		{instagramGraphQLURL(shortcode), "instagram_graphql"},
		{canonical + "?__a=1&__d=dis", "instagram_page_json"},
		{"https://www.instagram.com/api/v1/media/shortcode/" + url.PathEscape(shortcode) + "/info/", "instagram_web_media_api"},
	}

	var requestErrors []string
	var gotHTTP200 bool
	var sawLoginWall bool
	var sawUnavailable bool
	for _, target := range pageURLs {
		resp, fetchErr := instagramFetch(ctx, target.url, target.source, instagramPageLimit)
		if fetchErr != nil {
			requestErrors = append(requestErrors, target.source+": "+fetchErr.Error())
			if strings.Contains(strings.ToLower(fetchErr.Error()), "http 404") ||
				strings.Contains(strings.ToLower(fetchErr.Error()), "http 410") {
				continue
			}
			continue
		}
		gotHTTP200 = true
		lowerBody := strings.ToLower(string(resp.body))
		finalURL, _ := url.Parse(resp.finalURL)
		if instagramLooksLikeLoginWall(lowerBody) ||
			(finalURL != nil && strings.Contains(strings.ToLower(finalURL.Path), "/accounts/login")) {
			sawLoginWall = true
		}
		if instagramLooksUnavailable(lowerBody) {
			sawUnavailable = true
		}

		if strings.Contains(resp.contentType, "json") || looksLikeJSON(resp.body) {
			instagramParseJSONPayload(resp.body, out)
		}
		instagramParseHTML(resp.body, out)
		instagramReadEmbeddedText(string(resp.body), out)
		out.Source = mergeSource(out.Source, target.source)
	}

	// Official Graph API can enrich the result only when an authorized token is
	// configured and Instagram has exposed the real IG Media ID.
	if token := strings.TrimSpace(os.Getenv("INSTAGRAM_GRAPH_ACCESS_TOKEN")); token != "" && out.MediaID != "" {
		if graphResult, graphErr := InstagramGraphMedia(ctx, out.MediaID, token); graphErr == nil {
			mergeInstagramResult(out, graphResult)
			out.Source = mergeSource(out.Source, "instagram_graph_api")
		} else {
			out.Warnings = append(out.Warnings, "Graph API tidak dapat melengkapi metadata: "+graphErr.Error())
		}
	}

	if out.Type == "" && len(out.Media) > 0 {
		out.Type = strings.ToUpper(out.Media[0].Type)
	}
	if out.Title == "" && out.Caption != "" {
		out.Title = firstInstagramLine(out.Caption)
	}
	if out.Title == "" && out.Author != "" {
		out.Title = "Instagram post by @" + out.Author
	}
	if out.Title == "" {
		out.Title = "Instagram " + shortcode
	}
	if out.Author == "" {
		out.Author = instagramAuthorFromText(out.Title + " " + out.Caption)
	}

	if instagramHasUsefulMetadata(out) {
		out.Status = "ok"
		if len(out.Media) == 0 {
			out.Warnings = append(out.Warnings, "Metadata post ditemukan, tetapi URL file media tidak diberikan oleh respons Instagram.")
		}
		return out, nil
	}

	if gotHTTP200 {
		if sawLoginWall {
			return nil, errors.New("Instagram merespons halaman login/challenge, bukan data post. Pastikan post dapat dilihat publik tanpa login; scraper tidak melewati login atau challenge")
		}
		if sawUnavailable {
			return nil, errors.New("Instagram menyatakan post tidak tersedia. Periksa kembali URL, atau pastikan post belum dihapus dan akun pemiliknya publik")
		}
		return nil, errors.New("Instagram merespons HTTP 200 tetapi tidak mengirim data metadata post. Endpoint web/GraphQL mungkin dibatasi untuk IP ini atau struktur respons Instagram telah berubah; bukan berarti metadata berhasil diambil")
	}
	if len(requestErrors) == 0 {
		return nil, errors.New("Instagram tidak memberikan respons untuk post tersebut")
	}
	return nil, fmt.Errorf("gagal mengambil post langsung dari Instagram: %s", strings.Join(requestErrors, " | "))
}

// instagramGraphQLURL uses Instagram's logged-out web GraphQL media query.
// The doc_id is an internal web operation identifier and can change without notice.
func instagramGraphQLURL(shortcode string) string {
	variables := map[string]any{
		"shortcode": shortcode,
		"__relay_internal__pv__PolarisAIGMMediaWebLabelEnabledrelayprovider": false,
	}
	rawVariables, _ := json.Marshal(variables)
	q := url.Values{}
	q.Set("doc_id", "27128499623469141")
	q.Set("variables", string(rawVariables))
	return "https://www.instagram.com/graphql/query/?" + q.Encode()
}

// InstagramScrape is a compatibility alias for InstagramMetadata.
func InstagramScrape(ctx context.Context, rawURL string) (*InstagramMetadataResult, error) {
	return InstagramMetadata(ctx, rawURL)
}

func instagramFetch(ctx context.Context, raw, source string, maxBytes int64) (*instagramPageResponse, error) {
	req, err := newRequest(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", instagramUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/json;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9,id;q=0.8")
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("Pragma", "no-cache")
	req.Header.Set("X-IG-App-ID", instagramWebAppID)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("X-ASBD-ID", "129477")
	req.Header.Set("Referer", "https://www.instagram.com/")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	req.Header.Set("Sec-Fetch-Mode", "cors")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	client := &http.Client{
		Timeout: 25 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 6 {
				return errors.New("terlalu banyak redirect Instagram")
			}
			host := strings.ToLower(req.URL.Hostname())
			if req.URL.Scheme != "https" || (host != "instagram.com" && host != "www.instagram.com" && host != "m.instagram.com") {
				return errors.New("redirect keluar dari domain Instagram ditolak")
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("Instagram HTTP %d: %s", resp.StatusCode, cleanInstagramText(string(snippet)))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > maxBytes {
		return nil, fmt.Errorf("respons Instagram melebihi batas %d MB", maxBytes>>20)
	}
	return &instagramPageResponse{
		body: body, finalURL: resp.Request.URL.String(),
		contentType: strings.ToLower(resp.Header.Get("Content-Type")), source: source,
	}, nil
}

func instagramParseHTML(body []byte, out *InstagramMetadataResult) {
	s := string(body)
	meta := make(map[string]string)
	for _, match := range instagramMetaRE.FindAllStringSubmatch(s, -1) {
		attrs := parseInstagramAttrs(match[1])
		key := strings.ToLower(firstNonEmpty(attrs["property"], attrs["name"], attrs["itemprop"]))
		value := html.UnescapeString(strings.TrimSpace(attrs["content"]))
		if key != "" && value != "" && meta[key] == "" {
			meta[key] = value
		}
	}
	for _, match := range instagramLinkRE.FindAllStringSubmatch(s, -1) {
		attrs := parseInstagramAttrs(match[1])
		if strings.EqualFold(attrs["rel"], "canonical") && attrs["href"] != "" {
			out.CanonicalURL = attrs["href"]
		}
	}
	out.Title = firstNonEmpty(out.Title, meta["og:title"], meta["twitter:title"])
	out.Caption = firstNonEmpty(out.Caption, meta["og:description"], meta["description"], meta["twitter:description"])
	out.Thumbnail = firstNonEmpty(out.Thumbnail, meta["og:image"], meta["og:image:secure_url"], meta["twitter:image"])
	out.Type = firstNonEmpty(out.Type, meta["og:type"], meta["twitter:card"])
	if d := firstNonEmpty(meta["video:duration"], meta["og:video:duration"]); d != "" && out.Duration == 0 {
		out.Duration, _ = strconv.ParseFloat(d, 64)
	}
	if out.Author == "" {
		out.Author = instagramAuthorFromText(out.Title + " " + out.Caption)
	}
	if out.Thumbnail != "" {
		out.Media = mergeInstagramMedia(out.Media, []InstagramMediaResult{{
			Type: instagramGuessMediaType(out.Type, out.Title), URL: out.Thumbnail, Thumbnail: out.Thumbnail,
		}})
	}
	video := firstNonEmpty(meta["og:video"], meta["og:video:secure_url"], meta["twitter:player:stream"])
	if video != "" {
		out.Media = mergeInstagramMedia(out.Media, []InstagramMediaResult{{Type: "video", URL: video, Download: video, Thumbnail: out.Thumbnail}})
	}
	for _, match := range instagramScriptRE.FindAllStringSubmatch(s, -1) {
		attrs := parseInstagramAttrs(match[1])
		content := strings.TrimSpace(match[2])
		if content == "" {
			continue
		}
		if strings.EqualFold(attrs["type"], "application/ld+json") {
			instagramParseJSONPayload([]byte(content), out)
		}
		// JSON in script tags can be raw JSON or assigned to window variables.
		if strings.Contains(content, "shortcode_media") ||
			strings.Contains(content, "video_url") ||
			strings.Contains(content, "display_url") ||
			strings.Contains(content, "image_versions2") ||
			strings.Contains(content, "carousel_media") {
			instagramParseJSONPayload([]byte(content), out)
		}
	}
}

func instagramParseJSONPayload(body []byte, out *InstagramMetadataResult) {
	if len(body) == 0 || len(body) > instagramJSONLimit {
		return
	}
	textBody := html.UnescapeString(string(body))
	trimmed := strings.TrimSpace(textBody)
	var root any
	if json.Unmarshal([]byte(trimmed), &root) == nil {
		instagramReadEmbedded(root, out)
		return
	}

	// Instagram sometimes wraps JSON in JavaScript assignment, e.g.
	// window._sharedData = {...}; Find balanced JSON objects safely.
	for _, object := range extractInstagramJSONObject(textBody) {
		var value any
		if json.Unmarshal([]byte(object), &value) == nil {
			instagramReadEmbedded(value, out)
		}
	}
}

func extractInstagramJSONObject(s string) []string {
	var objects []string
	inString, escaped := false, false
	depth, start := 0, -1
	for i := 0; i < len(s); i++ {
		c := s[i]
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
			if depth == 0 {
				start = i
			}
			depth++
		} else if c == '}' && depth > 0 {
			depth--
			if depth == 0 && start >= 0 {
				objects = append(objects, s[start:i+1])
				start = -1
				if len(objects) >= 64 {
					break
				}
			}
		}
	}
	return objects
}

func instagramReadEmbedded(v any, out *InstagramMetadataResult) {
	switch x := v.(type) {
	case []any:
		for _, item := range x {
			instagramReadEmbedded(item, out)
		}
	case map[string]any:
		// Instagram's web JSON and mobile-style payloads use slightly different keys.
		if shortcode := instagramJSONText(x["code"]); shortcode != "" && out.Shortcode == "" {
			out.Shortcode = shortcode
		}
		if shortcode := instagramJSONText(x["shortcode"]); shortcode != "" && out.Shortcode == "" {
			out.Shortcode = shortcode
		}
		mediaID := firstNonEmpty(instagramJSONText(x["pk"]), instagramJSONText(x["id"]))
		if at := strings.IndexByte(mediaID, '_'); at > 0 {
			mediaID = mediaID[:at]
		}
		hasMediaShape := x["display_url"] != nil || x["video_url"] != nil ||
			x["image_versions2"] != nil || x["video_versions"] != nil ||
			x["carousel_media"] != nil || x["edge_sidecar_to_children"] != nil
		if hasMediaShape && mediaID != "" && out.MediaID == "" {
			out.MediaID = mediaID
		}

		if out.Caption == "" {
			out.Caption = instagramEmbeddedCaption(x)
		}
		if out.Author == "" {
			owner, _ := x["owner"].(map[string]any)
			if owner == nil {
				owner, _ = x["user"].(map[string]any)
			}
			if owner == nil {
				owner, _ = x["owner_profile"].(map[string]any)
			}
			if owner != nil {
				out.Author = firstNonEmpty(instagramJSONText(owner["username"]), instagramJSONText(owner["full_name"]))
				out.AuthorURL = firstNonEmpty(instagramJSONText(owner["profile_pic_url"]), instagramJSONText(owner["profile_pic_url_hd"]))
			}
		}
		if out.Views == nil {
			out.Views = firstInstagramInt(x, "video_view_count", "view_count", "play_count")
		}
		if out.Likes == nil {
			out.Likes = firstInstagramInt(x, "like_count", "likes")
			if edge, ok := x["edge_media_preview_like"].(map[string]any); ok && out.Likes == nil {
				out.Likes = instagramJSONInt(edge["count"])
			}
		}
		if out.Comments == nil {
			out.Comments = firstInstagramInt(x, "comment_count", "comments_count")
			if edge, ok := x["edge_media_to_parent_comment"].(map[string]any); ok && out.Comments == nil {
				out.Comments = instagramJSONInt(edge["count"])
			}
		}
		if out.UploadDate == "" {
			if ts := firstInstagramInt(x, "taken_at", "taken_at_timestamp", "timestamp"); ts != nil && *ts > 1000000000 {
				out.UploadDate = time.Unix(*ts, 0).UTC().Format(time.RFC3339)
			} else {
				out.UploadDate = firstNonEmpty(instagramJSONText(x["taken_at_iso8601"]), instagramJSONText(x["timestamp"]))
			}
		}
		if out.Duration == 0 {
			if n := firstInstagramFloat(x, "video_duration", "duration"); n != 0 {
				out.Duration = n
			}
		}

		mediaType := strings.ToLower(firstNonEmpty(instagramJSONText(x["media_type"]), instagramJSONText(x["__typename"])))
		if mediaType == "2" || strings.Contains(mediaType, "video") || strings.Contains(mediaType, "clip") || x["video_versions"] != nil || x["video_url"] != nil {
			out.Type = "VIDEO"
		} else if mediaType == "8" || strings.Contains(mediaType, "carousel") || x["carousel_media"] != nil || x["edge_sidecar_to_children"] != nil {
			out.Type = "CAROUSEL_ALBUM"
		} else if mediaType == "1" || hasMediaShape {
			out.Type = firstNonEmpty(out.Type, "IMAGE")
		}

		thumbnail := firstNonEmpty(
			instagramJSONText(x["display_url"]),
			instagramBestImageURL(x["image_versions2"]),
			instagramJSONText(x["thumbnail_src"]),
			instagramJSONText(x["thumbnail_url"]),
		)
		videoURL := firstNonEmpty(
			instagramJSONText(x["video_url"]),
			instagramBestVideoURL(x["video_versions"]),
		)
		if videoURL != "" {
			out.Media = mergeInstagramMedia(out.Media, []InstagramMediaResult{{
				Type: "video", URL: videoURL, Download: videoURL, Thumbnail: thumbnail,
			}})
			if out.Thumbnail == "" {
				out.Thumbnail = thumbnail
			}
			out.Type = "VIDEO"
		} else if thumbnail != "" && hasMediaShape {
			out.Media = mergeInstagramMedia(out.Media, []InstagramMediaResult{{
				Type: "image", URL: thumbnail, Download: thumbnail, Thumbnail: thumbnail,
			}})
			if out.Thumbnail == "" {
				out.Thumbnail = thumbnail
			}
		}

		if children, ok := x["carousel_media"].([]any); ok {
			out.Type = "CAROUSEL_ALBUM"
			for _, child := range children {
				instagramReadEmbedded(child, out)
			}
		}
		if edges, ok := x["edge_sidecar_to_children"].(map[string]any); ok {
			if data, ok := edges["edges"].([]any); ok {
				out.Type = "CAROUSEL_ALBUM"
				for _, edge := range data {
					if e, ok := edge.(map[string]any); ok {
						instagramReadEmbedded(e["node"], out)
					}
				}
			}
		}

		// Parse JSON-LD style metadata when Instagram nests it under arbitrary keys.
		for _, child := range x {
			instagramReadEmbedded(child, out)
		}
	}
}

func instagramEmbeddedCaption(x map[string]any) string {
	if edge, ok := x["edge_media_to_caption"].(map[string]any); ok {
		if edges, ok := edge["edges"].([]any); ok && len(edges) > 0 {
			if e, ok := edges[0].(map[string]any); ok {
				if node, ok := e["node"].(map[string]any); ok {
					return instagramJSONText(node["text"])
				}
			}
		}
	}
	if caption, ok := x["caption"].(map[string]any); ok {
		return instagramJSONText(caption["text"])
	}
	if caption := instagramJSONText(x["caption"]); caption != "" {
		return caption
	}
	if edge, ok := x["edge_media_to_caption"].(map[string]any); ok {
		return instagramJSONText(edge["text"])
	}
	return ""
}

func instagramBestImageURL(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	candidates, _ := m["candidates"].([]any)
	return bestInstagramCandidate(candidates)
}

func instagramBestVideoURL(v any) string {
	candidates, ok := v.([]any)
	if !ok {
		return ""
	}
	return bestInstagramCandidate(candidates)
}

func bestInstagramCandidate(candidates []any) string {
	type candidate struct {
		url  string
		size float64
	}
	var list []candidate
	for _, item := range candidates {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		u := instagramJSONText(m["url"])
		if u == "" {
			continue
		}
		w := firstInstagramFloat(m, "width", "config_width")
		h := firstInstagramFloat(m, "height", "config_height")
		list = append(list, candidate{url: u, size: w * h})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].size > list[j].size })
	if len(list) > 0 {
		return list[0].url
	}
	return ""
}

func instagramReadEmbeddedText(page string, out *InstagramMetadataResult) {
	for _, entry := range []struct {
		re  *regexp.Regexp
		typ string
	}{
		{instagramVideoURLRE, "video"},
		{instagramDisplayURLRE, "image"},
	} {
		for _, match := range entry.re.FindAllStringSubmatch(page, -1) {
			raw := decodeInstagramJSONString(match[1])
			if !strings.HasPrefix(raw, "https://") {
				continue
			}
			out.Media = mergeInstagramMedia(out.Media, []InstagramMediaResult{{
				Type: entry.typ, URL: raw, Download: raw,
			}})
		}
	}
	if out.Shortcode == "" {
		if m := instagramShortcodeTextRE.FindStringSubmatch(page); len(m) == 2 {
			out.Shortcode = m[1]
		}
	}
}

func decodeInstagramJSONString(s string) string {
	s = strings.ReplaceAll(s, `\/`, `/`)
	s = strings.ReplaceAll(s, `\u0026`, "&")
	s = strings.ReplaceAll(s, `\u003d`, "=")
	s = strings.ReplaceAll(s, `\u0025`, "%")
	s = strings.ReplaceAll(s, `\\`, `\`)
	s = html.UnescapeString(s)
	return s
}

func instagramGraphConfig() (string, string) {
	version := strings.TrimSpace(os.Getenv("INSTAGRAM_GRAPH_API_VERSION"))
	if version == "" {
		version = instagramGraphVersion
	}
	host := strings.TrimSpace(os.Getenv("INSTAGRAM_GRAPH_API_HOST"))
	if host == "" {
		host = "graph.instagram.com"
	}
	return version, host
}

// InstagramGraphMedia reads an IG Media object using Meta's official Graph API.
// It requires a real IG Media ID and a token authorized for that media.
func InstagramGraphMedia(ctx context.Context, mediaID, accessToken string) (*InstagramMetadataResult, error) {
	mediaID, accessToken = strings.TrimSpace(mediaID), strings.TrimSpace(accessToken)
	if mediaID == "" || accessToken == "" {
		return nil, errors.New("media ID dan Instagram Graph API access token wajib diisi")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	version, host := instagramGraphConfig()
	if host != "graph.instagram.com" && host != "graph.facebook.com" {
		return nil, errors.New("INSTAGRAM_GRAPH_API_HOST hanya boleh graph.instagram.com atau graph.facebook.com")
	}
	fields := "id,media_type,media_url,permalink,thumbnail_url,timestamp,username,like_count,comments_count,children{media_type,media_url,thumbnail_url}"
	if host == "graph.facebook.com" {
		fields = "id,caption," + fields[len("id,"):]
	}
	endpoint := "https://" + host + "/" + url.PathEscape(version) + "/" + url.PathEscape(mediaID)
	client := &http.Client{Timeout: 20 * time.Second}
	var body []byte
	var lastErr error
	// Field availability differs between Instagram Login and Facebook Login.
	// Retry with the minimal documented field set if Meta rejects optional fields.
	fieldAttempts := []string{fields, "id,media_type,media_url,permalink,thumbnail_url,timestamp"}
	for _, requestedFields := range fieldAttempts {
		q := url.Values{"fields": {requestedFields}, "access_token": {accessToken}}
		req, reqErr := newRequest(ctx, http.MethodGet, endpoint+"?"+q.Encode(), nil)
		if reqErr != nil {
			return nil, reqErr
		}
		req.Header.Set("Accept", "application/json")
		resp, reqErr := client.Do(req)
		if reqErr != nil {
			lastErr = reqErr
			continue
		}
		responseBody, readErr := io.ReadAll(io.LimitReader(resp.Body, instagramGraphLimit+1))
		status := resp.StatusCode
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if len(responseBody) > instagramGraphLimit {
			return nil, errors.New("respons Graph API terlalu besar")
		}
		if status >= 200 && status < 300 {
			body = responseBody
			break
		}
		lastErr = fmt.Errorf("Instagram Graph API HTTP %d: %s", status, strings.TrimSpace(string(responseBody)))
	}
	if len(body) == 0 {
		if lastErr == nil {
			lastErr = errors.New("Graph API tidak mengembalikan respons")
		}
		return nil, lastErr
	}

	var payload struct {
		ID           string `json:"id"`
		Caption      string `json:"caption"`
		MediaType    string `json:"media_type"`
		MediaURL     string `json:"media_url"`
		Permalink    string `json:"permalink"`
		ThumbnailURL string `json:"thumbnail_url"`
		Timestamp    string `json:"timestamp"`
		Username     string `json:"username"`
		LikeCount    *int64 `json:"like_count"`
		Comments     *int64 `json:"comments_count"`
		Children     struct {
			Data []struct {
				ID           string `json:"id"`
				MediaType    string `json:"media_type"`
				MediaURL     string `json:"media_url"`
				ThumbnailURL string `json:"thumbnail_url"`
			} `json:"data"`
		} `json:"children"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode Graph API: %w", err)
	}
	if payload.Error != nil {
		return nil, errors.New(payload.Error.Message)
	}
	result := &InstagramMetadataResult{
		URL: payload.Permalink, CanonicalURL: payload.Permalink,
		MediaID: payload.ID, Caption: payload.Caption, Author: payload.Username,
		Type: strings.ToUpper(payload.MediaType), UploadDate: payload.Timestamp,
		Likes: payload.LikeCount, Comments: payload.Comments, Source: "instagram_graph_api",
		Status: "ok",
	}
	if payload.MediaURL != "" {
		result.Media = append(result.Media, InstagramMediaResult{
			Type: strings.ToLower(payload.MediaType), URL: payload.MediaURL,
			Download: payload.MediaURL, Thumbnail: payload.ThumbnailURL,
		})
	}
	result.Thumbnail = payload.ThumbnailURL
	for _, child := range payload.Children.Data {
		result.Media = append(result.Media, InstagramMediaResult{
			Type: strings.ToLower(child.MediaType), URL: child.MediaURL,
			Download: child.MediaURL, Thumbnail: child.ThumbnailURL,
		})
	}
	return result, nil
}

func instagramLooksLikeLoginWall(body string) bool {
	signals := []string{
		"login to instagram", "log in to instagram",
		"challenge_required", "checkpoint_required", "please wait a few minutes",
		"consent_required", "login_and_signup_page", "login-form",
		"you must log in to continue",
	}
	for _, signal := range signals {
		if strings.Contains(body, signal) {
			return true
		}
	}
	return false
}

func instagramLooksUnavailable(body string) bool {
	signals := []string{
		"sorry, this page isn't available",
		"the link you followed may be broken",
		"the page may have been removed",
		"content isn't available",
		"this content isn't available",
		"media not found",
		"post not found",
	}
	for _, signal := range signals {
		if strings.Contains(body, signal) {
			return true
		}
	}
	return false
}

func instagramHasUsefulMetadata(out *InstagramMetadataResult) bool {
	return out != nil && (out.Caption != "" || out.Author != "" || out.Thumbnail != "" ||
		out.MediaID != "" || len(out.Media) > 0 || out.Likes != nil || out.Comments != nil || out.Views != nil)
}

func mergeInstagramResult(dst, src *InstagramMetadataResult) {
	if dst == nil || src == nil {
		return
	}
	dst.Media = mergeInstagramMedia(dst.Media, src.Media)
	if dst.MediaID == "" {
		dst.MediaID = src.MediaID
	}
	if dst.Caption == "" {
		dst.Caption = src.Caption
	}
	if dst.Author == "" {
		dst.Author = src.Author
	}
	if dst.Type == "" {
		dst.Type = src.Type
	}
	if dst.Thumbnail == "" {
		dst.Thumbnail = src.Thumbnail
	}
	if dst.UploadDate == "" {
		dst.UploadDate = src.UploadDate
	}
	if dst.CanonicalURL == "" {
		dst.CanonicalURL = src.CanonicalURL
	}
	if dst.Likes == nil {
		dst.Likes = src.Likes
	}
	if dst.Comments == nil {
		dst.Comments = src.Comments
	}
	if dst.Views == nil {
		dst.Views = src.Views
	}
}

func mergeSource(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" || strings.Contains(a, b) {
		return a
	}
	return a + "+" + b
}

func looksLikeJSON(body []byte) bool {
	s := strings.TrimSpace(string(body))
	return strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[")
}

func parseInstagramAttrs(raw string) map[string]string {
	out := make(map[string]string)
	for _, m := range instagramAttrRE.FindAllStringSubmatch(raw, -1) {
		out[strings.ToLower(m[1])] = html.UnescapeString(firstNonEmpty(m[2], m[3], m[4]))
	}
	return out
}

func cleanInstagramText(s string) string {
	return strings.TrimSpace(html.UnescapeString(strings.Join(strings.Fields(instagramTagRE.ReplaceAllString(s, " ")), " ")))
}

func instagramGuessMediaType(kind, title string) string {
	v := strings.ToLower(kind + " " + title)
	if strings.Contains(v, "video") || strings.Contains(v, "reel") || strings.Contains(v, "igtv") {
		return "video"
	}
	return "image"
}

func instagramAuthorFromText(s string) string {
	if m := instagramUsernameRE.FindStringSubmatch(s); len(m) == 2 {
		return m[1]
	}
	return ""
}

func firstInstagramLine(s string) string {
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func instagramJSONText(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case json.Number:
		return x.String()
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case map[string]any:
		return firstNonEmpty(instagramJSONText(x["url"]), instagramJSONText(x["text"]))
	case []any:
		if len(x) > 0 {
			return instagramJSONText(x[0])
		}
	}
	return ""
}

func instagramJSONInt(v any) *int64 {
	switch x := v.(type) {
	case float64:
		n := int64(x)
		return &n
	case json.Number:
		n, err := x.Int64()
		if err == nil {
			return &n
		}
	case string:
		n, err := strconv.ParseInt(x, 10, 64)
		if err == nil {
			return &n
		}
	}
	return nil
}

func firstInstagramInt(m map[string]any, keys ...string) *int64 {
	for _, key := range keys {
		if value, ok := m[key]; ok {
			if n := instagramJSONInt(value); n != nil {
				return n
			}
		}
	}
	return nil
}

func firstInstagramFloat(m map[string]any, keys ...string) float64 {
	for _, key := range keys {
		switch value := m[key].(type) {
		case float64:
			return value
		case json.Number:
			n, _ := value.Float64()
			return n
		case string:
			n, _ := strconv.ParseFloat(value, 64)
			return n
		}
	}
	return 0
}

func mergeInstagramMedia(a, b []InstagramMediaResult) []InstagramMediaResult {
	out := append([]InstagramMediaResult(nil), a...)
	seen := make(map[string]bool, len(out))
	for _, item := range out {
		if item.URL != "" {
			seen[item.URL] = true
		}
	}
	for _, item := range b {
		key := firstNonEmpty(item.URL, item.Download)
		if key == "" || seen[key] {
			continue
		}
		out = append(out, item)
		seen[key] = true
	}
	return out
}
