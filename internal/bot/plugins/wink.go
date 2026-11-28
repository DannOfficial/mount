package plugins

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
	"google.golang.org/protobuf/proto"
	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
)

const (
	winkBaseURL     = "https://wink.ai/"
	winkWorkspace   = "https://wink.ai/workspace"
	winkVideoRepair = "https://wink.ai/video-repair/upload"

	winkOauthURL    = "https://account.meitu.com/oauth/access_token"
	winkUserInfoAPI = "/api/user/info.json?client_id=1189857605&version=5.11.1&client_language=en_US"
	winkClientId    = "1189857605"

	winkUploadSubdir = "wink-uploads"

	winkFlowTimeout = 10 * time.Minute
)

var winkUploadTmpDir = filepath.Join(os.TempDir(), winkUploadSubdir)

var winkChromeSearchPaths = winkChromeSearchPathsFor(runtime.GOOS)

func winkChromeSearchPathsFor(goos string) []string {
	switch goos {
	case "windows":
		return []string{
			"$(LOCALAPPDATA)\\ms-playwright\\chromium-1200\\chrome-win64\\chrome.exe",
			"$(LOCALAPPDATA)\\ms-playwright\\chromium-1200\\chrome-linux64\\chrome",
			"$(LOCALAPPDATA)\\puppeteer\\chrome\\win64-127.0.6533.72\\chrome-win64\\chrome.exe",
			"$(LOCALAPPDATA)\\.agent-browser\\browsers\\chrome-158.0.8127.36\\chrome.exe",
			"$(PROGRAMFILES)\\Google\\Chrome\\Application\\chrome.exe",
			"$(PROGRAMFILES_X86)\\Google\\Chrome\\Application\\chrome.exe",
			"$(PROGRAMFILES)\\Microsoft\\Edge\\Application\\msedge.exe",
			"$(PROGRAMFILES_X86)\\Microsoft\\Edge\\Application\\msedge.exe",
			"$(LOCALAPPDATA)\\Google\\Chrome\\Application\\chrome.exe",
			"$(PROGRAMFILES)\\Chromium\\Application\\chromium.exe",
			"$(PROGRAMFILES_X86)\\Chromium\\Application\\chromium.exe",
			"C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe",
			"C:\\Program Files (x86)\\Google\\Chrome\\Application\\chrome.exe",
			"C:\\Program Files\\Microsoft\\Edge\\Application\\msedge.exe",
			"C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe",
		}
	case "darwin":
		return []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/opt/homebrew/bin/chromium",
			"/usr/local/bin/chromium",
			"/usr/bin/chromium",
		}
	default:
		return []string{
			"/home/z/.cache/ms-playwright/chromium-1200/chrome-linux64/chrome",
			"/home/z/.cache/puppeteer/chrome/linux-157.0.8103.78/chrome-linux64/chrome",
			"/home/z/.agent-browser/browsers/chrome-158.0.8127.36/chrome",
			"/usr/bin/chromium",
			"/usr/bin/chromium-browser",
			"/usr/bin/google-chrome",
			"/usr/bin/google-chrome-stable",
			"/usr/local/bin/chromium",
			"/snap/bin/chromium",
		}
	}
}

func winkExpandEnvPath(p string) string {
	for _, name := range []string{"LOCALAPPDATA", "PROGRAMFILES", "PROGRAMFILES_X86", "APPDATA", "HOME", "USERPROFILE"} {
		marker := "$(" + name + ")"
		if strings.Contains(p, marker) {
			if v := os.Getenv(name); v != "" {
				p = strings.ReplaceAll(p, marker, v)
			}
		}
	}
	return p
}

var winkBrowserMu sync.Mutex

var (
	winkResolvedChromeMu sync.Mutex
	winkResolvedChrome   string
)

func resolveWinkChrome(a *core.App) (string, error) {
	winkResolvedChromeMu.Lock()
	defer winkResolvedChromeMu.Unlock()

	if a != nil {
		if v := strings.TrimSpace(a.GetConfig("wink_chrome_bin")); v != "" {
			if isExecutable(v) {
				winkResolvedChrome = v
				return v, nil
			}
			winkResolvedChrome = ""
		}
	}

	if winkResolvedChrome != "" && isExecutable(winkResolvedChrome) {
		return winkResolvedChrome, nil
	}
	winkResolvedChrome = ""

	var tried []string
	for _, p := range winkChromeSearchPaths {
		expanded := winkExpandEnvPath(p)
		if expanded != p {
			tried = append(tried, expanded)
		} else {
			tried = append(tried, p)
		}
		if isExecutable(expanded) {
			winkResolvedChrome = expanded
			return expanded, nil
		}
	}
	hint := "Install Chrome/Edge (Windows: unduh dari google.com/chrome atau pakai Microsoft Edge bawaan; Linux: `apt install chromium-browser`; macOS: brew install chromium), atau set config `wink_chrome_bin` ke path binary."
	return "", fmt.Errorf("chromium/chrome binary tidak ditemukan. %s Path dicoba: %s", hint, strings.Join(tried, ", "))
}

func isExecutable(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		lower := strings.ToLower(path)
		for _, ext := range []string{".exe", ".bat", ".cmd"} {
			if strings.HasSuffix(lower, ext) {
				return true
			}
		}
		return false
	}
	return st.Mode().Perm()&0o111 != 0
}

type winkMediaPayload struct {
	Data        []byte
	MIMEType    string
	FileName    string
	ContentType string
}

func downloadWinkMedia(a *core.App, ctx context.Context, ev *events.Message, kind string) winkMediaPayload {
	out := winkMediaPayload{}
	if a.WA == nil {
		return out
	}
	switch kind {
	case "image":
		m := ev.Message.GetImageMessage()
		out.MIMEType = strings.TrimSpace(m.GetMimetype())
		if out.MIMEType == "" {
			out.MIMEType = "image/jpeg"
		}
		out.FileName = "wink-image.jpg"
		out.ContentType = out.MIMEType
		if data, e := a.WA.Download(ctx, m); e == nil {
			out.Data = data
		} else {
			a.Logf("WINK", "image download failed: %v", e)
		}
	case "video":
		m := ev.Message.GetVideoMessage()
		out.MIMEType = strings.TrimSpace(m.GetMimetype())
		if out.MIMEType == "" {
			out.MIMEType = "video/mp4"
		}
		out.FileName = "wink-video.mp4"
		out.ContentType = out.MIMEType
		if data, e := a.WA.Download(ctx, m); e == nil {
			out.Data = data
		} else {
			a.Logf("WINK", "video download failed: %v", e)
		}
	case "document":
		m := ev.Message.GetDocumentMessage()
		out.MIMEType = strings.TrimSpace(m.GetMimetype())
		if out.MIMEType == "" {
			out.MIMEType = "application/octet-stream"
		}
		out.FileName = strings.TrimSpace(m.GetFileName())
		if out.FileName == "" {
			out.FileName = "wink-document"
		}
		out.ContentType = out.MIMEType
		if data, e := a.WA.Download(ctx, m); e == nil {
			out.Data = data
		} else {
			a.Logf("WINK", "document download failed: %v", e)
		}
	}
	return out
}

func winkMediaType(ev *events.Message) (bool, string) {
	if ev == nil || ev.Message == nil {
		return false, ""
	}
	msg := ev.Message
	switch {
	case msg.GetImageMessage() != nil:
		return true, "image"
	case msg.GetVideoMessage() != nil:
		return true, "video"
	case msg.GetDocumentMessage() != nil:
		return true, "document"
	}
	return false, ""
}

func winkMIMEAcceptsUpload(mime string) bool {
	m := strings.ToLower(strings.TrimSpace(mime))
	if m == "" {
		return false
	}
	if strings.HasPrefix(m, "image/") || strings.HasPrefix(m, "video/") {
		return true
	}
	switch m {
	case "application/x-flv",
		"application/x-matroska",
		"application/ogg",
		"application/vnd.rn-realmedia",
		"application/x-msvideo",
		"application/annodex":
		return true
	}
	return false
}

func winkPersistMedia(media winkMediaPayload) (string, error) {
	if len(media.Data) == 0 {
		return "", fmt.Errorf("media kosong")
	}
	if err := os.MkdirAll(winkUploadTmpDir, 0755); err != nil {
		return "", err
	}
	ext := winkExtForMIME(media.MIMEType, media.FileName)
	name := fmt.Sprintf("wink-%d%s", time.Now().UnixNano(), ext)
	path := filepath.Join(winkUploadTmpDir, name)
	if err := os.WriteFile(path, media.Data, 0644); err != nil {
		return "", err
	}
	return path, nil
}

func winkExtForMIME(mime, fileName string) string {
	mime = strings.ToLower(strings.TrimSpace(mime))
	switch {
	case strings.HasPrefix(mime, "image/png"):
		return ".png"
	case strings.HasPrefix(mime, "image/jpeg"), strings.HasPrefix(mime, "image/jpg"):
		return ".jpg"
	case strings.HasPrefix(mime, "image/bmp"):
		return ".bmp"
	case strings.HasPrefix(mime, "video/mp4"):
		return ".mp4"
	case strings.HasPrefix(mime, "video/quicktime"):
		return ".mov"
	case strings.HasPrefix(mime, "video/x-msvideo"):
		return ".avi"
	case strings.HasPrefix(mime, "video/x-flv"):
		return ".flv"
	case strings.HasPrefix(mime, "video/3gpp"):
		return ".3gp"
	case strings.HasPrefix(mime, "video/x-m4v"):
		return ".m4v"
	}
	if ext := strings.ToLower(filepath.Ext(fileName)); ext != "" {
		return ext
	}
	return ".bin"
}

func winkSanitizeCookieStr(raw string) string {
	cleaned := strings.ReplaceAll(raw, "\r", "\n")
	cleaned = stripLineNumberPrefixes(cleaned)
	cleaned = strings.ReplaceAll(cleaned, "\n", " ")
	cleaned = splitMergedCookiePairs(cleaned)
	for strings.Contains(cleaned, "  ") {
		cleaned = strings.ReplaceAll(cleaned, "  ", " ")
	}
	parts := strings.Split(cleaned, ";")
	var keep []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		for {
			i := 0
			for i < len(p) && p[i] >= '0' && p[i] <= '9' {
				i++
			}
			if i > 0 && i < len(p) && p[i] == ':' {
				after := strings.TrimSpace(p[i+1:])
				if after != "" && (after[0] == '_' || (after[0] >= 'a' && after[0] <= 'z') ||
					(after[0] >= 'A' && after[0] <= 'Z')) {
					p = after
					continue
				}
			}
			break
		}
		if !strings.Contains(p, "=") {
			continue
		}
		keep = append(keep, p)
	}
	return strings.Join(keep, "; ")
}

func splitMergedCookiePairs(s string) string {
	var out strings.Builder
	out.Grow(len(s) + 16)
	i := 0
	for i < len(s) {
		ch := s[i]
		if ch == ' ' && i+3 < len(s) {
			j := i + 1
			if j < len(s) && (s[j] == '_' || (s[j] >= 'a' && s[j] <= 'z') ||
				(s[j] >= 'A' && s[j] <= 'Z')) {
				k := j + 1
				for k < len(s) && k-j < 40 && (s[k] == '_' || s[k] == '-' || s[k] == '.' ||
					(s[k] >= 'a' && s[k] <= 'z') || (s[k] >= 'A' && s[k] <= 'Z') ||
					(s[k] >= '0' && s[k] <= '9')) {
					k++
				}
				if k-j >= 2 && k < len(s) && s[k] == '=' {
					if i > 0 && s[i-1] != ';' && s[i-1] != ' ' {
						out.WriteByte(';')
						out.WriteByte(' ')
						i = i + 1
						continue
					}
				}
			}
		}
		out.WriteByte(ch)
		i++
	}
	return out.String()
}

func stripLineNumberPrefixes(s string) string {
	lines := strings.Split(s, "\n")
	for i, ln := range lines {
		j := 0
		for j < len(ln) && (ln[j] == ' ' || ln[j] == '\t') {
			j++
		}
		rest := ln[j:]
		k := 0
		for k < len(rest) && rest[k] >= '0' && rest[k] <= '9' {
			k++
		}
		if k > 0 && k < len(rest) && rest[k] == ':' {
			after := rest[k+1:]
			if after != "" && (after[0] == '_' || (after[0] >= 'a' && after[0] <= 'z') ||
				(after[0] >= 'A' && after[0] <= 'Z')) {
				lines[i] = after
			}
		}
	}
	return strings.Join(lines, "\n")
}

func winkInjectCookies(ctx context.Context, cookieStr string) (int, error) {
	clean := winkSanitizeCookieStr(cookieStr)
	if clean == "" {
		return 0, fmt.Errorf("cookie string kosong setelah sanitasi")
	}
	parts := strings.Split(clean, ";")
	var params []*network.CookieParam
	count := 0
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		eq := strings.Index(p, "=")
		if eq <= 0 {
			continue
		}
		name := strings.TrimSpace(p[:eq])
		val := strings.TrimSpace(p[eq+1:])
		if name == "" {
			continue
		}
		params = append(params, &network.CookieParam{
			Name:     name,
			Value:    val,
			Domain:   ".wink.ai",
			Path:     "/",
			Secure:   true,
			HTTPOnly: false,
			SameSite: network.CookieSameSiteNone,
		})
		count++
	}
	if count == 0 {
		return 0, fmt.Errorf("tidak ada cookie valid setelah parsing")
	}
	if _, err := chromedp.Call(ctx, network.SetCookies, network.SetCookiesParams{Cookies: params}); err != nil {
		return 0, fmt.Errorf("network.SetCookies: %w", err)
	}
	return count, nil
}

func winkBypassUpload(ctx context.Context, a *core.App, mediaPath, cookieStr, featureURL, modeName string, logf func(string, ...any)) (metaURL string, metaStatus int, resultURL string, authed bool, err error) {
	chromeBin, err := resolveWinkChrome(a)
	if err != nil {
		return "", 0, "", false, err
	}
	logf("chromium binary: %s", chromeBin)

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(chromeBin),
		chromedp.Flag("headless", "new"),
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("disable-gpu", true),
		chromedp.UserAgent("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"),
	)
	allocCtx, cancel := chromedp.NewExecAllocator(ctx, opts...)
	defer cancel()
	bctx, cancel := chromedp.NewContext(allocCtx)
	defer cancel()
	defer chromedp.Cancel(bctx)

	var (
		metaMu      sync.Mutex
		metaHits    []string
		resultMu    sync.Mutex
		tempHits    []string
		baseStems   = map[string]bool{}
		originalURL string
	)
	if listenErr := chromedp.Listen(bctx, func(ev any) {
		if e, ok := ev.(*network.EventResponseReceived); ok {
			u := e.Response.URL
			switch {
			case strings.Contains(u, "meta_info.json"):
				metaMu.Lock()
				metaHits = append(metaHits, fmt.Sprintf("url=%s status=%d", u, e.Response.Status))
				metaMu.Unlock()
			case strings.HasPrefix(u, "https://mt-wink-storage.meitudata.com/temp/") && e.Response.Status == 200:
				resultMu.Lock()
				tempHits = append(tempHits, u)
				resultMu.Unlock()
			}
		}
	}); listenErr != nil {
		return "", 0, "", false, fmt.Errorf("listen network: %w", listenErr)
	}

	logf("opening %s ...", winkWorkspace)
	if err := winkInstallPersistentSpy(bctx); err != nil {
		logf("WARN: persistent spy install failed: %v", err)
	} else {
		logf("persistent spy installed (survives navigations via AddScriptToEvaluateOnNewDocument)")
	}
	navCtx, navCancel := context.WithTimeout(bctx, 90*time.Second)
	defer navCancel()
	if _, e := chromedp.RunResponse(navCtx, chromedp.Navigate(winkWorkspace)); e != nil {
		return "", 0, "", false, fmt.Errorf("navigate workspace: %w", e)
	}
	if _, e := chromedp.Run(bctx, chromedp.Sleep(5*time.Second)); e != nil {
		logf("WARN: post-navigate sleep failed: %v", e)
	}
	logf("workspace loaded")

	if cookieStr != "" {
		lsJSON := a.GetConfig("wink_local_storage")
		if lsJSON != "" {
			logf("injecting localStorage (%d chars) via JS ...", len(lsJSON))
			escaped := strings.ReplaceAll(lsJSON, "\\", "\\\\")
			escaped = strings.ReplaceAll(escaped, "'", "\\'")
			escaped = strings.ReplaceAll(strings.ReplaceAll(escaped, "\n", "\\n"), "\r", "\\r")
			injectLSJS := fmt.Sprintf(`(function(raw){
                                try {
                                        var data = JSON.parse(raw);
                                        var count = 0;
                                        for (var k in data.localStorage) {
                                                if (data.localStorage.hasOwnProperty(k)) {
                                                        try { localStorage.setItem(k, data.localStorage[k]); count++; } catch(e) {}
                                                }
                                        }
                                        for (var k in data.sessionStorage) {
                                                if (data.sessionStorage.hasOwnProperty(k)) {
                                                        try { sessionStorage.setItem(k, data.sessionStorage[k]); count++; } catch(e) {}
                                                }
                                        }
                                        return 'injected ' + count + ' storage keys';
                                } catch(e) { return 'ERR: ' + e.message; }
                        })('%s')`, escaped)
			lsRes, lsErr := chromedp.Run(bctx, chromedp.Evaluate[string](injectLSJS))
			if lsErr != nil {
				logf("WARN: localStorage injection failed: %v", lsErr)
			} else {
				logf("localStorage injection: %s", lsRes)
			}
		} else {
			logf("WARN: no localStorage in config — SPA will not recognize login.")
		}
		logf("injecting session cookie via CDP network.SetCookies (%d chars raw) ...", len(cookieStr))
		n, e := winkInjectSavedSession(bctx, a, cookieStr)
		if e != nil {
			logf("WARN: cookie injection failed: %v", e)
		} else {
			logf("cookie injection OK: %d cookies set", n)
		}
		logf("reloading workspace with injected session...")
		if _, e := chromedp.RunResponse(bctx, chromedp.Navigate(winkWorkspace)); e != nil {
			logf("WARN: reload after injection failed: %v", e)
		}
		if _, e := chromedp.Run(bctx, chromedp.Sleep(5*time.Second)); e != nil {
			logf("WARN: post-reload sleep failed: %v", e)
		}
		logf("verifying session via SPA /api/user/info.json (persistent spy captures response automatically)...")
		uiStatus, uiBody := winkWaitTrackedResponse(bctx, "/api/user/info", 0, 20*time.Second)
		preAuthRes := fmt.Sprintf("HTTP %d body=%s", uiStatus, uiBody)
		logf("pre-upload session verify: %s", preAuthRes)
		authed = winkAuthOK(preAuthRes)
		if !authed && (uiBody == "TIMEOUT" || uiBody == "CTX_DONE") {
			logf("SPA did not fetch /api/user/info.json within 20s, trying fallback...")
			fb := winkCheckAuth(bctx, 400, 8*time.Second)
			logf("fallback verify: %s", fb)
			authed = winkAuthOK(fb)
		}
		if authed {
			logf("session valid — HD enhancement will be available")
		} else {
			logf("session invalid — upload-only mode (HD enhancement disabled)")
		}
	}

	targetURL := winkVideoRepair
	if strings.TrimSpace(featureURL) != "" {
		if strings.HasPrefix(featureURL, "http") {
			targetURL = featureURL
		} else {
			targetURL = winkBaseURL + strings.TrimPrefix(featureURL, "/")
		}
	}
	snapshotTemp := func() {
		resultMu.Lock()
		for _, u := range tempHits {
			baseStems[winkURLStem(u)] = true
		}
		resultMu.Unlock()
		dom := winkEval(bctx, `(function(){var o=[];document.querySelectorAll('img').forEach(function(i){var s=i.src||'';if(s.indexOf('https://mt-wink-storage.meitudata.com/temp/')===0)o.push(s);});return JSON.stringify(o);})()`)
		var list []string
		if json.Unmarshal([]byte(dom), &list) == nil {
			for _, u := range list {
				baseStems[winkURLStem(u)] = true
			}
		}
	}
	tempCount := func() int {
		resultMu.Lock()
		defer resultMu.Unlock()
		return len(tempHits)
	}
	uploadFile := func() error {
		metaMu.Lock()
		metaHits = nil
		metaMu.Unlock()
		logf("navigating to feature upload page: %s", targetURL)
		if _, e := chromedp.RunResponse(bctx, chromedp.Navigate(targetURL)); e != nil {
			return fmt.Errorf("navigate upload page: %w", e)
		}
		_, _ = chromedp.Run(bctx, chromedp.Sleep(3*time.Second))

		if strings.TrimSpace(modeName) != "" {
			logf("selecting mode: %s", modeName)
			modeSelectJS := fmt.Sprintf(`(function(){
                        function fire(el) {
                                var r = el.getBoundingClientRect();
                                var o = {bubbles:true,cancelable:true,clientX:r.left+r.width/2,clientY:r.top+r.height/2,view:window,button:0};
                                el.dispatchEvent(new PointerEvent('pointerdown',o));
                                el.dispatchEvent(new MouseEvent('mousedown',o));
                                el.dispatchEvent(new PointerEvent('pointerup',o));
                                el.dispatchEvent(new MouseEvent('mouseup',o));
                                el.dispatchEvent(new MouseEvent('click',o));
                        }
                        var want = %q.toLowerCase();
                        var els = document.querySelectorAll('button, [role=button], div[class*="item"], div[class*="card"], [class*="resolution"] *, [class*="quality"] *, [class*="mode"] *');
                        var best = null;
                        var bestScore = 0;
                        for (var i = 0; i < els.length; i++) {
                                var el = els[i];
                                var rect = el.getBoundingClientRect();
                                if (rect.width < 20 || rect.height < 10) continue;
                                if (el.children.length > 2) continue;
                                var t = (el.textContent || '').trim().toLowerCase();
                                if (!t || t.length > 40) continue;
                                var score = 0;
                                if (t === want) score = 100;
                                else if (t.indexOf(want) !== -1) score = 80;
                                else {
                                        var parts = want.split(/[\s\-_]+/);
                                        for (var p = 0; p < parts.length; p++) {
                                                if (parts[p].length > 0 && t.indexOf(parts[p]) !== -1) score += 20;
                                        }
                                }
                                if (score > bestScore) { bestScore = score; best = el; }
                        }
                        if (best && bestScore >= 40) {
                                fire(best);
                                return 'CLICKED: ' + (best.textContent || '').trim();
                        }
                        return 'NOT_FOUND (want=' + want + ')';
                })()`, modeName)
			modeRes, _ := chromedp.Run(bctx, chromedp.Evaluate[string](modeSelectJS))
			logf("mode selection: %s", modeRes)
			_, _ = chromedp.Run(bctx, chromedp.Sleep(2*time.Second))
		}

		snapshotTemp()
		uploadMark := tempCount()
		logf("setting files on <input type=file>: %s", filepath.Base(mediaPath))
		upCtx, upCancel := context.WithTimeout(bctx, 30*time.Second)
		defer upCancel()
		if _, e := chromedp.Run(upCtx, chromedp.Steps(
			chromedp.WaitReady(`input[type=file]`),
			chromedp.SetUploadFiles(`input[type=file]`, []string{mediaPath}),
		)); e != nil {
			return fmt.Errorf("setUploadFiles: %w", e)
		}
		logf("upload dispatched, polling for meta_info.json ...")

		// Modal-detection JS: looks for the "Upgrade" / "Insufficient credits"
		// / "Subscribe" pricing modal that wink.ai shows when the account has
		// no credits left. When this modal appears, enhancement never starts
		// and meta_info.json is never produced — so we surface a clear error
		// instead of waiting the full 40s with a generic message.
		modalCheckJS := `(function(){
			var all = document.querySelectorAll('*');
			for (var i = 0; i < all.length; i++) {
				var el = all[i];
				if (el.children.length !== 0) continue;
				var t = (el.innerText || '').trim();
				if (!t || t.length > 200) continue;
				var tl = t.toLowerCase();
				if (tl.indexOf('insufficient') !== -1 ||
				    tl.indexOf('upgrade') !== -1 ||
				    tl.indexOf('subscribe to') !== -1 ||
				    tl.indexOf('out of credits') !== -1 ||
				    tl.indexOf('no credits') !== -1) {
					return t.substring(0, 150);
				}
			}
			return '';
		})()`

		deadline := time.Now().Add(40 * time.Second)
		var modalSeen string
		for time.Now().Before(deadline) {
			metaMu.Lock()
			n := len(metaHits)
			metaMu.Unlock()
			if n > 0 {
				break
			}
			// Check for the Upgrade/credits-exhausted modal — if it is showing,
			// enhancement cannot proceed (no credits), so we abort early with
			// a clear message instead of waiting the full 40s.
			if modalSeen == "" {
				if md, _ := chromedp.Run(bctx, chromedp.Evaluate[string](modalCheckJS)); strings.TrimSpace(md) != "" {
					modalSeen = strings.TrimSpace(md)
					logf("detected account modal: %q", modalSeen)
				}
			}
			if modalSeen != "" {
				// Give it a couple more polls in case meta_info lands anyway
				// (some accounts get a preview even with the modal up).
				earlyDeadline := time.Now().Add(5 * time.Second)
				for time.Now().Before(earlyDeadline) {
					metaMu.Lock()
					n2 := len(metaHits)
					metaMu.Unlock()
					if n2 > 0 {
						break
					}
					time.Sleep(500 * time.Millisecond)
				}
				metaMu.Lock()
				n2 := len(metaHits)
				metaMu.Unlock()
				if n2 == 0 {
					return fmt.Errorf("kredit akun wink.ai habis — modal \"%s\" muncul. Enhancement HD butuh kredit. Berlangganan di wink.ai/pricing atau ganti akun", modalSeen)
				}
				break
			}
			if ctx.Err() != nil {
				break
			}
			time.Sleep(500 * time.Millisecond)
		}
		metaMu.Lock()
		hits := append([]string{}, metaHits...)
		metaMu.Unlock()
		if len(hits) == 0 {
			return fmt.Errorf("meta_info.json tidak terdeteksi dalam 40s (mungkin file ditolak oleh validasi Wink, mis. <64px untuk gambar, atau akun kehabisan kredit)")
		}

		first := hits[0]
		for _, part := range strings.Split(first, " ") {
			if strings.HasPrefix(part, "url=") {
				metaURL = strings.TrimPrefix(part, "url=")
			} else if strings.HasPrefix(part, "status=") {
				fmt.Sscanf(strings.TrimPrefix(part, "status="), "%d", &metaStatus)
			}
		}
		logf("meta_info.json: %s (status=%d)", metaURL, metaStatus)

		logf("waiting for initial result URL on mt-wink-storage.meitudata.com/temp/ ...")
		originalURL = ""
		resultURL = ""
		origDeadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(origDeadline) && originalURL == "" {
			resultMu.Lock()
			for i := uploadMark; i < len(tempHits); i++ {
				if !baseStems[winkURLStem(tempHits[i])] {
					originalURL = tempHits[i]
					break
				}
			}
			resultMu.Unlock()
			if originalURL != "" {
				resultURL = originalURL
				break
			}
			if ctx.Err() != nil {
				break
			}
			time.Sleep(500 * time.Millisecond)
		}
		if originalURL == "" {
			logf("WARN: initial result URL not captured in 20s")
		} else {
			logf("initial result URL (original upload): %s", originalURL)
		}
		return nil
	}
	if err := uploadFile(); err != nil {
		return "", 0, "", false, err
	}

	logf("checking if feature page needs login (after upload)...")
	if winkAutoLoginOnPage(bctx, a, logf) {
		authed = true
		logf("auto-login on feature page succeeded, re-uploading so only your file is processed in the logged-in session")
		if err := uploadFile(); err != nil {
			return "", 0, "", false, err
		}
	} else {
		logf("auto-login not needed or failed, current authed=%v", authed)
	}

	if cookieStr != "" && authed {
		snapshotTemp()
		startMark := tempCount()
		logf("clicking enhancement trigger button...")
		clickRes, _ := chromedp.Run(bctx, chromedp.Evaluate[string](`(function(){
                        function fire(el) {
                                var r = el.getBoundingClientRect();
                                var o = {bubbles:true,cancelable:true,clientX:r.left+r.width/2,clientY:r.top+r.height/2,view:window,button:0};
                                el.dispatchEvent(new PointerEvent('pointerdown',o));
                                el.dispatchEvent(new MouseEvent('mousedown',o));
                                el.dispatchEvent(new PointerEvent('pointerup',o));
                                el.dispatchEvent(new MouseEvent('mouseup',o));
                                el.dispatchEvent(new MouseEvent('click',o));
                        }
                        var btn = document.querySelector('[class*="submitButton"]');
                        if (btn) {
                                var t = (btn.textContent || '').trim().toLowerCase();
                                if (t.indexOf('sign up') === -1 && t.indexOf('log in') === -1) {
                                        fire(btn);
                                        return 'CLICKED: ' + t;
                                }
                        }
                        var els = document.querySelectorAll('button, [role=button], div[class*="button"], div[class*="start"], div[class*="trigger"]');
                        var kws = ['start', 'enhance', 'begin', 'process', 'repair', 'restore', 'upscaler', 'continue', 'generate'];
                        for (var i = 0; i < els.length; i++) {
                                var el = els[i];
                                var rect = el.getBoundingClientRect();
                                if (rect.width < 30 || rect.height < 15) continue;
                                var t = (el.textContent || '').trim().toLowerCase();
                                if (!t || t.length > 40) continue;
                                if (t.indexOf('sign up') !== -1 || t.indexOf('log in') !== -1) continue;
                                for (var k = 0; k < kws.length; k++) {
                                        if (t.indexOf(kws[k]) !== -1) { fire(el); return 'CLICKED: ' + t; }
                                }
                        }
                        return 'NO_TRIGGER_FOUND';
                })()`))
		logf("enhancement trigger: %s", clickRes)

		baseList := make([]string, 0, len(baseStems))
		for k := range baseStems {
			baseList = append(baseList, k)
		}
		logf("baseline: %d temp URLs from history/page-load are excluded from result", len(baseList))
		baseJSON, _ := json.Marshal(baseList)
		pickJS := `(function(base){
			var imgs = document.querySelectorAll('img');
			var best = '', area = -1;
			for (var i = 0; i < imgs.length; i++) {
				var im = imgs[i];
				var src = im.src || '';
				if (src.indexOf('https://mt-wink-storage.meitudata.com/temp/') !== 0) continue;
				if (base.indexOf(src.split('?')[0]) !== -1) continue;
				var a = (im.naturalWidth || 0) * (im.naturalHeight || 0);
				if (a >= area) { area = a; best = src; }
			}
			return best;
		})(` + string(baseJSON) + `)`
		readyJS := `(function(){` + winkJSLib + `
			var els = document.querySelectorAll('button,a,[role=button],div,span');
			for (var i = 0; i < els.length; i++) {
				var el = els[i];
				if (el.children.length > 2 || !wkVisible(el)) continue;
				var t = (el.innerText || '').trim().toLowerCase();
				if (t && t.length < 30 && (t.indexOf('download') !== -1 || t === 'save')) return 'READY';
			}
			return 'WAIT';
		})()`

		hdDeadline := time.Now().Add(300 * time.Second)
		resultURL = ""
		candidate := ""
		var candSince time.Time
		for time.Now().Before(hdDeadline) {
			if ctx.Err() != nil {
				break
			}
			found := winkEval(bctx, pickJS)
			if strings.HasPrefix(found, "ERR:") {
				found = ""
			}
			if found == "" {
				resultMu.Lock()
				for i := len(tempHits) - 1; i >= startMark; i-- {
					if !baseStems[winkURLStem(tempHits[i])] {
						found = tempHits[i]
						break
					}
				}
				resultMu.Unlock()
			}
			if found != "" && found != candidate {
				candidate = found
				candSince = time.Now()
				logf("result candidate: %s", candidate)
			}
			if candidate != "" {
				stable := time.Since(candSince)
				ready := winkEval(bctx, readyJS) == "READY"
				if (ready && stable >= 8*time.Second) || stable >= 25*time.Second {
					resultURL = candidate
					logf("HD result final (stable %s, ready=%v): %s", stable.Round(time.Second), ready, resultURL)
					break
				}
			}
			time.Sleep(2 * time.Second)
		}
		if resultURL == "" && candidate != "" {
			resultURL = candidate
		}

		// PREFERRED: extract the unwatermarked full-resolution HD result from
		// the captured query_batch.json response. wink.ai's feature page does
		// NOT expose a "Download result" button to the browser — the result
		// file URL is only available inside /api/meitu_ai/query_batch.json
		// (field data.item_list[].media_info_list[].raw_media_data), captured
		// by the persistent spy. This gives us the full-resolution, watermark-
		// free HD file directly.
		//
		// This runs UNCONDITIONALLY whenever we have a candidate (watermarked
		// preview or original). If query_batch returns a URL, it OVERRIDES
		// the candidate (which is watermarked/low-res). If query_batch fails,
		// we fall through to the existing watermarked-preview logic below so
		// the user still gets a result (the working behavior they had before).
		var qbResultURL string
		if cookieStr != "" && authed && (resultURL != "" || candidate != "") {
			logf("extracting unwatermarked HD result from query_batch.json (response captured by persistent spy)...")
			qbResultURL = winkWaitQueryBatchResult(bctx, 60*time.Second, logf)
			if qbResultURL != "" {
				resultURL = qbResultURL
				logf("HD result (unwatermarked) extracted from query_batch: %s", resultURL)
			} else {
				logf("query_batch did not return result URL; falling back to captured candidate (may be watermarked preview)")
			}
		}

		// IMPORTANT: only run winkBestResultURL on the watermarked-preview
		// candidate, NOT on the query_batch HD result. winkBestResultURL
		// strips ?k=...&t=... access parameters when it sees imageView2/,
		// which would break the signed URL. The query_batch raw_media_data
		// URL is already the correct full-resolution unwatermarked HD file,
		// so we return it as-is.
		if qbResultURL != "" {
			// query_batch result — use as-is, no further processing
		} else if resultURL == "" || resultURL == originalURL {
			logf("WARN: HD result URL not captured in 300s; enhancement may still be processing")
			if resultURL == "" {
				resultURL = originalURL
			}
		} else {
			resultURL = winkBestResultURL(resultURL, logf)
		}
	} else if cookieStr != "" && !authed {
		logf("session invalid — upload-only mode (original file only)")
	}

	if resultURL == "" {
		logf("WARN: no result URL captured — owner can open https://wink.ai/video-repair/upload manually")
	} else if resultURL == originalURL {
		logf("result URL = original upload (no HD enhancement; check .winklogin for HD)")
	}
	return metaURL, metaStatus, resultURL, authed, nil
}

type WinkSession struct {
	OK         bool
	Who        string
	Plan       string
	ExpiryUnix int64
	ExpiryStr  string
	DaysLeft   int
	RawBody    string
	AvatarURL  string
	UID        string
}

func winkVerifySession(ctx context.Context, cookieStr, localStorageJSON string) (WinkSession, error) {
	var s WinkSession

	if _, err := chromedp.RunResponse(ctx, chromedp.Navigate(winkWorkspace)); err != nil {
		return s, fmt.Errorf("navigate workspace: %w", err)
	}
	if _, err := chromedp.Run(ctx, chromedp.Sleep(3*time.Second)); err != nil {
		return s, err
	}

	if localStorageJSON != "" {
		escaped := strings.ReplaceAll(localStorageJSON, "\\", "\\\\")
		escaped = strings.ReplaceAll(escaped, "'", "\\'")
		escaped = strings.ReplaceAll(strings.ReplaceAll(escaped, "\n", "\\n"), "\r", "\\r")
		injectLSJS := fmt.Sprintf(`(function(raw){
                        try {
                                var data = JSON.parse(raw);
                                var count = 0;
                                for (var k in data.localStorage) {
                                        if (data.localStorage.hasOwnProperty(k)) {
                                                try { localStorage.setItem(k, data.localStorage[k]); count++; } catch(e) {}
                                        }
                                }
                                for (var k in data.sessionStorage) {
                                        if (data.sessionStorage.hasOwnProperty(k)) {
                                                try { sessionStorage.setItem(k, data.sessionStorage[k]); count++; } catch(e) {}
                                        }
                                }
                                return 'injected ' + count + ' storage keys';
                        } catch(e) { return 'ERR: ' + e.message; }
                })('%s')`, escaped)
		if _, lsErr := chromedp.Run(ctx, chromedp.Evaluate[string](injectLSJS)); lsErr != nil {
			return s, fmt.Errorf("localStorage injection failed: %w", lsErr)
		}
	}

	if strings.TrimSpace(cookieStr) != "" {
		if _, injErr := winkInjectCookies(ctx, cookieStr); injErr != nil {
			return s, fmt.Errorf("cookie injection failed: %w", injErr)
		}
	}

	if _, err := chromedp.RunResponse(ctx, chromedp.Navigate(winkWorkspace)); err != nil {
		return s, fmt.Errorf("reload after inject: %w", err)
	}
	if _, err := chromedp.Run(ctx, chromedp.Sleep(3*time.Second)); err != nil {
		return s, err
	}
	if err := winkInstallPersistentSpy(ctx); err != nil {
		return s, fmt.Errorf("oauth spy install failed (post-reload): %w", err)
	}
	_, _ = chromedp.Run(ctx, chromedp.Sleep(2*time.Second))

	uiStatus, uiBody := winkWaitTrackedResponse(ctx, "/api/user/info", 0, 25*time.Second)
	authRes := fmt.Sprintf("HTTP %d body=%s", uiStatus, uiBody)
	s.RawBody = authRes

	if uiBody == "TIMEOUT" || uiBody == "CTX_DONE" || uiBody == "" {
		authRes = winkCheckAuth(ctx, 1500, 12*time.Second)
		s.RawBody = authRes
	}

	if strings.Contains(authRes, "(pending)") || strings.HasPrefix(authRes, "ERR:") {
		return s, fmt.Errorf("verify fetch did not complete: %s", authRes)
	}
	if strings.Contains(authRes, "\"code\":10111") {
		s.OK = false
		s.Who = "(server rejected session — code 10111, localStorage tidak berisi access_token valid)"
		return s, nil
	}
	if !winkAuthOK(authRes) {
		s.OK = false
		s.Who = "(unexpected response — no code:0)"
		return s, nil
	}

	parsed := winkParseUserInfo(uiBody)
	if parsed.OK {
		s.OK = true
		s.Who = parsed.Who
		s.Plan = parsed.Plan
		s.ExpiryUnix = parsed.ExpiryUnix
		s.ExpiryStr = parsed.ExpiryStr
		s.DaysLeft = parsed.DaysLeft
		return s, nil
	}

	s.OK = true
	for _, marker := range []string{"\"screen_name\":", "\"nickname\":", "\"email\":", "\"uid\":"} {
		if idx := strings.Index(authRes, marker); idx >= 0 {
			rest := authRes[idx+len(marker):]
			rest = strings.TrimLeft(rest, " ")
			if len(rest) > 0 && rest[0] == '"' {
				end := strings.Index(rest[1:], "\"")
				if end > 0 {
					s.Who = rest[1 : 1+end]
					break
				}
			}
		}
	}
	if s.Who == "" {
		s.Who = "(account ok)"
	}

	bodyLower := strings.ToLower(authRes)
	switch {
	case strings.Contains(bodyLower, "\"vip_type\":1") || strings.Contains(bodyLower, "\"vip_type\": 1"):
		s.Plan = "pro"
	case strings.Contains(bodyLower, "\"vip_type\":2"):
		s.Plan = "vip"
	case strings.Contains(bodyLower, "\"vip_type\":0"):
		s.Plan = "free"
	default:
		if strings.Contains(bodyLower, "\"vip_status\":1") || strings.Contains(bodyLower, "\"vip_status\":true") {
			s.Plan = "pro"
		} else {
			s.Plan = "free"
		}
	}

	expiryMarkers := []string{
		"\"vip_invalid_time\":", "\"vip_end_time\":", "\"vip_end\":", "\"vip_expire\":",
		"\"pro_end_time\":", "\"pro_end\":", "\"pro_expire\":",
		"\"trial_end_time\":", "\"trial_end\":", "\"trial_expire\":",
		"\"expire_time\":", "\"expire\":", "\"expiry\":",
	}
	for _, marker := range expiryMarkers {
		if idx := strings.Index(authRes, marker); idx >= 0 {
			rest := authRes[idx+len(marker):]
			rest = strings.TrimLeft(rest, " \t")
			numEnd := 0
			for numEnd < len(rest) && rest[numEnd] >= '0' && rest[numEnd] <= '9' {
				numEnd++
			}
			if numEnd > 0 {
				var ts int64
				for i := 0; i < numEnd; i++ {
					ts = ts*10 + int64(rest[i]-'0')
				}
				if ts > 1_000_000_000_000 {
					ts = ts / 1000
				}
				if ts > 1_000_000_000 {
					s.ExpiryUnix = ts
					break
				}
			}
		}
	}
	if s.ExpiryUnix > 0 {
		t := time.Unix(s.ExpiryUnix, 0)
		s.ExpiryStr = t.UTC().Format("2006-01-02 15:04 MST")
		if time.Until(t) <= 0 {
			s.DaysLeft = -1
		} else {
			s.DaysLeft = int(time.Until(t).Hours() / 24)
		}
	}
	return s, nil
}

const winkJSLib = `
function wkVisible(el){
  if(!el) return false;
  var r=el.getBoundingClientRect();
  if(r.width<4||r.height<4) return false;
  var s=window.getComputedStyle(el);
  return s.visibility!=='hidden'&&s.display!=='none'&&s.opacity!=='0';
}
function wkClick(el){
  var r=el.getBoundingClientRect();
  var o={bubbles:true,cancelable:true,clientX:r.left+r.width/2,clientY:r.top+r.height/2,view:window,button:0};
  el.dispatchEvent(new PointerEvent('pointerdown',o));
  el.dispatchEvent(new MouseEvent('mousedown',o));
  el.dispatchEvent(new PointerEvent('pointerup',o));
  el.dispatchEvent(new MouseEvent('mouseup',o));
  el.dispatchEvent(new MouseEvent('click',o));
}
function wkFindInput(kind){
  var list=Array.prototype.slice.call(document.querySelectorAll('input,textarea'));
  var best=null;
  for(var i=0;i<list.length;i++){
    var el=list[i];
    if(!wkVisible(el)||el.disabled||el.readOnly) continue;
    var t=(el.getAttribute('type')||'text').toLowerCase();
    if(t==='hidden'||t==='checkbox'||t==='radio'||t==='file'||t==='submit'||t==='button') continue;
    var meta=((el.getAttribute('placeholder')||'')+' '+(el.getAttribute('name')||'')+' '+(el.id||'')+' '+(el.getAttribute('autocomplete')||'')+' '+(el.getAttribute('aria-label')||'')+' '+((el.className&&el.className.toString())||'')).toLowerCase();
    var isPass=(t==='password'||meta.indexOf('password')!==-1);
    if(kind==='password'){
      if(isPass) return el;
    } else {
      if(isPass) continue;
      if(t==='email'||meta.indexOf('mail')!==-1) return el;
      if(!best) best=el;
    }
  }
  return best;
}
`

type winkCookieRecord struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Domain   string `json:"domain"`
	Path     string `json:"path"`
	Secure   bool   `json:"secure"`
	HTTPOnly bool   `json:"http_only"`
	SameSite string `json:"same_site"`
}

func winkTagInputJS(kind string) string {
	return `(function(){` + winkJSLib + `
        var old=document.querySelectorAll('[data-wink-target="` + kind + `"]');
        for(var i=0;i<old.length;i++) old[i].removeAttribute('data-wink-target');
        var el=wkFindInput('` + kind + `');
        if(!el) return 'NO_FIELD';
        el.setAttribute('data-wink-target','` + kind + `');
        return 'TAGGED';
})()`
}

func winkSetValueJS(kind, value string) string {
	v, _ := json.Marshal(value)
	return `(function(){
        var el=document.querySelector('[data-wink-target="` + kind + `"]');
        if(!el) return 'NO_FIELD';
        el.focus();
        var setter=Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype,'value').set;
        setter.call(el,` + string(v) + `);
        el.dispatchEvent(new Event('input',{bubbles:true}));
        el.dispatchEvent(new Event('change',{bubbles:true}));
        return el.value===` + string(v) + ` ? 'FILLED' : 'MISMATCH';
})()`
}

func winkClearValueJS(kind string) string {
	return `(function(){
        var el=document.querySelector('[data-wink-target="` + kind + `"]');
        if(!el) return 'NO_FIELD';
        var setter=Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype,'value').set;
        setter.call(el,'');
        el.dispatchEvent(new Event('input',{bubbles:true}));
        return 'CLEARED';
})()`
}

func winkCheckValueJS(kind, value string) string {
	v, _ := json.Marshal(value)
	return `(function(){
        var el=document.querySelector('[data-wink-target="` + kind + `"]');
        if(!el) return 'NO_FIELD';
        return el.value===` + string(v) + ` ? 'FILLED' : 'MISMATCH';
})()`
}

func winkEval(bctx context.Context, js string) string {
	r, err := chromedp.Run(bctx, chromedp.Evaluate[string](js))
	if err != nil {
		return "ERR:" + err.Error()
	}
	return r
}

func winkFillField(bctx context.Context, kind, value string, timeout time.Duration) string {
	sel := `[data-wink-target="` + kind + `"]`
	deadline := time.Now().Add(timeout)
	last := "NO_FIELD"
	for time.Now().Before(deadline) {
		if bctx.Err() != nil {
			return "CTX_DONE"
		}
		tag := winkEval(bctx, winkTagInputJS(kind))
		if tag == "TAGGED" {
			res := winkEval(bctx, winkSetValueJS(kind, value))
			if res == "FILLED" {
				return "FILLED"
			}
			last = "SET_" + res
			winkEval(bctx, winkClearValueJS(kind))
			_, _ = chromedp.Run(bctx, chromedp.Steps(
				chromedp.Focus(sel),
				chromedp.SendKeys(sel, value),
			))
			if winkEval(bctx, winkCheckValueJS(kind, value)) == "FILLED" {
				return "FILLED"
			}
			last = "KEYS_MISMATCH"
		} else {
			last = tag
		}
		time.Sleep(500 * time.Millisecond)
	}
	return last
}

func winkClickAny(bctx context.Context, texts []string) string {
	b, _ := json.Marshal(texts)
	return winkEval(bctx, `(function(){`+winkJSLib+`
        var want=`+string(b)+`.map(function(x){return String(x).trim().toLowerCase();});
        var all=document.querySelectorAll('button,a,[role=button],div,span,li,p');
        for(var i=0;i<all.length;i++){
                var el=all[i];
                if(el.children.length>2||!wkVisible(el)) continue;
                var t=(el.innerText||el.textContent||'').trim().toLowerCase();
                if(!t||t.length>40) continue;
                if(want.indexOf(t)!==-1){wkClick(el);return 'CLICKED:'+t;}
        }
        return 'NOT_FOUND';
})()`)
}

func winkClickSel(bctx context.Context, sel string) string {
	b, _ := json.Marshal(sel)
	return winkEval(bctx, `(function(){`+winkJSLib+`
        var el=document.querySelector(`+string(b)+`);
        if(!el) return 'NOT_FOUND';
        if(!wkVisible(el)) return 'NOT_VISIBLE';
        wkClick(el);
        return 'CLICKED';
})()`)
}

func winkDOMDump(bctx context.Context) string {
	return winkEval(bctx, `(function(){
        var inputs=Array.prototype.slice.call(document.querySelectorAll('input'));
        var vis=inputs.filter(function(el){var r=el.getBoundingClientRect();return r.width>=4&&r.height>=4;});
        return 'URL='+location.href+' | inputs='+vis.length+' | '+vis.map(function(el){
                return '[type='+(el.type||'text')+' ph='+(el.placeholder||'')+' name='+(el.name||'')+' cls='+((el.className||'').toString().slice(0,40))+']';
        }).join(' ');
})()`)
}

func winkCheckAuth(bctx context.Context, maxChars int, wait time.Duration) string {
	js := fmt.Sprintf(`(function(){
        window.__winkauth='(pending)';
        fetch(%q,{credentials:'include',headers:{'Accept':'application/json'}}).then(function(r){
                return r.text().then(function(t){window.__winkauth='HTTP '+r.status+' body='+t.slice(0,%d);});
        }).catch(function(e){window.__winkauth='ERR: '+e.message;});
        return 'started';
})()`, winkUserInfoAPI, maxChars)
	winkEval(bctx, js)
	deadline := time.Now().Add(wait)
	res := "(pending)"
	for time.Now().Before(deadline) {
		r := winkEval(bctx, `window.__winkauth || '(pending)'`)
		if !strings.HasPrefix(r, "ERR:") && r != "(pending)" {
			return r
		}
		res = r
		time.Sleep(500 * time.Millisecond)
	}
	return res
}

func winkAuthOK(res string) bool {
	compact := strings.ReplaceAll(strings.ReplaceAll(res, " ", ""), `\"`, `"`)
	return strings.Contains(compact, `"code":0`)
}

func winkURLStem(u string) string {
	if i := strings.Index(u, "?"); i >= 0 {
		return u[:i]
	}
	return u
}

// winkWaitQueryBatchResult polls the persistent spy's captured query_batch.json
// responses and parses out the unwatermarked HD result URL from the most
// recent item. The actual HD result file lives in
// media_info_list[].raw_media_data (unwatermarked full-res). The
// watermarked_* siblings are the watermarked variants the SPA shows in the
// browser; thumb_* and *_cover_pic / *_thumb_pic are low-res thumbnails.
//
// Why this exists: wink.ai's feature page does NOT expose a "Download result"
// button to the browser — the "Download Desktop" button visible in the UI is
// for downloading the Wink desktop app, NOT the processed media. The result
// file URL is only available inside /api/meitu_ai/query_batch.json, which the
// SPA polls after processing completes. By capturing that response (via the
// persistent fetch/XHR spy installed in winkInstallPersistentSpy) and parsing
// it, we obtain the unwatermarked HD result directly — no need to click any
// button.
//
// Field priority (per item):
//  1. raw_media_data       — full-resolution UNWATERMARKED HD result (preferred)
//  2. media_data           — full-resolution watermarked HD (fallback if no raw)
//  3. raw_cover_pic        — cover image, unwatermarked (last resort, smaller)
//
// We scan ALL captured query_batch responses (no baseline skip) because the
// baseline was taken after processing completed, so the result-bearing response
// would be skipped. We exclude thumb_*.jpg (low-res preview thumbnails) and
// any URL containing an imageView2/ resize parameter — those are NOT the
// full-resolution HD result.
func winkWaitQueryBatchResult(bctx context.Context, timeout time.Duration, logf func(string, ...any)) string {
	type mediaInfo struct {
		MediaData      string `json:"media_data"`
		WatermarkMedia string `json:"watermark_media_data"`
		RawMediaData   string `json:"raw_media_data"`
		CoverPic       string `json:"cover_pic"`
		RawCoverPic    string `json:"raw_cover_pic"`
		ThumbPic       string `json:"thumb_pic"`
		RawThumbPic    string `json:"raw_thumb_pic"`
		MediaProfiles  struct {
			Height int    `json:"media_data_height"`
			Width  int    `json:"media_data_width"`
			Size   int64  `json:"media_data_size"`
			Type   string `json:"media_data_type"`
		} `json:"media_profiles"`
	}
	type qbItem struct {
		URL           string      `json:"url"`
		CoverPic      string      `json:"cover_pic"`
		TaskName      string      `json:"task_name"`
		TypeName      string      `json:"type_name"`
		MsgID         string      `json:"msg_id"`
		MediaInfoList []mediaInfo `json:"media_info_list"`
		Parameter     struct {
			HasWatermask int  `json:"has_watermask"`
			ExistWater   bool `json:"exist_watermark"`
		} `json:"parameter"`
	}
	type qbResp struct {
		Code int `json:"code"`
		Data struct {
			ItemList []qbItem `json:"item_list"`
		} `json:"data"`
	}
	isHDCandidate := func(u string) bool {
		if u == "" {
			return false
		}
		if !strings.HasPrefix(u, "https://mt-wink-storage.meitudata.com/temp/") {
			return false
		}
		stem := u
		if q := strings.Index(stem, "?"); q >= 0 {
			stem = stem[:q]
		}
		if strings.Contains(stem, "/thumb_") {
			return false
		}
		if strings.Contains(u, "imageView2/") {
			return false
		}
		return true
	}
	deadline := time.Now().Add(timeout)
	lastSeen := ""
	for time.Now().Before(deadline) {
		if bctx.Err() != nil {
			return ""
		}
		r, _ := chromedp.Run(bctx, chromedp.Evaluate[string](`(function(){
            var arr = window.__winkOauthResponses || [];
            return JSON.stringify(arr);
        })()`))
		if strings.HasPrefix(r, "ERR:") || r == "" {
			time.Sleep(800 * time.Millisecond)
			continue
		}
		var arr []struct {
			URL    string `json:"url"`
			Status int    `json:"status"`
			Body   string `json:"body"`
			TS     int64  `json:"ts"`
		}
		if json.Unmarshal([]byte(r), &arr) != nil {
			time.Sleep(800 * time.Millisecond)
			continue
		}
		// Walk newest-first across ALL captured query_batch responses.
		for i := len(arr) - 1; i >= 0; i-- {
			if !strings.Contains(arr[i].URL, "query_batch") {
				continue
			}
			var qb qbResp
			if json.Unmarshal([]byte(arr[i].Body), &qb) != nil {
				continue
			}
			if qb.Code != 0 {
				continue
			}
			// Find the most recent item that has at least one media_info entry.
			// Skip items where media_info_list is empty — those are placeholder
			// entries the SPA returns while processing is still in-flight.
			for j := len(qb.Data.ItemList) - 1; j >= 0; j-- {
				it := qb.Data.ItemList[j]
				if len(it.MediaInfoList) == 0 {
					continue
				}
				// Pick the unwatermarked HD result by priority:
				//   1. raw_media_data      (preferred — full-res unwatermarked HD)
				//   2. media_data          (watermarked HD fallback)
				//   3. raw_cover_pic       (unwatermarked cover, smaller)
				mi := it.MediaInfoList[len(it.MediaInfoList)-1]
				var pick string
				var pickLabel string
				for _, cand := range []struct {
					label string
					val   string
				}{
					{"raw_media_data", mi.RawMediaData},
					{"media_data", mi.MediaData},
					{"raw_cover_pic", mi.RawCoverPic},
				} {
					if isHDCandidate(cand.val) {
						pick = cand.val
						pickLabel = cand.label
						break
					}
				}
				if pick == "" {
					continue
				}
				if pick != lastSeen {
					wm := it.Parameter.HasWatermask
					logf("query_batch result: task=%q type=%s field=%s wm=%d %dx%d url=%s",
						it.TaskName, it.TypeName, pickLabel, wm,
						mi.MediaProfiles.Width, mi.MediaProfiles.Height, pick)
					lastSeen = pick
				}
				return pick
			}
		}
		time.Sleep(800 * time.Millisecond)
	}
	return ""
}

func winkBestResultURL(raw string, logf func(string, ...any)) string {
	// Only build candidate list (stripped URL) for non-wink-storage URLs
	// (e.g. qbox-style URLs that use imageView2/ for resizing). For wink.ai
	// storage URLs the ?k=...&t=... parameters are signed access tokens and
	// must NOT be stripped — doing so returns a 403.
	var cands []string
	if i := strings.Index(raw, "imageView2/"); i > 0 && !strings.Contains(raw, "meitudata.com/temp/") {
		cands = append(cands, strings.TrimRight(raw[:i], "&?"))
	}
	cands = append(cands, raw)
	best := raw
	var bestSize int64 = -1
	client := &http.Client{Timeout: 30 * time.Second}
	for _, u := range cands {
		req, err := http.NewRequest("GET", u, nil)
		if err != nil {
			logf("result size check build req failed for %s: %v", u, err)
			continue
		}
		// wink.ai CDN requires a Referer header for temp/ URLs
		req.Header.Set("Referer", "https://wink.ai/")
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36")
		resp, err := client.Do(req)
		if err != nil {
			logf("result size check failed for %s: %v", u, err)
			continue
		}
		n, _ := io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<20))
		resp.Body.Close()
		logf("result candidate size: status=%d bytes=%d url=%s", resp.StatusCode, n, u)
		if resp.StatusCode == 200 && n > bestSize {
			best = u
			bestSize = n
		}
	}
	return best
}

func winkSaveBrowserSession(bctx context.Context, a *core.App) {
	var parts []string
	var jar []winkCookieRecord
	if res, err := chromedp.Call(bctx, network.GetCookies, network.GetCookiesParams{}); err == nil {
		for _, c := range res.Cookies {
			parts = append(parts, c.Name+"="+c.Value)
			jar = append(jar, winkCookieRecord{
				Name:     c.Name,
				Value:    c.Value,
				Domain:   c.Domain,
				Path:     c.Path,
				Secure:   c.Secure,
				HTTPOnly: c.HTTPOnly,
				SameSite: string(c.SameSite),
			})
		}
	}
	cookieStr := strings.Join(parts, "; ")
	if cookieStr == "" {
		cookieStr = winkEval(bctx, `document.cookie || ''`)
		if strings.HasPrefix(cookieStr, "ERR:") {
			cookieStr = ""
		}
	}
	lsJSON := winkEval(bctx, `(function(){
	function dump(s){var o={};for(var i=0;i<s.length;i++){var k=s.key(i);try{o[k]=s.getItem(k);}catch(e){}}return o;}
	return JSON.stringify({localStorage:dump(localStorage),sessionStorage:dump(sessionStorage)});
})()`)
	if cookieStr != "" {
		_ = a.SetConfig("wink_session_cookie", cookieStr)
	}
	if len(jar) > 0 {
		if b, e := json.Marshal(jar); e == nil {
			_ = a.SetConfig("wink_cookie_jar", string(b))
		}
	}
	if lsJSON != "" && !strings.HasPrefix(lsJSON, "ERR:") {
		_ = a.SetConfig("wink_local_storage", lsJSON)
	}
	_ = a.SetConfig("wink_last_login", time.Now().UTC().Format(time.RFC3339))
}

func winkClearSession(a *core.App) {
	for _, k := range []string{"wink_session_cookie", "wink_cookie_jar", "wink_local_storage", "wink_plan", "wink_expiry_unix", "wink_expiry_str", "wink_last_login", "wink_last_warn", "wink_access_token", "wink_uid"} {
		_ = a.SetConfig(k, "")
	}
}

func winkInjectCookieJar(ctx context.Context, jarJSON string) (int, error) {
	var recs []winkCookieRecord
	if err := json.Unmarshal([]byte(jarJSON), &recs); err != nil {
		return 0, fmt.Errorf("cookie jar rusak: %w", err)
	}
	var params []*network.CookieParam
	for _, r := range recs {
		if r.Name == "" {
			continue
		}
		p := &network.CookieParam{
			Name:     r.Name,
			Value:    r.Value,
			Domain:   r.Domain,
			Path:     r.Path,
			Secure:   r.Secure,
			HTTPOnly: r.HTTPOnly,
		}
		if p.Path == "" {
			p.Path = "/"
		}
		if p.Domain == "" {
			p.Domain = ".wink.ai"
		}
		switch r.SameSite {
		case "Strict":
			p.SameSite = network.CookieSameSiteStrict
		case "Lax":
			p.SameSite = network.CookieSameSiteLax
		case "None":
			if r.Secure {
				p.SameSite = network.CookieSameSiteNone
			}
		}
		params = append(params, p)
	}
	if len(params) == 0 {
		return 0, fmt.Errorf("cookie jar kosong")
	}
	if _, err := chromedp.Call(ctx, network.SetCookies, network.SetCookiesParams{Cookies: params}); err != nil {
		return 0, fmt.Errorf("network.SetCookies: %w", err)
	}
	return len(params), nil
}

func winkInjectSavedSession(ctx context.Context, a *core.App, cookieStr string) (int, error) {
	if jar := strings.TrimSpace(a.GetConfig("wink_cookie_jar")); jar != "" {
		if n, err := winkInjectCookieJar(ctx, jar); err == nil {
			return n, nil
		}
	}
	return winkInjectCookies(ctx, cookieStr)
}

type winkOauthMeta struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

type winkOauthResp struct {
	Meta winkOauthMeta `json:"meta"`
}

type winkUserInfoData struct {
	UID            string `json:"uid"`
	ScreenName     string `json:"screen_name"`
	AvatarURL      string `json:"avatar_url"`
	VipType        int    `json:"vip_type"`
	VipStatus      *int   `json:"vip_status"`
	VipInvalidTime int64  `json:"vip_invalid_time"`
}

type winkUserInfoResp struct {
	ReqID string           `json:"reqid"`
	Code  int              `json:"code"`
	Data  winkUserInfoData `json:"data"`
}

func winkParseUserInfo(body string) WinkSession {
	var s WinkSession
	var r winkUserInfoResp
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		s.RawBody = body
		return s
	}
	s.RawBody = body
	if r.Code != 0 {
		return s
	}
	s.OK = true
	if r.Data.ScreenName != "" {
		s.Who = r.Data.ScreenName
	} else if r.Data.UID != "" {
		s.Who = "uid:" + r.Data.UID
	} else {
		s.Who = "(account ok)"
	}
	s.AvatarURL = r.Data.AvatarURL
	s.UID = r.Data.UID
	switch r.Data.VipType {
	case 1:
		s.Plan = "pro"
	case 2:
		s.Plan = "vip"
	default:
		s.Plan = "free"
	}
	ts := r.Data.VipInvalidTime
	if ts > 1_000_000_000_000 {
		ts = ts / 1000
	}
	if ts > 1_000_000_000 {
		s.ExpiryUnix = ts
		t := time.Unix(ts, 0)
		s.ExpiryStr = t.UTC().Format("2006-01-02 15:04 MST")
		if time.Until(t) <= 0 {
			s.DaysLeft = -1
		} else {
			s.DaysLeft = int(time.Until(t).Hours() / 24)
		}
	}
	return s
}

type winkFeature struct {
	Name string
	Desc string
	Href string
}

type winkFeatureGroup struct {
	Title    string
	Features []winkFeature
}

func winkExtractFeatures(bctx context.Context) []winkFeatureGroup {
	js := `(function(){
        var groups = [];
        var seen = {};
        function addGroup(title) {
                var g = {title: title, features: []};
                groups.push(g);
                return g;
        }
        var heroCards = document.querySelectorAll('a[class*="__heroCard"], article[class*="__heroCard"]');
        if (heroCards.length > 0) {
                var g = addGroup('Tools');
                for (var i = 0; i < heroCards.length; i++) {
                        var card = heroCards[i];
                        var h2 = card.querySelector('h2');
                        var name = h2 ? h2.textContent.trim() : '';
                        if (!name || name.length > 60) continue;
                        var key = name.toLowerCase();
                        if (seen[key]) continue;
                        seen[key] = true;
                        g.features.push({name: name, desc: 'AI tool', href: card.getAttribute('href') || ''});
                }
        }
        var squareCards = document.querySelectorAll('a[class*="__squareCard"]');
        if (squareCards.length > 0) {
                var g = addGroup('AI Sets');
                for (var i = 0; i < squareCards.length; i++) {
                        var card = squareCards[i];
                        var name = (card.textContent || '').trim();
                        if (!name || name.length > 60) continue;
                        var key = name.toLowerCase();
                        if (seen[key]) continue;
                        seen[key] = true;
                        g.features.push({name: name, desc: 'AI set', href: card.getAttribute('href') || ''});
                }
        }
        var enhCards = document.querySelectorAll('a[class*="__no8t-G__card"], a[class*="index-module-scss-module__no8t-G__card"]');
        if (enhCards.length > 0) {
                var g = addGroup('Enhancer');
                for (var i = 0; i < enhCards.length; i++) {
                        var card = enhCards[i];
                        var h2 = card.querySelector('h2');
                        var name = '';
                        if (h2) {
                                name = h2.textContent.trim();
                        } else {
                                var txt = (card.textContent || '').trim();
                                var parts = txt.split(/Use Now/);
                                name = parts[0].trim();
                        }
                        if (!name || name.length > 60) continue;
                        var key = name.toLowerCase();
                        if (seen[key]) continue;
                        seen[key] = true;
                        g.features.push({name: name, desc: 'Use Now', href: card.getAttribute('href') || ''});
                }
        }
        var out = [];
        for (var i = 0; i < groups.length; i++) {
                if (groups[i].features.length > 0) out.push(groups[i]);
        }
        return JSON.stringify(out);
})()`
	r, err := chromedp.Run(bctx, chromedp.Evaluate[string](js))
	if err != nil || r == "" || strings.HasPrefix(r, "ERR:") {
		return nil
	}
	var groups []winkFeatureGroup
	if json.Unmarshal([]byte(r), &groups) != nil {
		return nil
	}
	return groups
}

func winkGroupsToSections(groups []winkFeatureGroup) []core.NativeFlowSection {
	var sections []core.NativeFlowSection
	for _, g := range groups {
		if len(g.Features) == 0 {
			continue
		}
		var rows []core.NativeFlowRow
		for _, f := range g.Features {
			name := f.Name
			if len(name) > 24 {
				name = name[:21] + "..."
			}
			desc := f.Desc
			if len(desc) > 40 {
				desc = desc[:37] + "..."
			}
			featureID := sanitizeFeatureID(f.Name)
			rows = append(rows, core.NativeFlowRow{
				Title:       name,
				Description: desc,
				ID:          "winkfeature " + featureID,
			})
		}
		if len(rows) > 0 {
			sections = append(sections, core.NativeFlowSection{Title: g.Title, Rows: rows})
		}
	}
	return sections
}

func winkSendFeaturesList(a *core.App, chat types.JID, groups []winkFeatureGroup) error {
	if len(groups) == 0 {
		return nil
	}
	winkFeatureStore.setFeatures(groups)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	sections := winkGroupsToSections(groups)
	if len(sections) == 0 {
		return nil
	}
	totalRows := 0
	for _, s := range sections {
		totalRows += len(s.Rows)
	}
	body := fmt.Sprintf("Pilih fitur Wink AI (%d fitur). Setelah memilih, kirim gambar/video untuk diproses:", totalRows)
	title := "Wink AI Workspace"
	buttonText := "Lihat Fitur"
	footer := fmt.Sprintf("%d fitur tersedia", totalRows)
	if totalRows <= 10 {
		return a.SendListMessage(ctx, chat, body, title, buttonText, footer, sections, nil)
	}
	_, err := a.SendListMessagePaginated(ctx, chat, body, title, buttonText, footer, sections, "wink_features", 1)
	return err
}

func sanitizeFeatureID(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	s := b.String()
	if len(s) > 40 {
		s = s[:40]
	}
	if s == "" {
		s = "feature"
	}
	return s
}

func winkSendSubscriptionImage(a *core.App, chat types.JID, s WinkSession) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	caption := fmt.Sprintf("WINK AI - LOGIN BERHASIL\n\nAkun: %s\nPlan: %s", s.Who, s.Plan)
	if s.ExpiryStr != "" {
		caption += "\nBerakhir: " + s.ExpiryStr
		if s.DaysLeft >= 0 {
			caption += fmt.Sprintf(" (%d hari lagi)", s.DaysLeft)
			if s.DaysLeft <= 1 {
				caption += "\n\n⚠️ Trial/Pro hampir habis!"
			}
		} else {
			caption += "\n\n⚠️ SUDAH EXPIRED - login ulang dengan akun Pro baru"
		}
	}
	caption += "\n\n✅ Sesi tersimpan. Kirim media (gambar/video) untuk diproses Wink AI HD."
	if strings.TrimSpace(s.AvatarURL) == "" {
		return a.SendMessage(ctx, chat, caption)
	}
	if err := a.SendImageFromUrl(ctx, chat, s.AvatarURL, caption); err != nil {
		return a.SendMessage(ctx, chat, caption+"\n\n(avatar gagal diunduh: "+err.Error()+")")
	}
	return nil
}

func winkParseOauthResp(body string) (int, string) {
	var r winkOauthResp
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		return -1, ""
	}
	return r.Meta.Code, r.Meta.Msg
}

func winkExtractAccessToken(body string) string {
	var r struct {
		Response struct {
			AccessToken string `json:"access_token"`
		} `json:"response"`
	}
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		return ""
	}
	return r.Response.AccessToken
}

type winkOauthResponseData struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	UID          int64  `json:"uid"`
	ExpiresAt    int64  `json:"expires_at"`
}

func winkExtractOauthData(body string) winkOauthResponseData {
	var r struct {
		Response winkOauthResponseData `json:"response"`
	}
	json.Unmarshal([]byte(body), &r)
	return r.Response
}

func winkAutoLoginOnPage(bctx context.Context, a *core.App, logf func(string, ...any)) bool {
	email := strings.TrimSpace(a.GetConfig("wink_login_email"))
	password := a.GetConfig("wink_login_password")
	if email == "" || password == "" {
		logf("auto-login: no saved credentials, skipping")
		return false
	}

	loginModalCheck := winkEval(bctx, `(function(){
                var btn = document.querySelector('[class*="submitButton"]');
                if (!btn) return 'NO_SUBMIT_BTN';
                var t = (btn.textContent || '').trim().toLowerCase();
                if (t.indexOf('sign up') !== -1 || t.indexOf('log in') !== -1) return 'NEEDS_LOGIN';
                if (t.indexOf('start') !== -1 || t.indexOf('begin') !== -1 || t.indexOf('process') !== -1 || t.indexOf('enhance') !== -1) return 'ALREADY_LOGGED_IN';
                return 'UNKNOWN:' + t;
        })()`)
	logf("auto-login check: %s", loginModalCheck)

	if !strings.Contains(loginModalCheck, "NEEDS_LOGIN") {
		return false
	}

	logf("auto-login: clicking submit button to trigger login modal...")
	winkClickSel(bctx, `[class*="submitButton"]`)
	_, _ = chromedp.Run(bctx, chromedp.Sleep(3*time.Second))

	emailBtnTexts := []string{"continue with email", "log in with email", "sign in with email", "use email", "email login", "email"}
	hasEmailField := func() bool {
		return winkEval(bctx, winkTagInputJS("email")) == "TAGGED"
	}

	modalSeen := false
	for i := 0; i < 10 && !modalSeen; i++ {
		if hasEmailField() {
			modalSeen = true
			break
		}
		r := winkEval(bctx, `(function(){
                        var els = document.querySelectorAll('div, span, button, a');
                        for (var i = 0; i < els.length; i++) {
                                var t = (els[i].innerText || els[i].textContent || '').trim().toLowerCase();
                                if (t === 'continue with email' || t === 'log in with email' || t === 'sign in with email') return 'FOUND';
                        }
                        return 'NOT_FOUND';
                })()`)
		if r == "FOUND" {
			modalSeen = true
			break
		}
		time.Sleep(time.Second)
	}
	if !modalSeen {
		logf("auto-login: login modal did not appear (maybe already logged in or different flow): %s", winkDOMDump(bctx))
		return false
	}

	logf("auto-login: login modal detected, opening email form...")
	emailRes := "NO_FIELD"
	for attempt := 1; attempt <= 3 && emailRes != "FILLED"; attempt++ {
		if !hasEmailField() {
			clicked := winkClickAny(bctx, emailBtnTexts)
			logf("auto-login: continue-with-email click (attempt %d): %s", attempt, clicked)
			_, _ = chromedp.Run(bctx, chromedp.Sleep(2*time.Second))
		}
		logf("auto-login: filling email + password...")
		emailRes = winkFillField(bctx, "email", email, 10*time.Second)
		logf("auto-login: email fill (attempt %d): %s", attempt, emailRes)
		if emailRes != "FILLED" {
			logf("auto-login: DOM: %s", winkDOMDump(bctx))
		}
	}
	if emailRes != "FILLED" {
		return false
	}

	passRes := winkFillField(bctx, "password", password, 8*time.Second)
	logf("auto-login: password fill: %s", passRes)
	if passRes != "FILLED" {
		return false
	}

	agree := winkEval(bctx, `(function(){`+winkJSLib+`
        var el=document.querySelector('[class*="agreement-policy-checkbox"]');
        if(!el||!wkVisible(el)) return 'NONE';
        var c=(el.className||'').toString().toLowerCase();
        var inp=el.querySelector('input[type=checkbox]');
        if(el.getAttribute('aria-checked')==='true'||(inp&&inp.checked)||/(^|[-_ ])(checked|active|selected)($|[-_ ])/.test(c)) return 'ALREADY';
        wkClick(el);
        return 'CLICKED';
})()`)
	logf("auto-login: agreement: %s", agree)
	time.Sleep(time.Second)

	sub := winkClickSel(bctx, `[class*="email-password-login-view-submit"]`)
	if sub != "CLICKED" {
		sub = winkClickAny(bctx, []string{"log in", "login", "sign in", "continue", "submit"})
	}
	logf("auto-login: submit: %s", sub)
	time.Sleep(3 * time.Second)

	attentionCheck := winkEval(bctx, `(function(){
                var nodes = document.querySelectorAll('[class*="popuper"], [class*="modal"], [class*="dialog"]');
                for (var i = 0; i < nodes.length; i++) {
                        var t = (nodes[i].innerText || '').trim().toLowerCase();
                        if (t.indexOf('attention') !== -1 || t.indexOf('agree') !== -1 || t.indexOf('terms') !== -1) {
                                var btns = nodes[i].querySelectorAll('button, [role=button], div, span');
                                for (var j = 0; j < btns.length; j++) {
                                        var bt = (btns[j].textContent || '').trim().toLowerCase();
                                        if (bt === 'agree' || bt === 'ok' || bt === 'confirm' || bt === 'i agree') {
                                                var r = btns[j].getBoundingClientRect();
                                                if (r.width > 20 && r.height > 10) {
                                                        var o = {bubbles:true,cancelable:true,clientX:r.left+r.width/2,clientY:r.top+r.height/2,view:window,button:0};
                                                        btns[j].dispatchEvent(new PointerEvent('pointerdown',o));
                                                        btns[j].dispatchEvent(new MouseEvent('mousedown',o));
                                                        btns[j].dispatchEvent(new PointerEvent('pointerup',o));
                                                        btns[j].dispatchEvent(new MouseEvent('mouseup',o));
                                                        btns[j].dispatchEvent(new MouseEvent('click',o));
                                                        return 'CLICKED_AGREE: ' + bt;
                                                }
                                        }
                                }
                                return 'ATTENTION_NO_AGREE_BTN: ' + t.slice(0, 80);
                        }
                }
                return 'NO_ATTENTION';
        })()`)
	logf("auto-login: attention check: %s", attentionCheck)
	if strings.Contains(attentionCheck, "CLICKED_AGREE") {
		time.Sleep(time.Second)
		logf("auto-login: agreement popup dismissed, re-clicking checkbox + submit...")
		winkEval(bctx, `(function(){`+winkJSLib+`
                var el=document.querySelector('[class*="agreement-policy-checkbox"]');
                if(el) wkClick(el);
                })()`)
		time.Sleep(time.Second)
		sub = winkClickSel(bctx, `[class*="email-password-login-view-submit"]`)
		if sub != "CLICKED" {
			sub = winkClickAny(bctx, []string{"log in", "login", "sign in", "continue", "submit"})
		}
		logf("auto-login: re-submit: %s", sub)
	}

	oauthBaseline := winkOauthCount(bctx)
	logf("auto-login: waiting for oauth response (baseline=%d)...", oauthBaseline)
	_, body := winkWaitOauthResponse(bctx, oauthBaseline, 45*time.Second)
	code, msg := winkParseOauthResp(body)
	logf("auto-login: oauth code=%d msg=%q", code, msg)

	if code == 0 {
		if at := winkExtractAccessToken(body); at != "" {
			_ = a.SetConfig("wink_access_token", at)
			logf("auto-login: access_token updated")
		}
		winkSaveBrowserSession(bctx, a)
		logf("auto-login: login successful on feature page, session updated")
		_, _ = chromedp.Run(bctx, chromedp.Sleep(3*time.Second))
		return true
	}
	logf("auto-login: login failed on feature page (code=%d msg=%q)", code, msg)
	return false
}

func winkOauthClassify(code int, msg string) string {
	switch code {
	case 0:
		return "OK"
	case 21302, 21303, 21321, 21323, 21325:
		return "CREDENTIALS:" + msg
	case 21330, 21331:
		return "CAPTCHA:" + msg
	case 21340, 21341, 21342, 21343:
		return "OTP:" + msg
	case 21350:
		return "RATE_LIMIT:" + msg
	case 21304, 21305, 21306:
		return "ACCOUNT:" + msg
	default:
		if strings.Contains(strings.ToLower(msg), "verification") || strings.Contains(strings.ToLower(msg), "code") ||
			strings.Contains(msg, "验证码") || strings.Contains(msg, "验证") {
			return "OTP:" + msg
		}
		if strings.Contains(strings.ToLower(msg), "captcha") || strings.Contains(msg, "验证码") {
			return "CAPTCHA:" + msg
		}
		return "UNKNOWN:" + msg
	}
}

func winkInstallOauthSpy(bctx context.Context) error {
	js := `(function(){
        if (window.__winkOauthSpy) return 'already';
        window.__winkOauthResponses = [];
        window.__winkOauthRequestCount = 0;
        function isTracked(u) {
                return u && (u.indexOf('oauth/access_token') !== -1 || u.indexOf('passport') !== -1 ||
                        u.indexOf('/api/user/info') !== -1 || u.indexOf('/api/account') !== -1 ||
                        u.indexOf('/api/meitu_ai/query_batch') !== -1);
        }
        function record(u, status, body) {
                window.__winkOauthResponses.push({url: u, status: status, body: (body || '').slice(0, 8000), ts: Date.now()});
        }
        var origFetch = window.fetch;
        window.fetch = function(url, opts) {
                var p = origFetch.apply(this, arguments);
                try {
                        var u = (typeof url === 'string') ? url : (url && url.url);
                        if (isTracked(u)) {
                                window.__winkOauthRequestCount++;
                                p.then(function(r) {
                                        var clone = r.clone();
                                        clone.text().then(function(t) {
                                                record(u, r.status, t);
                                        }).catch(function(e) {
                                                record(u, r.status, 'ERR_CLONE: ' + e.message);
                                        });
                                }).catch(function(e) {
                                        record(u, -1, 'ERR: ' + e.message);
                                });
                        }
                } catch(e) {}
                return p;
        };
        var origXHRopen = XMLHttpRequest.prototype.open;
        var origSend = XMLHttpRequest.prototype.send;
        XMLHttpRequest.prototype.open = function(method, url) {
                this.__winkURL = url;
                return origXHRopen.apply(this, arguments);
        };
        XMLHttpRequest.prototype.send = function(body) {
                var self = this;
                var url = this.__winkURL || '';
                if (isTracked(url)) {
                        window.__winkOauthRequestCount++;
                        this.addEventListener('load', function() {
                                try {
                                        record(url, self.status, self.responseText || '');
                                } catch(e) {}
                        });
                }
                return origSend.apply(this, arguments);
        };
        window.__winkOauthSpy = true;
        return 'installed';
})()`
	_, err := chromedp.Run(bctx, chromedp.Evaluate[string](js))
	return err
}

func winkInstallPersistentSpy(bctx context.Context) error {
	js := `(function(){
        if (window.__winkOauthSpy) return;
        window.__winkOauthResponses = [];
        window.__winkOauthRequestCount = 0;
        function isTracked(u) {
                return u && (u.indexOf('oauth/access_token') !== -1 || u.indexOf('passport') !== -1 ||
                        u.indexOf('/api/user/info') !== -1 || u.indexOf('/api/account') !== -1 ||
                        u.indexOf('/api/meitu_ai/query_batch') !== -1);
        }
        function record(u, status, body) {
                window.__winkOauthResponses.push({url: u, status: status, body: (body || '').slice(0, 8000), ts: Date.now()});
        }
        var origFetch = window.fetch;
        window.fetch = function(url, opts) {
                var p = origFetch.apply(this, arguments);
                try {
                        var u = (typeof url === 'string') ? url : (url && url.url);
                        if (isTracked(u)) {
                                window.__winkOauthRequestCount++;
                                p.then(function(r) {
                                        var clone = r.clone();
                                        clone.text().then(function(t) {
                                                record(u, r.status, t);
                                        }).catch(function(e) {
                                                record(u, r.status, 'ERR_CLONE: ' + e.message);
                                        });
                                }).catch(function(e) {
                                        record(u, -1, 'ERR: ' + e.message);
                                });
                        }
                } catch(e) {}
                return p;
        };
        var origXHRopen = XMLHttpRequest.prototype.open;
        var origSend = XMLHttpRequest.prototype.send;
        XMLHttpRequest.prototype.open = function(method, url) {
                this.__winkURL = url;
                return origXHRopen.apply(this, arguments);
        };
        XMLHttpRequest.prototype.send = function(body) {
                var self = this;
                var url = this.__winkURL || '';
                if (isTracked(url)) {
                        window.__winkOauthRequestCount++;
                        this.addEventListener('load', function() {
                                try {
                                        record(url, self.status, self.responseText || '');
                                } catch(e) {}
                        });
                }
                return origSend.apply(this, arguments);
        };
        window.__winkOauthSpy = true;
})();`
	_, err := chromedp.Call(bctx, page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{Source: js})
	if err != nil {
		return fmt.Errorf("AddScriptToEvaluateOnNewDocument: %w", err)
	}
	_, _ = chromedp.Run(bctx, chromedp.Evaluate[string](`(function(){
                if (!window.__winkOauthSpy) {
                        try { eval(`+fmt.Sprintf("%q", js)+`); } catch(e) {}
                }
                return window.__winkOauthSpy ? 'spy_active' : 'spy_inactive';
        })()`))
	return nil
}

func winkExtractModes(bctx context.Context) []winkFeature {
	js := `(function(){
        var modes = [];
        var seen = {};
        var selectors = [
                '[class*="resolution"] [class*="item"]',
                '[class*="resolution-item"]',
                '[class*="quality-item"]',
                '[class*="mode-item"]',
                '[class*="preset"] [class*="card"]',
                '[class*="functionItem"]',
                '[class*="select-item"]',
                'button[class*="resolution"]',
                'div[class*="resolution"] button',
                'div[class*="quality"] div[role=button]',
                'div[class*="mode"] div[role=button]'
        ];
        for (var si = 0; si < selectors.length; si++) {
                var els = document.querySelectorAll(selectors[si]);
                if (els.length < 2) continue;
                for (var i = 0; i < els.length; i++) {
                        var el = els[i];
                        var rect = el.getBoundingClientRect();
                        if (rect.width < 20 || rect.height < 10) continue;
                        var t = (el.textContent || '').trim().replace(/\\s+/g, ' ');
                        if (!t || t.length > 40) continue;
                        var key = t.toLowerCase();
                        if (seen[key]) continue;
                        seen[key] = true;
                        var cls = (el.className || '').toString();
                        var isSelected = cls.indexOf('active') !== -1 || cls.indexOf('selected') !== -1 || el.getAttribute('aria-selected') === 'true';
                        modes.push({name: t, desc: isSelected ? 'selected' : 'available', href: ''});
                }
                if (modes.length >= 2) break;
        }
        if (modes.length < 2) {
                var allBtns = document.querySelectorAll('button, [role=button], [class*="card"]');
                var resolutionKws = ['1080', '2k', '4k', '8k', 'hd', 'uhd', 'ultimate', 'master', 'sd', '720', '480'];
                for (var i = 0; i < allBtns.length; i++) {
                        var el = allBtns[i];
                        var rect = el.getBoundingClientRect();
                        if (rect.width < 20 || rect.height < 10) continue;
                        var t = (el.textContent || '').trim().replace(/\\s+/g, ' ');
                        if (!t || t.length > 40) continue;
                        var tl = t.toLowerCase();
                        var matched = false;
                        for (var k = 0; k < resolutionKws.length; k++) {
                                if (tl.indexOf(resolutionKws[k]) !== -1) { matched = true; break; }
                        }
                        if (!matched) continue;
                        var key = t.toLowerCase();
                        if (seen[key]) continue;
                        seen[key] = true;
                        modes.push({name: t, desc: 'mode', href: ''});
                }
        }
        return JSON.stringify(modes);
})()`
	r, err := chromedp.Run(bctx, chromedp.Evaluate[string](js))
	if err != nil || r == "" || strings.HasPrefix(r, "ERR:") {
		return nil
	}
	var modes []winkFeature
	if json.Unmarshal([]byte(r), &modes) != nil {
		return nil
	}
	return modes
}

func winkWaitOauthResponse(bctx context.Context, baseline int, timeout time.Duration) (status int, body string) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if bctx.Err() != nil {
			return 0, "CTX_DONE"
		}
		r, _ := chromedp.Run(bctx, chromedp.Evaluate[string](`(function(){
                var arr = window.__winkOauthResponses || [];
                return JSON.stringify(arr);
        })()`))
		if !strings.HasPrefix(r, "ERR:") && r != "" {
			var arr []struct {
				URL    string `json:"url"`
				Status int    `json:"status"`
				Body   string `json:"body"`
				TS     int64  `json:"ts"`
			}
			if json.Unmarshal([]byte(r), &arr) == nil && len(arr) > baseline {
				last := arr[len(arr)-1]
				return last.Status, last.Body
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	return 0, "TIMEOUT"
}

func winkWaitTrackedResponse(bctx context.Context, urlSubstr string, baseline int, timeout time.Duration) (status int, body string) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if bctx.Err() != nil {
			return 0, "CTX_DONE"
		}
		r, _ := chromedp.Run(bctx, chromedp.Evaluate[string](`(function(){
                var arr = window.__winkOauthResponses || [];
                return JSON.stringify(arr);
        })()`))
		if !strings.HasPrefix(r, "ERR:") && r != "" {
			var arr []struct {
				URL    string `json:"url"`
				Status int    `json:"status"`
				Body   string `json:"body"`
				TS     int64  `json:"ts"`
			}
			if json.Unmarshal([]byte(r), &arr) == nil {
				for i := len(arr) - 1; i >= 0; i-- {
					if strings.Contains(arr[i].URL, urlSubstr) {
						return arr[i].Status, arr[i].Body
					}
				}
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	return 0, "TIMEOUT"
}

func winkTrackedCount(bctx context.Context, urlSubstr string) int {
	r, _ := chromedp.Run(bctx, chromedp.Evaluate[string](`(function(){
        var arr = window.__winkOauthResponses || [];
        return JSON.stringify(arr);
})()`))
	if strings.HasPrefix(r, "ERR:") || r == "" {
		return 0
	}
	var arr []struct {
		URL    string `json:"url"`
		Status int    `json:"status"`
		Body   string `json:"body"`
		TS     int64  `json:"ts"`
	}
	if json.Unmarshal([]byte(r), &arr) != nil {
		return 0
	}
	n := 0
	for _, a := range arr {
		if strings.Contains(a.URL, urlSubstr) {
			n++
		}
	}
	return n
}

func winkOauthCount(bctx context.Context) int {
	r, _ := chromedp.Run(bctx, chromedp.Evaluate[string](`window.__winkOauthResponses ? window.__winkOauthResponses.length : 0`))
	n, _ := strconv.Atoi(strings.TrimSpace(r))
	return n
}

func winkMD5Password(password string) string {
	sum := md5.Sum([]byte(password))
	return hex.EncodeToString(sum[:])
}

func winkDirectOauthLogin(bctx context.Context, email, password string) (int, string, error) {
	js := fmt.Sprintf(`(function(){
        window.__winkDirectLogin = '(pending)';
        var pwd = %q;
        var body = new URLSearchParams();
        body.append('client_id', '1189857605');
        body.append('client_language', 'en-US');
        body.append('overseas', '1');
        body.append('client_type', '2');
        body.append('web_version', '4.13.3');
        body.append('zip_version', '4.13.3');
        body.append('is_web', '1');
        body.append('client_accept_cookies', '1');
        body.append('country_code', 'CN');
        body.append('email', %q);
        body.append('password', pwd);
        body.append('captcha', '');
        body.append('grant_type', 'email');
        try {
                var sidMatch = document.cookie.match(/sid=([^;]+)/);
                if (sidMatch) body.append('sid', sidMatch[1]);
        } catch(e) {}
        var headers = {'Content-Type': 'application/x-www-form-urlencoded', 'Accept': 'application/json'};
        var tk = document.cookie.match(/unlogin_token=([^;]+)/);
        if (tk) headers['Unlogin-Token'] = tk[1];
        fetch(%q, {
                method: 'POST',
                credentials: 'include',
                headers: headers,
                body: body.toString()
        }).then(function(r) {
                return r.text().then(function(t) {
                        window.__winkDirectLogin = 'HTTP ' + r.status + '\\n' + t.slice(0, 2000);
                });
        }).catch(function(e) {
                window.__winkDirectLogin = 'ERR: ' + e.message;
        });
        return 'started';
})()`, winkMD5Password(password), email, winkOauthURL)
	if _, err := chromedp.Run(bctx, chromedp.Evaluate[string](js)); err != nil {
		return -1, "", err
	}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if bctx.Err() != nil {
			return -1, "CTX_DONE", nil
		}
		r, _ := chromedp.Run(bctx, chromedp.Evaluate[string](`window.__winkDirectLogin || '(pending)'`))
		if !strings.HasPrefix(r, "ERR:") && r != "(pending)" && r != "" {
			idx := strings.Index(r, "\n")
			if idx < 0 {
				return -1, r, nil
			}
			statusStr := strings.TrimSpace(strings.TrimPrefix(r[:idx], "HTTP "))
			body := r[idx+1:]
			status, _ := strconv.Atoi(statusStr)
			return status, body, nil
		}
		time.Sleep(400 * time.Millisecond)
	}
	return -1, "TIMEOUT", nil
}

func winkLoginEmailPassword(a *core.App, chat types.JID, email, password string, otpCh chan string, report func(string)) (string, error) {
	chromeBin, err := resolveWinkChrome(a)
	if err != nil {
		return "", err
	}
	profileDir := filepath.Join(os.TempDir(), "wink-login-profile")
	_ = os.RemoveAll(profileDir)
	_ = os.MkdirAll(profileDir, 0755)
	defer os.RemoveAll(profileDir)

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(chromeBin),
		chromedp.Flag("headless", "new"),
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("disable-gpu", true),
		chromedp.UserDataDir(profileDir),
		chromedp.WindowSize(1280, 900),
		chromedp.UserAgent("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"),
	)
	allocCtx, cancel := chromedp.NewExecAllocator(context.Background(), opts...)
	defer cancel()
	ctx, cancel := context.WithTimeout(allocCtx, 8*time.Minute)
	defer cancel()
	bctx, cancel := chromedp.NewContext(ctx)
	defer cancel()

	openWorkspace := func() error {
		if _, err := chromedp.RunResponse(bctx, chromedp.Navigate(winkWorkspace)); err != nil {
			return err
		}
		_, _ = chromedp.Run(bctx, chromedp.Sleep(4*time.Second))
		return nil
	}

	report("Wink: membuka workspace...")
	if err := openWorkspace(); err != nil {
		return "", fmt.Errorf("navigate workspace: %w", err)
	}

	if err := winkInstallPersistentSpy(bctx); err != nil {
		report("Wink: WARN gagal install oauth spy: " + err.Error())
	} else {
		report("Wink: oauth spy terpasang (akan capture response /oauth/access_token).")
	}

	hasField := func(kind string) bool {
		return winkEval(bctx, winkTagInputJS(kind)) == "TAGGED"
	}
	acceptTexts := []string{"accept cookies", "accept all", "accept", "agree", "got it"}
	emailBtnTexts := []string{"continue with email", "log in with email", "sign in with email", "use email", "email login", "email"}

	openEmailForm := func() {
		if hasField("email") {
			return
		}
		winkClickAny(bctx, acceptTexts)
		time.Sleep(time.Second)
		opened := false
		for i := 0; i < 40 && !opened; i++ {
			if hasField("email") {
				return
			}
			if winkClickSel(bctx, `[class*="loginButton"]`) == "CLICKED" {
				opened = true
				break
			}
			if strings.HasPrefix(winkClickAny(bctx, []string{"log in", "login", "sign in"}), "CLICKED") {
				opened = true
				break
			}
			time.Sleep(500 * time.Millisecond)
		}
		time.Sleep(2 * time.Second)
		for i := 0; i < 20; i++ {
			if hasField("email") {
				return
			}
			if strings.HasPrefix(winkClickAny(bctx, emailBtnTexts), "CLICKED") {
				time.Sleep(2 * time.Second)
				if hasField("email") {
					return
				}
			}
			time.Sleep(time.Second)
		}
	}

	emailOK := false
	var lastFill string
	for attempt := 1; attempt <= 3 && !emailOK; attempt++ {
		report(fmt.Sprintf("Wink: membuka form login (percobaan %d/3)...", attempt))
		openEmailForm()
		lastFill = winkFillField(bctx, "email", email, 15*time.Second)
		report("Wink: isi email: " + lastFill)
		emailOK = lastFill == "FILLED"
		if !emailOK {
			report("Wink: DEBUG DOM: " + winkDOMDump(bctx))
			if err := openWorkspace(); err != nil {
				return "", fmt.Errorf("reload workspace: %w", err)
			}
			_ = winkInstallPersistentSpy(bctx)
		}
	}
	if !emailOK {
		return "", fmt.Errorf("field email tidak ditemukan setelah 3 percobaan (%s). DOM: %s", lastFill, winkDOMDump(bctx))
	}

	report("Wink: mengisi password...")
	passRes := winkFillField(bctx, "password", password, 6*time.Second)
	if passRes != "FILLED" {
		winkClickAny(bctx, []string{"continue", "next", "continue with password", "use password", "password"})
		time.Sleep(2 * time.Second)
		passRes = winkFillField(bctx, "password", password, 12*time.Second)
	}
	report("Wink: isi password: " + passRes)
	if passRes != "FILLED" {
		return "", fmt.Errorf("field password tidak ditemukan (%s). DOM: %s", passRes, winkDOMDump(bctx))
	}

	agree := winkEval(bctx, `(function(){`+winkJSLib+`
        var el=document.querySelector('[class*="agreement-policy-checkbox"]');
        if(!el||!wkVisible(el)) return 'NONE';
        var c=(el.className||'').toString().toLowerCase();
        var inp=el.querySelector('input[type=checkbox]');
        if(el.getAttribute('aria-checked')==='true'||(inp&&inp.checked)||/(^|[-_ ])(checked|active|selected)($|[-_ ])/.test(c)) return 'ALREADY';
        wkClick(el);
        return 'CLICKED';
})()`)
	report("Wink: agreement: " + agree)
	time.Sleep(time.Second)

	oauthBaseline := winkOauthCount(bctx)
	sub := winkClickSel(bctx, `[class*="email-password-login-view-submit"]`)
	if sub != "CLICKED" {
		sub = winkClickAny(bctx, []string{"log in", "login", "sign in", "continue", "submit"})
	}
	if !strings.HasPrefix(sub, "CLICKED") {
		_, _ = chromedp.Run(bctx, chromedp.Steps(chromedp.SendKeys(`[data-wink-target="password"]`, "\r")))
		sub = "ENTER_KEY"
	}
	report("Wink: submit: " + sub)

	report("Wink: menunggu response /oauth/access_token dari server Meitu...")
	status, body := winkWaitOauthResponse(bctx, oauthBaseline, 45*time.Second)
	report(fmt.Sprintf("Wink: oauth response: HTTP %d body=%s", status, body))

	if body == "TIMEOUT" || body == "CTX_DONE" || body == "" {
		report("Wink: tidak ada response /oauth/access_token dalam 45s. Mencoba polling /api/user/info.json sebagai fallback...")
		authRes := winkCheckAuth(bctx, 600, 8*time.Second)
		report("Wink: auth response (fallback): " + authRes)
		if winkAuthOK(authRes) {
			return winkFinishLogin(bctx, a, chat, report)
		}
		return "", fmt.Errorf("tidak ada response dari /oauth/access_token dan /api/user/info.json juga gagal. Submit button mungkin tidak ter-trigger; coba ulang atau gunakan .winklogin <cookie_string>")
	}

	code, msg := winkParseOauthResp(body)
	klass := winkOauthClassify(code, msg)
	report(fmt.Sprintf("Wink: server Meitu code=%d msg=%q klasifikasi=%s", code, msg, strings.SplitN(klass, ":", 2)[0]))

	if code == 0 {
		if at := winkExtractAccessToken(body); at != "" {
			_ = a.SetConfig("wink_access_token", at)
			report("Wink: access_token tersimpan untuk direct API calls.")
		}
		report("Wink: login berhasil di server Meitu. Memverifikasi sesi + mengambil subscription...")
		return winkFinishLogin(bctx, a, chat, report)
	}

	if strings.HasPrefix(klass, "OTP:") {
		report("🔐 Wink meminta kode OTP/verifikasi. Cek email " + email + " untuk kode 4-8 digit, lalu kirim `.winkotp <kode>` dalam 5 menit.")
		select {
		case codeStr, ok := <-otpCh:
			if !ok || codeStr == "" {
				return "", fmt.Errorf("OTP channel closed tanpa kode")
			}
			report("Wink: kode OTP diterima, mengisi formulir...")
			cj, _ := json.Marshal(codeStr)
			otpRes := winkEval(bctx, `(function(){`+winkJSLib+`
                        var code=`+string(cj)+`;
                        var inputs=Array.prototype.slice.call(document.querySelectorAll('input')).filter(function(el){
                                var t=(el.getAttribute('type')||'text').toLowerCase();
                                return wkVisible(el)&&t!=='password'&&t!=='checkbox'&&t!=='hidden';
                        });
                        var setter=Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype,'value').set;
                        function put(el,v){setter.call(el,v);el.dispatchEvent(new Event('input',{bubbles:true}));el.dispatchEvent(new Event('change',{bubbles:true}));}
                        var singles=inputs.filter(function(el){return parseInt(el.getAttribute('maxlength')||'0')===1;});
                        if(singles.length>=code.length){
                                for(var i=0;i<code.length;i++) put(singles[i],code.charAt(i));
                                return 'OTP_FILLED_DIGITS';
                        }
                        var codeInputs=inputs.filter(function(el){
                                var m=((el.getAttribute('placeholder')||'')+' '+(el.getAttribute('autocomplete')||'')+' '+(el.getAttribute('name')||'')).toLowerCase();
                                return m.indexOf('code')!==-1||m.indexOf('otp')!==-1||parseInt(el.getAttribute('maxlength')||'0')>=4;
                        });
                        var target=codeInputs.length?codeInputs[0]:(inputs.length?inputs[inputs.length-1]:null);
                        if(!target) return 'OTP_NO_INPUT';
                        target.focus();
                        put(target,code);
                        return 'OTP_FILLED_SINGLE';
                })()`)
			report("Wink: OTP fill: " + otpRes)
			time.Sleep(time.Second)
			oauthBaseline2 := winkOauthCount(bctx)
			if !strings.HasPrefix(winkClickAny(bctx, []string{"continue", "submit", "verify", "confirm", "next", "log in", "login", "sign in", "ok", "继续", "确认", "确定", "登录"}), "CLICKED") {
				_, _ = chromedp.Run(bctx, chromedp.Steps(chromedp.SendKeys(`[data-wink-target="password"]`, "\r")))
			}
			report("Wink: menunggu response /oauth/access_token setelah OTP...")
			status2, body2 := winkWaitOauthResponse(bctx, oauthBaseline2, 60*time.Second)
			report(fmt.Sprintf("Wink: oauth response (post-OTP): HTTP %d body=%s", status2, body2))
			if body2 == "TIMEOUT" || body2 == "CTX_DONE" {
				authRes := winkCheckAuth(bctx, 600, 8*time.Second)
				if winkAuthOK(authRes) {
					return winkFinishLogin(bctx, a, chat, report)
				}
				return "", fmt.Errorf("OTP dikirim tapi tidak ada response konfirmasi dari server")
			}
			code2, msg2 := winkParseOauthResp(body2)
			if code2 == 0 {
				report("Wink: OTP diterima server. Memverifikasi sesi + subscription...")
				return winkFinishLogin(bctx, a, chat, report)
			}
			klass2 := winkOauthClassify(code2, msg2)
			return "", fmt.Errorf("login gagal setelah OTP (code=%d msg=%q klasifikasi=%s)", code2, msg2, klass2)
		case <-time.After(5 * time.Minute):
			return "", fmt.Errorf("timeout menunggu OTP (5 menit). Jalankan ulang .winklogin dan kirim .winkotp lebih cepat")
		}
	}

	if strings.HasPrefix(klass, "CAPTCHA:") {
		return "", fmt.Errorf("Wink meminta CAPTCHA (code=%d msg=%q). Bot tidak bisa solve CAPTCHA otomatis — login manual di browser lalu `.winklogin <cookie_string>`.", code, msg)
	}

	return "", fmt.Errorf("login ditolak server (code=%d msg=%q). Klasifikasi: %s", code, msg, klass)
}

func winkFinishLogin(bctx context.Context, a *core.App, chat types.JID, report func(string)) (string, error) {
	userInfoBaseline := winkTrackedCount(bctx, "/api/user/info")
	report("Wink: menunggu SPA fetch /api/user/info.json sendiri (dengan auth header dari localStorage)...")
	uiStatus, uiBody := winkWaitTrackedResponse(bctx, "/api/user/info", userInfoBaseline, 30*time.Second)
	authRes := fmt.Sprintf("HTTP %d body=%s", uiStatus, uiBody)
	report("Wink: user/info response: " + authRes)

	if uiBody == "TIMEOUT" || uiBody == "CTX_DONE" || uiBody == "" {
		report("Wink: SPA tidak otomatis fetch /api/user/info.json. Coba trigger via reload workspace...")
		if _, err := chromedp.RunResponse(bctx, chromedp.Navigate(winkWorkspace)); err != nil {
			report("Wink: WARN reload gagal: " + err.Error())
		}
		_, _ = chromedp.Run(bctx, chromedp.Sleep(4*time.Second))
		uiStatus, uiBody = winkWaitTrackedResponse(bctx, "/api/user/info", userInfoBaseline, 20*time.Second)
		authRes = fmt.Sprintf("HTTP %d body=%s", uiStatus, uiBody)
		report("Wink: user/info response (post-reload): " + authRes)
	}

	if !winkAuthOK(authRes) {
		if strings.Contains(authRes, "\"code\":10111") {
			return "", fmt.Errorf("server Meitu menerima login (oauth code=0) tapi SPA gagal fetch /api/user/info.json dengan auth (status=%d body=%.300s). Kemungkinan response oauth tidak terbaca oleh SPA. Coba ulang atau inject manual via .winklogin <cookie>", uiStatus, uiBody)
		}
		return "", fmt.Errorf("auth check gagal setelah login (response: %s)", authRes)
	}

	report("Wink: login berhasil, mengambil sesi...")
	getRes, _ := chromedp.Call(bctx, network.GetCookies, network.GetCookiesParams{})
	var cookieParts []string
	var jar []winkCookieRecord
	for _, c := range getRes.Cookies {
		cookieParts = append(cookieParts, c.Name+"="+c.Value)
		jar = append(jar, winkCookieRecord{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   c.Domain,
			Path:     c.Path,
			Secure:   c.Secure,
			HTTPOnly: c.HTTPOnly,
			SameSite: string(c.SameSite),
		})
	}
	cookieStr := strings.Join(cookieParts, "; ")
	if cookieStr == "" {
		cookieStr = winkEval(bctx, `document.cookie || ''`)
		if strings.HasPrefix(cookieStr, "ERR:") {
			cookieStr = ""
		}
	}
	lsJSON := winkEval(bctx, `(function(){
        function dump(s){var o={};for(var i=0;i<s.length;i++){var k=s.key(i);try{o[k]=s.getItem(k);}catch(e){}}return o;}
        return JSON.stringify({localStorage:dump(localStorage),sessionStorage:dump(sessionStorage)});
})()`)
	if lsJSON == "" || strings.HasPrefix(lsJSON, "ERR:") {
		lsJSON = "{}"
	}
	if cookieStr == "" && lsJSON == "{}" {
		return "", fmt.Errorf("login berhasil tapi cookie dan localStorage kosong")
	}
	jarJSON := ""
	if len(jar) > 0 {
		if b, e := json.Marshal(jar); e == nil {
			jarJSON = string(b)
		}
	}
	_ = a.SetConfig("wink_session_cookie", cookieStr)
	_ = a.SetConfig("wink_cookie_jar", jarJSON)
	_ = a.SetConfig("wink_local_storage", lsJSON)
	_ = a.SetConfig("wink_last_login", time.Now().UTC().Format(time.RFC3339))
	_ = a.SetConfig("wink_last_warn", "")
	report(fmt.Sprintf("Wink: %d cookie + %d char localStorage tersimpan. Memparsing subscription dari response SPA...", len(cookieParts), len(lsJSON)))

	s := winkParseUserInfo(uiBody)
	if !s.OK {
		report("Wink: login berhasil tapi detail subscription tidak terbaca dari response SPA (sesi tetap disimpan).")
		return cookieStr, nil
	}
	_ = a.SetConfig("wink_plan", s.Plan)
	_ = a.SetConfig("wink_expiry_unix", strconv.FormatInt(s.ExpiryUnix, 10))
	_ = a.SetConfig("wink_expiry_str", s.ExpiryStr)
	if s.UID != "" {
		_ = a.SetConfig("wink_uid", s.UID)
	}

	if chat.Server != "" {
		if err := winkSendSubscriptionImage(a, chat, s); err != nil {
			report("Wink: WARN gagal kirim subscription image: " + err.Error())
			subMsg := "👤 Akun: " + s.Who + "\n📋 Plan: " + s.Plan
			if s.ExpiryStr != "" {
				subMsg += "\n⏳ Berakhir: " + s.ExpiryStr
				if s.DaysLeft >= 0 {
					subMsg += fmt.Sprintf(" (%d hari lagi)", s.DaysLeft)
				} else {
					subMsg += " (SUDAH EXPIRED)"
				}
			}
			report(subMsg)
		}
	} else {
		subMsg := "👤 Akun: " + s.Who + "\n📋 Plan: " + s.Plan
		if s.ExpiryStr != "" {
			subMsg += "\n⏳ Berakhir: " + s.ExpiryStr
			if s.DaysLeft >= 0 {
				subMsg += fmt.Sprintf(" (%d hari lagi)", s.DaysLeft)
			} else {
				subMsg += " (SUDAH EXPIRED)"
			}
		}
		report(subMsg)
	}

	if chat.Server != "" {
		report("Wink: mengambil daftar fitur workspace...")
		groups := winkExtractFeatures(bctx)
		if len(groups) > 0 {
			totalCount := 0
			for _, g := range groups {
				totalCount += len(g.Features)
			}
			report(fmt.Sprintf("Wink: %d fitur ditemukan di workspace, mengirim sebagai list message...", totalCount))
			if err := winkSendFeaturesList(a, chat, groups); err != nil {
				report("Wink: WARN gagal kirim list fitur: " + err.Error())
			}
		} else {
			report("Wink: tidak ada fitur terdeteksi di workspace DOM.")
		}
	}
	return cookieStr, nil
}

func winkEnsureSession(a *core.App, c *commands.Context, report func(string), force bool) string {
	if !force {
		if existing := strings.TrimSpace(a.GetConfig("wink_session_cookie")); existing != "" {
			return existing
		}
	}
	email := strings.TrimSpace(a.GetConfig("wink_login_email"))
	password := a.GetConfig("wink_login_password")
	if email == "" || password == "" {
		return ""
	}
	report("Wink: sesi tidak valid/kosong, login otomatis dengan kredensial tersimpan...")
	otpCh := winkOTPPendingStore.set(c.Chat.String(), c.Sender.String())
	defer winkOTPPendingStore.clear(c.Chat.String())
	cookieStr, err := winkLoginEmailPassword(a, c.Chat, email, password, otpCh, report)
	if err != nil {
		report("❌ Wink: login otomatis gagal — " + err.Error())
		return ""
	}
	return cookieStr
}

func runWinkWithMedia(a *core.App, c *commands.Context, ev *events.Message, kind string) error {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), winkFlowTimeout)
		defer cancel()

		report := func(msg string) { _ = a.SendMessage(context.Background(), c.Chat, msg) }
		logf := func(f string, args ...any) {
			msg := fmt.Sprintf(f, args...)
			a.Logf("WINK", "%s", msg)
		}

		winkBrowserMu.Lock()
		defer winkBrowserMu.Unlock()

		if _, err := resolveWinkChrome(a); err != nil {
			report("❌ Wink: " + err.Error())
			return
		}

		media := downloadWinkMedia(a, ctx, ev, kind)
		if len(media.Data) == 0 {
			report("Wink: media tidak dapat diunduh. Coba kirim ulang sebagai image/video.")
			return
		}

		if !winkMIMEAcceptsUpload(media.MIMEType) {
			report(fmt.Sprintf("Wink: tipe MIME %q tidak didukung. Hanya image/* dan video/*.", media.MIMEType))
			return
		}

		path, err := winkPersistMedia(media)
		if err != nil {
			report("Wink: gagal menulis media ke disk: " + err.Error())
			return
		}
		defer os.Remove(path)
		logf("media persisted to %s", path)

		cookieStr := strings.TrimSpace(a.GetConfig("wink_session_cookie"))
		email := strings.TrimSpace(a.GetConfig("wink_login_email"))
		password := a.GetConfig("wink_login_password")
		if cookieStr == "" && (email == "" || password == "") {
			report("❌ Wink: belum login. Jalankan `.winklogin email password` dulu.")
			return
		}
		if exp, perr := strconv.ParseInt(a.GetConfig("wink_expiry_unix"), 10, 64); perr == nil && exp > 0 {
			remaining := time.Until(time.Unix(exp, 0))
			if remaining <= 0 {
				expStr := a.GetConfig("wink_expiry_str")
				winkClearSession(a)
				report("❌ Wink: masa Pro sudah habis (" + expStr + "). Jalankan `.winklogin` lagi.")
				return
			}
		}

		featureHref := ""
		featureName := "Video Repair (default)"
		modeName := ""
		if pendingID, ok := winkFeatureStore.getPending(c.Chat.String()); ok {
			if feat, found := winkFeatureStore.get(pendingID); found {
				featureHref = feat.Href
				featureName = feat.Name
			}
			winkFeatureStore.clearPending(c.Chat.String())
		}
		if pendingMode, ok := winkModeStore.getPending(c.Chat.String()); ok {
			modes := winkModeStore.getModes(c.Chat.String())
			for _, m := range modes {
				if sanitizeFeatureID(m.Name) == pendingMode {
					modeName = m.Name
					break
				}
			}
			winkModeStore.clearPending(c.Chat.String())
		}
		if modeName != "" {
			report(fmt.Sprintf("✨ Wink: memproses media via *%s* mode *%s* (HD enhancement)...", featureName, modeName))
		} else {
			report(fmt.Sprintf("✨ Wink: memproses media via *%s* (HD enhancement)...", featureName))
		}

		metaURL, metaStatus, resultURL, authed, err := winkBypassUpload(ctx, a, path, cookieStr, featureHref, modeName, logf)
		if err != nil {
			report("❌ Wink: upload gagal — " + err.Error())
			return
		}
		_ = metaURL

		if authed && resultURL != "" {
			// Indicate whether the result is the unwatermarked HD (from
			// query_batch.json raw_media_data) or a fallback watermarked preview.
			wmNote := ""
			if strings.Contains(resultURL, "/watermark_") {
				wmNote = " (⚠️ watermarked preview — query_batch tidak tersedia, fallback)"
			} else if strings.Contains(resultURL, "/thumb_") {
				wmNote = " (⚠️ thumbnail — fallback low-res)"
			} else if strings.Contains(resultURL, "imageView2/") {
				wmNote = " (⚠️ resized preview — fallback)"
			} else {
				wmNote = " (✅ no watermark — HD full-res dari query_batch.json)"
			}
			report(fmt.Sprintf("✅ Wink: HD enhancement selesai (HTTP %d)!%s Mengirim hasil...", metaStatus, wmNote))
			if err := winkSendResultURL(a, c.Chat, resultURL, kind, media.FileName); err != nil {
				report("Wink: HD hasil sudah diproses tapi gagal dikirim — " + err.Error() +
					"\nURL hasil: " + resultURL)
			}
			return
		}

		if !authed {
			report("⚠️ Wink: sesi tidak valid untuk HD enhancement. Upload berhasil (HTTP " + strconv.Itoa(metaStatus) +
				") tapi hasil HD tidak tersedia. Jalankan `.winklogin` lagi untuk refresh sesi.")
		} else if resultURL == "" {
			report("⚠️ Wink: upload berhasil (HTTP " + strconv.Itoa(metaStatus) +
				") tapi result URL tidak ter-capture. Coba ulang atau buka " + winkVideoRepair + " manual.")
		}

		if err := winkForwardLocalMedia(a, c.Chat, media, kind); err != nil {
			logf("forward local media failed: %v", err)
		}
		logf("upload flow done for chat %s", c.Chat.String())
	}()
	return nil
}

func winkForwardLocalMedia(a *core.App, chat types.JID, media winkMediaPayload, kind string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	caption := "📦 File yang ter-upload ke Wink (HD butuh login Wink, lihat catatan di atas)"
	switch kind {
	case "image":
		return a.SendImage(ctx, chat, media.Data, media.MIMEType, caption)
	case "video":
		return a.SendVideo(ctx, chat, media.Data, media.MIMEType, caption)
	case "document":
		return a.SendDocument(ctx, chat, media.Data, media.MIMEType, media.FileName, caption)
	default:
		return a.SendDocument(ctx, chat, media.Data, media.MIMEType, "wink-upload", caption)
	}
}

func winkSendResultURL(a *core.App, chat types.JID, url, kind, origFileName string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	caption := "✨ Wink AI HD enhanced"
	switch kind {
	case "image":
		return a.SendImageFromUrl(ctx, chat, url, caption)
	case "video":
		return a.SendVideoFromUrl(ctx, chat, url, caption)
	case "document":
		return a.SendDocumentFromUrl(ctx, chat, url, origFileName, caption)
	default:
		return a.SendDocumentFromUrl(ctx, chat, url, "wink-result", caption)
	}
}

func registerWink(a *core.App, r *commands.Registry) {
	if a == nil || r == nil {
		return
	}
	register := func(name string, aliases []string, desc string, fn commands.Handler) {
		r.Register(commands.Command{Name: name, Aliases: aliases, Description: desc, Category: "Wink AI", Handler: fn})
	}

	register("wink", []string{"winkai", "winkworkspace", "videorepair"}, "Buka Wink AI workspace + kirim list fitur, lalu kirim media", func(c *commands.Context) error {

		if c.QuotedMessage != nil {
			if ok, kind := winkMediaType(c.QuotedMessage); ok {
				return runWinkWithMedia(a, c, c.QuotedMessage, kind)
			}
		}

		winkPendingStore.set(c.Chat.String(), c.Sender.String())
		cookieStr := strings.TrimSpace(a.GetConfig("wink_session_cookie"))
		if cookieStr == "" {
			if !c.IsOwner {
				return c.Reply("Wink: layanan belum aktif. Hubungi owner bot untuk login Wink.")
			}
			return c.Reply("Wink: belum login. Jalankan `.winklogin email password` dulu untuk memulai.")
		}
		go func() {
			report := func(msg string) { _ = a.SendMessage(context.Background(), c.Chat, msg) }
			report("✨ Wink: membuka workspace untuk extract daftar fitur...")
			chromeBin, err := resolveWinkChrome(a)
			if err != nil {
				report("❌ Wink: " + err.Error())
				return
			}
			opts := append(chromedp.DefaultExecAllocatorOptions[:],
				chromedp.ExecPath(chromeBin),
				chromedp.Flag("headless", "new"),
				chromedp.Flag("no-sandbox", true),
				chromedp.Flag("disable-dev-shm-usage", true),
				chromedp.Flag("disable-gpu", true),
				chromedp.UserAgent("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"),
			)
			allocCtx, cancel := chromedp.NewExecAllocator(context.Background(), opts...)
			defer cancel()
			fctx, cancel := context.WithTimeout(allocCtx, 90*time.Second)
			defer cancel()
			bctx, cancel := chromedp.NewContext(fctx)
			defer cancel()
			lsJSON := a.GetConfig("wink_local_storage")
			if lsJSON != "" {
				escaped := strings.ReplaceAll(lsJSON, "\\", "\\\\")
				escaped = strings.ReplaceAll(escaped, "'", "\\'")
				escaped = strings.ReplaceAll(strings.ReplaceAll(escaped, "\n", "\\n"), "\r", "\\r")
				injectLSJS := fmt.Sprintf(`(function(raw){
                                        try {
                                                var data = JSON.parse(raw);
                                                var count = 0;
                                                for (var k in data.localStorage) {
                                                        if (data.localStorage.hasOwnProperty(k)) {
                                                                try { localStorage.setItem(k, data.localStorage[k]); count++; } catch(e) {}
                                                        }
                                                }
                                                for (var k in data.sessionStorage) {
                                                        if (data.sessionStorage.hasOwnProperty(k)) {
                                                                try { sessionStorage.setItem(k, data.sessionStorage[k]); count++; } catch(e) {}
                                                        }
                                                }
                                                return 'injected ' + count + ' storage keys';
                                        } catch(e) { return 'ERR: ' + e.message; }
                                })('%s')`, escaped)
				if _, e := chromedp.RunResponse(bctx, chromedp.Navigate(winkWorkspace)); e == nil {
					_, _ = chromedp.Run(bctx, chromedp.Sleep(3*time.Second))
					_, _ = chromedp.Run(bctx, chromedp.Evaluate[string](injectLSJS))
					_, _ = chromedp.Run(bctx, chromedp.Sleep(2*time.Second))
				}
			}
			if _, e := chromedp.RunResponse(bctx, chromedp.Navigate(winkWorkspace)); e != nil {
				report("❌ Wink: gagal buka workspace — " + e.Error())
				return
			}
			_, _ = chromedp.Run(bctx, chromedp.Sleep(5*time.Second))
			groups := winkExtractFeatures(bctx)
			if len(groups) == 0 {
				report("Wink: tidak ada fitur terdeteksi di workspace. Kirim media langsung untuk diproses (default: Video Repair).")
				return
			}
			totalCount := 0
			for _, g := range groups {
				totalCount += len(g.Features)
			}
			report(fmt.Sprintf("✅ Wink: %d fitur ditemukan di workspace. Mengirim list message...", totalCount))
			if err := winkSendFeaturesList(a, c.Chat, groups); err != nil {
				report("Wink: gagal kirim list fitur — " + err.Error() + "\nKirim media langsung untuk diproses (default: Video Repair).")
			}
		}()
		return nil
	})

	register("winkclose", []string{"winkexit"}, "Reset pending wink media state", func(c *commands.Context) error {
		winkPendingStore.clear(c.Chat.String())
		return c.Reply("Wink: state pending media direset. (Chromedp menutup Chromium otomatis setelah setiap flow.)")
	})

	register("winklogin", []string{"winksetcookie", "winksession"}, "Login Wink via email+password (auto form-fill + OTP), atau simpan cookie langsung (owner)", func(c *commands.Context) error {
		if !c.IsOwner {
			return c.Reply(core.PermissionMessages["owner"])
		}
		arg := strings.TrimSpace(c.RawArgs)

		if arg == "" {
			savedEmail := strings.TrimSpace(a.GetConfig("wink_login_email"))
			savedPass := a.GetConfig("wink_login_password")
			if savedEmail == "" || savedPass == "" {
				return c.Reply("*CARA LOGIN WINK*\n\n" +
					"Mode 1 — *email + password* (recommended):\n" +
					"`.winklogin email@contoh.com passwordAnda`\n" +
					"Bot akan buka Wink, klik login, isi email+password otomatis. " +
					"Kalau Wink minta OTP, bot balas minta kode, Anda kirim via `.winkotp 123456`.\n\n" +
					"Mode 2 — *cookie manual* (fallback kalau mode 1 gagal):\n" +
					"`.winklogin nama=nilai; nama2=nilai2; ...`\n" +
					"Salin cookie dari DevTools browser Anda (Application → Cookies → wink.ai).\n\n" +
					"Mode 3 — *retry* (kalau email+password pernah disimpan):\n" +
					"`.winklogin`  ← tanpa argumen, pakai kredensial terakhir.\n\n" +
					"Lihat juga: `.winklogout` untuk hapus sesi.")
			}
			arg = savedEmail + " " + savedPass
		}

		parts := strings.Fields(arg)
		isEmailMode := len(parts) >= 2 && strings.Contains(parts[0], "@") && !strings.Contains(parts[0], "=") && !strings.HasSuffix(parts[0], ";")

		if isEmailMode {
			email := parts[0]
			password := strings.Join(parts[1:], " ")

			_ = a.SetConfig("wink_login_email", email)
			_ = a.SetConfig("wink_login_password", password)

			otpCh := winkOTPPendingStore.set(c.Chat.String(), c.Sender.String())
			go func(email, password string, otpCh chan string) {
				report := func(msg string) { _ = a.SendMessage(context.Background(), c.Chat, msg) }
				winkBrowserMu.Lock()
				defer winkBrowserMu.Unlock()
				defer winkOTPPendingStore.clear(c.Chat.String())
				report("Wink: memulai login email+password via chromedp (~60-120s). Jika diminta OTP, kirim `.winkotp <kode>`.")
				if _, err := winkLoginEmailPassword(a, c.Chat, email, password, otpCh, report); err != nil {
					report("❌ Wink: login email+password gagal — " + err.Error() +
						"\n\nCoba ulang dengan `.winklogin` (tanpa argumen, memakai kredensial tersimpan), " +
						"atau fallback: `.winklogin <cookie_string>`.")
					return
				}
			}(email, password, otpCh)
			return c.Reply("Wink: login dimulai di background. Bot akan update progres via chat.")
		}

		argLower := strings.ToLower(arg)
		hasAuth := strings.Contains(argLower, "auth_token=") ||
			strings.Contains(argLower, "auth-token=") ||
			strings.Contains(argLower, "sessionid=") ||
			strings.Contains(argLower, "token=")

		hint := ""
		if !hasAuth {
			hint = "\n\n⚠️ Cookie tidak mengandung 'auth_token' (nama cookie sesi Wink). " +
				"Pastikan Anda login di wink.ai DULU, lalu salin cookie dari tab yang SUDAH login. " +
				"Bot akan tetap mencoba verifikasi..."
		}
		_ = a.SetConfig("wink_cookie_jar", "")
		if err := a.SetConfig("wink_session_cookie", arg); err != nil {
			return c.Reply("Wink: gagal simpan cookie — " + err.Error())
		}
		go func(cookieStr string) {
			report := func(msg string) { _ = a.SendMessage(context.Background(), c.Chat, msg) }
			report("Wink: cookie disimpan. Memverifikasi sesi via chromedp (~30s)..." + hint)
			chromeBin, err := resolveWinkChrome(a)
			if err != nil {
				report("❌ Wink: " + err.Error())
				return
			}
			opts := append(chromedp.DefaultExecAllocatorOptions[:],
				chromedp.ExecPath(chromeBin),
				chromedp.Flag("headless", "new"),
				chromedp.Flag("no-sandbox", true),
				chromedp.Flag("disable-dev-shm-usage", true),
				chromedp.UserAgent("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"),
			)
			allocCtx, cancel := chromedp.NewExecAllocator(context.Background(), opts...)
			defer cancel()
			verifyCtx, cancel := context.WithTimeout(allocCtx, 60*time.Second)
			defer cancel()
			bctx, cancel := chromedp.NewContext(verifyCtx)
			defer cancel()
			s, err := winkVerifySession(bctx, cookieStr, "")
			if err != nil {
				report("❌ Wink: verifikasi gagal — " + err.Error() + "\nCookie mungkin expired atau format salah. Login ulang di browser dan salin cookie baru.")
				return
			}
			if !s.OK {
				report("❌ Wink: cookie ditolak server (code 10111). Wink menyimpan access_token di localStorage (BUKAN cookies), jadi cookie-only mode jarang works.\n\nGunakan mode email+password: `.winklogin email@anda.com password` — bot akan capture localStorage lengkap otomatis.")
				return
			}

			_ = a.SetConfig("wink_plan", s.Plan)
			_ = a.SetConfig("wink_expiry_unix", strconv.FormatInt(s.ExpiryUnix, 10))
			_ = a.SetConfig("wink_expiry_str", s.ExpiryStr)
			_ = a.SetConfig("wink_last_login", time.Now().UTC().Format(time.RFC3339))
			_ = a.SetConfig("wink_last_warn", "")

			msg := "✅ Wink: sesi valid!\n"
			msg += "👤 Akun: " + s.Who + "\n"
			msg += "📋 Plan: " + s.Plan
			if s.ExpiryStr != "" {
				msg += "\n⏳ Berakhir: " + s.ExpiryStr
				if s.DaysLeft >= 0 {
					msg += fmt.Sprintf(" (%d hari lagi)", s.DaysLeft)
					if s.DaysLeft <= 1 {
						msg += "\n\n⚠️ Trial/Pro hampir habis! Siapkan akun baru sebelum expired."
					}
				} else {
					msg += " (SUDAH EXPIRED — login ulang dengan akun Pro baru)"
				}
			} else {
				msg += "\n⏳ Trial/Pro expiry tidak terdeteksi (response API tidak punya field expiry)."
			}
			msg += "\n\nBot sekarang akan trigger enhancement HD otomatis saat upload media."
			report(msg)
		}(arg)
		return nil
	})

	register("winkotp", []string{"winkcode"}, "Kirim kode OTP Wink saat bot menunggu (owner)", func(c *commands.Context) error {
		if !c.IsOwner {
			return c.Reply(core.PermissionMessages["owner"])
		}
		code := strings.TrimSpace(c.RawArgs)

		var digits strings.Builder
		for _, r := range code {
			if r >= '0' && r <= '9' {
				digits.WriteRune(r)
			}
		}
		code = digits.String()
		if len(code) < 4 || len(code) > 8 {
			return c.Reply("Wink: format kode OTP salah. Kirim `.winkotp 123456` (4-8 digit).")
		}
		ch, ok := winkOTPPendingStore.get(c.Chat.String())
		if !ok {
			return c.Reply("Wink: tidak ada login OTP yang sedang menunggu di chat ini. Jalankan `.winklogin email password` dulu.")
		}

		select {
		case ch <- code:
			return c.Reply("Wink: kode OTP diterima, melanjutkan login...")
		default:
			return c.Reply("Wink: kode diterima tapi login sudah timeout/sudah selesai. Coba `.winklogin` lagi.")
		}
	})

	register("winklogout", []string{"winkclearcookie"}, "Hapus cookie sesi Wink (owner)", func(c *commands.Context) error {
		if !c.IsOwner {
			return c.Reply(core.PermissionMessages["owner"])
		}
		winkClearSession(a)
		_ = a.SetConfig("wink_login_email", "")
		_ = a.SetConfig("wink_login_password", "")
		return c.Reply("Wink: sesi + metadata subscription dihapus. Bot balik ke mode upload-only (HD butuh `.winklogin` lagi).")
	})

	register("winkstatus", []string{"winkstat", "winkcheck"}, "Status sesi + subscription Wink: plan, sisa trial, last-login (owner)", func(c *commands.Context) error {
		if !c.IsOwner {
			return c.Reply(core.PermissionMessages["owner"])
		}
		cookieStr := strings.TrimSpace(a.GetConfig("wink_session_cookie"))
		chromeBin, _ := resolveWinkChrome(a)

		var sb strings.Builder
		sb.WriteString("*WINK STATUS*\n\n")

		if chromeBin == "" {
			sb.WriteString("❌ Chromium: TIDAK ditemukan. Install dulu.\n")
		} else {
			sb.WriteString("✅ Chromium: " + chromeBin + "\n")
		}
		sb.WriteString("📁 Upload dir: " + winkUploadTmpDir + "\n\n")

		if cookieStr == "" {
			sb.WriteString("🔒 Sesi: BELUM login (mode upload-only).\n")
			sb.WriteString("\nUntuk HD: `.winklogin email@anda.com password`")
			return c.Reply(sb.String())
		}
		sb.WriteString("🔑 Sesi: cookie tersimpan di config (persisten across restarts).\n")

		plan := a.GetConfig("wink_plan")
		if plan == "" {
			plan = "(belum terverifikasi)"
		}
		expStr := a.GetConfig("wink_expiry_str")
		expUnixStr := a.GetConfig("wink_expiry_unix")
		lastLogin := a.GetConfig("wink_last_login")
		sb.WriteString("📋 Plan: " + plan + "\n")
		if expStr != "" {
			sb.WriteString("⏳ Trial/Pro expiry: " + expStr + "\n")
			if exp, perr := strconv.ParseInt(expUnixStr, 10, 64); perr == nil && exp > 0 {
				remaining := time.Until(time.Unix(exp, 0))
				if remaining <= 0 {
					sb.WriteString("⚠️ Status: SUDAH EXPIRED! Login ulang dengan akun Pro baru.\n")
				} else {
					days := int(remaining.Hours() / 24)
					hours := int(remaining.Hours()) % 24
					sb.WriteString(fmt.Sprintf("📊 Sisa: %d hari %d jam\n", days, hours))
					if remaining < 24*time.Hour {
						sb.WriteString("⚠️ Status: trial hampir habis, siapkan akun baru.\n")
					}
				}
			}
		} else {
			sb.WriteString("⏳ Trial/Pro expiry: tidak terdeteksi (response API tidak punya field expiry).\n")
		}
		if lastLogin != "" {
			if t, perr := time.Parse(time.RFC3339, lastLogin); perr == nil {
				sb.WriteString("🕐 Last login: " + t.Local().Format("2006-01-02 15:04 MST") + "\n")
			}
		}
		sb.WriteString("\nUntuk verifikasi live (cek apakah cookie masih valid di server): ")
		sb.WriteString("jalankan `.winklogin <cookie_lama>` lagi, atau langsung `.wink` lalu kirim media.")
		return c.Reply(sb.String())
	})

	register("winkfeature", []string{"winkf"}, "Pilih fitur Wink AI dari list", func(c *commands.Context) error {
		featureID := strings.TrimSpace(c.RawArgs)
		if featureID == "" {
			return c.Reply("Wink: tentukan fitur. Ketik `.wink` untuk melihat list fitur yang tersedia.")
		}
		feature, ok := winkFeatureStore.get(featureID)
		if !ok {
			return c.Reply("Wink: fitur *" + featureID + "* tidak ditemukan. Ketik `.wink` untuk refresh list fitur.")
		}
		href := feature.Href
		if href == "" {
			href = "/video-repair/upload"
		}
		winkFeatureStore.setPending(c.Chat.String(), featureID)
		winkPendingStore.set(c.Chat.String(), c.Sender.String())
		cookieStr := strings.TrimSpace(a.GetConfig("wink_session_cookie"))
		if cookieStr == "" {
			if !c.IsOwner {
				return c.Reply("Wink: layanan belum aktif. Hubungi owner bot untuk login Wink.")
			}
			return c.Reply("✅ Wink: fitur *" + feature.Name + "* dipilih.\n\n⚠️ Sesi belum login. Jalankan `.winklogin email password` dulu, lalu kirim media.")
		}
		go func(featureName, featureHref string) {
			report := func(msg string) { _ = a.SendMessage(context.Background(), c.Chat, msg) }
			report("✅ Wink: fitur *" + featureName + "* dipilih. Mengekstrak mode/resolusi yang tersedia...")
			chromeBin, err := resolveWinkChrome(a)
			if err != nil {
				winkFeatureStore.setPending(c.Chat.String(), featureID)
				report("Wink: mode extraction gagal (" + err.Error() + "). Kirim media langsung untuk diproses dengan default mode.")
				return
			}
			opts := append(chromedp.DefaultExecAllocatorOptions[:],
				chromedp.ExecPath(chromeBin),
				chromedp.Flag("headless", "new"),
				chromedp.Flag("no-sandbox", true),
				chromedp.Flag("disable-dev-shm-usage", true),
				chromedp.Flag("disable-gpu", true),
				chromedp.UserAgent("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"),
			)
			allocCtx, cancel := chromedp.NewExecAllocator(context.Background(), opts...)
			defer cancel()
			mctx, cancel := context.WithTimeout(allocCtx, 60*time.Second)
			defer cancel()
			bctx, cancel := chromedp.NewContext(mctx)
			defer cancel()
			_ = winkInstallPersistentSpy(bctx)
			lsJSON := a.GetConfig("wink_local_storage")
			if lsJSON != "" {
				escaped := strings.ReplaceAll(lsJSON, "\\", "\\\\")
				escaped = strings.ReplaceAll(escaped, "'", "\\'")
				escaped = strings.ReplaceAll(strings.ReplaceAll(escaped, "\n", "\\n"), "\r", "\\r")
				injectLSJS := fmt.Sprintf(`(function(raw){
                                        try {
                                                var data = JSON.parse(raw);
                                                var count = 0;
                                                for (var k in data.localStorage) {
                                                        if (data.localStorage.hasOwnProperty(k)) {
                                                                try { localStorage.setItem(k, data.localStorage[k]); count++; } catch(e) {}
                                                        }
                                                }
                                                return 'injected ' + count;
                                        } catch(e) { return 'ERR'; }
                                })('%s')`, escaped)
				if _, e := chromedp.RunResponse(bctx, chromedp.Navigate(winkWorkspace)); e == nil {
					_, _ = chromedp.Run(bctx, chromedp.Sleep(3*time.Second))
					_, _ = chromedp.Run(bctx, chromedp.Evaluate[string](injectLSJS))
				}
			}
			targetURL := winkBaseURL + strings.TrimPrefix(featureHref, "/")
			if _, e := chromedp.RunResponse(bctx, chromedp.Navigate(targetURL)); e != nil {
				report("Wink: gagal buka halaman fitur — " + e.Error() + "\nKirim media langsung (default mode).")
				return
			}
			_, _ = chromedp.Run(bctx, chromedp.Sleep(5*time.Second))
			modes := winkExtractModes(bctx)
			if len(modes) < 2 {
				report("✅ Wink: *" + featureName + "* tidak punya pilihan mode. Kirim gambar/video untuk diproses langsung.")
				return
			}
			winkModeStore.setModes(c.Chat.String(), modes)
			var rows []core.NativeFlowRow
			for i, m := range modes {
				if i >= 9 {
					break
				}
				name := m.Name
				if len(name) > 24 {
					name = name[:21] + "..."
				}
				rows = append(rows, core.NativeFlowRow{
					Title:       name,
					Description: m.Desc,
					ID:          "winkmode " + sanitizeFeatureID(m.Name),
				})
			}
			sections := []core.NativeFlowSection{{Title: featureName + " — Pilih Mode", Rows: rows}}
			sctx, scancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer scancel()
			body := fmt.Sprintf("Fitur %s punya %d mode. Pilih mode yang diinginkan:", featureName, len(modes))
			if err := a.SendListMessage(sctx, c.Chat, body, "Pilih Mode", "Lihat Mode", featureName, sections, nil); err != nil {
				report("Wink: gagal kirim list mode — " + err.Error() + "\nKirim media langsung (default mode).")
			}
		}(feature.Name, href)
		return c.Reply("⏳ Wink: membuka halaman fitur untuk extract mode...")
	})

	register("winkmode", []string{"winkm"}, "Pilih mode/resolusi Wink AI", func(c *commands.Context) error {
		modeID := strings.TrimSpace(c.RawArgs)
		if modeID == "" {
			return c.Reply("Wink: tentukan mode. Pilih dari list mode yang dikirim sebelumnya.")
		}
		modes := winkModeStore.getModes(c.Chat.String())
		if len(modes) == 0 {
			return c.Reply("Wink: tidak ada mode tersimpan untuk chat ini. Pilih fitur dulu via `.wink`.")
		}
		var selected *winkFeature
		for i, m := range modes {
			if sanitizeFeatureID(m.Name) == modeID {
				selected = &modes[i]
				break
			}
		}
		if selected == nil {
			return c.Reply("Wink: mode *" + modeID + "* tidak ditemukan. Pilih dari list mode yang dikirim.")
		}
		winkModeStore.setPending(c.Chat.String(), modeID)
		return c.Reply("✅ Wink: mode *" + selected.Name + "* dipilih. Kirim gambar/video sekarang untuk diproses.")
	})

	register("wink_features", nil, "Navigasi pagination list fitur Wink", func(c *commands.Context) error {
		args := strings.Fields(strings.TrimSpace(c.RawArgs))
		pageNum := 1
		if len(args) >= 2 && args[0] == "page" {
			if n, err := strconv.Atoi(args[1]); err == nil {
				pageNum = n
			}
		}
		groups := winkFeatureStore.getGroups()
		if len(groups) == 0 {
			return c.Reply("Wink: list fitur kosong. Jalankan `.wink` untuk extract fitur dari workspace.")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		sections := winkGroupsToSections(groups)
		if len(sections) == 0 {
			return c.Reply("Wink: tidak ada section fitur tersedia.")
		}
		totalRows := 0
		for _, s := range sections {
			totalRows += len(s.Rows)
		}
		body := fmt.Sprintf("Pilih fitur Wink AI (%d fitur total, halaman %d):", totalRows, pageNum)
		title := "Wink AI Workspace"
		buttonText := "Lihat Fitur"
		footer := fmt.Sprintf("%d fitur tersedia", totalRows)
		_, err := a.SendListMessagePaginated(ctx, c.Chat, body, title, buttonText, footer, sections, "wink_features", pageNum)
		if err != nil {
			return c.Reply("Wink: gagal kirim halaman fitur — " + err.Error())
		}
		return nil
	})

	register("winkhelp", nil, "Panduan Wink AI", func(c *commands.Context) error {
		return c.Reply("*WINK AI (chromedp bypass)*\n" +
			"• Pastikan Chromium/Chrome for Testing terinstall (cek `.winkstatus`).\n" +
			"• Jalankan `.winklogin email password` untuk login (bot akan kirim avatar + list fitur).\n" +
			"• Pilih fitur dari list message, lalu kirim gambar/video.\n" +
			"• Bot buka halaman fitur terpilih, upload media, klik enhancement trigger, kirim hasil HD.\n" +
			"• Tanpa pilih fitur: default ke Video Repair.\n" +
			"• Override binary via config `wink_chrome_bin` bila Chrome ada di lokasi lain.")
	})
}

func checkWinkChrome(a *core.App) string {
	bin, err := resolveWinkChrome(a)
	if err != nil {
		return "❌ *WINK STATUS*\nChromium tidak ditemukan:\n" + err.Error()
	}
	return fmt.Sprintf("*WINK STATUS*\nChromium binary: %s\nUpload dir: %s\nStatus: chromedp siap. Jalankan .wink lalu kirim media.", bin, winkUploadTmpDir)
}

type winkPending struct {
	mu  sync.Mutex
	cfg map[string]string
}

var winkPendingStore = winkPending{cfg: map[string]string{}}

func (w *winkPending) set(chat, sender string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.cfg[chat] = sender
}
func (w *winkPending) get(chat string) (string, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	s, ok := w.cfg[chat]
	return s, ok
}
func (w *winkPending) clear(chat string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.cfg, chat)
}

type winkOTPPending struct {
	mu  sync.Mutex
	cfg map[string]chan string
}

var winkOTPPendingStore = winkOTPPending{cfg: map[string]chan string{}}

type winkFeatureEntry struct {
	Name string
	Href string
	Desc string
}

type winkFeatureStoreT struct {
	mu       sync.Mutex
	features map[string]winkFeatureEntry
	pending  map[string]string
	groups   []winkFeatureGroup
}

var winkFeatureStore = winkFeatureStoreT{
	features: map[string]winkFeatureEntry{},
	pending:  map[string]string{},
}

func (s *winkFeatureStoreT) setFeatures(groups []winkFeatureGroup) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.features = map[string]winkFeatureEntry{}
	s.groups = groups
	for _, g := range groups {
		for _, f := range g.Features {
			id := sanitizeFeatureID(f.Name)
			if id == "" {
				continue
			}
			s.features[id] = winkFeatureEntry{Name: f.Name, Href: f.Href, Desc: f.Desc}
		}
	}
}

func (s *winkFeatureStoreT) getGroups() []winkFeatureGroup {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]winkFeatureGroup, len(s.groups))
	copy(out, s.groups)
	return out
}

func (s *winkFeatureStoreT) get(id string) (winkFeatureEntry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.features[id]
	return f, ok
}

func (s *winkFeatureStoreT) setPending(chat, featureID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending[chat] = featureID
}

func (s *winkFeatureStoreT) getPending(chat string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.pending[chat]
	return id, ok
}

func (s *winkFeatureStoreT) clearPending(chat string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.pending, chat)
}

type winkModeStoreT struct {
	mu      sync.Mutex
	modes   map[string][]winkFeature
	pending map[string]string
}

var winkModeStore = winkModeStoreT{
	modes:   map[string][]winkFeature{},
	pending: map[string]string{},
}

func (s *winkModeStoreT) setModes(chat string, modes []winkFeature) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.modes[chat] = modes
}

func (s *winkModeStoreT) getModes(chat string) []winkFeature {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.modes[chat]
}

func (s *winkModeStoreT) setPending(chat, modeID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending[chat] = modeID
}

func (s *winkModeStoreT) getPending(chat string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.pending[chat]
	return id, ok
}

func (s *winkModeStoreT) clearPending(chat string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.pending, chat)
}

func (w *winkOTPPending) set(chat, sender string) chan string {
	ch := make(chan string, 1)
	w.mu.Lock()
	defer w.mu.Unlock()
	w.cfg[chat] = ch
	return ch
}
func (w *winkOTPPending) get(chat string) (chan string, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	ch, ok := w.cfg[chat]
	return ch, ok
}
func (w *winkOTPPending) clear(chat string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if ch, ok := w.cfg[chat]; ok {
		defer func() { _ = recover() }()
		close(ch)
		delete(w.cfg, chat)
	}
}

func HookWinkMedia(ev *events.Message) bool {
	a := winkApp
	if a == nil || ev == nil || ev.Message == nil {
		return false
	}
	chat := ev.Info.Chat.String()
	_, ok := winkPendingStore.get(chat)
	if !ok {
		return false
	}
	okMedia, kind := winkMediaType(ev)
	if !okMedia {
		return false
	}
	winkPendingStore.clear(chat)
	ctx := context.Background()
	c := &commands.Context{
		Context: ctx, Chat: ev.Info.Chat, Sender: ev.Info.Sender,
		IsOwner: a.IsOwner(normalizeNumberWink(ev.Info.Sender.User)),
		Reply: func(s string) error {
			return a.SendMessage(ctx, ev.Info.Chat, s)
		},
	}
	_ = runWinkWithMedia(a, c, ev, kind)
	return true
}

func normalizeNumberWink(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var winkApp *core.App

func SetWinkApp(a *core.App) { winkApp = a }

var _ = proto.Marshal
var _ waE2E.Message
var _ types.JID
