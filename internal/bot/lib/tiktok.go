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
	"strconv"
	"strings"
	"time"
)

const tiktokUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36"
const maxTikTokResponse = 16 << 20
const maxTikTokDownload = 256 << 20

var (
	tiktokIDPattern    = regexp.MustCompile(`/(?:video|v|photo)/(\d{15,22})`)
	tiktokStatePattern = regexp.MustCompile(`(?s)<script[^>]*id=["']__FRONTITY_CONNECT_STATE__["'][^>]*>(.*?)</script>`)
)

type TikTokMetadataResult struct {
	ID, Author, Nickname, Title, Description string
	Duration                                 int64
	FormattedDuration, Resolution            string
	Width, Height                            int
	Thumbnail, UploadDate                    string
	Views, Likes, Comments, Shares           *int64
	VideoURL, AudioURL                       string
	Photos                                   []string
}

func TikTokExtractID(raw string) string {
	m := tiktokIDPattern.FindStringSubmatch(raw)
	if len(m) != 2 {
		return ""
	}
	return m[1]
}

func TikTokFormatDuration(seconds int64) string {
	if seconds < 0 {
		seconds = 0
	}
	if seconds >= 3600 {
		return fmt.Sprintf("%02d:%02d:%02d", seconds/3600, (seconds%3600)/60, seconds%60)
	}
	return fmt.Sprintf("%02d:%02d", seconds/60, seconds%60)
}

func TikTokFormatUploadDate(ts int64) string {
	if ts <= 0 {
		return ""
	}
	return time.Unix(ts, 0).UTC().Format("2006-01-02 15:04:05 UTC")
}

func TikTokDetermineResolution(ratio string, width, height int) string {
	r := strings.ToLower(strings.TrimSpace(ratio))
	if strings.Contains(r, "p") || strings.Contains(r, "k") {
		return ratio
	}
	if width > 0 && height > 0 {
		min := width
		if height < min {
			min = height
		}
		switch {
		case min >= 1080:
			return "1080p"
		case min >= 720:
			return "720p"
		case min >= 480:
			return "480p"
		case min >= 360:
			return "360p"
		default:
			return fmt.Sprintf("%dx%d", width, height)
		}
	}
	return "unknown"
}

func TikTokSanitizeFilename(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 32 || strings.ContainsRune(`<>:"/\\|?*`, r) {
			b.WriteRune('_')
		} else {
			b.WriteRune(r)
		}
		if b.Len() >= 180 {
			break
		}
	}
	v := strings.Trim(b.String(), " ._")
	if v == "" {
		return "media"
	}
	return v
}

func newTikTokHTTPClient() *http.Client {
	return &http.Client{Timeout: 35 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 8 {
			return errors.New("terlalu banyak redirect")
		}
		if req.URL.Scheme != "https" {
			return errors.New("redirect non-HTTPS ditolak")
		}
		return nil
	}}
}

func tiktokGet(ctx context.Context, rawURL, referer string, limit int64) ([]byte, *http.Response, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, nil, err
	}
	if u.Scheme != "https" || u.Host == "" {
		return nil, nil, errors.New("URL harus HTTPS")
	}
	req, err := newRequest(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", tiktokUserAgent)
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	resp, err := newTikTokHTTPClient().Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		if resp.Body != nil { /* body is closed by caller after read */
		}
	}()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body.Close()
		return nil, resp, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	resp.Body.Close()
	if err != nil {
		return nil, resp, err
	}
	if int64(len(body)) > limit {
		return nil, resp, errors.New("respons terlalu besar")
	}
	return body, resp, nil
}

func TikTokResolveVideoID(ctx context.Context, raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", err
	}
	if u.Scheme != "https" || !(u.Hostname() == "tiktok.com" || strings.HasSuffix(u.Hostname(), ".tiktok.com")) {
		return "", errors.New("hanya URL TikTok HTTPS yang didukung")
	}
	if id := TikTokExtractID(u.Path); id != "" {
		return id, nil
	}
	req, err := newRequest(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", tiktokUserAgent)
	req.Header.Set("Referer", "https://www.tiktok.com/")
	resp, err := newTikTokHTTPClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.Request != nil && resp.Request.URL != nil {
		final := resp.Request.URL
		if final.Scheme != "https" || !(final.Hostname() == "tiktok.com" || strings.HasSuffix(final.Hostname(), ".tiktok.com")) {
			return "", errors.New("redirect keluar dari domain TikTok ditolak")
		}
		if id := TikTokExtractID(final.Path); id != "" {
			return id, nil
		}
	}
	return "", errors.New("ID video tidak ditemukan; URL mungkin bukan post publik")
}

func TikTokMetadata(ctx context.Context, raw string) (*TikTokMetadataResult, error) {
	id, err := TikTokResolveVideoID(ctx, raw)
	if err != nil {
		if fallback, fallbackErr := TikTokMetadataTikWM(ctx, raw); fallbackErr == nil {
			return fallback, nil
		}
		return nil, err
	}
	body, _, err := tiktokGet(ctx, "https://www.tiktok.com/embed/v2/"+id, "https://www.tiktok.com/", maxTikTokResponse)
	if err != nil {
		if fallback, fallbackErr := TikTokMetadataTikWM(ctx, raw); fallbackErr == nil {
			return fallback, nil
		}
		return nil, fmt.Errorf("TikTok embed: %w", err)
	}
	m := tiktokStatePattern.FindSubmatch(body)
	if len(m) != 2 {
		if fallback, fallbackErr := TikTokMetadataTikWM(ctx, raw); fallbackErr == nil {
			return fallback, nil
		}
		return nil, errors.New("metadata embed tidak ditemukan; format TikTok mungkin berubah")
	}
	var root map[string]any
	if err := json.Unmarshal(m[1], &root); err != nil {
		if fallback, fallbackErr := TikTokMetadataTikWM(ctx, raw); fallbackErr == nil {
			return fallback, nil
		}
		return nil, fmt.Errorf("JSON metadata tidak valid: %w", err)
	}
	source, _ := root["source"].(map[string]any)
	data, _ := source["data"].(map[string]any)
	var target map[string]any
	for _, v := range data {
		obj, _ := v.(map[string]any)
		if vi, ok := obj["videoData"].(map[string]any); ok {
			target = vi
			break
		}
	}
	if target == nil {
		if fallback, fallbackErr := TikTokMetadataTikWM(ctx, raw); fallbackErr == nil {
			return fallback, nil
		}
		return nil, errors.New("post tidak tersedia, privat, atau sudah dihapus")
	}
	item := objMap(target["itemInfos"])
	author := objMap(target["authorInfos"])
	music := objMap(target["musicInfos"])
	video := objMap(item["video"])
	videoMeta := objMap(video["videoMeta"])
	imageInfo := objMap(target["imagePostInfo"])
	out := &TikTokMetadataResult{ID: str(item["id"]), Author: str(author["uniqueId"]), Nickname: str(author["nickName"]), Description: str(item["text"])}
	out.Title = strings.TrimSpace(strings.Split(out.Description, "\n")[0])
	if out.Title == "" {
		if out.Author != "" {
			out.Title = "Video by @" + out.Author
		} else {
			out.Title = "TikTok Post"
		}
	}
	out.Duration = int64(num(videoMeta["duration"]))
	out.FormattedDuration = TikTokFormatDuration(out.Duration)
	out.Width, out.Height = int(num(videoMeta["width"])), int(num(videoMeta["height"]))
	if out.Width == 0 || out.Height == 0 {
		imgs := anySlice(imageInfo["displayImages"])
		if len(imgs) == 0 {
			imgs = anySlice(imageInfo["images"])
		}
		if len(imgs) > 0 {
			im := objMap(imgs[0])
			out.Width = int(num(im["width"]))
			out.Height = int(num(im["height"]))
		}
	}
	out.Resolution = TikTokDetermineResolution(str(videoMeta["ratio"]), out.Width, out.Height)
	out.VideoURL = firstString(anySlice(video["urls"]))
	out.AudioURL = firstString(anySlice(music["playUrl"]))
	if out.AudioURL == "" {
		out.AudioURL = str(music["playUrl"])
	}
	out.Thumbnail = firstString(anySlice(item["covers"]))
	out.UploadDate = TikTokFormatUploadDate(int64(num(item["createTime"])))
	out.Views, out.Likes, out.Comments, out.Shares = optionalInt(item["playCount"]), optionalInt(item["diggCount"]), optionalInt(item["commentCount"]), optionalInt(item["shareCount"])
	imgs := anySlice(imageInfo["displayImages"])
	if len(imgs) == 0 {
		imgs = anySlice(imageInfo["images"])
	}
	for _, v := range imgs {
		im := objMap(v)
		list := anySlice(objMap(im["imageURL"])["urlList"])
		if len(list) == 0 {
			list = anySlice(im["urlList"])
		}
		u := firstString(list)
		if u == "" {
			u = str(im["url"])
		}
		if u != "" {
			out.Photos = append(out.Photos, u)
		}
	}
	if out.ID == "" {
		out.ID = id
	}
	if out.VideoURL == "" && len(out.Photos) == 0 {
		if fallback, fallbackErr := TikTokMetadataTikWM(ctx, raw); fallbackErr == nil {
			return fallback, nil
		}
		return nil, errors.New("tidak ada media publik pada post")
	}
	return out, nil
}

// TikTokMetadataTikWM is a secondary resolver used when TikTok's public embed
// changes shape. It only handles public URLs and never bypasses private posts.
func TikTokMetadataTikWM(ctx context.Context, raw string) (*TikTokMetadataResult, error) {
	form := url.Values{"url": {strings.TrimSpace(raw)}, "hd": {"1"}}
	req, err := newRequest(ctx, http.MethodPost, "https://www.tikwm.com/api/", bytes.NewBufferString(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", tiktokUserAgent)
	client := &http.Client{Timeout: 25 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("TikWM HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			ID       string   `json:"id"`
			Title    string   `json:"title"`
			Cover    string   `json:"cover"`
			Play     string   `json:"play"`
			HDPlay   string   `json:"hdplay"`
			WMPlay   string   `json:"wmplay"`
			Music    string   `json:"music"`
			Images   []string `json:"images"`
			Duration int64    `json:"duration"`
			Author   struct {
				UniqueID string `json:"unique_id"`
				Nickname string `json:"nickname"`
			} `json:"author"`
			PlayCount    int64 `json:"play_count"`
			DiggCount    int64 `json:"digg_count"`
			CommentCount int64 `json:"comment_count"`
			ShareCount   int64 `json:"share_count"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxTikTokResponse)).Decode(&payload); err != nil {
		return nil, fmt.Errorf("TikWM JSON: %w", err)
	}
	if payload.Code != 0 {
		return nil, fmt.Errorf("TikWM: %s", payload.Msg)
	}
	d := payload.Data
	videoURL := d.HDPlay
	if videoURL == "" {
		videoURL = d.Play
	}
	if videoURL == "" {
		videoURL = d.WMPlay
	}
	if videoURL == "" && len(d.Images) == 0 {
		return nil, errors.New("TikWM tidak memberikan URL media publik")
	}
	out := &TikTokMetadataResult{
		ID: d.ID, Author: d.Author.UniqueID, Nickname: d.Author.Nickname,
		Title: d.Title, Description: d.Title, Duration: d.Duration,
		FormattedDuration: TikTokFormatDuration(d.Duration),
		Thumbnail:         d.Cover, VideoURL: videoURL, AudioURL: d.Music, Photos: d.Images,
		Views: &d.PlayCount, Likes: &d.DiggCount, Comments: &d.CommentCount, Shares: &d.ShareCount,
	}
	if out.Title == "" {
		out.Title = "TikTok Post"
	}
	if out.ID == "" {
		out.ID = TikTokExtractID(raw)
	}
	return out, nil
}

func objMap(v any) map[string]any { m, _ := v.(map[string]any); return m }
func anySlice(v any) []any        { s, _ := v.([]any); return s }
func str(v any) string            { s, _ := v.(string); return s }
func num(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case json.Number:
		f, _ := n.Float64()
		return f
	case string:
		f, _ := strconv.ParseFloat(n, 64)
		return f
	}
	return 0
}
func firstString(s []any) string {
	for _, v := range s {
		if x := str(v); x != "" {
			return x
		}
	}
	return ""
}
func optionalInt(v any) *int64 {
	switch v.(type) {
	case float64, json.Number, int, int64:
		n := int64(num(v))
		return &n
	}
	return nil
}

// FetchTikTokMedia downloads public TikTok media into memory. It deliberately
// does not create files or a downloads directory; callers can send the bytes
// directly to WhatsApp and release them after the send completes.
type TikTokMedia struct {
	Data     []byte
	MIMEType string
	FileName string
	IsVideo  bool
	IsAudio  bool
	Index    int
}

func FetchTikTokMedia(ctx context.Context, meta *TikTokMetadataResult, audio bool, maxBytes int64) ([]TikTokMedia, error) {
	if meta == nil {
		return nil, errors.New("metadata TikTok kosong")
	}
	if maxBytes <= 0 || maxBytes > maxTikTokDownload {
		maxBytes = maxTikTokDownload
	}
	var urls []string
	mimeType, ext := "", ""
	isVideo, isAudio := false, false
	switch {
	case audio:
		if strings.TrimSpace(meta.AudioURL) == "" {
			return nil, errors.New("audio publik tidak tersedia")
		}
		urls, mimeType, ext, isAudio = []string{meta.AudioURL}, "audio/mpeg", ".mp3", true
	case strings.TrimSpace(meta.VideoURL) != "":
		urls, mimeType, ext, isVideo = []string{meta.VideoURL}, "video/mp4", ".mp4", true
	case len(meta.Photos) > 0:
		urls, mimeType, ext = meta.Photos, "image/jpeg", ".jpg"
	default:
		return nil, errors.New("media publik tidak tersedia")
	}

	base := TikTokSanitizeFilename(meta.Author) + "_" + TikTokSanitizeFilename(meta.ID)
	items := make([]TikTokMedia, 0, len(urls))
	for i, mediaURL := range urls {
		data, err := fetchTikTokBytes(ctx, mediaURL, maxBytes)
		if err != nil {
			return nil, fmt.Errorf("media %d: %w", i+1, err)
		}
		name := base + ext
		if len(urls) > 1 {
			name = fmt.Sprintf("%s_%02d%s", base, i+1, ext)
		}
		items = append(items, TikTokMedia{Data: data, MIMEType: mimeType, FileName: name, IsVideo: isVideo, IsAudio: isAudio, Index: i + 1})
	}
	return items, nil
}

func fetchTikTokBytes(ctx context.Context, rawURL string, maxBytes int64) ([]byte, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, errors.New("URL media tidak aman (wajib HTTPS)")
	}
	req, err := newRequest(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", tiktokUserAgent)
	req.Header.Set("Referer", "https://www.tiktok.com/")
	resp, err := newTikTokHTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("download HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxBytes {
		return nil, fmt.Errorf("file melebihi batas %d MiB", maxBytes/(1<<20))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("file melebihi batas %d MiB", maxBytes/(1<<20))
	}
	if len(data) == 0 {
		return nil, errors.New("media kosong")
	}
	return data, nil
}
