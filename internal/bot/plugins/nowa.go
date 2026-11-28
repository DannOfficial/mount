package plugins

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/polymorfa/hypermeow/types"
	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
)

// registerNowa wires the "nowa" command.
//
// Per the user's request, the command supports a masked pattern: numbers may
// end with "**" (or a literal asterisk run) which represents "the remaining
// active digits". For example "0895429290874**" expands to every number that
// starts with 0895429290874 and is followed by 2 more digits — the bot
// queries WhatsApp's IsOnWhatsApp for that expansion and reports which of the
// resulting numbers are registered (active) and which are not.
//
// The mask digit count is taken from the number of "*" characters in the
// input. To prevent unbounded expansion, a mask may resolve to at most 256
// candidate numbers per query.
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
		masked := map[string][]string{} // pattern -> expanded candidates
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
		// Build a set of registered numbers for quick lookup.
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
		// Masked mode: group results by pattern.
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

// expandMaskedNumber turns "0895429290874**" into the list of all 2-digit
// completions of the prefix. The mask is the run of trailing '*' characters;
// any other '*' anywhere in the input is rejected.
func expandMaskedNumber(input string) []string {
	input = strings.TrimSpace(input)
	if input == "" || !strings.HasSuffix(input, "*") {
		return nil
	}
	// Count trailing '*'.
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

// registeredKey returns the canonical lookup key used in the registered set.
// It prefers the bare phone digits (the Query) so the masked expansion matches.
func registeredKey(query string, jid types.JID) string {
	q := strings.TrimSpace(query)
	if q != "" {
		return q
	}
	return jid.User
}

// displayJID renders a JID without the literal "@s.whatsapp.net" suffix, using
// only the user portion (the bare phone number) for cleaner output.
func displayJID(jid types.JID) string {
	if jid.User != "" {
		return jid.User
	}
	return jid.String()
}

// normalizeDigits strips every non-digit rune. Local definition so this file
// has no dependency on the (unexported) core normalizeNumber.
func normalizeNowa(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// keep the imports list honest (core is referenced via a.GetConfig / a.WA).
var _ = core.PermissionMessages
