package plugins

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/types"
	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
)

const maxGroupTargets = 20

func registerGroup(a *core.App, r *commands.Registry) {
	if a == nil || r == nil || a.WA == nil {
		return
	}
	reg := func(name string, aliases []string, desc string, handler func(*commands.Context) error) {
		r.Register(commands.Command{Name: name, Aliases: aliases, Description: desc, GroupOnly: true, Handler: handler})
	}

	reg("group", []string{"groupmenu", "gmenu"}, "Menu tombol fitur grup", func(c *commands.Context) error {
		page := 0
		if len(c.Args) > 0 {
			if n, err := strconv.Atoi(c.Args[0]); err == nil && n >= 0 {
				page = n
			}
		}
		return sendGroupMenu(a, c, page)
	})
	reg("grouphelp", []string{"ghelp"}, "Menu bantuan grup", func(c *commands.Context) error { return sendGroupMenu(a, c, 0) })
	reg("groupinfo", []string{"ginfo"}, "Informasi grup", func(c *commands.Context) error {
		info, err := a.WA.GetGroupInfo(c.Context, c.Chat)
		if err != nil {
			return fmt.Errorf("ambil info grup: %w", err)
		}
		topic := strings.TrimSpace(info.Topic)
		if topic == "" {
			topic = "(kosong)"
		}
		return c.Reply(fmt.Sprintf("*INFO GRUP*\nNama: %s\nID: %s\nAnggota: %d\nDeskripsi: %s\nDibuat: %s\nPengumuman saja: %t\nGrup terkunci: %t\nPersetujuan anggota: %t", info.Name, c.Chat, len(info.Participants), topic, info.GroupCreated.Format("02-01-2006 15:04"), info.IsAnnounce, info.IsLocked, info.IsJoinApprovalRequired))
	})
	reg("groupmembers", []string{"members", "listmember"}, "Daftar anggota", func(c *commands.Context) error {
		info, err := a.WA.GetGroupInfo(c.Context, c.Chat)
		if err != nil {
			return err
		}
		sort.Slice(info.Participants, func(i, j int) bool { return info.Participants[i].JID.String() < info.Participants[j].JID.String() })
		var b strings.Builder
		b.WriteString("*ANGGOTA GRUP*\n\n")
		mentions := make([]string, 0, len(info.Participants))
		for i, p := range info.Participants {
			role := ""
			if isGroupSuperAdmin(p) {
				role = " OWNER"
			} else if isGroupAdmin(p) {
				role = " ADMIN"
			}
			fmt.Fprintf(&b, "%d. @%s%s\n", i+1, p.JID.User, role)
			mentions = append(mentions, p.JID.String())
		}
		fmt.Fprintf(&b, "\nTotal: %d", len(info.Participants))
		if c.ReplyMentions != nil {
			return c.ReplyMentions(b.String(), mentions)
		}
		return c.Reply(b.String())
	})
	reg("groupadmins", []string{"admins", "listadmin"}, "Daftar admin", func(c *commands.Context) error {
		info, err := a.WA.GetGroupInfo(c.Context, c.Chat)
		if err != nil {
			return err
		}
		var b strings.Builder
		mentions := []string{}
		n := 0
		for _, p := range info.Participants {
			if isGroupAdmin(p) {
				n++
				role := "Admin"
				if isGroupSuperAdmin(p) {
					role = "Owner grup"
				}
				fmt.Fprintf(&b, "%d. @%s — %s\n", n, p.JID.User, role)
				mentions = append(mentions, p.JID.String())
			}
		}
		if n == 0 {
			return c.Reply("Tidak ada admin.")
		}
		if c.ReplyMentions != nil {
			return c.ReplyMentions("*ADMIN GRUP*\n"+b.String(), mentions)
		}
		return c.Reply(b.String())
	})
	reg("groupcount", []string{"membercount"}, "Statistik anggota", func(c *commands.Context) error {
		info, err := a.WA.GetGroupInfo(c.Context, c.Chat)
		if err != nil {
			return err
		}
		admins := 0
		for _, p := range info.Participants {
			if isGroupAdmin(p) {
				admins++
			}
		}
		return c.Reply(fmt.Sprintf("*STATISTIK GRUP*\nTotal: %d\nAdmin: %d\nAnggota: %d", len(info.Participants), admins, len(info.Participants)-admins))
	})
	reg("groupid", []string{"gid"}, "ID grup", func(c *commands.Context) error { return c.Reply(c.Chat.String()) })
	reg("grouplink", []string{"invitelink"}, "Link undangan grup", func(c *commands.Context) error {
		if err := requireGroupAdmin(a, c); err != nil {
			return err
		}
		link, err := a.WA.GetGroupInviteLink(c.Context, c.Chat, false)
		if err != nil {
			return err
		}
		return c.Reply("Link grup:\n" + link)
	})
	reg("resetgrouplink", []string{"resetlink"}, "Reset link undangan", func(c *commands.Context) error {
		if err := requireGroupAdmin(a, c); err != nil {
			return err
		}
		link, err := a.WA.GetGroupInviteLink(c.Context, c.Chat, true)
		if err != nil {
			return err
		}
		return c.Reply("Link undangan baru:\n" + link)
	})
	reg("tagall", []string{"everyone", "mentionall"}, "Mention semua anggota", func(c *commands.Context) error {
		if err := requireSenderGroupAdmin(a, c); err != nil {
			return err
		}
		info, err := a.WA.GetGroupInfo(c.Context, c.Chat)
		if err != nil {
			return err
		}
		msg := strings.TrimSpace(c.RawArgs)
		if msg == "" {
			msg = "Pemberitahuan untuk seluruh anggota."
		}
		var b strings.Builder
		fmt.Fprintf(&b, "*PEMBERITAHUAN GRUP*\n%s\n\n", msg)
		mentions := []string{}
		for _, p := range info.Participants {
			fmt.Fprintf(&b, "@%s\n", p.JID.User)
			mentions = append(mentions, p.JID.String())
		}
		if c.ReplyMentions != nil {
			return c.ReplyMentions(b.String(), mentions)
		}
		return c.Reply(b.String())
	})

	// tag mentions a single target (the replied user, or a number given in args)
	// and guarantees the target is in the mentions list even when the message
	// body does not literally contain @user — "jika tidak termention maka jadi
	// termention".
	reg("tag", []string{"sttag", "totag"}, "Tag pengguna tertentu (auto-mention)", func(c *commands.Context) error {
		var targetJID types.JID
		msg := strings.TrimSpace(c.RawArgs)
		// Prefer the replied message's sender.
		if c.QuotedMessage != nil && !c.QuotedMessage.Info.Sender.IsEmpty() {
			targetJID = c.QuotedMessage.Info.Sender
			if msg == "" {
				msg = "Tagged."
			}
		} else if msg != "" {
			num := normalizeDigits(msg)
			if num == "" {
				return c.Reply("Balas pesan target atau berikan nomor: " + c.Prefix + "tag <nomor> [pesan]")
			}
			targetJID = types.NewJID(num, types.DefaultUserServer)
			if fields := strings.Fields(msg); len(fields) > 1 {
				msg = strings.TrimSpace(strings.TrimPrefix(msg, fields[0]))
			} else {
				msg = "Tagged."
			}
		} else {
			return c.Reply("Balas pesan target atau berikan nomor: " + c.Prefix + "tag <nomor> [pesan]")
		}
		body := fmt.Sprintf("*TAG*\n@%s\n%s", targetJID.User, msg)
		mentions := []string{targetJID.String()}
		if c.ReplyMentions != nil {
			return c.ReplyMentions(body, mentions)
		}
		return c.Reply(body)
	})

	participantAction := func(name string, aliases []string, desc string, action whatsmeow.ParticipantChange) {
		reg(name, aliases, desc, func(c *commands.Context) error {
			if err := requireGroupAdmin(a, c); err != nil {
				return err
			}
			targets, err := parseGroupTargets(c.RawArgs)
			if err != nil {
				return err
			}
			info, err := a.WA.GetGroupInfo(c.Context, c.Chat)
			if err != nil {
				return err
			}
			bot := a.WA.Store.GetJID().ToNonAD()
			for _, jid := range targets {
				if jid.ToNonAD() == bot {
					return fmt.Errorf("tidak dapat menjalankan %s pada akun bot", name)
				}
				if !info.OwnerJID.IsEmpty() && jid.ToNonAD() == info.OwnerJID.ToNonAD() {
					return fmt.Errorf("tidak dapat menjalankan %s pada pemilik grup", name)
				}
			}
			resp, err := a.WA.UpdateGroupParticipants(c.Context, c.Chat, targets, action)
			if err != nil {
				return fmt.Errorf("%s gagal: %w", name, err)
			}
			return c.Reply(formatParticipantResult(name, resp))
		})
	}
	participantAction("kick", []string{"remove", "banmember"}, "Keluarkan anggota", whatsmeow.ParticipantChangeRemove)
	participantAction("promote", []string{"angkatadmin"}, "Jadikan admin", whatsmeow.ParticipantChangePromote)
	participantAction("demote", []string{"turunkanadmin"}, "Turunkan admin", whatsmeow.ParticipantChangeDemote)
	participantAction("add", []string{"invite", "addmember"}, "Tambahkan anggota", whatsmeow.ParticipantChangeAdd)

	reg("setgroupname", []string{"setname", "gname"}, "Ubah nama grup", func(c *commands.Context) error {
		if err := requireGroupAdmin(a, c); err != nil {
			return err
		}
		v := strings.TrimSpace(c.RawArgs)
		if v == "" {
			return fmt.Errorf("format: .setgroupname Nama baru")
		}
		return a.WA.SetGroupName(c.Context, c.Chat, v)
	})
	reg("setgroupdesc", []string{"setdesc", "gdesc"}, "Ubah deskripsi grup", func(c *commands.Context) error {
		if err := requireGroupAdmin(a, c); err != nil {
			return err
		}
		v := strings.TrimSpace(c.RawArgs)
		if v == "" {
			return fmt.Errorf("format: .setgroupdesc Deskripsi")
		}
		return a.WA.SetGroupTopic(c.Context, c.Chat, "", "", v)
	})
	reg("groupannounce", []string{"announce"}, "Mode hanya admin yang dapat mengirim", func(c *commands.Context) error {
		if err := requireGroupAdmin(a, c); err != nil {
			return err
		}
		v, err := parseOnOff(c.RawArgs)
		if err != nil {
			return err
		}
		return a.WA.SetGroupAnnounce(c.Context, c.Chat, v)
	})
	reg("grouplock", []string{"grouplocked"}, "Kunci pengaturan grup", func(c *commands.Context) error {
		if err := requireGroupAdmin(a, c); err != nil {
			return err
		}
		v, err := parseOnOff(c.RawArgs)
		if err != nil {
			return err
		}
		return a.WA.SetGroupLocked(c.Context, c.Chat, v)
	})
	reg("joinapproval", []string{"approvalmode"}, "Aktifkan persetujuan permintaan bergabung", func(c *commands.Context) error {
		if err := requireGroupAdmin(a, c); err != nil {
			return err
		}
		v, err := parseOnOff(c.RawArgs)
		if err != nil {
			return err
		}
		return a.WA.SetGroupJoinApprovalMode(c.Context, c.Chat, v)
	})
	reg("addmode", []string{"memberaddmode"}, "Atur siapa yang boleh menambahkan anggota", func(c *commands.Context) error {
		if err := requireGroupAdmin(a, c); err != nil {
			return err
		}
		v := strings.ToLower(strings.TrimSpace(c.RawArgs))
		var mode types.GroupMemberAddMode
		switch v {
		case "admin", "admins":
			mode = types.GroupMemberAddModeAdmin
		case "all", "everyone", "member":
			mode = types.GroupMemberAddModeAllMember
		default:
			return fmt.Errorf("format: .addmode admin|all")
		}
		return a.WA.SetGroupMemberAddMode(c.Context, c.Chat, mode)
	})

	reg("grouprequests", []string{"joinrequests", "requests"}, "Lihat permintaan bergabung", func(c *commands.Context) error {
		if err := requireGroupAdmin(a, c); err != nil {
			return err
		}
		requests, err := a.WA.GetGroupRequestParticipants(c.Context, c.Chat)
		if err != nil {
			return err
		}
		if len(requests) == 0 {
			return c.Reply("Tidak ada permintaan bergabung.")
		}
		var b strings.Builder
		for i, p := range requests {
			fmt.Fprintf(&b, "%d. %s\n", i+1, p.JID)
		}
		b.WriteString("\nGunakan .groupapprove nomor atau .groupreject nomor")
		return c.Reply(b.String())
	})
	requestAction := func(name string, action whatsmeow.ParticipantRequestChange) {
		reg(name, nil, "Proses permintaan bergabung", func(c *commands.Context) error {
			if err := requireGroupAdmin(a, c); err != nil {
				return err
			}
			targets, err := parseGroupTargets(c.RawArgs)
			if err != nil {
				return err
			}
			if len(targets) > 20 {
				return fmt.Errorf("maksimal %d target", maxGroupTargets)
			}
			resp, err := a.WA.UpdateGroupRequestParticipants(c.Context, c.Chat, targets, action)
			if err != nil {
				return err
			}
			return c.Reply(formatParticipantResult(name, resp))
		})
	}
	requestAction("groupapprove", whatsmeow.ParticipantChangeApprove)
	requestAction("groupreject", whatsmeow.ParticipantChangeReject)
	reg("leavegroup", []string{"groupleave"}, "Bot keluar dari grup", func(c *commands.Context) error {
		if !c.IsOwner && !c.IsAdmin {
			return fmt.Errorf("hanya owner bot atau admin grup")
		}
		return a.WA.LeaveGroup(c.Context, c.Chat)
	})
}

func sendGroupMenu(a *core.App, c *commands.Context, page int) error {
	prefix := strings.TrimSpace(a.Prefix)
	if prefix == "" {
		prefix = "."
	}
	choices := []struct{ id, title, description string }{
		{prefix + "groupinfo", "Info Grup", "Nama, deskripsi, dan pengaturan"},
		{prefix + "groupmembers", "Daftar Anggota", "Lihat semua anggota grup"},
		{prefix + "groupadmins", "Daftar Admin", "Lihat admin dan pemilik grup"},
		{prefix + "groupcount", "Statistik", "Jumlah anggota dan admin"},
		{prefix + "tagall", "Tag Semua", "Mention seluruh anggota (admin)"},
		{prefix + "grouplink", "Link Grup", "Ambil link undangan (admin + bot admin)"},
		{prefix + "grouprequests", "Permintaan Join", "Lihat permintaan bergabung"},
		{prefix + "grouphelp", "Bantuan Grup", "Panduan command moderasi"},
	}
	if page < 0 {
		page = 0
	}
	if page >= len(choices) {
		page = len(choices) - 1
	}
	before, open, close := strings.TrimSpace(a.Before), a.HeaderOpen, a.HeaderClose
	if before == "" {
		before = ""
	}
	if open == "" {
		open = "──〔"
	}
	if close == "" {
		close = "〕── "
	}
	var body strings.Builder
	fmt.Fprintf(&body, "%s %s %s %s\n*GROUP CONTROL CENTER*\nPilih command yang ingin digunakan. Sebagian tindakan memerlukan hak admin.\n\n", before, open, a.Name, close)
	for i, choice := range choices {
		fmt.Fprintf(&body, "%d. %s — %s\n", i+1, choice.title, choice.description)
	}
	fmt.Fprintf(&body, "\nHalaman %d/%d", page+1, len(choices))
	buttons := make([]struct{ ID, Text string }, 0, 3)
	if page > 0 {
		buttons = append(buttons, struct{ ID, Text string }{ID: fmt.Sprintf("%sgroup %d", prefix, page-1), Text: "Sebelumnya"})
	}
	buttons = append(buttons, struct{ ID, Text string }{ID: choices[page].id, Text: choices[page].title})
	if page+1 < len(choices) {
		buttons = append(buttons, struct{ ID, Text string }{ID: fmt.Sprintf("%sgroup %d", prefix, page+1), Text: "Berikutnya"})
	}
	for _, button := range buttons {
		fmt.Fprintf(&body, "\n• %s ketik `%s`", button.Text, button.ID)
	}
	// Footer (watermark) is appended exactly once by c.Reply -> SendCommandReply,
	// so we do NOT append it to the body here. Appending it would duplicate the
	// watermark in the outgoing message.
	return c.Reply(body.String())
}

func requireSenderGroupAdmin(a *core.App, c *commands.Context) error {
	if a == nil || a.WA == nil {
		return fmt.Errorf("WhatsApp client tidak tersedia")
	}
	info, err := a.WA.GetGroupInfo(c.Context, c.Chat)
	if err != nil {
		return fmt.Errorf("gagal memeriksa admin grup: %w", err)
	}
	for _, p := range info.Participants {
		if sameGroupUserJID(c.Context, a, p.JID, c.Sender) || sameGroupUserJID(c.Context, a, p.PhoneNumber, c.Sender) || sameGroupUserJID(c.Context, a, p.LID, c.Sender) {
			if isGroupAdmin(p) {
				return nil
			}
		}
	}
	return fmt.Errorf("perintah ini hanya untuk admin grup")
}

func requireGroupAdmin(a *core.App, c *commands.Context) error {
	if a == nil || a.WA == nil {
		return fmt.Errorf("WhatsApp client tidak tersedia")
	}
	info, err := a.WA.GetGroupInfo(c.Context, c.Chat)
	if err != nil {
		return fmt.Errorf("gagal memeriksa admin grup: %w", err)
	}
	senderAdmin := false
	botAdmin := false
	botJID := a.WA.Store.GetJID()
	botLID := a.WA.Store.GetLID()
	for _, p := range info.Participants {
		if sameGroupUserJID(c.Context, a, p.JID, c.Sender) ||
			sameGroupUserJID(c.Context, a, p.PhoneNumber, c.Sender) ||
			sameGroupUserJID(c.Context, a, p.LID, c.Sender) {
			senderAdmin = senderAdmin || isGroupAdmin(p)
		}
		// Participant data can expose either the primary JID, phone-number JID,
		// or LID. Check all identities against both local device identities.
		if sameGroupUserJID(c.Context, a, p.JID, botJID) ||
			sameGroupUserJID(c.Context, a, p.PhoneNumber, botJID) ||
			sameGroupUserJID(c.Context, a, p.LID, botJID) ||
			sameGroupUserJID(c.Context, a, p.JID, botLID) ||
			sameGroupUserJID(c.Context, a, p.PhoneNumber, botLID) ||
			sameGroupUserJID(c.Context, a, p.LID, botLID) {
			botAdmin = isGroupAdmin(p)
		}
	}
	if !senderAdmin {
		return fmt.Errorf("perintah ini hanya untuk admin grup")
	}
	if !botAdmin {
		return fmt.Errorf("bot harus menjadi admin grup untuk menjalankan tindakan ini")
	}
	return nil
}

func sameGroupUserJID(ctx context.Context, a *core.App, left, right types.JID) bool {
	left = left.ToNonAD()
	right = right.ToNonAD()
	if left == right {
		return true
	}
	if a == nil || a.WA == nil || a.WA.Store == nil {
		return false
	}

	leftPN, rightPN := left, right
	if left.Server == types.HiddenUserServer {
		if pn, err := a.WA.Store.LIDs.GetPNForLID(ctx, left); err == nil && !pn.IsEmpty() {
			leftPN = pn.ToNonAD()
		}
	}
	if right.Server == types.HiddenUserServer {
		if pn, err := a.WA.Store.LIDs.GetPNForLID(ctx, right); err == nil && !pn.IsEmpty() {
			rightPN = pn.ToNonAD()
		}
	}
	if leftPN == rightPN {
		return true
	}

	// Also compare LIDs when either side is represented by a phone number.
	leftLID, rightLID := left, right
	if left.Server == types.DefaultUserServer || left.Server == types.LegacyUserServer {
		if lid, err := a.WA.Store.LIDs.GetLIDForPN(ctx, left); err == nil && !lid.IsEmpty() {
			leftLID = lid.ToNonAD()
		}
	}
	if right.Server == types.DefaultUserServer || right.Server == types.LegacyUserServer {
		if lid, err := a.WA.Store.LIDs.GetLIDForPN(ctx, right); err == nil && !lid.IsEmpty() {
			rightLID = lid.ToNonAD()
		}
	}
	return leftLID == rightLID
}

func parseGroupTargets(raw string) ([]types.JID, error) {
	fields := strings.Fields(strings.ReplaceAll(strings.ReplaceAll(raw, ",", " "), "\n", " "))
	if len(fields) == 0 {
		return nil, fmt.Errorf("masukkan nomor/JID target")
	}
	if len(fields) > maxGroupTargets {
		return nil, fmt.Errorf("maksimal %d target per perintah", maxGroupTargets)
	}
	out := make([]types.JID, 0, len(fields))
	seen := map[string]bool{}
	for _, field := range fields {
		field = strings.TrimPrefix(field, "@")
		var jid types.JID
		var err error
		if strings.Contains(field, "@") {
			jid, err = types.ParseJID(field)
		} else {
			digits := strings.Map(func(r rune) rune {
				if r >= '0' && r <= '9' {
					return r
				}
				return -1
			}, field)
			if digits == "" {
				return nil, fmt.Errorf("nomor tidak valid: %s", field)
			}
			jid = types.JID{User: digits, Server: types.DefaultUserServer}
		}
		if err != nil {
			return nil, fmt.Errorf("JID tidak valid %q: %w", field, err)
		}
		key := jid.ToNonAD().String()
		if !seen[key] {
			seen[key] = true
			out = append(out, jid)
		}
	}
	return out, nil
}

func parseOnOff(raw string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "on", "yes", "true", "1", "aktif":
		return true, nil
	case "off", "no", "false", "0", "nonaktif":
		return false, nil
	default:
		return false, fmt.Errorf("gunakan on atau off")
	}
}
func formatParticipantResult(action string, results any) string {
	var b strings.Builder
	fmt.Fprintf(&b, "*HASIL %s*\n", strings.ToUpper(action))
	v := reflect.ValueOf(results)
	if v.Kind() == reflect.Slice {
		for i := 0; i < v.Len(); i++ {
			item := v.Index(i)
			if item.Kind() == reflect.Pointer && !item.IsNil() {
				item = item.Elem()
			}
			if item.Kind() != reflect.Struct {
				fmt.Fprintf(&b, "• %v\n", item.Interface())
				continue
			}
			jid, status := "target", "OK"
			if f := item.FieldByName("JID"); f.IsValid() && f.CanInterface() {
				jid = fmt.Sprint(f.Interface())
			}
			if f := item.FieldByName("Error"); f.IsValid() && f.CanInterface() && !f.IsZero() {
				status = fmt.Sprint(f.Interface())
			}
			fmt.Fprintf(&b, "• %s — %s\n", jid, status)
		}
	} else {
		fmt.Fprintf(&b, "%v", results)
	}
	return b.String()
}
func isGroupAdmin(p any) bool {
	return participantBoolField(p, "IsAdmin") || participantBoolField(p, "IsSuperAdmin")
}
func isGroupSuperAdmin(p any) bool { return participantBoolField(p, "IsSuperAdmin") }
func participantBoolField(p any, field string) bool {
	v := reflect.ValueOf(p)
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return false
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return false
	}
	f := v.FieldByName(field)
	return f.IsValid() && f.Kind() == reflect.Bool && f.Bool()
}
func isValidGroupJID(jid types.JID) bool { return jid.Server == types.GroupServer }
