package plugins

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/polymorfa/hypermeow/types"
	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
)

// registerBroadcast wires the broadcast feature: an owner-only command that
// ships a text (or templated) message to every JID on the broadcast target
// list. Targets are persisted in bot_config so they survive restarts.
func registerBroadcast(a *core.App, r *commands.Registry) {
	if a == nil || r == nil {
		return
	}

	loadTargets := func() []string {
		raw := strings.TrimSpace(a.GetConfig("broadcast_targets"))
		if raw == "" {
			return nil
		}
		parts := strings.Split(raw, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		return out
	}
	saveTargets := func(targets []string) error {
		seen := map[string]bool{}
		clean := make([]string, 0, len(targets))
		for _, t := range targets {
			t = strings.TrimSpace(t)
			if t == "" || seen[t] {
				continue
			}
			seen[t] = true
			clean = append(clean, t)
		}
		return a.SetConfig("broadcast_targets", strings.Join(clean, ","))
	}
	validateJID := func(s string) (types.JID, error) {
		s = strings.TrimSpace(s)
		if s == "" {
			return types.JID{}, fmt.Errorf("jid kosong")
		}
		if !strings.Contains(s, "@") {
			// Allow plain group IDs or phone numbers; default to group server.
			if strings.HasSuffix(s, "@g.us") || strings.HasSuffix(s, "@s.whatsapp.net") || strings.HasSuffix(s, "@lid") {
				return types.ParseJID(s)
			}
			// Heuristic: long numeric => group id, else phone.
			if isAllDigits(s) && len(s) >= 8 {
				return types.ParseJID(s + "@s.whatsapp.net")
			}
			return types.ParseJID(s + "@g.us")
		}
		return types.ParseJID(s)
	}

	r.Register(commands.Command{
		Name: "broadcast", Aliases: []string{"bc"}, Description: "Kirim pesan broadcast ke semua target terdaftar (owner)", Category: "Owner", OwnerOnly: true,
		Handler: func(c *commands.Context) error {
			arg := strings.TrimSpace(c.RawArgs)
			if arg == "" {
				return c.Reply(fmt.Sprintf("Format: %sbroadcast <pesan>\nKelola target: %sbroadcast add|del|list <jid>", c.Prefix, c.Prefix))
			}
			parts := strings.Fields(arg)
			head := strings.ToLower(parts[0])
			switch head {
			case "add", "del", "remove", "list":
				targets := loadTargets()
				if head == "list" {
					if len(targets) == 0 {
						return c.Reply("Belum ada target broadcast.\nTambahkan dengan: " + c.Prefix + "broadcast add <jid>")
					}
					var b strings.Builder
					fmt.Fprintf(&b, "*BROADCAST TARGETS* (%d)\n", len(targets))
					for i, t := range targets {
						fmt.Fprintf(&b, "%d. %s\n", i+1, t)
					}
					return c.Reply(b.String())
				}
				if len(parts) < 2 {
					return c.Reply("Format: " + c.Prefix + "broadcast " + head + " <jid>")
				}
				jid, err := validateJID(parts[1])
				if err != nil {
					return c.Reply("JID tidak valid: " + err.Error())
				}
				targetStr := jid.String()
				if head == "add" {
					if !containsString(targets, targetStr) {
						targets = append(targets, targetStr)
					}
					if err := saveTargets(targets); err != nil {
						return err
					}
					return c.Reply("Target ditambahkan: " + targetStr)
				}
				// del / remove
				next := make([]string, 0, len(targets))
				for _, t := range targets {
					if t != targetStr {
						next = append(next, t)
					}
				}
				if err := saveTargets(next); err != nil {
					return err
				}
				return c.Reply("Target dihapus: " + targetStr)
			}
			// default: send broadcast. Supports an audience prefix:
			//   broadcast all <pesan>    -> users + groups + manual targets
			//   broadcast users <pesan>  -> all known private users
			//   broadcast groups <pesan> -> all known groups
			//   broadcast <pesan>        -> manual targets only
			audience := "targets"
			message := strings.TrimSpace(arg)
			if fields := strings.Fields(message); len(fields) > 1 {
				switch strings.ToLower(fields[0]) {
				case "all", "users", "groups":
					audience = strings.ToLower(fields[0])
					message = strings.TrimSpace(strings.TrimPrefix(message, fields[0]))
				}
			}
			if message == "" {
				return c.Reply("Pesan broadcast kosong. Format: " + c.Prefix + "broadcast [all|users|groups] <pesan>")
			}
			var targets []string
			switch audience {
			case "users":
				targets = a.BroadcastUserJIDs()
			case "groups":
				targets = a.BroadcastGroupJIDs()
			case "all":
				seen := make(map[string]bool)
				add := func(list []string) {
					for _, t := range list {
						if !seen[t] {
							seen[t] = true
							targets = append(targets, t)
						}
					}
				}
				add(a.BroadcastUserJIDs())
				add(a.BroadcastGroupJIDs())
				add(loadTargets())
			default:
				targets = loadTargets()
			}
			if len(targets) == 0 {
				return c.Reply("Tidak ada target untuk audience '" + audience + "'. Tambahkan dengan " + c.Prefix + "broadcast add <jid>, atau ajak bot ke grup/chat dulu.")
			}
			signature := fmt.Sprintf("\n\n— *%s Broadcast*", a.Name)
			go func(targets []string, body, aud string) {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
				defer cancel()
				delivered := 0
				for _, t := range targets {
					jid, err := types.ParseJID(t)
					if err != nil {
						a.LogPluginEvent("broadcast", t, err)
						continue
					}
					if err := a.SendMessage(ctx, jid, body+signature); err != nil {
						a.LogPluginEvent("broadcast send", t, err)
						continue
					}
					delivered++
					// Pace delivery to avoid WhatsApp rate limiting.
					time.Sleep(800 * time.Millisecond)
				}
				_, _ = a.DB.Exec(`INSERT INTO broadcast_log(sender,target,message,audience,delivered) VALUES(?,?,?,?,?)`,
					c.SenderID, strings.Join(targets, ","), body, aud, delivered)
				_ = a.SendMessage(ctx, c.Chat, fmt.Sprintf("Broadcast selesai: %d/%d target terkirim (audience: %s).", delivered, len(targets), aud))
			}(targets, message, audience)
			return c.Reply(fmt.Sprintf("Broadcast dikirim ke %d target (audience: %s)...", len(targets), audience))
		},
	})
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
