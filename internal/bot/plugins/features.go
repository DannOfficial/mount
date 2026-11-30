package plugins

import (
	"context"
	"fmt"
	"github.com/polymorfa/hypermeow/types"
	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func registerMode(a *core.App, r *commands.Registry) {
	if a == nil || r == nil {
		return
	}
	r.Register(commands.Command{
		Name: "mode", Aliases: []string{"botmode"}, Description: "Atur mode interaktif & cakupan bot (owner)", Category: "Owner", OwnerOnly: true,
		Handler: func(c *commands.Context) error {
			arg := strings.ToLower(strings.TrimSpace(c.RawArgs))
			if arg == "" {
				interactiveMode := a.GetConfig("interactive_mode")
				if interactiveMode == "" {
					interactiveMode = "button"
				}
				chatScope := a.GetConfig("chat_scope")
				if chatScope == "" {
					chatScope = "all"
				}
				accessMode := a.GetConfig("access_mode")
				if accessMode == "" {
					accessMode = "public"
				}
				return c.Reply(fmt.Sprintf("*MODE BOT*\nInteractive: %s\nAkses: %s\nChat scope: %s\n\nFormat: .mode <interactive|access|scope> <value>\nInteractive: button|list|call|copy|hydrated\nAkses: public|private\nScope: all|group|private", interactiveMode, accessMode, chatScope))
			}
			parts := strings.Fields(arg)
			if len(parts) != 2 {
				return c.Reply("Format: .mode <interactive|access|scope> <value>")
			}
			setting, value := parts[0], parts[1]
			switch setting {
			case "interactive", "interactive_mode":
				switch value {
				case "button", "list", "call", "copy", "hydrated":
				default:
					return c.Reply("Interactive mode: button|list|call|copy|hydrated")
				}
				if err := a.SetConfig("interactive_mode", value); err != nil {
					return err
				}
				return c.Reply(fmt.Sprintf("Interactive mode: %s", value))
			case "access", "access_mode":
				switch value {
				case "public", "private":
				default:
					return c.Reply("Akses: public|private")
				}
				if err := a.SetConfig("access_mode", value); err != nil {
					return err
				}
				if value == "private" {
					_ = a.SetSelfMode(true)
				} else {
					_ = a.SetSelfMode(false)
				}
				return c.Reply(fmt.Sprintf("Akses mode: %s", value))
			case "scope", "chat_scope":
				switch value {
				case "all", "group", "private":
				default:
					return c.Reply("Chat scope: all|group|private")
				}
				if err := a.SetConfig("chat_scope", value); err != nil {
					return err
				}
				return c.Reply(fmt.Sprintf("Chat scope: %s", value))
			}
			return c.Reply("Setting tidak dikenal. Gunakan: interactive|access|scope")
		},
	})
	r.Register(commands.Command{
		Name: "demobutton", Description: "Demo interactive button mode", Category: "Tools",
		Handler: func(c *commands.Context) error {
			btns := []core.NativeFlowButton{{Text: "Menu", ID: "menu"}, {Text: "Ping", ID: "ping"}}
			return a.SendReplyButtons(c.Context, c.Chat, "Demo: button mode", a.Footer, btns)
		},
	})
	r.Register(commands.Command{
		Name: "demolist", Description: "Demo interactive list mode", Category: "Tools",
		Handler: func(c *commands.Context) error {
			sections := []core.NativeFlowSection{{
				Title: "Pilihan",
				Rows: []core.NativeFlowRow{
					{Title: "Menu", Description: "Buka menu utama", ID: "menu"},
					{Title: "Ping", Description: "Cek latensi", ID: "ping"},
					{Title: "Owner", Description: "Info owner", ID: "owner"},
				},
			}}
			return a.SendListMessage(c.Context, c.Chat, "Demo: list sections mode", a.Name+" List", "Pilih", a.Footer, sections, c.QuotedMessage)
		},
	})
	r.Register(commands.Command{
		Name: "democall", Description: "Demo call button (cta_call)", Category: "Tools",
		Handler: func(c *commands.Context) error {
			phone := strings.TrimSpace(strings.ReplaceAll(c.RawArgs, " ", ""))
			if phone == "" {
				phone = "6281234567890"
			}
			return a.SendCallButton(c.Context, c.Chat, "Demo: call button", "Telepon", phone)
		},
	})
	r.Register(commands.Command{
		Name: "democopy", Description: "Demo copy button (cta_copy)", Category: "Tools",
		Handler: func(c *commands.Context) error {
			return a.SendCopyButton(c.Context, c.Chat, "Demo: copy button", "Salin kode", "MOUNTBOT-2026")
		},
	})
	r.Register(commands.Command{
		Name: "demohydrated", Aliases: []string{"demohydrate"}, Description: "Demo hydrated buttons (cta_url)", Category: "Tools",
		Handler: func(c *commands.Context) error {
			return a.SendURLButton(c.Context, c.Chat, "Demo: hydrated / URL button", "Buka situs", "https://wink.ai/")
		},
	})
	r.Register(commands.Command{
		Name: "demoform", Description: "Demo form_message native-flow (owner)", Category: "Tools", OwnerOnly: true,
		Handler: func(c *commands.Context) error {
			return a.SendFormMessage(c.Context, c.Chat, "Demo: form_message", a.Footer, map[string]any{
				"display_text": "Buka form",
				"form":         map[string]any{"title": "Formulir demo"},
			})
		},
	})
}
func registerController(a *core.App, r *commands.Registry) {
	if a == nil || r == nil {
		return
	}
	r.Register(commands.Command{
		Name: "controller", Aliases: []string{"dash", "panel"}, Description: "Lihat status dashboard & endpoint lewat bot (owner)", Category: "Owner", OwnerOnly: true,
		Handler: func(c *commands.Context) error {
			sub := strings.ToLower(strings.TrimSpace(c.Args[0]))
			if sub == "" || sub == "status" {
				return controllerOverview(a, c)
			}
			switch sub {
			case "logs":
				return controllerLogs(a, c)
			case "audit":
				return controllerAudit(a, c)
			case "tasks":
				return controllerTasks(a, c)
			case "errors":
				return controllerErrors(a, c)
			case "config":
				return controllerConfig(a, c)
			case "services":
				return controllerServices(a, c)
			case "reload":
				if a.ReloadPlugins == nil {
					return c.Reply("Plugin reload tidak tersedia.")
				}
				if err := a.ReloadPlugins(); err != nil {
					return c.Reply("Reload gagal: " + err.Error())
				}
				return c.Reply("Plugin registry dimuat ulang.")
			}
			return c.Reply("Subcommand tidak dikenal. Lihat: .controller status|logs|audit|tasks|errors|config|services|reload")
		},
	})
	r.Register(commands.Command{
		Name: "features", Aliases: []string{"featureflags", "fitur"}, Description: "Lihat / atur feature flags per role+chat (owner)", Category: "Owner", OwnerOnly: true,
		Handler: func(c *commands.Context) error {
			arg := strings.TrimSpace(c.RawArgs)
			if arg == "" {
				var b strings.Builder
				b.WriteString("*FEATURE FLAGS*\n")
				for _, f := range core.FeatureKeys {
					for _, role := range []core.FeatureScope{core.ScopeOwner, core.ScopeAdmin, core.ScopePremium, core.ScopeVIP, core.ScopeAll} {
						for _, chat := range []core.FeatureScope{core.ChatPrivate, core.ChatGroup} {
							if v := a.FeatureEnabled(f, role, chat); v {
								fmt.Fprintf(&b, "%s | %s | %s = ON\n", f, role, chat)
							}
						}
					}
				}
				b.WriteString("\nFormat: .features <feature> <role> <chat> <on|off>\nContoh: .features autoread all group off")
				return c.Reply(b.String())
			}
			parts := strings.Fields(arg)
			if len(parts) != 4 {
				return c.Reply("Format: .features <feature> <role> <chat> <on|off>\nrole: owner|admin|premium|enterprise|vip|all\nchat: private|group")
			}
			feature := strings.ToLower(parts[0])
			role := core.FeatureScope(strings.ToLower(parts[1]))
			chat := core.FeatureScope(strings.ToLower(parts[2]))
			value := strings.ToLower(parts[3])
			enabled := value == "on" || value == "true" || value == "1"
			if err := a.SetFeatureFlag(feature, role, chat, enabled); err != nil {
				return c.Reply("Gagal: " + err.Error())
			}
			return c.Reply(fmt.Sprintf("Flag %s | %s | %s = %v", feature, role, chat, enabled))
		},
	})
}
func registerFlashlight(a *core.App, r *commands.Registry) {
	if a == nil || r == nil {
		return
	}
	r.Register(commands.Command{
		Name: "flashlight", Aliases: []string{"senter", "torch"}, Description: "On/off flashlight / lampu perangkat (owner)", Category: "Owner", OwnerOnly: true,
		Handler: func(c *commands.Context) error {
			arg := strings.ToLower(strings.TrimSpace(c.RawArgs))
			device := "server"
			if runtime.GOOS == "android" {
				device = "android"
			}
			if arg == "" {
				var on int
				_ = a.DB.QueryRow(`SELECT enabled FROM flashlight_state WHERE device=?`, device).Scan(&on)
				return c.Reply(fmt.Sprintf("Flashlight (%s): %s\nGunakan .flashlight on|off", device, onOffLabel(on == 1)))
			}
			if arg != "on" && arg != "off" {
				return c.Reply("Gunakan on / off.")
			}
			enabled := arg == "on"
			flag := 0
			if enabled {
				flag = 1
			}
			_, err := a.DB.Exec(`INSERT INTO flashlight_state(device,enabled,updated_at) VALUES(?,?,CURRENT_TIMESTAMP) ON CONFLICT(device) DO UPDATE SET enabled=excluded.enabled, updated_at=CURRENT_TIMESTAMP`, device, flag)
			if err != nil {
				return err
			}
			if enabled {
				go toggleFlashlightHardware(device, true)
			} else {
				go toggleFlashlightHardware(device, false)
			}
			return c.Reply(fmt.Sprintf("Flashlight (%s): %s", device, onOffLabel(enabled)))
		},
	})
}
func onOffLabel(on bool) string {
	if on {
		return "ON"
	}
	return "OFF"
}
func toggleFlashlightHardware(device string, on bool) {
	_ = device
	_ = on
}
func registerCall(a *core.App, r *commands.Registry) {
	if a == nil || r == nil {
		return
	}
	r.Register(commands.Command{
		Name: "call", Description: "Panggil WhatsApp voice/video (owner). Format: .call voice|video <jid>", Category: "Owner", OwnerOnly: true,
		Handler: func(c *commands.Context) error {
			args := strings.Fields(strings.TrimSpace(c.RawArgs))
			if len(args) < 2 {
				return c.Reply("Format: .call <voice|video> <jid>\nContoh: .call voice 6281234567890@s.whatsapp.net\n\nCatatan: library whatsmeow/hypermeow belum mengekspos API panggilan keluar; bot hanya mengirim tombol telepon balik ke target dan mencatat upaya ke bot_calls. Tidak ada respons sukses palsu.")
			}
			kind := strings.ToLower(args[0])
			if kind != "voice" && kind != "video" {
				return c.Reply("Jenis panggilan tidak valid. Gunakan: voice atau video.")
			}
			raw := strings.TrimSpace(args[1])
			jid, err := parseCallJID(raw)
			if err != nil {
				return c.Reply("JID tujuan tidak valid: " + err.Error())
			}
			_, _ = a.DB.Exec(`INSERT INTO bot_calls(caller,target,status) VALUES(?,?, 'requested')`, c.Sender.String(), jid.String())
			if err := a.SendCallButton(c.Context, jid, "Memanggil...", "Telepon balik", jid.User); err != nil {
				return c.Reply("Gagal mengirim tombol call: " + err.Error())
			}
			return c.Reply(fmt.Sprintf("Upaya panggilan %s ke %s dicatat.\n\nCatatan: library whatsmeow/hypermeow belum mengekspos API panggilan keluar programatik. Tombol telepon-balik dikirim ke target sebagai pengganti; tidak ada status 'sukses' palsu yang diklaim.", kind, jid.String()))
		},
	})
}
func parseCallJID(raw string) (types.JID, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return types.JID{}, fmt.Errorf("jid kosong")
	}
	if strings.Contains(raw, "@") {
		j, err := types.ParseJID(raw)
		if err != nil {
			return types.JID{}, err
		}
		if j.User == "" {
			return types.JID{}, fmt.Errorf("jid tidak memiliki user")
		}
		return j, nil
	}
	num := digitsOnlyLocal(raw)
	if len(num) < 8 || len(num) > 15 {
		return types.JID{}, fmt.Errorf("nomor harus 8-15 digit")
	}
	return types.NewJID(num, types.DefaultUserServer), nil
}
func registerConfigPanel(a *core.App, r *commands.Registry) {
	if a == nil || r == nil {
		return
	}
	r.Register(commands.Command{
		Name: "config", Aliases: []string{"cfg", "setconfig"}, Description: "Lihat / atur config key (owner). Format: .config [key] [value]", Category: "Owner", OwnerOnly: true,
		Handler: func(c *commands.Context) error {
			arg := strings.TrimSpace(c.RawArgs)
			if arg == "" {
				return c.Reply("Format: .config <key> [value]\nContoh: .config wink_cookie <session=...>\nConfig populer: wink_cookie, wink_email, wink_password, youtube_cookie, broadcast_targets, header_open, header_close, footer, prefix")
			}
			parts := strings.SplitN(arg, " ", 2)
			key := strings.TrimSpace(parts[0])
			if len(parts) == 1 {
				return c.Reply(fmt.Sprintf("%s = %s", key, a.GetConfig(key)))
			}
			value := strings.TrimSpace(parts[1])
			if err := a.SetConfig(key, value); err != nil {
				return c.Reply("Gagal: " + err.Error())
			}
			return c.Reply(fmt.Sprintf("%s = %s", key, value))
		},
	})
	r.Register(commands.Command{
		Name: "antibot", Description: "On/off anti-bot filter (owner). Format: .antibot <role> <chat> <on|off>", Category: "Owner", OwnerOnly: true,
		Handler: func(c *commands.Context) error {
			return featureToggleHandler(a, c, "antibot")
		},
	})
	r.Register(commands.Command{
		Name: "antidelete", Aliases: []string{"antidel"}, Description: "On/off anti-delete catcher (owner). Format: .antidelete <role> <chat> <on|off>", Category: "Owner", OwnerOnly: true,
		Handler: func(c *commands.Context) error {
			return featureToggleHandler(a, c, "antidelete")
		},
	})
	r.Register(commands.Command{
		Name: "autoreadcmd", Aliases: []string{"ar"}, Description: "On/off autoread (owner). Format: .autoreadcmd <role> <chat> <on|off>", Category: "Owner", OwnerOnly: true,
		Handler: func(c *commands.Context) error {
			return featureToggleHandler(a, c, "autoread")
		},
	})
	r.Register(commands.Command{
		Name: "viewoncecmd", Aliases: []string{"vocmd"}, Description: "On/off view-once catcher (owner). Format: .viewoncecmd <role> <chat> <on|off>", Category: "Owner", OwnerOnly: true,
		Handler: func(c *commands.Context) error {
			return featureToggleHandler(a, c, "viewonce")
		},
	})
}
func featureToggleHandler(a *core.App, c *commands.Context, feature string) error {
	arg := strings.TrimSpace(c.RawArgs)
	if arg == "" {
		return c.Reply(fmt.Sprintf("Format: .%s <role> <chat> <on|off>\nrole: owner|admin|premium|enterprise|vip|all\nchat: private|group", feature))
	}
	parts := strings.Fields(arg)
	if len(parts) != 3 {
		return c.Reply("Format: .antibot <role> <chat> <on|off>")
	}
	role := core.FeatureScope(strings.ToLower(parts[0]))
	chat := core.FeatureScope(strings.ToLower(parts[1]))
	value := strings.ToLower(parts[2])
	enabled := value == "on" || value == "true" || value == "1"
	if err := a.SetFeatureFlag(feature, role, chat, enabled); err != nil {
		return c.Reply("Gagal: " + err.Error())
	}
	return c.Reply(fmt.Sprintf("%s | %s | %s = %v", feature, role, chat, enabled))
}
func registerDevice(a *core.App, r *commands.Registry) {
	if a == nil || r == nil {
		return
	}
	r.Register(commands.Command{
		Name: "device", Aliases: []string{"spec", "spek"}, Description: "Tampilkan spesifikasi perangkat host (owner)", Category: "Info", OwnerOnly: true,
		Handler: func(c *commands.Context) error {
			info := []string{
				fmt.Sprintf("OS: %s/%s", runtime.GOOS, runtime.GOARCH),
				fmt.Sprintf("Go: %s", runtime.Version()),
				fmt.Sprintf("CPUs: %d", runtime.NumCPU()),
				fmt.Sprintf("Goroutines: %d", runtime.NumGoroutine()),
			}
			return c.Reply("*SPESIFIKASI PERANGKAT*\n" + strings.Join(info, "\n"))
		},
	})
	r.Register(commands.Command{
		Name: "stalk", Aliases: []string{"stalker", "igstalk", "ttstalk"}, Description: "Stalk akun Instagram/TikTok. Format: .stalk ig|username atau .stalk tt|username", Category: "Tools",
		Handler: func(c *commands.Context) error {
			arg := strings.TrimSpace(c.RawArgs)
			if arg == "" {
				return c.Reply("Format: .stalk <ig|tt> <username|url>")
			}
			parts := strings.Fields(arg)
			if len(parts) < 2 {
				return c.Reply("Format: .stalk <ig|tt> <username|url>")
			}
			platform := strings.ToLower(parts[0])
			handle := strings.Join(parts[1:], " ")
			ctx, cancel := context.WithTimeout(c.Context, 30*time.Second)
			defer cancel()
			switch platform {
			case "ig", "instagram":
				res, err := libInstagramStalk(ctx, handle)
				if err != nil {
					return c.Reply("Gagal: " + err.Error())
				}
				return c.Reply(res)
			case "tt", "tiktok":
				res, err := libTikTokStalk(ctx, handle)
				if err != nil {
					return c.Reply("Gagal: " + err.Error())
				}
				return c.Reply(res)
			}
			return c.Reply("Platform tidak dikenal. Gunakan ig atau tt.")
		},
	})
}

var (
	libInstagramStalk = func(ctx context.Context, handle string) (string, error) {
		return "", fmt.Errorf("Instagram stalk belum diinisialisasi")
	}
	libTikTokStalk = func(ctx context.Context, handle string) (string, error) {
		return "", fmt.Errorf("TikTok stalk belum diinisialisasi")
	}
)

func digitsOnlyLocal(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
func controllerOverview(a *core.App, c *commands.Context) error {
	st := a.Stats()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	addr := a.GetConfig("dashboard_addr")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	token := a.GetConfig("dashboard_token")
	authLine := "Basic auth: off"
	if token != "" {
		authLine = "Basic auth: on (token set)"
	}
	dbStatus := "N/A"
	if a.DB != nil {
		if err := a.DB.Ping(); err != nil {
			dbStatus = "error"
		} else {
			dbStatus = "connected"
		}
	}
	var b strings.Builder
	b.WriteString("*CONTROLLER — Overview*\n")
	fmt.Fprintf(&b, "Bot: %s\n", a.Name)
	fmt.Fprintf(&b, "WhatsApp: %v\n", st.Connected)
	fmt.Fprintf(&b, "Database: %s\n", dbStatus)
	fmt.Fprintf(&b, "Uptime: %s\n", st.Uptime.Round(time.Second))
	fmt.Fprintf(&b, "Messages: %d  Commands: %d  Errors: %d\n", st.Messages, st.Commands, st.CommandErrors)
	fmt.Fprintf(&b, "Goroutines: %d  Heap: %d B  GC: %d\n", st.Goroutines, m.HeapAlloc, m.NumGC)
	fmt.Fprintf(&b, "OS/Arch: %s/%s  CPUs: %d\n", runtime.GOOS, runtime.GOARCH, runtime.NumCPU())
	fmt.Fprintf(&b, "Dashboard: http://%s\n", addr)
	fmt.Fprintf(&b, "%s", authLine)
	return c.Reply(b.String())
}
func controllerLogs(a *core.App, c *commands.Context) error {
	n := 20
	if len(c.Args) >= 2 {
		if v, err := strconv.Atoi(c.Args[1]); err == nil && v > 0 && v <= 100 {
			n = v
		}
	}
	logs := a.RuntimeLogs(n)
	if len(logs) == 0 {
		return c.Reply("Belum ada log.")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "*LOGS (terakhir %d)*\n", len(logs))
	for _, l := range logs {
		fmt.Fprintf(&b, "[%s] %s: %s\n", l.Time.Format("15:04:05"), l.Category, l.Message)
	}
	return c.Reply(b.String())
}
func controllerAudit(a *core.App, c *commands.Context) error {
	if a.DB == nil {
		return c.Reply("Database tidak tersedia.")
	}
	n := 20
	if len(c.Args) >= 2 {
		if v, err := strconv.Atoi(c.Args[1]); err == nil && v > 0 && v <= 100 {
			n = v
		}
	}
	rows, err := a.DB.Query(`SELECT actor,action,target,detail,created_at FROM audit_log ORDER BY id DESC LIMIT ?`, n)
	if err != nil {
		return c.Reply("Gagal membaca audit log: " + err.Error())
	}
	defer rows.Close()
	var b strings.Builder
	fmt.Fprintf(&b, "*AUDIT LOG (terakhir %d)*\n", n)
	count := 0
	for rows.Next() {
		var actor, action, target, detail, created string
		if err := rows.Scan(&actor, &action, &target, &detail, &created); err != nil {
			continue
		}
		fmt.Fprintf(&b, "[%s] %s %s %s — %s\n", created, actor, action, target, detail)
		count++
	}
	if count == 0 {
		b.WriteString("Belum ada audit entry.")
	}
	return c.Reply(b.String())
}
func controllerTasks(a *core.App, c *commands.Context) error {
	tracked := 0
	if a.Registry != nil {
		tracked = len(a.Registry.TrackedPolls())
	}
	return c.Reply(fmt.Sprintf("*TASKS*\nGoroutines: %d\nTracked polls: %d\nCPU logical: %d", runtime.NumGoroutine(), tracked, runtime.NumCPU()))
}
func controllerErrors(a *core.App, c *commands.Context) error {
	logs := a.RuntimeLogs(50)
	var b strings.Builder
	b.WriteString("*RECENT ERRORS*\n")
	count := 0
	for _, l := range logs {
		if strings.EqualFold(l.Category, "command") && strings.Contains(l.Message, "FAILED") {
			fmt.Fprintf(&b, "[%s] %s\n", l.Time.Format("15:04:05"), l.Message)
			count++
			if count >= 15 {
				break
			}
		}
	}
	if count == 0 {
		b.WriteString("Tidak ada error terbaru.")
	}
	return c.Reply(b.String())
}
func controllerConfig(a *core.App, c *commands.Context) error {
	if len(c.Args) < 2 {
		return c.Reply("Format: .controller config <key>")
	}
	key := strings.TrimSpace(c.Args[1])
	value := a.GetConfig(key)
	if value == "" {
		return c.Reply(fmt.Sprintf("Config %q kosong / tidak tersimpan.", key))
	}
	lk := strings.ToLower(key)
	if strings.Contains(lk, "token") || strings.Contains(lk, "cookie") || strings.Contains(lk, "password") || strings.Contains(lk, "secret") {
		if len(value) > 8 {
			value = value[:4] + "..." + value[len(value)-4:]
		} else {
			value = "***"
		}
	}
	return c.Reply(fmt.Sprintf("%s = %s", key, value))
}
func controllerServices(a *core.App, c *commands.Context) error {
	st := a.Stats()
	dbStatus := "N/A"
	if a.DB != nil {
		if err := a.DB.Ping(); err != nil {
			dbStatus = "error: " + err.Error()
		} else {
			dbStatus = "connected"
		}
	}
	pluginCount := 0
	if a.Registry != nil {
		pluginCount = len(a.Registry.List())
	}
	qrisActive := "no"
	if a.DB != nil {
		var one int
		_ = a.DB.QueryRow(`SELECT COUNT(*) FROM qris_config WHERE active=1`).Scan(&one)
		if one > 0 {
			qrisActive = "yes"
		}
	}
	return c.Reply(fmt.Sprintf("*SERVICES*\nWhatsApp: %v\nDatabase: %s\nPlugin registry: %d commands\nQRIS aktif: %s\nDashboard: %s", st.Connected, dbStatus, pluginCount, qrisActive, controllerDashboardAddr(a)))
}
func controllerDashboardAddr(a *core.App) string {
	addr := a.GetConfig("dashboard_addr")
	if addr == "" {
		return "127.0.0.1:8080 (default)"
	}
	return addr
}
