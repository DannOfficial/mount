package plugins

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
)

func registerInfo(a *core.App, r *commands.Registry) {
	reg := func(name string, aliases []string, desc string, fn commands.Handler) {
		r.Register(commands.Command{Name: name, Aliases: aliases, Description: desc, Category: "Info", Handler: fn})
	}
	reg("botinfo", []string{"infobot"}, "Informasi ringkas bot", func(c *commands.Context) error {
		st := a.Stats()
		// Footer (watermark) is appended once by c.Reply -> SendCommandReply, so
		// it is intentionally NOT included in the body here.
		return c.Reply(fmt.Sprintf("*%s*\nRuntime: %s\nOS/Arch: %s/%s\nCPU: %d\nGoroutine: %d\nUptime: %s\nWhatsApp connected: %t\nMessages: %d\nCommands: %d\nErrors: %d", a.Name, runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), runtime.NumGoroutine(), st.Uptime.Round(time.Second), st.Connected, st.Messages, st.Commands, st.CommandErrors))
	})
	reg("serverinfo", []string{"sysinfo"}, "Informasi proses server yang tersedia", func(c *commands.Context) error {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return c.Reply(fmt.Sprintf("*SERVER RUNTIME*\nPlatform: %s/%s\nCPU logical: %d\nGoroutines: %d\nHeap: %s\nSystem memory tracked by Go: %s\nGC: %d", runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), runtime.NumGoroutine(), bytesHuman(m.HeapAlloc), bytesHuman(m.Sys), m.NumGC))
	})
	reg("commands", []string{"cmdlist"}, "Daftar command terdaftar", func(c *commands.Context) error {
		items := a.Registry.List()
		var b strings.Builder
		fmt.Fprintf(&b, "*COMMANDS (%d)*\n", len(items))
		for _, it := range items {
			fmt.Fprintf(&b, "• %s — %s\n", a.Registry.DisplayPrefix()+it.Name, it.Description)
			if b.Len() > 5000 {
				b.WriteString("… daftar dipotong")
				break
			}
		}
		return c.Reply(b.String())
	})
	reg("categories", []string{"menucategories"}, "Daftar kategori plugin", func(c *commands.Context) error {
		counts := map[string]int{}
		for _, it := range a.Registry.List() {
			counts[it.Category]++
		}
		keys := make([]string, 0, len(counts))
		for k := range counts {
			keys = append(keys, k)
		}
		sortStringsFold(keys)
		var b strings.Builder
		b.WriteString("*KATEGORI PLUGIN*\n")
		for _, k := range keys {
			fmt.Fprintf(&b, "• %s: %d command\n", k, counts[k])
		}
		return c.Reply(b.String())
	})
	reg("memoryinfo", nil, "Informasi penggunaan memori Go", func(c *commands.Context) error {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return c.Reply(fmt.Sprintf("Alloc: %s\nHeap alloc: %s\nHeap idle: %s\nHeap in-use: %s\nSys: %s\nGC cycles: %d", bytesHuman(m.Alloc), bytesHuman(m.HeapAlloc), bytesHuman(m.HeapIdle), bytesHuman(m.HeapInuse), bytesHuman(m.Sys), m.NumGC))
	})
	reg("eventstats", nil, "Statistik event WhatsApp yang diterima", func(c *commands.Context) error {
		st := a.Stats()
		return c.Reply(fmt.Sprintf("Events received: %d\nMessages received: %d\nCommands executed: %d\nButton interactions: %d\nCommand errors: %d", st.Events, st.Messages, st.Commands, st.Buttons, st.CommandErrors))
	})
	reg("prefixinfo", nil, "Informasi prefix command", func(c *commands.Context) error {
		return c.Reply(fmt.Sprintf("Prefix display: %s\nPrefix matcher: %s\nContoh: %smenu", a.Registry.DisplayPrefix(), a.Registry.Prefix, a.Registry.DisplayPrefix()))
	})
	reg("pluginlist", []string{"listplugins"}, "Daftar plugin kategori yang dimuat", func(c *commands.Context) error {
		cats := map[string]int{}
		for _, it := range a.Registry.List() {
			cats[it.Category]++
		}
		keys := make([]string, 0, len(cats))
		for k := range cats {
			keys = append(keys, k)
		}
		sortStringsFold(keys)
		var b strings.Builder
		for _, k := range keys {
			fmt.Fprintf(&b, "• %s (%d command)\n", k, cats[k])
		}
		return c.Reply("*PLUGIN MODULES*\n" + b.String())
	})
	reg("sessionstatus", nil, "Status koneksi WhatsApp tanpa membuka data session", func(c *commands.Context) error {
		st := a.Stats()
		status := "Offline"
		if st.Connected {
			status = "Online"
		}
		return c.Reply(fmt.Sprintf("WhatsApp: %s\nUptime: %s\nEvent handler count: %d", status, st.Uptime.Round(time.Second), st.Events))
	})
	reg("health", []string{"healthcheck"}, "Status dasar aplikasi dan koneksi WhatsApp", func(c *commands.Context) error {
		st := a.Stats()
		state := "DISCONNECTED"
		if st.Connected {
			state = "CONNECTED"
		}
		return c.Reply(fmt.Sprintf("Health: OK (handler aktif)\nWhatsApp: %s\nUptime: %s\nEvent count: %d\nCommand errors: %d", state, st.Uptime.Round(time.Second), st.Events, st.CommandErrors))
	})
	reg("timezone", nil, "Tampilkan timezone bot", func(c *commands.Context) error {
		return c.Reply("Timezone bot: " + a.Timezone + "\nWaktu: " + a.Now().Format(time.RFC3339))
	})
}
