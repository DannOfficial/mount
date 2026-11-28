package plugins

import (
	"context"
	"fmt"
	"strings"
	"time"

	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
	"mountstore/internal/bot/lib"
)

// registerAlight wires the Alight Motion share scraper. The /am/share/u/{user}/p/{project}
// URL is a detail page; this command scrapes it via the UA-rotating bypass and
// returns the project metadata (title, author/user, project id, package size,
// thumbnails) as a search-style card, optionally attaching the thumbnail image.
func registerAlight(a *core.App, r *commands.Registry) {
	if a == nil || r == nil {
		return
	}
	r.Register(commands.Command{
		Name:        "alight",
		Aliases:     []string{"am", "alightmotion"},
		Description: "Scrape metadata project Alight Motion dari URL share (bypass)",
		Category:    "Alight Motion",
		Handler: func(c *commands.Context) error {
			raw := strings.TrimSpace(c.RawArgs)
			if raw == "" {
				return c.Reply(fmt.Sprintf(
					"*ALIGHT MOTION SHARE*\n\nFormat:\n%s alight <url-share>\n\nContoh:\n%s alight https://alightcreative.com/am/share/u/UvCG6JO3HZdcPUFvLQERZCvcx4Z2/p/7ac85cc5-f3c0-4635-9449-78a9dd8964ef\n\nBot mengambil metadata (judul, user, project id, ukuran paket, thumbnail) lewat bypass UA.",
					c.Prefix, c.Prefix,
				))
			}
			// Allow ".alight search <url>" syntax for parity with other search commands.
			parts := strings.Fields(raw)
			if len(parts) >= 2 && (strings.EqualFold(parts[0], "search") || strings.EqualFold(parts[0], "info")) {
				raw = strings.TrimSpace(strings.TrimPrefix(raw, parts[0]))
			}

			ctx, cancel := context.WithTimeout(c.Context, 40*time.Second)
			defer cancel()

			result, err := lib.ScrapeAlightShare(ctx, raw)
			if err != nil {
				return c.Reply("Alight Motion gagal di-scrape:\n" + err.Error())
			}
			caption := lib.FormatAlightShare(result)

			// Attach the thumbnail image when available; fall back to a text card.
			if result.Thumbnail != "" && a.WA != nil && a.WA.IsConnected() {
				if imgErr := a.SendImageFromUrl(context.Background(), c.Chat, result.Thumbnail, caption); imgErr == nil {
					return nil
				}
			}
			return c.Reply(caption)
		},
	})
}
