package core

import (
	"fmt"
	"strings"

	"mountstore/internal/bot/commands"
)

// PermissionMessages centralizes the Indonesian access-control messages used
// by command handlers, matching the message keys from the legacy JS bot.
var PermissionMessages = map[string]string{
	"mods":     "Perintah ini hanya dapat digunakan oleh *Moderator*!",
	"banned":   "Perintah ini hanya untuk pengguna yang di *Banned*!",
	"private":  "Perintah ini hanya digunakan di *Private*!",
	"group":    "Perintah ini hanya digunakan di *Group*!",
	"admin":    "Perintah ini hanya dapat digunakan oleh *Admin*!",
	"botadmin": "Silahkan jadikan bot sebagai *Admin* terlebih dahulu!",
	"premium":  "Perintah ini hanya dapat digunakan user *Premium*!",
	"owner":    "Perintah ini hanya dapat digunakan oleh *Owner*!",
	"rowner":   "Perintah ini hanya dapat digunakan oleh *Real Owner*!",
	"legends":  "Perintah ini hanya dapat digunakan user *Legends*!",
}

// SendMessageType sends a standardized message with quick-action buttons.
// Buttons are best-effort: if the account rejects interactive payloads, the
// same message is delivered as plain text instead.
func (a *App) SendMessageType(c *commands.Context, kind string) error {
	if a == nil || c == nil {
		return fmt.Errorf("app/context tidak tersedia")
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	prefix := strings.TrimSpace(a.Prefix)
	if a.Registry != nil {
		if display := strings.TrimSpace(a.Registry.DisplayPrefix()); display != "" {
			prefix = display
		}
	}
	if prefix == "" {
		prefix = "."
	}
	headerOpen, headerClose := a.HeaderOpen, a.HeaderClose
	if headerOpen == "" {
		headerOpen = "──〔"
	}
	if headerClose == "" {
		headerClose = "〕── "
	}
	body, ok := PermissionMessages[kind]
	if !ok && kind == "daftar" {
		body = fmt.Sprintf("%s *UNREGISTERED* %s\nHalo! Kamu belum terdaftar.\n\nSilakan daftar dengan perintah:\n%sdaftar nama.umur\n\nContoh:\n%sdaftar Manusia.19", headerOpen, headerClose, prefix, prefix)
		ok = true
	}
	if !ok {
		return fmt.Errorf("jenis pesan tidak dikenal: %s", kind)
	}

	if c.Reply == nil {
		return fmt.Errorf("reply handler tidak tersedia")
	}
	return c.Reply(body)
}
