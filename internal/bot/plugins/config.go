package plugins

import (
	"fmt"
	"strings"
	"time"

	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
)

// registerConfig wires the runtime configuration commands: autoread, plugins
// enable/disable, viewonce catcher toggle, profile/bio updates, and the
// sendpoll helper that creates a tracked poll bound to a command.
func registerConfig(a *core.App, r *commands.Registry) {
	if a == nil || r == nil {
		return
	}

	toggleReply := func(label string, enabled bool) string {
		state := "nonaktif"
		if enabled {
			state = "aktif"
		}
		return fmt.Sprintf("*%s* sekarang *%s*.", label, state)
	}
	parseOnOff := func(s string) (bool, bool) {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "on", "true", "1", "enable", "aktif":
			return true, true
		case "off", "false", "0", "disable", "mati":
			return false, true
		}
		return false, false
	}

	r.Register(commands.Command{
		Name: "autoread", Aliases: []string{"read"}, Description: "Aktif/nonaktifkan auto-read pesan masuk (owner)", Category: "Owner", OwnerOnly: true,
		Handler: func(c *commands.Context) error {
			if c.RawArgs == "" {
				return c.Reply(fmt.Sprintf("Auto-read: %t\nGunakan %sautoread on/off", a.AutoReadEnabled(), c.Prefix))
			}
			enabled, ok := parseOnOff(c.RawArgs)
			if !ok {
				return c.Reply("Gunakan on / off.")
			}
			if err := a.SetAutoRead(enabled); err != nil {
				return err
			}
			return c.Reply(toggleReply("Auto-read", enabled))
		},
	})

	r.Register(commands.Command{
		Name: "viewonce", Aliases: []string{"vo", "antivo"}, Description: "Aktif/nonaktifkan view-once catcher (owner)", Category: "Owner", OwnerOnly: true,
		Handler: func(c *commands.Context) error {
			if c.RawArgs == "" {
				return c.Reply(fmt.Sprintf("View-once catcher: %t\nGunakan %sviewonce on/off", a.ViewOnceForwardEnabled(), c.Prefix))
			}
			enabled, ok := parseOnOff(c.RawArgs)
			if !ok {
				return c.Reply("Gunakan on / off.")
			}
			if err := a.SetViewOnceForward(enabled); err != nil {
				return err
			}
			return c.Reply(toggleReply("View-once catcher", enabled))
		},
	})

	r.Register(commands.Command{
		Name: "setbio", Aliases: []string{"bio"}, Description: "Ubah bio / status bot (owner)", Category: "Owner", OwnerOnly: true,
		Handler: func(c *commands.Context) error {
			if c.RawArgs == "" {
				return c.Reply("Format: " + c.Prefix + "setbio <teks>")
			}
			if err := a.SetBio(c.Context, c.RawArgs); err != nil {
				return c.Reply("Gagal mengubah bio: " + err.Error())
			}
			return c.Reply("Bio diperbarui: " + c.RawArgs)
		},
	})

	r.Register(commands.Command{
		Name: "setname", Aliases: []string{"setpushname"}, Description: "Ubah push name / display name bot (owner)", Category: "Owner", OwnerOnly: true,
		Handler: func(c *commands.Context) error {
			if c.RawArgs == "" {
				return c.Reply("Format: " + c.Prefix + "setname <nama>")
			}
			if err := a.SetProfile(c.Context, c.RawArgs); err != nil {
				return c.Reply("Gagal mengubah nama: " + err.Error())
			}
			return c.Reply("Push name diperbarui: " + c.RawArgs)
		},
	})

	r.Register(commands.Command{
		Name: "setpp", Aliases: []string{"setprofilepic", "setavatar"}, Description: "Ubah foto profil bot dari URL (owner)", Category: "Owner", OwnerOnly: true,
		Handler: func(c *commands.Context) error {
			if c.RawArgs == "" {
				return c.Reply("Format: " + c.Prefix + "setpp <url gambar>\nCatatan: upstream HyperMeow mungkin menolak; re-registration untuk menerapkan.")
			}
			if err := a.SendProfilePictureUrl(c.Context, c.RawArgs); err != nil {
				return c.Reply("Gagal mengubah foto profil: " + err.Error())
			}
			return c.Reply("Permintaan ubah foto profil diterima.")
		},
	})

	r.Register(commands.Command{
		Name: "sendpoll", Description: "Kirim polling native (admin+) — polling akan dilacak bot", Category: "Group & Moderasi", AdminOnly: true,
		Handler: func(c *commands.Context) error {
			arg := strings.TrimSpace(c.RawArgs)
			if arg == "" || !strings.Contains(arg, "|") {
				return c.Reply("Format: " + c.Prefix + "sendpoll pertanyaan | opsi1, opsi2, opsi3")
			}
			parts := strings.SplitN(arg, "|", 2)
			question := strings.TrimSpace(parts[0])
			opts := strings.Split(parts[1], ",")
			clean := make([]string, 0, len(opts))
			for _, o := range opts {
				if o = strings.TrimSpace(o); o != "" {
					clean = append(clean, o)
				}
			}
			if question == "" || len(clean) < 2 {
				return c.Reply("Polling membutuhkan pertanyaan dan minimal 2 opsi.")
			}
			if err := a.SendPollTracked(c.Context, c.Chat, question, clean, 1, "sendpoll"); err != nil {
				return c.Reply("Gagal membuat polling: " + err.Error())
			}
			return c.Reply("Polling dibuat dan sedang dilacak.")
		},
	})

	r.Register(commands.Command{
		Name: "role", Description: "Atur role pengguna: vip/premium/enterprise/admin (owner)", Category: "Owner", OwnerOnly: true,
		Handler: func(c *commands.Context) error {
			arg := strings.TrimSpace(c.RawArgs)
			if arg == "" {
				return c.Reply("Format: " + c.Prefix + "role <jid|nomor> <vip|premium|enterprise|admin> on|off")
			}
			parts := strings.Fields(arg)
			if len(parts) < 3 {
				return c.Reply("Format: " + c.Prefix + "role <jid|nomor> <role> on|off")
			}
			target := parts[0]
			if !strings.Contains(target, "@") {
				if isAllDigits(target) {
					target = target + "@s.whatsapp.net"
				} else {
					return c.Reply("JID/nomor tidak valid.")
				}
			}
			role := strings.ToLower(parts[1])
			enabled, ok := parseOnOff(parts[2])
			if !ok {
				return c.Reply("Argumen ketiga harus on / off.")
			}
			if err := a.SetUserRole(target, role, enabled); err != nil {
				return c.Reply("Gagal: " + err.Error())
			}
			state := "dicabut"
			if enabled {
				state = "diberikan"
			}
			return c.Reply(fmt.Sprintf("Role *%s* %s untuk %s.", role, state, target))
		},
	})

	r.Register(commands.Command{
		Name: "broadcaststats", Aliases: []string{"bcstats"}, Description: "Statistik broadcast & view-once catcher (owner)", Category: "Owner", OwnerOnly: true,
		Handler: func(c *commands.Context) error {
			var bcCount, voCount int
			_ = a.DB.QueryRow(`SELECT COUNT(*) FROM broadcast_log`).Scan(&bcCount)
			_ = a.DB.QueryRow(`SELECT COUNT(*) FROM viewonce_log`).Scan(&voCount)
			var lastBC, lastVO string
			_ = a.DB.QueryRow(`SELECT created_at FROM broadcast_log ORDER BY id DESC LIMIT 1`).Scan(&lastBC)
			_ = a.DB.QueryRow(`SELECT captured_at FROM viewonce_log ORDER BY id DESC LIMIT 1`).Scan(&lastVO)
			return c.Reply(fmt.Sprintf("*STATS*\nBroadcast terkirim: %d (terakhir: %s)\nView-once ditangkap: %d (terakhir: %s)\nDiperbarui: %s",
				bcCount, fallbackEmpty(lastBC), voCount, fallbackEmpty(lastVO), a.Now().Format(time.RFC3339)))
		},
	})
}

func fallbackEmpty(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "—"
	}
	return s
}
