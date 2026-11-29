package plugins

import (
	"context"
	"fmt"
	"github.com/polymorfa/hypermeow/types"
	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
	"sort"
	"strings"
	"time"
)

func registerNowa(a *core.App, r *commands.Registry) {
	if a == nil || r == nil {
		return
	}
	register := func(name string, aliases []string, desc, category string, fn commands.Handler) {
		r.Register(commands.Command{Name: name, Aliases: aliases, Description: desc, Category: category, Handler: fn})
	}
	register("nowa", []string{"cekwa", "ceknomor"}, "Cek nomor WhatsApp aktif / tidak aktif (mendukung pola **)", "Tools", func(c *commands.Context) error {
		raw := strings.TrimSpace(c.RawArgs)
		if raw == "" {
			return c.Reply(fmt.Sprintf("Format: %snowa <nomor> [nomor ...]\nMendukung pola mask: %snowa 0895429290874**\n** dihitung dari digit aktif (jumlah * = jumlah digit ekstra yang dicoba).", c.Prefix, c.Prefix))
		}
		fields := strings.FieldsFunc(raw, func(r rune) bool {
			return r == ' ' || r == ',' || r == '\n' || r == ';' || r == '\t'
		})
		var phones []string
		masked := map[string][]string{}
		for _, f := range fields {
			if strings.Contains(f, "*") {
				cands := expandMaskedNumber(f)
				if len(cands) == 0 {
					return c.Reply("Pola mask tidak valid: maksimum 4 digit (****) dan minimal 6 digit prefix.")
				}
				if len(cands) > 256 {
					return c.Reply(fmt.Sprintf("Pola mask %s terlalu luas (%d kandidat). Batasi mask hingga **** (4 digit).", f, len(cands)))
				}
				masked[f] = cands
				phones = append(phones, cands...)
			} else {
				if d := normalizeNowa(f); d != "" {
					phones = append(phones, d)
				}
			}
		}
		if len(phones) == 0 {
			return c.Reply("Tidak ada nomor valid ditemukan pada input.")
		}
		if len(phones) > 256 {
			phones = phones[:256]
		}
		if a.WA == nil || !a.WA.IsConnected() {
			return c.Reply("WhatsApp belum terhubung; coba lagi nanti.")
		}
		ctx, cancel := context.WithTimeout(c.Context, 60*time.Second)
		defer cancel()
		res, err := a.WA.IsOnWhatsApp(ctx, phones)
		if err != nil {
			return c.Reply("Gagal mengecek nomor: " + err.Error())
		}
		registered := map[string]bool{}
		for _, item := range res {
			if item.IsIn {
				key := item.Query
				if key == "" {
					key = item.JID.User
				}
				registered[key] = true
			}
		}
		var b strings.Builder
		b.WriteString("*CEK NOMOR WHATSAPP*\n")
		if len(masked) == 0 {
			active, inactive := 0, 0
			for _, item := range res {
				num := strings.TrimSpace(item.Query)
				if num == "" {
					num = item.JID.User
				}
				if item.IsIn {
					active++
					fmt.Fprintf(&b, "%s  ->  *AKTIF* (%s)\n", num, displayJID(item.JID))
				} else {
					inactive++
					fmt.Fprintf(&b, "%s  ->  TIDAK AKTIF\n", num)
				}
			}
			fmt.Fprintf(&b, "\nTotal: %d  |  Aktif: %d  |  Tidak aktif: %d", len(res), active, inactive)
			return c.Reply(b.String())
		}
		patterns := make([]string, 0, len(masked))
		for p := range masked {
			patterns = append(patterns, p)
		}
		sort.Strings(patterns)
		for _, p := range patterns {
			cands := masked[p]
			fmt.Fprintf(&b, "\nPola: %s (%d kandidat)\n", p, len(cands))
			actives := []string{}
			inactives := []string{}
			for _, cand := range cands {
				if registered[cand] {
					actives = append(actives, cand)
				} else {
					inactives = append(inactives, cand)
				}
			}
			if len(actives) > 0 {
				fmt.Fprintf(&b, "Terdaftar (%d):\n", len(actives))
				for _, n := range actives {
					fmt.Fprintf(&b, "  %s\n", n)
				}
			}
			if len(inactives) > 0 {
				fmt.Fprintf(&b, "Tidak terdaftar (%d):\n", len(inactives))
				for _, n := range inactives {
					fmt.Fprintf(&b, "  %s\n", n)
				}
			}
		}
		return c.Reply(b.String())
	})
}
func expandMaskedNumber(input string) []string {
	input = strings.TrimSpace(input)
	if input == "" || !strings.HasSuffix(input, "*") {
		return nil
	}
	mask := 0
	for i := len(input) - 1; i >= 0 && input[i] == '*'; i-- {
		mask++
	}
	if mask == 0 || mask > 4 {
		return nil
	}
	prefix := input[:len(input)-mask]
	if strings.Contains(prefix, "*") {
		return nil
	}
	prefix = normalizeNowa(prefix)
	if len(prefix) < 6 {
		return nil
	}
	total := 1
	for i := 0; i < mask; i++ {
		total *= 10
	}
	out := make([]string, 0, total)
	for i := 0; i < total; i++ {
		out = append(out, fmt.Sprintf("%s%0*d", prefix, mask, i))
	}
	return out
}
func registeredKey(query string, jid types.JID) string {
	q := strings.TrimSpace(query)
	if q != "" {
		return q
	}
	return jid.User
}
func displayJID(jid types.JID) string {
	if jid.User != "" {
		return jid.User
	}
	return jid.String()
}
func normalizeNowa(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var _ = core.PermissionMessages
