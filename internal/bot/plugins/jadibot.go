package plugins

import (
	"fmt"
	"strings"
	"time"

	"github.com/polymorfa/hypermeow/types"
	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
)

// registerJadibot wires the "jadibot" rental/queue feature: a user requests to
// become a sub-bot operator, the request is stored in jadibot_sessions, and the
// owner approves or rejects it. Approved operators receive an elevated role so
// they can use a restricted command set while their session is active.
func registerJadibot(a *core.App, r *commands.Registry) {
	if a == nil || r == nil {
		return
	}

	r.Register(commands.Command{
		Name: "jadibot", Aliases: []string{"rentbot", "subbot"}, Description: "Daftar / kelola jadibot (rental sub-bot)", Category: "Owner",
		Handler: func(c *commands.Context) error {
			arg := strings.TrimSpace(c.RawArgs)
			if arg == "" {
				// User-facing request flow.
				if a == nil || a.DB == nil {
					return c.Reply("Database tidak tersedia.")
				}
				phone := normalizeDigits(c.SenderID)
				if phone == "" {
					return c.Reply("Nomor pengirim tidak terdeteksi.")
				}
				// If already approved, do NOT re-request approval — return the
				// existing pairing code (or note it is pending regeneration).
				var existStatus, existCode string
				_ = a.DB.QueryRow(`SELECT status, COALESCE(pairing_code,'') FROM jadibot_sessions WHERE phone=?`, phone).Scan(&existStatus, &existCode)
				if existStatus == "approved" {
					if existCode != "" {
						return c.Reply(fmt.Sprintf("*JADIBOT SUDAH APPROVED*\nNomor: %s\nKode pairing: %s\nTidak perlu permintaan approve lagi.", phone, existCode))
					}
					return c.Reply(fmt.Sprintf("*JADIBOT SUDAH APPROVED*\nNomor: %s\nKode pairing belum tersedia. Minta owner regenerate via .jadibot approve %s.", phone, phone))
				}
				_, err := a.DB.Exec(`INSERT INTO jadibot_sessions(phone,owner_jid,status) VALUES(?,?, 'pending')
					ON CONFLICT(phone) DO UPDATE SET owner_jid=excluded.owner_jid, status='pending', updated_at=CURRENT_TIMESTAMP`,
					phone, c.Sender.String())
				if err != nil {
					return c.Reply("Gagal mendaftarkan permintaan jadibot: " + err.Error())
				}
				return c.Reply(fmt.Sprintf("*PERMINTAAN JADIBOT*\nNomor: %s\nJID: %s\nStatus: pending\n\nOwner akan meninjau. Setelah disetujui, kode pairing langsung dikirim ke kamu.", phone, c.Sender.String()))
			}
			// Owner management subcommands.
			if !c.IsOwner {
				return c.Reply(core.PermissionMessages["owner"])
			}
			parts := strings.Fields(arg)
			switch strings.ToLower(parts[0]) {
			case "list", "pending":
				rows, err := a.DB.Query(`SELECT phone,status,created_at FROM jadibot_sessions ORDER BY created_at DESC LIMIT 50`)
				if err != nil {
					return c.Reply("Gagal membaca daftar jadibot: " + err.Error())
				}
				defer rows.Close()
				var b strings.Builder
				b.WriteString("*DAFTAR JADIBOT*\n")
				count := 0
				for rows.Next() {
					var phone, status, created string
					if err := rows.Scan(&phone, &status, &created); err != nil {
						continue
					}
					count++
					fmt.Fprintf(&b, "%d. %s — %s (%s)\n", count, phone, status, created)
				}
				if count == 0 {
					b.WriteString("— belum ada permintaan —")
				}
				return c.Reply(b.String())
			case "approve", "accept":
				if len(parts) < 2 {
					return c.Reply("Format: " + c.Prefix + "jadibot approve <nomor>")
				}
				phone := normalizeDigits(parts[1])
				if phone == "" {
					return c.Reply("Nomor tidak valid.")
				}
				_, err := a.DB.Exec(`UPDATE jadibot_sessions SET status='approved', updated_at=CURRENT_TIMESTAMP WHERE phone=?`, phone)
				if err != nil {
					return c.Reply("Gagal menyetujui: " + err.Error())
				}
				// Promote to enterprise role so the operator unlocks premium-tier commands.
				jid := types.NewJID(phone, types.DefaultUserServer).String()
				if err := a.SetUserRole(jid, "enterprise", true); err != nil {
					return c.Reply("Disetujui, tetapi gagal memberikan role: " + err.Error())
				}
				// Generate a real pairing code and ship it to the operator so they
				// can link their device immediately — no second approval needed.
				var ownerJID string
				_ = a.DB.QueryRow(`SELECT owner_jid FROM jadibot_sessions WHERE phone=?`, phone).Scan(&ownerJID)
				deliverJID, derr := types.ParseJID(ownerJID)
				if derr != nil {
					deliverJID = types.NewJID(phone, types.DefaultUserServer)
				}
				pairCode, perr := a.GeneratePairingCode(c.Context, phone)
				if perr == nil && pairCode != "" {
					_, _ = a.DB.Exec(`UPDATE jadibot_sessions SET pairing_code=?, updated_at=CURRENT_TIMESTAMP WHERE phone=?`, pairCode, phone)
					_ = a.SendMessage(c.Context, deliverJID, fmt.Sprintf("*JADIBOT APPROVED*\nNomor: %s\nKode pairing: %s\nMasukkan kode di klien jadibot untuk menautkan perangkat.", phone, pairCode))
					return c.Reply(fmt.Sprintf("*JADIBOT APPROVED*\nNomor: %s\nJID: %s\nRole: Enterprise\nKode pairing: %s (dikirim ke pengguna)\nSesi aktif sampai dicabut.", phone, jid, pairCode))
				}
				_ = a.SendMessage(c.Context, deliverJID, fmt.Sprintf("*JADIBOT APPROVED*\nNomor: %s\nRole: Enterprise. Kode pairing belum bisa dibuat (WhatsApp belum terhubung).", phone))
				return c.Reply(fmt.Sprintf("*JADIBOT APPROVED*\nNomor: %s\nJID: %s\nRole: Enterprise\nKode pairing belum tersedia: %v\nSesi aktif sampai dicabut.", phone, jid, perr))
			case "reject", "revoke", "kick":
				if len(parts) < 2 {
					return c.Reply("Format: " + c.Prefix + "jadibot reject <nomor>")
				}
				phone := normalizeDigits(parts[1])
				_, err := a.DB.Exec(`UPDATE jadibot_sessions SET status='revoked', updated_at=CURRENT_TIMESTAMP WHERE phone=?`, phone)
				if err != nil {
					return c.Reply("Gagal mencabut: " + err.Error())
				}
				jid := types.NewJID(phone, types.DefaultUserServer).String()
				_ = a.SetUserRole(jid, "enterprise", false)
				_ = a.SetUserRole(jid, "premium", false)
				return c.Reply("Jadibot dicabut untuk " + phone)
			case "stats":
				var pending, approved, revoked int
				_ = a.DB.QueryRow(`SELECT COUNT(*) FROM jadibot_sessions WHERE status='pending'`).Scan(&pending)
				_ = a.DB.QueryRow(`SELECT COUNT(*) FROM jadibot_sessions WHERE status='approved'`).Scan(&approved)
				_ = a.DB.QueryRow(`SELECT COUNT(*) FROM jadibot_sessions WHERE status='revoked'`).Scan(&revoked)
				return c.Reply(fmt.Sprintf("*STATS JADIBOT*\nPending: %d\nApproved: %d\nRevoked: %d\nDiperbarui: %s", pending, approved, revoked, a.Now().Format(time.RFC3339)))
			default:
				return c.Reply("Subcommand: list | approve <nomor> | reject <nomor> | stats")
			}
		},
	})
}

func normalizeDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
