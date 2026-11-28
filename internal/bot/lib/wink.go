package lib

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// WinkPage is a compact, public-page scrape. It intentionally excludes login
// forms, cookies, tokens, private endpoints and account-specific information.
type WinkPage struct {
	URL         string
	Title       string
	Description string
	Headings    []string
	Links       []string
	Text        string
	StatusCode  int
}

func ScrapeWinkPublic(ctx context.Context) (*WinkPage, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	req, err := newRequest(ctx, http.MethodGet, "https://wink.ai/", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return http.ErrUseLastResponse
		}
		host := strings.ToLower(req.URL.Hostname())
		if host != "wink.ai" && !strings.HasSuffix(host, ".wink.ai") {
			return fmt.Errorf("redirect ke domain non-Wink ditolak")
		}
		return nil
	}}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request halaman publik Wink: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return nil, fmt.Errorf("Wink HTTP %d", resp.StatusCode)
	}
	// Bound response size so a changed or unexpectedly large page cannot
	// consume unbounded memory.
	root, err := html.Parse(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("parse HTML Wink: %w", err)
	}
	page := &WinkPage{URL: resp.Request.URL.String(), StatusCode: resp.StatusCode}
	seenLinks := map[string]bool{}
	var textParts []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch strings.ToLower(n.Data) {
			case "script", "style", "noscript", "svg":
				return
			case "meta":
				var name, content string
				for _, a := range n.Attr {
					if strings.EqualFold(a.Key, "name") || strings.EqualFold(a.Key, "property") {
						name = strings.ToLower(a.Val)
					}
					if strings.EqualFold(a.Key, "content") {
						content = strings.TrimSpace(a.Val)
					}
				}
				if (name == "description" || name == "og:description") && page.Description == "" {
					page.Description = content
				}
			case "title":
				if page.Title == "" {
					page.Title = strings.TrimSpace(nodeText(n))
				}
			case "h1", "h2", "h3":
				v := strings.TrimSpace(nodeText(n))
				if v != "" && len(page.Headings) < 20 {
					page.Headings = append(page.Headings, v)
				}
			case "a":
				for _, a := range n.Attr {
					if a.Key == "href" && strings.TrimSpace(a.Val) != "" {
						ref, e := url.Parse(strings.TrimSpace(a.Val))
						if e == nil {
							resolved := resp.Request.URL.ResolveReference(ref).String()
							if strings.HasPrefix(resolved, "https://wink.ai/") || strings.HasPrefix(resolved, "https://www.wink.ai/") {
								if !seenLinks[resolved] && len(page.Links) < 30 {
									seenLinks[resolved] = true
									page.Links = append(page.Links, resolved)
								}
							}
						}
					}
				}
			}
		}
		if n.Type == html.TextNode {
			v := strings.Join(strings.Fields(n.Data), " ")
			if v != "" {
				textParts = append(textParts, v)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	page.Text = strings.Join(textParts, " ")
	if len([]rune(page.Text)) > 5000 {
		page.Text = string([]rune(page.Text)[:5000])
	}
	return page, nil
}

func nodeText(n *html.Node) string {
	if n == nil {
		return ""
	}
	if n.Type == html.TextNode {
		return n.Data
	}
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		b.WriteString(nodeText(c))
		b.WriteByte(' ')
	}
	return b.String()
}

// CheckWinkPublic checks reachability of Wink's public homepage and returns
// the final HTTP status and URL. Some hosts reject HEAD requests, so it falls
// back to a small GET request. It never logs in or accesses private endpoints.
func CheckWinkPublic(ctx context.Context) (int, string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	target := "https://wink.ai/"
	client := &http.Client{
		Timeout: 12 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("terlalu banyak redirect")
			}
			host := strings.ToLower(req.URL.Hostname())
			if host != "wink.ai" && !strings.HasSuffix(host, ".wink.ai") {
				return fmt.Errorf("redirect ke domain non-Wink ditolak")
			}
			return nil
		},
	}
	req, err := newRequest(ctx, http.MethodHead, target, nil)
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	resp, err := client.Do(req)
	if err == nil && resp != nil {
		status, finalURL := resp.StatusCode, target
		if resp.Request != nil && resp.Request.URL != nil {
			finalURL = resp.Request.URL.String()
		}
		resp.Body.Close()
		// HEAD is unsupported by some CDNs; retry with GET in those cases.
		if status != http.StatusMethodNotAllowed && status != http.StatusNotImplemented {
			if status >= 200 && status < 400 {
				return status, finalURL, nil
			}
			return status, finalURL, fmt.Errorf("Wink HTTP %d", status)
		}
	}
	// Retry GET if HEAD failed at transport level or was unsupported.
	getReq, err := newRequest(ctx, http.MethodGet, target, nil)
	if err != nil {
		return 0, "", err
	}
	getReq.Header.Set("Accept", "text/html,application/xhtml+xml")
	getResp, err := client.Do(getReq)
	if err != nil {
		return 0, "", fmt.Errorf("memeriksa Wink: %w", err)
	}
	defer getResp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(getResp.Body, 64<<10))
	finalURL := target
	if getResp.Request != nil && getResp.Request.URL != nil {
		finalURL = getResp.Request.URL.String()
	}
	if getResp.StatusCode < 200 || getResp.StatusCode >= 400 {
		return getResp.StatusCode, finalURL, fmt.Errorf("Wink HTTP %d", getResp.StatusCode)
	}
	return getResp.StatusCode, finalURL, nil
}
