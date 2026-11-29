package plugins

import (
	"context"
	"fmt"
	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
	"mountstore/internal/bot/lib"
	"strings"
	"time"
)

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
			if result.Thumbnail != "" && a.WA != nil && a.WA.IsConnected() {
				if imgErr := a.SendImageFromUrl(context.Background(), c.Chat, result.Thumbnail, caption); imgErr == nil {
					return nil
				}
			}
			return c.Reply(caption)
		},
	})
}
