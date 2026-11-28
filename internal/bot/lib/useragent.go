package lib

import (
	"context"
	"io"
	"net/http"
)

// UserAgent is shared by scraper/downloader requests to make HTTP behavior
// consistent and easy to override at build time.
var UserAgent = "MountBot/1.0"

func newRequest(ctx context.Context, method, target string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, err
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", UserAgent)
	}
	return req, nil
}
