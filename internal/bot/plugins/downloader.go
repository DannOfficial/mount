package plugins

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
	"mountstore/internal/bot/lib"
)

const downloaderTimeout = 3 * time.Minute

func registerDownloader(a *core.App, r *commands.Registry, enabled bool, maxFileMB int) {
	registerTikTokCommand(a, r, enabled, maxFileMB)
	registerInstagramCommand(a, r, enabled, maxFileMB)
	registerYouTubeCommand(a, r, enabled, maxFileMB)
}

// ============================================================
// TIKTOK
// ============================================================

func registerTikTokCommand(a *core.App, r *commands.Registry, enabled bool, maxFileMB int) {
	r.Register(commands.Command{
		Name:        "tiktok",
		Aliases:     []string{"tt"},
		Description: "Unduh video, foto, atau audio TikTok publik",
		Handler: func(c *commands.Context) error {
			if !enabled {
				return c.Reply("Fitur downloader sedang nonaktif.\nAktifkan downloader.enabled di konfigurasi bot.")
			}
			if len(c.Args) == 0 {
				return c.Reply(fmt.Sprintf(
					"*TIKTOK DOWNLOADER*\n\nFormat:\n%s tiktok <url> [audio]\n\nContoh:\n%s tiktok https://www.tiktok.com/@user/video/123456789\n%s tiktok https://www.tiktok.com/@user/video/123456789 audio",
					a.Prefix, a.Prefix, a.Prefix,
				))
			}

			rawURL := strings.TrimSpace(c.Args[0])
			if err := validatePlatformURL(rawURL, "tiktok.com"); err != nil {
				return c.Reply("URL TikTok tidak valid: " + err.Error())
			}
			audio := len(c.Args) > 1 && strings.EqualFold(strings.TrimSpace(c.Args[1]), "audio")

			ctx, cancel := downloaderContext(c.Context)
			defer cancel()

			meta, err := lib.TikTokMetadata(ctx, rawURL)
			if err != nil {
				return c.Reply("Gagal mengambil metadata TikTok:\n" + err.Error())
			}
			limit := downloaderByteLimit(maxFileMB)
			media, err := lib.FetchTikTokMedia(ctx, meta, audio, limit)
			if err != nil {
				return c.Reply("Gagal mengambil media TikTok:\n" + err.Error())
			}
			caption := fmt.Sprintf("%s\n@%s", strings.TrimSpace(meta.Title), strings.TrimSpace(meta.Author))
			for i, item := range media {
				item.MIMEType = verifiedTikTokMIME(item.Data, item.MIMEType, item.IsVideo, item.IsAudio)
				if err := a.SendMediaBytes(ctx, c.Chat, item.Data, item.MIMEType, caption, item.FileName); err != nil {
					return c.Reply(fmt.Sprintf("Upload/pengiriman media %d/%d gagal (MIME %s, %d bytes): %v", i+1, len(media), item.MIMEType, len(item.Data), err))
				}
			}
			return c.Reply(formatTikTokResult(meta, len(media), audio))
		},
	})
}

// ============================================================
// INSTAGRAM
// Command: .ig <url>
// Alias: .instagram
// ============================================================

func registerInstagramCommand(a *core.App, r *commands.Registry, enabled bool, maxFileMB int) {
	r.Register(commands.Command{
		Name:        "ig",
		Aliases:     []string{"instagram"},
		Description: "Ambil metadata dan kirim foto/video Instagram publik",
		Handler: func(c *commands.Context) error {
			if !enabled {
				return c.Reply("Fitur downloader sedang nonaktif.\nAktifkan downloader.enabled di konfigurasi bot.")
			}
			if len(c.Args) == 0 {
				return c.Reply(fmt.Sprintf(
					"*INSTAGRAM*\n\nFormat:\n%s ig <url>\n\nContoh:\n%s ig https://www.instagram.com/reel/SHORTCODE/\n%s ig https://www.instagram.com/p/SHORTCODE/",
					a.Prefix, a.Prefix, a.Prefix,
				))
			}

			rawURL := strings.TrimSpace(c.Args[0])
			canonical, err := lib.InstagramNormalizeURL(rawURL)
			if err != nil {
				return c.Reply("URL Instagram tidak valid: " + err.Error())
			}

			ctx, cancel := downloaderContext(c.Context)
			defer cancel()

			// Metadata dan URL media berasal langsung dari lib/instagram.go.
			// Tidak ada request ke situs web downloader pihak ketiga.
			meta, err := lib.InstagramMetadata(ctx, canonical)
			if err != nil {
				return c.Reply("Gagal mengambil metadata Instagram:\n" + err.Error())
			}

			caption := formatInstagramResult(meta, 0)
			if len(meta.Media) == 0 {
				return c.Reply(caption + "\n\nTidak ada URL media yang dapat diakses dari metadata Instagram.")
			}

			limit := downloaderByteLimit(maxFileMB)
			sent := 0
			var failures []string
			seen := make(map[string]bool)

			for i, item := range meta.Media {
				mediaURL := strings.TrimSpace(item.Download)
				if mediaURL == "" {
					mediaURL = strings.TrimSpace(item.URL)
				}
				if mediaURL == "" || seen[mediaURL] {
					continue
				}
				seen[mediaURL] = true

				data, contentType, err := fetchInstagramMedia(ctx, mediaURL, limit)
				if err != nil {
					failures = append(failures, fmt.Sprintf("media %d: %v", i+1, err))
					continue
				}

				fileName := instagramFileName(meta, i+1, contentType)
				mediaCaption := ""
				if sent == 0 {
					mediaCaption = caption
				}
				if err := a.SendMediaBytes(ctx, c.Chat, data, contentType, mediaCaption, fileName); err != nil {
					failures = append(failures, fmt.Sprintf("media %d gagal dikirim (%s, %d bytes): %v", i+1, contentType, len(data), err))
					continue
				}
				sent++
			}

			if sent == 0 {
				if len(failures) > 0 {
					return c.Reply(caption + "\n\nGagal mengunduh/mengirim media:\n" + strings.Join(failures, "\n"))
				}
				return c.Reply(caption + "\n\nTidak ditemukan file media yang bisa dikirim.")
			}

			result := formatInstagramResult(meta, sent)
			if len(failures) > 0 {
				result += "\n\nSebagian media gagal:\n" + strings.Join(failures, "\n")
			}
			return c.Reply(result)
		},
	})
}

func downloaderContext(parent context.Context) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	return context.WithTimeout(parent, downloaderTimeout)
}

func downloaderByteLimit(maxFileMB int) int64 {
	if maxFileMB <= 0 {
		maxFileMB = 20
	}
	return int64(maxFileMB) << 20
}

// fetchInstagramMedia hanya mengizinkan URL CDN Instagram/Meta untuk mencegah
// URL media dari metadata dipakai mengakses host internal atau layanan lain.
func fetchInstagramMedia(ctx context.Context, rawURL string, maxBytes int64) ([]byte, string, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, "", fmt.Errorf("URL media tidak valid")
	}
	if !isInstagramCDNHost(u.Hostname()) || u.Scheme != "https" {
		return nil, "", fmt.Errorf("host media bukan CDN HTTPS Instagram/Meta: %s", u.Hostname())
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/130.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "image/avif,image/webp,image/apng,image/*,video/*;q=0.9,*/*;q=0.8")
	client := &http.Client{
		Timeout: 45 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 5 {
				return fmt.Errorf("terlalu banyak redirect media")
			}
			if req.URL.Scheme != "https" || !isInstagramCDNHost(req.URL.Hostname()) {
				return fmt.Errorf("redirect ke host non-CDN Instagram ditolak")
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("CDN Instagram HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxBytes {
		return nil, "", fmt.Errorf("ukuran media melebihi batas %d MB", maxBytes>>20)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(data)) > maxBytes {
		return nil, "", fmt.Errorf("ukuran media melebihi batas %d MB", maxBytes>>20)
	}
	if len(data) == 0 {
		return nil, "", fmt.Errorf("file media kosong")
	}

	detected, _, _ := mime.ParseMediaType(http.DetectContentType(data))
	declared, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	contentType := detected
	if strings.HasPrefix(detected, "application/octet-stream") && (strings.HasPrefix(declared, "image/") || strings.HasPrefix(declared, "video/")) {
		contentType = declared
	}
	if !strings.HasPrefix(contentType, "image/") && !strings.HasPrefix(contentType, "video/") {
		return nil, "", fmt.Errorf("format media tidak didukung (detected %s, declared %s)", detected, declared)
	}
	return data, contentType, nil
}

func isInstagramCDNHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	return host == "cdninstagram.com" ||
		strings.HasSuffix(host, ".cdninstagram.com") ||
		host == "fbcdn.net" ||
		strings.HasSuffix(host, ".fbcdn.net")
}

func instagramFileName(meta *lib.InstagramMetadataResult, index int, contentType string) string {
	ext := ".bin"
	if extensions, _ := mime.ExtensionsByType(contentType); len(extensions) > 0 {
		ext = extensions[0]
	}
	if contentType == "image/jpeg" {
		ext = ".jpg"
	}
	if contentType == "video/mp4" {
		ext = ".mp4"
	}
	base := "instagram"
	if meta != nil && strings.TrimSpace(meta.Shortcode) != "" {
		base += "_" + meta.Shortcode
	}
	return fmt.Sprintf("%s_%02d%s", base, index, ext)
}

func formatInstagramResult(meta *lib.InstagramMetadataResult, sent int) string {
	if meta == nil {
		return "Metadata Instagram tidak tersedia."
	}
	author := strings.TrimSpace(meta.Author)
	if author == "" {
		author = "Unknown"
	}
	title := strings.TrimSpace(meta.Title)
	if title == "" {
		title = "Instagram post"
	}
	caption := strings.TrimSpace(meta.Caption)
	if caption == "" {
		caption = "-"
	}
	kind := strings.ToUpper(strings.TrimSpace(meta.Type))
	if kind == "" && len(meta.Media) > 0 {
		kind = strings.ToUpper(meta.Media[0].Type)
	}
	if kind == "" {
		kind = "UNKNOWN"
	}
	likes, comments, views := metric(meta.Likes), metric(meta.Comments), metric(meta.Views)
	date := strings.TrimSpace(meta.UploadDate)
	if date == "" {
		date = "-"
	}
	link := strings.TrimSpace(meta.CanonicalURL)
	if link == "" {
		link = strings.TrimSpace(meta.URL)
	}
	status := "Metadata berhasil diambil"
	if sent > 0 {
		status = fmt.Sprintf("%d media berhasil dikirim", sent)
	}
	return fmt.Sprintf(
		"*INSTAGRAM* \n\n"+
			"Judul: %s\n"+
			"Author: @%s\n"+
			"Tipe: %s\n"+
			"Upload: %s\n\n"+
			"*STATISTIK*\n"+
			"Views: %s\n"+
			"Likes: %s\n"+
			"Komentar: %s\n\n"+
			"*CAPTION*\n%s\n\n"+
			"URL: %s\n"+
			"Status: %s\n"+
			"Sumber: %s",
		title, author, kind, date, views, likes, comments, caption, link, status, meta.Source,
	)
}

// verifiedTikTokMIME checks downloaded bytes before selecting WhatsApp media type.
func verifiedTikTokMIME(data []byte, declared string, isVideo, isAudio bool) string {
	detected, _, _ := mime.ParseMediaType(http.DetectContentType(data))
	declared, _, _ = mime.ParseMediaType(strings.TrimSpace(declared))
	if isVideo {
		if strings.HasPrefix(detected, "video/") {
			return detected
		}
		return "video/mp4"
	}
	if isAudio {
		if strings.HasPrefix(detected, "audio/") {
			return detected
		}
		return "audio/mpeg"
	}
	if strings.HasPrefix(detected, "image/") {
		return detected
	}
	if strings.HasPrefix(declared, "image/") {
		return declared
	}
	return "application/octet-stream"
}

// ============================================================
// URL VALIDATION
// ============================================================

func validatePlatformURL(rawURL, allowedDomain string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("format URL tidak dapat dibaca")
	}
	if u.Scheme != "https" {
		return fmt.Errorf("URL harus menggunakan HTTPS")
	}
	if u.Hostname() == "" {
		return fmt.Errorf("domain URL kosong")
	}
	host := strings.ToLower(u.Hostname())
	allowedDomain = strings.ToLower(allowedDomain)
	if host != allowedDomain && !strings.HasSuffix(host, "."+allowedDomain) {
		return fmt.Errorf("domain harus berasal dari %s", allowedDomain)
	}
	return nil
}

// ============================================================
// TIKTOK RESULT FORMATTER
// ============================================================

func formatTikTokResult(meta *lib.TikTokMetadataResult, mediaCount int, audio bool) string {
	if meta == nil {
		return "Metadata TikTok tidak tersedia."
	}
	mode := "Video / Foto"
	if audio {
		mode = "Audio"
	}
	title := strings.TrimSpace(meta.Title)
	if title == "" {
		title = "Tidak tersedia"
	}
	author := strings.TrimSpace(meta.Author)
	if author == "" {
		author = "Unknown"
	}
	nickname := strings.TrimSpace(meta.Nickname)
	if nickname == "" {
		nickname = "-"
	}
	duration := meta.FormattedDuration
	if duration == "" {
		duration = "-"
	}
	resolution := meta.Resolution
	if resolution == "" {
		resolution = "-"
	}
	uploadDate := meta.UploadDate
	if uploadDate == "" {
		uploadDate = "-"
	}
	files := fmt.Sprintf("%d media dikirim langsung ke chat", mediaCount)
	return fmt.Sprintf(
		"*TIKTOK DOWNLOADER* \n\n"+
			"Judul: %s\n"+
			"Author: @%s\n"+
			"Nickname: %s\n"+
			"Durasi: %s\n"+
			"Resolusi: %s\n"+
			"Upload: %s\n\n"+
			"*STATISTIK*\n"+
			"Views: %s\n"+
			"Likes: %s\n"+
			"Komentar: %s\n"+
			"Share: %s\n\n"+
			"Mode: %s\n"+
			"Status: %s\n\n"+
			"Selesai — media tidak disimpan ke folder server.",
		title, author, nickname, duration, resolution, uploadDate,
		metric(meta.Views), metric(meta.Likes), metric(meta.Comments), metric(meta.Shares), mode, files,
	)
}

func metric(v *int64) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprintf("%d", *v)
}

// ============================================================
// YOUTUBE
// Commands:
// .yt search <query>
// .yt info <url>
// .yt mp4 <url>
// .yt mp3 <url>
// .yt stalk <channel-url-or-@handle>
// Alias: .youtube
// ============================================================

func registerYouTubeCommand(a *core.App, r *commands.Registry, enabled bool, maxFileMB int) {
	r.Register(commands.Command{
		Name:        "yt",
		Aliases:     []string{"youtube"},
		Description: "Cari, cek metadata, stalk channel, dan unduh video/audio YouTube",
		Handler: func(c *commands.Context) error {
			if !enabled {
				return c.Reply("Fitur downloader sedang nonaktif.\nAktifkan downloader.enabled di konfigurasi bot.")
			}
			if len(c.Args) == 0 {
				return c.Reply(fmt.Sprintf(
					"*YOUTUBE TOOLS*\n\n"+
						"Format:\n"+
						"%s yt search <kata kunci>\n"+
						"%s yt info <url>\n"+
						"%s yt mp4 <url>\n"+
						"%s yt mp3 <url>\n"+
						"%s yt shorts <url>\n"+
						"%s yt stalk <url-channel atau @handle>\n\n"+
						"Contoh:\n"+
						"%s yt search lofi music\n"+
						"%s yt mp4 https://youtu.be/VIDEO_ID\n"+
						"%s yt mp3 https://youtube.com/shorts/VIDEO_ID\n"+
						"%s yt stalk @YouTube",
					a.Prefix, a.Prefix, a.Prefix, a.Prefix, a.Prefix, a.Prefix,
					a.Prefix, a.Prefix, a.Prefix, a.Prefix,
				))
			}

			ctx, cancel := downloaderContext(c.Context)
			defer cancel()

			action := strings.ToLower(strings.TrimSpace(c.Args[0]))
			// Push the configured YouTube cookie (if any) into lib so metadata +
			// stream requests carry it "to the root" (the actual media bytes).
			lib.SetYouTubeCookie(a.GetConfig("youtube_cookie"))
			switch action {
			case "search", "s":
				if len(c.Args) < 2 {
					return c.Reply(fmt.Sprintf("Format: %s yt search <kata kunci>", a.Prefix))
				}
				query := strings.TrimSpace(strings.Join(c.Args[1:], " "))
				result, err := lib.YouTubeSearch(ctx, query, 10)
				if err != nil {
					return c.Reply("Pencarian YouTube gagal:\n" + err.Error())
				}
				return c.Reply(formatYouTubeSearch(result))

			case "stalk", "channel", "ch":
				if len(c.Args) < 2 {
					return c.Reply(fmt.Sprintf("Format: %s yt stalk <url-channel atau @handle>", a.Prefix))
				}
				channel, err := lib.YouTubeChannel(ctx, strings.TrimSpace(c.Args[1]), 5)
				if err != nil {
					return c.Reply("Gagal mengambil data channel YouTube:\n" + err.Error())
				}
				return c.Reply(formatYouTubeChannel(channel))

			case "info", "metadata":
				if len(c.Args) < 2 {
					return c.Reply(fmt.Sprintf("Format: %s yt info <url>", a.Prefix))
				}
				meta, err := lib.YouTubeMetadata(ctx, strings.TrimSpace(c.Args[1]))
				if err != nil {
					return c.Reply("Gagal mengambil metadata YouTube:\n" + err.Error())
				}
				return c.Reply(formatYouTubeMetadata(meta))

			case "mp4", "video", "mp3", "audio", "shorts":
				if len(c.Args) < 2 {
					return c.Reply(fmt.Sprintf("Format: %s yt %s <url>", a.Prefix, action))
				}
				mode := "mp4"
				if action == "mp3" || action == "audio" {
					mode = "mp3"
				}
				rawURL := strings.TrimSpace(c.Args[1])
				if _, err := lib.YouTubeNormalizeURL(rawURL); err != nil {
					return c.Reply("URL YouTube tidak valid: " + err.Error())
				}
				result, err := lib.YouTubeDownload(ctx, rawURL, mode, downloaderByteLimit(maxFileMB))
				if err != nil {
					return c.Reply("Download YouTube gagal:\n" + err.Error())
				}
				caption := formatYouTubeMetadata(result.Metadata)
				if err := a.SendMediaBytes(ctx, c.Chat, result.Data, result.MIMEType, caption, result.FileName); err != nil {
					return c.Reply(fmt.Sprintf("Upload/pengiriman YouTube gagal (MIME %s, %d bytes): %v", result.MIMEType, len(result.Data), err))
				}
				return c.Reply(fmt.Sprintf("*YOUTUBE DOWNLOAD* \n\nFile: %s\nFormat: %s\nUkuran: %.2f MB\nStatus: Berhasil dikirim.", result.FileName, strings.ToUpper(mode), float64(len(result.Data))/(1<<20)))

			default:
				// .yt <url> acts as a metadata lookup.
				meta, err := lib.YouTubeMetadata(ctx, c.Args[0])
				if err != nil {
					return c.Reply("Perintah YouTube tidak dikenal atau URL tidak valid.\nGunakan .yt untuk melihat bantuan.\n\n" + err.Error())
				}
				return c.Reply(formatYouTubeMetadata(meta))
			}
		},
	})
}

func formatYouTubeSearch(result *lib.YouTubeSearchResult) string {
	if result == nil || len(result.Items) == 0 {
		return "Tidak ada hasil pencarian YouTube."
	}
	var b strings.Builder
	fmt.Fprintf(&b, "*YOUTUBE SEARCH* \nKata kunci: %s\n\n", result.Query)
	for i, item := range result.Items {
		fmt.Fprintf(&b, "%d. *%s*\n", i+1, item.Title)
		fmt.Fprintf(&b, "   Channel: %s\n", firstDownloaderValue(item.Author, "-"))
		fmt.Fprintf(&b, "   Durasi: %s | Views: %s\n", firstDownloaderValue(item.Duration, "-"), firstDownloaderValue(item.Views, "-"))
		fmt.Fprintf(&b, "   %s\n\n", item.URL)
	}
	return strings.TrimSpace(b.String())
}

func formatYouTubeMetadata(meta *lib.YouTubeMetadataResult) string {
	if meta == nil {
		return "Metadata YouTube tidak tersedia."
	}
	title := firstDownloaderValue(meta.Title, "-")
	author := firstDownloaderValue(meta.Author, "-")
	duration := firstDownloaderValue(meta.DurationText, "-")
	upload := firstDownloaderValue(meta.UploadDate, "-")
	thumbnail := firstDownloaderValue(meta.Thumbnail, "-")
	desc := strings.TrimSpace(meta.Description)
	if len(desc) > 700 {
		desc = desc[:700] + "..."
	}
	if desc == "" {
		desc = "-"
	}
	kind := "VIDEO"
	if meta.IsShort {
		kind = "SHORTS"
	}
	if meta.IsLive {
		kind = "LIVE"
	}
	return fmt.Sprintf(
		"*YOUTUBE METADATA* \n\n"+
			"Judul: %s\nChannel: %s\nTipe: %s\nDurasi: %s\nViews: %s\nUpload: %s\n\n"+
			"*DESKRIPSI*\n%s\n\nThumbnail: %s\nURL: %s",
		title, author, kind, duration, formatDownloaderNumber(meta.Views), upload, desc, thumbnail, meta.URL,
	)
}

func formatYouTubeChannel(channel *lib.YouTubeChannelResult) string {
	if channel == nil {
		return "Data channel YouTube tidak tersedia."
	}
	var b strings.Builder
	fmt.Fprintf(&b, "*YOUTUBE CHANNEL STALK* \n\nNama: %s\nHandle: %s\nChannel ID: %s\nSubscriber: %s\nJumlah video: %s\nDeskripsi: %s\nURL: %s",
		firstDownloaderValue(channel.Name, "-"),
		firstDownloaderValue(channel.Handle, "-"),
		firstDownloaderValue(channel.ID, "-"),
		firstDownloaderValue(channel.Subscribers, "Tidak ditampilkan YouTube"),
		firstDownloaderValue(channel.VideoCount, "-"),
		firstDownloaderValue(channel.Description, "-"),
		channel.URL,
	)
	if len(channel.Latest) > 0 {
		b.WriteString("\n\n*VIDEO TERBARU*\n")
		for i, item := range channel.Latest {
			fmt.Fprintf(&b, "%d. %s\n%s\n", i+1, item.Title, item.URL)
		}
	}
	return b.String()
}

func firstDownloaderValue(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

func formatDownloaderNumber(value int64) string {
	if value <= 0 {
		return "-"
	}
	return fmt.Sprintf("%d", value)
}
