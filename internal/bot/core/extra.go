package core

import (
	"context"
	"fmt"
	"strings"

	"mountstore/internal/bot/lib"

	whatsmeow "github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/types"
)

// GeneratePairingCode requests a real WhatsApp companion pairing code for the
// given phone (international format, no leading 0). The returned code links the
// sub-bot operator's device. Requires an active primary session.
func (a *App) GeneratePairingCode(ctx context.Context, phone string) (string, error) {
	if a == nil || a.WA == nil || !a.WA.IsConnected() {
		return "", fmt.Errorf("WhatsApp belum terhubung")
	}
	phone = digitsOnly(phone)
	if phone == "" {
		return "", fmt.Errorf("nomor tidak valid")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return a.WA.PairPhone(ctx, phone, true, whatsmeow.PairClientChrome, a.Name+" SubBot")
}

// SendBypass scrapes targetURL by rotating realistic browser user-agents and
// headers until one gets through (HTTP 200). It returns the response body, the
// final status code, the final URL and the UA that succeeded. Use this for
// downloader/scraper features whose target blocks the default bot UA.
func (a *App) SendBypass(ctx context.Context, targetURL string) (*lib.BypassResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	res, err := lib.BypassFetch(ctx, targetURL)
	if err != nil {
		a.logf("BYPASS", "fetch failed url=%s: %v", targetURL, err)
		return nil, err
	}
	a.logf("BYPASS", "fetched url=%s status=%d ua=%s attempts=%d", targetURL, res.Status, res.UA, res.Attempts)
	return res, nil
}

// GetProfilePictureURL fetches the full profile picture URL of a target JID
// (user or group) via GetProfilePictureInfo. Returns "" when the target has no
// picture set or hides it.
func (a *App) GetProfilePictureURL(ctx context.Context, jid types.JID) (string, error) {
	if a == nil || a.WA == nil || !a.WA.IsConnected() {
		return "", fmt.Errorf("WhatsApp belum terhubung")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	info, err := a.WA.GetProfilePictureInfo(ctx, jid, nil)
	if err != nil {
		a.logf("PROFILE", "get picture url failed jid=%s: %v", jid, err)
		return "", err
	}
	if info == nil {
		return "", nil
	}
	return info.URL, nil
}

// IsGroup reports whether chat is a group JID.
func (a *App) IsGroup(chat types.JID) bool {
	return chat.Server == types.GroupServer
}

// IsPrivate reports whether chat is a 1:1 user chat (not group/status/newsletter).
func (a *App) IsPrivate(chat types.JID) bool {
	if chat.User == "status" && chat.Server == "broadcast" {
		return false
	}
	if strings.Contains(strings.ToLower(chat.Server), "newsletter") {
		return false
	}
	return chat.Server == types.DefaultUserServer
}

// IsBotAdmin reports whether the bot itself is an admin/super-admin of the
// given group. It performs a GetGroupInfo network round-trip.
func (a *App) IsBotAdmin(ctx context.Context, group types.JID) bool {
	if a == nil || a.WA == nil || !a.WA.IsConnected() {
		return false
	}
	if a.WA.Store == nil {
		return false
	}
	bot := a.WA.Store.ID
	if bot == nil {
		return false
	}
	if ctx == nil {
		ctx = context.Background()
	}
	info, err := a.WA.GetGroupInfo(ctx, group)
	if err != nil || info == nil {
		return false
	}
	for _, p := range info.Participants {
		if !p.IsAdmin && !p.IsSuperAdmin {
			continue
		}
		if p.JID.User == bot.User {
			return true
		}
		if !p.PhoneNumber.IsEmpty() && p.PhoneNumber.User == bot.User {
			return true
		}
	}
	return false
}

// trackChat records every group/private chat the bot interacts with so the
// broadcast-to-all feature can reach them. Groups go into bot_groups; private
// chats into bot_users. Fire-and-forget; errors are only logged.
func (a *App) trackChat(chat types.JID) {
	if a == nil || a.DB == nil {
		return
	}
	if chat.User == "" {
		return
	}
	if chat.Server == types.GroupServer {
		_, _ = a.DB.Exec(`INSERT INTO bot_groups(jid,name,last_seen) VALUES(?,?,CURRENT_TIMESTAMP) ON CONFLICT(jid) DO UPDATE SET last_seen=CURRENT_TIMESTAMP`, chat.String(), "")
	} else if chat.Server == types.DefaultUserServer {
		_, _ = a.DB.Exec(`INSERT INTO bot_users(jid,last_seen) VALUES(?,CURRENT_TIMESTAMP) ON CONFLICT(jid) DO UPDATE SET last_seen=CURRENT_TIMESTAMP`, chat.String())
	}
}

// BroadcastGroupJIDs returns every group JID the bot has seen (bot_groups).
func (a *App) BroadcastGroupJIDs() []string {
	return a.collectJIDs(`SELECT jid FROM bot_groups`)
}

// BroadcastUserJIDs returns every private-chat user JID the bot has seen
// (bot_users), plus every JID known from profiles and user_roles, de-duplicated.
func (a *App) BroadcastUserJIDs() []string {
	out := a.collectJIDs(`SELECT jid FROM bot_users`)
	for _, q := range []string{`SELECT jid FROM profiles`, `SELECT DISTINCT jid FROM user_roles`} {
		out = append(out, a.collectJIDs(q)...)
	}
	return dedupStrings(out)
}

func (a *App) collectJIDs(query string) []string {
	if a == nil || a.DB == nil {
		return nil
	}
	rows, err := a.DB.Query(query)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var j string
		if err := rows.Scan(&j); err == nil {
			j = strings.TrimSpace(j)
			if j != "" {
				out = append(out, j)
			}
		}
	}
	return out
}

func dedupStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := in[:0]
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
