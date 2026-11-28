package plugins

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
)

func registerBasic(a *core.App, r *commands.Registry) {
	if a == nil || r == nil {
		return
	}
	register := func(name string, aliases []string, desc, category string, fn commands.Handler) {
		r.Register(commands.Command{Name: name, Aliases: aliases, Description: desc, Category: category, Handler: fn})
	}
	register("menu", []string{"help", "allmenu"}, "Menu command berdasarkan kategori", "Umum", func(c *commands.Context) error {
		items := a.Registry.List()
		prefix := strings.TrimSpace(c.Prefix)
		if prefix == "" {
			prefix = a.Registry.DisplayPrefix()
		}
		arg := strings.ToLower(strings.TrimSpace(c.RawArgs))

		// Consolidated category groups. The top-level WhatsApp list is capped at
		// ten selectable rows, so minor categories are folded into a group. Each
		// group carries a URL-safe slug used as the list row ID (".menu <slug>").
		type menuGroup struct {
			Display string
			Slug    string
			Cats    []string
		}
		groups := []menuGroup{
			{"Umum", "umum", []string{"Umum", "Lainnya"}},
			{"Tools", "tools", []string{"Tools", "Text Tools"}},
			{"Downloader", "downloader", []string{"Downloader"}},
			{"Group & Moderasi", "group", []string{"Group & Moderasi"}},
			{"Info", "info", []string{"Info"}},
			{"Fun & Games", "fun", []string{"Fun", "Games"}},
			{"Store", "store", []string{"Store"}},
			{"RPG", "rpg", []string{"RPG"}},
			{"Wink AI", "wink", []string{"Wink AI"}},
			{"Owner", "owner", []string{"Owner"}},
		}
		matchGroup := func(g menuGroup, cat string) bool {
			cat = strings.ToLower(strings.TrimSpace(cat))
			if cat == "" {
				return false
			}
			if strings.ToLower(g.Display) == cat || strings.ToLower(g.Slug) == cat {
				return true
			}
			for _, cc := range g.Cats {
				if strings.ToLower(cc) == cat {
					return true
				}
			}
			return false
		}
		countInGroup := func(g menuGroup) int {
			n := 0
			for _, it := range items {
				if matchGroup(g, it.Category) {
					n++
				}
			}
			return n
		}

		// Info header (bot/device/greeting/total/users/uptime) — commands are NOT
		// listed as plain text; they live in the interactive list sections below.
		users := countRegisteredUsers(a)
		info := []string{
			a.DecorLine("", fmt.Sprintf("Halo! Selamat %s.", core.DecorGreeting(a.Now()))),
			a.DecorLine("", "Bot: *"+a.Name+"*"),
			a.DecorLine("", "Device: "+botDeviceInfo(a)),
			a.DecorLine("", "Prefix: `"+prefix+"` (multi-prefix aktif)"),
			a.DecorLine("", fmt.Sprintf("Total fitur: *%d*", len(items))),
			a.DecorLine("", fmt.Sprintf("Pengguna terdaftar: *%d*", users)),
			a.DecorLine("", "Runtime: "+runtime.GOOS+"/"+runtime.GOARCH+" · "+runtime.Version()),
			a.DecorLine("", "Uptime: "+formatUptime(time.Since(a.Started))),
			a.DecorLine("", "Role kamu: "+roleLabel(c)),
			a.DecorLine("", "Diperbarui: "+a.Now().Format("02 Jan 2006 15:04 MST")),
		}

		if arg == "" {
			info = append(info, a.DecorLine("", "Pilih kategori di bawah untuk melihat daftar perintah."))
			card := a.DecorCard("", a.Name+" MENU", info)
			section := core.NativeFlowSection{Title: "Kategori"}
			for _, g := range groups {
				section.Rows = append(section.Rows, core.NativeFlowRow{
					Title:       g.Display,
					Description: fmt.Sprintf("%d perintah", countInGroup(g)),
					ID:          prefix + "menu " + g.Slug,
				})
			}
			sections := []core.NativeFlowSection{section}
			if err := a.SendListMessage(c.Context, c.Chat, card, a.Name+" Menu", "Pilih kategori", a.Footer, sections, c.QuotedMessage); err == nil {
				return nil
			} else {
				a.LogPluginEvent("menu list fallback", "menu", err)
			}
			fb := append([]string{}, info...)
			fb = append(fb, a.DecorSection("", "Kategori"))
			for _, g := range groups {
				fb = append(fb, a.DecorItem(prefix, "menu "+g.Slug, g.Display+" · "+fmt.Sprintf("%d perintah", countInGroup(g)), false))
			}
			return c.Reply(a.DecorCard("", a.Name+" MENU", fb))
		}

		// Category view: list the commands in the matched group as rows.
		// WhatsApp caps a single list message at 10 sections × 10 rows, so
		// when a category has more than 9 commands we paginate across
		// multiple list messages. The convention is:
		//   .menu <slug>            -> page 1
		//   .menu <slug> page <N>   -> page N (used by the nav row)
		var sel *menuGroup
		var page int = 1
		slugFields := strings.Fields(arg)
		slug := slugFields[0]
		if len(slugFields) >= 3 && slugFields[1] == "page" {
			if v, err := strconvAtoiLocal(slugFields[2]); err == nil && v > 0 {
				page = v
			}
		}
		for i := range groups {
			if matchGroup(groups[i], slug) {
				g := groups[i]
				sel = &g
				break
			}
		}
		if sel == nil {
			return c.Reply("Kategori *" + arg + "* tidak ditemukan. Ketik `" + prefix + "menu` untuk daftar kategori.")
		}
		matched := make([]commands.Command, 0)
		for _, it := range items {
			if matchGroup(*sel, it.Category) {
				matched = append(matched, it)
			}
		}
		if len(matched) == 0 {
			return c.Reply("Belum ada perintah pada kategori *" + sel.Display + "*.")
		}
		sort.Slice(matched, func(i, j int) bool { return matched[i].Name < matched[j].Name })
		catBody := []string{
			a.DecorLine("", "Kategori: *"+sel.Display+"*"),
			a.DecorLine("", fmt.Sprintf("Total perintah: *%d*", len(matched))),
			a.DecorLine("", "Pilih perintah di bawah untuk menjalankannya."),
		}
		section := core.NativeFlowSection{Title: sel.Display}
		for _, it := range matched {
			section.Rows = append(section.Rows, core.NativeFlowRow{
				Title:       prefix + it.Name,
				Description: it.Description,
				ID:          prefix + it.Name,
			})
		}
		card := a.DecorCard("", a.Name+" — "+sel.Display, catBody)
		sections := []core.NativeFlowSection{section}
		// Use the paginated sender so all commands are reachable even when
		// the category has more than 9 entries. The page ID prefix routes
		// "next page" taps back into this same handler.
		pageIDPrefix := prefix + "menu " + sel.Slug
		if _, err := a.SendListMessagePaginated(c.Context, c.Chat, card, sel.Display, "Pilih perintah", a.Footer, sections, pageIDPrefix, page); err == nil {
			return nil
		}
		a.LogPluginEvent("menu list fallback", "menu:"+sel.Slug, nil)
		fb := append([]string{}, catBody...)
		for i, it := range matched {
			fb = append(fb, a.DecorItem(prefix, it.Name, it.Description, i == len(matched)-1))
		}
		return c.Reply(a.DecorCard("", a.Name+" — "+sel.Display, fb))
	})
	register("ping", []string{"speed", "latency"}, "Diagnostik lengkap: device, system, server, runtime", "Umum", func(c *commands.Context) error {
		start := time.Now()
		st := a.Stats()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		goVer, mainPath, vcsRev, buildTime := buildInfo()
		prefix := "."
		if a.Registry != nil {
			prefix = a.Registry.DisplayPrefix()
		}
		// DB status: ping the database once so the report reflects reality.
		dbStatus, dbLatency := "N/A", "N/A"
		if a.DB != nil {
			dbStart := time.Now()
			if err := a.DB.Ping(); err != nil {
				dbStatus = "error: " + err.Error()
			} else {
				dbStatus = "connected"
				dbLatency = time.Since(dbStart).Round(time.Microsecond).String()
			}
		}
		// WA connection latency: we don't have a cheap public ping API on
		// the whatsmeow client, so report the connection state only. The
		// response-time field below already measures end-to-end handling.
		waLatency := "N/A"
		body := []string{
			a.DecorSection("", "Device"),
			a.DecorLine("", fmt.Sprintf("Bot: %s", a.Name)),
			a.DecorLine("", fmt.Sprintf("Version: %s", nonEmpty(botVersion(), "dev"))),
			a.DecorLine("", fmt.Sprintf("JID: %s", botJIDDisplay(a))),
			a.DecorLine("", fmt.Sprintf("Platform: %s", deviceField(a, "platform"))),
			a.DecorLine("", fmt.Sprintf("Push name: %s", deviceField(a, "push"))),
			a.DecorSection("", "System"),
			a.DecorLine("", fmt.Sprintf("Host: %s", hostName())),
			a.DecorLine("", fmt.Sprintf("OS/Arch: %s/%s", runtime.GOOS, runtime.GOARCH)),
			a.DecorLine("", fmt.Sprintf("CPU: %s (%d cores)", nonEmpty(cpuModel(), "unknown"), runtime.NumCPU())),
			a.DecorLine("", fmt.Sprintf("RAM total: %s", nonEmpty(memTotal(), "unknown"))),
			a.DecorSection("", "Runtime"),
			a.DecorLine("", fmt.Sprintf("Go: %s | Compiler: %s", goVer, runtime.Compiler)),
			a.DecorLine("", fmt.Sprintf("Goroutines: %d | CGO calls: %d", runtime.NumGoroutine(), runtime.NumCgoCall())),
			a.DecorLine("", fmt.Sprintf("Module: %s", nonEmpty(mainPath, "-"))),
			a.DecorLine("", fmt.Sprintf("Build: %s", buildTimeOrRev(buildTime, vcsRev))),
			a.DecorSection("", "Memory"),
			a.DecorLine("", fmt.Sprintf("Heap alloc: %s / sys: %s", bytesHuman(m.HeapAlloc), bytesHuman(m.Sys))),
			a.DecorLine("", fmt.Sprintf("Heap inuse: %s / idle: %s", bytesHuman(m.HeapInuse), bytesHuman(m.HeapIdle))),
			a.DecorLine("", fmt.Sprintf("Stack inuse: %s", bytesHuman(m.StackInuse))),
			a.DecorLine("", fmt.Sprintf("GC: %d runs | pause total: %s", m.NumGC, durHuman(m.PauseTotalNs))),
			a.DecorSection("", "Services"),
			a.DecorLine("", fmt.Sprintf("WhatsApp: %v | latency: %s", st.Connected, waLatency)),
			a.DecorLine("", fmt.Sprintf("Database: %s | latency: %s", dbStatus, dbLatency)),
			a.DecorSection("", "Server / Bot"),
			a.DecorLine("", fmt.Sprintf("Uptime: %s", st.Uptime.Round(time.Second))),
			a.DecorLine("", fmt.Sprintf("Prefix: %s", prefix)),
			a.DecorLine("", fmt.Sprintf("Messages: %d | Commands: %d | Buttons: %d", st.Messages, st.Commands, st.Buttons)),
			a.DecorLine("", fmt.Sprintf("Errors: %d | Events: %d", st.CommandErrors, st.Events)),
			a.DecorLine("", fmt.Sprintf("Response time: %s", time.Since(start).Round(time.Microsecond))),
		}
		return c.Reply(a.DecorCard("", "PONG", body))
	})
	register("uptime", nil, "Lama bot berjalan", "Umum", func(c *commands.Context) error {
		return c.Reply(a.DecorCard("", "UPTIME", []string{a.DecorLine("", a.Stats().Uptime.Round(time.Second).String())}))
	})
	register("greeting", []string{"halo", "hi"}, "Sapaan otomatis", "Umum", func(c *commands.Context) error {
		return c.Reply(a.DecorCard("", "HALO", []string{
			a.DecorLine("", fmt.Sprintf("Selamat %s! Semoga harimu menyenangkan.", core.DecorGreeting(a.Now()))),
			a.DecorLine("", fmt.Sprintf("Ketik %smenu untuk melihat daftar perintah.", c.Prefix)),
		}))
	})
	register("time", nil, "Waktu server sesuai timezone bot", "Umum", func(c *commands.Context) error {
		return c.Reply(a.DecorCard("", "WAKTU SERVER", []string{a.DecorLine("", a.Now().Format("Monday, 02 January 2006 15:04:05 MST"))}))
	})
	register("debug", nil, "Aktif/nonaktifkan debug log (owner)", "Owner", func(c *commands.Context) error {
		if !c.IsOwner {
			return c.Reply(core.PermissionMessages["owner"])
		}
		enabled := !a.DebugEnabled()
		a.SetDebug(enabled)
		state := "nonaktif"
		if enabled {
			state = "aktif"
		}
		return c.Reply(a.DecorCard("", "DEBUG LOG", []string{a.DecorLine("", "Debug logging: "+state)}))
	})
	register("format", nil, "Panduan format teks WhatsApp", "Tools", func(c *commands.Context) error {
		body := []string{
			a.DecorLine("", "*teks* tebal"),
			a.DecorLine("", "_teks_ miring"),
			a.DecorLine("", "~teks~ coret"),
			a.DecorLine("", "`teks` monospace"),
			a.DecorLine("", "```teks``` blok kode"),
			a.DecorLine("", "Gunakan karakter pembuka dan penutup yang sama."),
		}
		return c.Reply(a.DecorCard("", "FORMAT WHATSAPP", body))
	})
	register("bold", nil, "Format teks tebal WhatsApp", "Text Tools", func(c *commands.Context) error {
		if c.RawArgs == "" {
			return c.Reply("Format: " + r.DisplayPrefix() + "bold teks")
		}
		return c.Reply(core.WABold(c.RawArgs))
	})
	register("italic", nil, "Format teks miring WhatsApp", "Text Tools", func(c *commands.Context) error {
		if c.RawArgs == "" {
			return c.Reply("Format: " + r.DisplayPrefix() + "italic teks")
		}
		return c.Reply(core.WAItalic(c.RawArgs))
	})
	register("strike", []string{"strikethrough"}, "Format teks coret WhatsApp", "Text Tools", func(c *commands.Context) error {
		if c.RawArgs == "" {
			return c.Reply("Format: " + r.DisplayPrefix() + "strike teks")
		}
		return c.Reply(core.WAStrike(c.RawArgs))
	})
	register("mono", nil, "Format monospace WhatsApp", "Text Tools", func(c *commands.Context) error {
		if c.RawArgs == "" {
			return c.Reply("Format: " + r.DisplayPrefix() + "mono teks")
		}
		return c.Reply(core.WAMonospace(c.RawArgs))
	})
	register("quote", nil, "Format kutipan WhatsApp", "Text Tools", func(c *commands.Context) error {
		if c.RawArgs == "" {
			return c.Reply("Format: " + r.DisplayPrefix() + "quote teks")
		}
		return c.Reply(core.WAQuote(c.RawArgs))
	})
	register("code", []string{"codeblock"}, "Format blok kode WhatsApp", "Text Tools", func(c *commands.Context) error {
		if c.RawArgs == "" {
			return c.Reply("Format: " + r.DisplayPrefix() + "code teks")
		}
		return c.Reply(core.WACodeBlock(c.RawArgs))
	})
	register("about", []string{"info"}, "Informasi bot dan library", "Umum", func(c *commands.Context) error {
		body := []string{
			a.DecorLine("", "Nama: "+a.Name),
			a.DecorLine("", "Engine: HyperMeow / whatsmeow-compatible"),
			a.DecorLine("", "Runtime: "+runtime.Version()),
			a.DecorLine("", fmt.Sprintf("Platform: %s/%s", runtime.GOOS, runtime.GOARCH)),
			a.DecorLine("", fmt.Sprintf("Prefix aktif: %s", a.Registry.DisplayPrefix())),
		}
		return c.Reply(a.DecorCard("", "TENTANG BOT", body))
	})
	register("categories", []string{"menukategori"}, "Daftar kategori command", "Umum", func(c *commands.Context) error {
		counts := map[string]int{}
		for _, item := range a.Registry.List() {
			cat := strings.TrimSpace(item.Category)
			if cat == "" {
				cat = "Lainnya"
			}
			counts[cat]++
		}
		cats := make([]string, 0, len(counts))
		for cat := range counts {
			cats = append(cats, cat)
		}
		sort.Strings(cats)
		body := make([]string, 0, len(cats))
		for _, cat := range cats {
			body = append(body, a.DecorLine("", fmt.Sprintf("%s — %d command", cat, counts[cat])))
		}
		body = append(body, a.DecorLine("", fmt.Sprintf("Gunakan %smenu <kategori> untuk membuka kategori.", a.Registry.DisplayPrefix())))
		return c.Reply(a.DecorCard("", "KATEGORI COMMAND", body))
	})
	register("prefixinfo", nil, "Informasi konfigurasi prefix", "Info", func(c *commands.Context) error {
		last := a.Registry.LastUsedPrefix()
		if last == "" {
			last = "—"
		}
		body := []string{
			a.DecorLine("", "Prefix display: "+a.Registry.DisplayPrefix()),
			a.DecorLine("", "Pattern: "+a.Registry.Prefix),
			a.DecorLine("", "Prefix terakhir dipakai: "+last),
			a.DecorLine("", "Prefix display mengikuti prefix yang baru saja kamu gunakan."),
		}
		return c.Reply(a.DecorCard("", "PREFIX INFO", body))
	})

}

// roleLabel renders a friendly summary of the caller's access tier.
func roleLabel(c *commands.Context) string {
	if c == nil {
		return "Free"
	}
	switch {
	case c.IsOwner:
		return "Owner"
	case c.IsAdmin:
		return "Admin"
	case c.IsEnterprise:
		return "Enterprise"
	case c.IsPremium:
		return "Premium"
	case c.IsVIP:
		return "VIP"
	default:
		return "Free"
	}
}

func bytesHuman(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := uint64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// durHuman formats a nanosecond duration (e.g. GC pause total) human-readable.
func durHuman(ns uint64) string { return time.Duration(ns).Round(time.Millisecond).String() }

func nonEmpty(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}

// hostName returns the server hostname (best-effort).
func hostName() string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		return "unknown"
	}
	return h
}

// cpuModel reads the CPU model name from /proc/cpuinfo (Linux). Returns "" off-Linux.
func cpuModel() string {
	data, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(strings.ToLower(line), "model name") {
			if i := strings.Index(line, ":"); i >= 0 {
				return strings.TrimSpace(line[i+1:])
			}
		}
	}
	return ""
}

// memTotal reads MemTotal from /proc/meminfo (Linux). Returns "" off-Linux.
func memTotal() string {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "MemTotal:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				return fields[1] + " kB"
			}
		}
	}
	return ""
}

// buildInfo returns the Go version, main module path, VCS revision and build
// time from runtime/debug build info when available.
func buildInfo() (goVer, mainPath, vcsRev, buildTime string) {
	goVer = runtime.Version()
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return
	}
	mainPath = info.Main.Path
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			vcsRev = s.Value
		case "vcs.time":
			buildTime = s.Value
		}
	}
	return
}

// botVersion returns a short version string derived from the VCS revision.
// Falls back to "dev" when no build info is available.
func botVersion() string {
	_, _, vcsRev, _ := buildInfo()
	if vcsRev == "" {
		return "dev"
	}
	if len(vcsRev) > 7 {
		return vcsRev[:7]
	}
	return vcsRev
}

// strconvAtoiLocal parses an integer without importing strconv into the
// already-large basic.go import list.
func strconvAtoiLocal(s string) (int, error) {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("not a digit: %q", r)
		}
		n = n*10 + int(r-'0')
	}
	return n, nil
}

func buildTimeOrRev(bt, rev string) string {
	if bt != "" {
		return bt
	}
	if rev != "" {
		if len(rev) > 12 {
			rev = rev[:12]
		}
		return "rev " + rev
	}
	return "-"
}

// botJIDDisplay returns the bot's own JID user (phone) without @s.whatsapp.net.
func botJIDDisplay(a *core.App) string {
	if a == nil || a.WA == nil || a.WA.Store == nil || a.WA.Store.ID == nil {
		return "-"
	}
	if u := a.WA.Store.ID.User; u != "" {
		return u
	}
	return a.WA.Store.ID.String()
}

// deviceField returns the bot device platform or push name.
func deviceField(a *core.App, field string) string {
	if a == nil || a.WA == nil || a.WA.Store == nil {
		return "-"
	}
	switch field {
	case "platform":
		if p := strings.TrimSpace(a.WA.Store.Platform); p != "" {
			return p
		}
		return "unknown"
	case "push":
		if p := strings.TrimSpace(a.WA.Store.PushName); p != "" {
			return p
		}
		return "(unset)"
	}
	return "-"
}

// countRegisteredUsers returns the number of users known to the bot (RPG
// profiles table is the broadest per-user store). Returns 0 if the DB is nil.
func countRegisteredUsers(a *core.App) int {
	if a == nil || a.DB == nil {
		return 0
	}
	var n int
	if err := a.DB.QueryRow(`SELECT COUNT(*) FROM profiles`).Scan(&n); err != nil {
		// Fall back to the role table if the profiles table is empty/missing.
		if e2 := a.DB.QueryRow(`SELECT COUNT(DISTINCT jid) FROM user_roles`).Scan(&n); e2 != nil {
			return 0
		}
	}
	return n
}

// botDeviceInfo summarizes the bot's WhatsApp identity for the menu header.
func botDeviceInfo(a *core.App) string {
	if a == nil || a.WA == nil || a.WA.Store == nil {
		return "—"
	}
	parts := make([]string, 0, 3)
	if a.WA.Store.ID != nil && a.WA.Store.ID.User != "" {
		parts = append(parts, "+"+a.WA.Store.ID.User)
	}
	if p := strings.TrimSpace(a.WA.Store.Platform); p != "" {
		parts = append(parts, p)
	}
	if pn := strings.TrimSpace(a.WA.Store.PushName); pn != "" {
		parts = append(parts, pn)
	}
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, " · ")
}

// formatUptime renders a duration as a compact human string (e.g. "2j 15m 4d").
func formatUptime(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	days := int(d / (24 * time.Hour))
	d -= time.Duration(days) * 24 * time.Hour
	hours := int(d / time.Hour)
	d -= time.Duration(hours) * time.Hour
	mins := int(d / time.Minute)
	d -= time.Duration(mins) * time.Minute
	secs := int(d / time.Second)
	switch {
	case days > 0:
		return fmt.Sprintf("%dj %dj %dm", days, hours, mins)
	case hours > 0:
		return fmt.Sprintf("%dj %dm %dd", hours, mins, secs)
	case mins > 0:
		return fmt.Sprintf("%dm %dd", mins, secs)
	default:
		return fmt.Sprintf("%dd", secs)
	}
}
