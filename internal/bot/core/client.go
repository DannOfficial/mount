package core

import (
	"context"
	crand "crypto/rand"
	"database/sql"
	"fmt"
	"github.com/mdp/qrterminal/v3"
	"github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/store"
	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
	waLog "github.com/polymorfa/hypermeow/util/log"
	"github.com/purpshell/meowcaller"
	"google.golang.org/protobuf/proto"
	"math/big"
	"mountstore/internal/bot/commands"
	"os"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

type App struct {
	Name, Prefix, Currency  string
	Footer, Timezone        string
	Before                  string
	HeaderOpen, HeaderClose string
	AutoReconnect           bool
	AutoRead                bool
	SelfMode                bool
	FooterEnabled           bool
	WA                      *whatsmeow.Client
	Calls                   *meowcaller.Client
	DB                      *sql.DB
	Registry                *commands.Registry
	Owners, Admins          map[string]bool
	ownersMu                sync.RWMutex
	settingsMu              sync.RWMutex
	Started                 time.Time
	logger                  waLog.Logger
	debug                   atomic.Bool
	inMessages              atomic.Uint64
	commandsRun             atomic.Uint64
	buttonsRun              atomic.Uint64
	commandErrs             atomic.Uint64
	eventsSeen              atomic.Uint64
	eventsRegistered        atomic.Bool
	recentMu                sync.RWMutex
	recentMessages          map[string]string
	logsMu                  sync.RWMutex
	logs                    []RuntimeLog
	recentOrder             []string
	pairing                 atomic.Pointer[PairingInfo]
	OnInteractiveResponse   func(InteractiveResponse)
	OnRawMessage            func(chat types.JID, sender, message string) bool
	OnMediaMessage          func(*events.Message) bool
	ReloadPlugins           func() error
	SetPluginEnabled        func(string, bool) error
	PluginStates            func() map[string]bool
}
type PairingInfo struct {
	Code      string
	Kind      string
	ExpiresAt time.Time
}

func (a *App) LastPairing() *PairingInfo {
	if a == nil {
		return nil
	}
	return a.pairing.Load()
}
func New(name, prefix string,
	device *store.Device, logger waLog.Logger, db *sql.DB, r *commands.Registry, owners, admins []string, currency string) *App {
	own, adm := make(map[string]bool), make(map[string]bool)
	for _, n := range owners {
		if n = normalizeNumber(n); n != "" {
			own[n] = true
		}
	}
	for _, n := range admins {
		if n = normalizeNumber(n); n != "" {
			adm[n] = true
		}
	}
	if strings.TrimSpace(prefix) == "" {
		prefix = "."
	}
	if r != nil && strings.TrimSpace(r.Prefix) != "" {
		prefix = r.Prefix
	}
	waClient := whatsmeow.NewClient(device, logger)
	app := &App{
		Name: name, Prefix: prefix, Currency: currency,
		Timezone: "Asia/Jakarta", HeaderOpen: "✦ ──〔", HeaderClose: "〕── ✦",
		FooterEnabled: true,
		WA:            waClient, DB: db, Registry: r,
		Owners: own, Admins: adm, Started: time.Now(), logger: logger,
		recentMessages: make(map[string]string),
		recentOrder:    make([]string, 0, 1000),
	}
	if r != nil {
		app.Prefix = r.DisplayPrefix()
	}
	return app
}
func (a *App) SetAutoRead(enabled bool) error {
	if a == nil {
		return fmt.Errorf("app nil")
	}
	a.settingsMu.Lock()
	a.AutoRead = enabled
	a.settingsMu.Unlock()
	if a.DB != nil {
		_, err := a.DB.Exec(`INSERT INTO app_settings(key,value,updated_at) VALUES('autoread',?,CURRENT_TIMESTAMP) ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_at=CURRENT_TIMESTAMP`, fmt.Sprint(enabled))
		if err != nil {
			return err
		}
	}
	a.logf("SETTINGS", "autoread=%t", enabled)
	return nil
}
func (a *App) LoadSettings() error {
	if a == nil || a.DB == nil {
		return nil
	}
	var value string
	err := a.DB.QueryRow(`SELECT value FROM app_settings WHERE key='autoread'`).Scan(&value)
	if err == nil {
		a.settingsMu.Lock()
		a.AutoRead = strings.EqualFold(strings.TrimSpace(value), "true") || strings.TrimSpace(value) == "1" || strings.EqualFold(strings.TrimSpace(value), "on")
		a.settingsMu.Unlock()
	} else if err != sql.ErrNoRows {
		return err
	}
	var selfValue string
	if err := a.DB.QueryRow(`SELECT value FROM app_settings WHERE key='self_mode'`).Scan(&selfValue); err == nil {
		a.settingsMu.Lock()
		a.SelfMode = strings.EqualFold(strings.TrimSpace(selfValue), "true") || strings.TrimSpace(selfValue) == "1"
		a.settingsMu.Unlock()
	} else if err != sql.ErrNoRows {
		return err
	}
	loadString := func(key string) string {
		var v string
		_ = a.DB.QueryRow(`SELECT value FROM bot_config WHERE key=?`, key).Scan(&v)
		return strings.TrimSpace(v)
	}
	if v := loadString("header_open"); v != "" {
		a.HeaderOpen = v
	}
	if v := loadString("header_close"); v != "" {
		a.HeaderClose = v
	}
	if v := loadString("footer"); v != "" {
		a.Footer = v
	}
	if v := loadString("bot_name"); v != "" {
		a.Name = v
	}
	a.settingsMu.Lock()
	switch strings.ToLower(strings.TrimSpace(loadString("footer_enabled"))) {
	case "", "1", "true", "on", "yes":
		a.FooterEnabled = true
	default:
		a.FooterEnabled = false
	}
	a.settingsMu.Unlock()
	return nil
}
func (a *App) SetSelfMode(enabled bool) error {
	if a == nil {
		return fmt.Errorf("app nil")
	}
	a.settingsMu.Lock()
	a.SelfMode = enabled
	a.settingsMu.Unlock()
	if a.DB != nil {
		_, err := a.DB.Exec(`INSERT INTO app_settings(key,value,updated_at) VALUES('self_mode',?,CURRENT_TIMESTAMP) ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_at=CURRENT_TIMESTAMP`, fmt.Sprint(enabled))
		if err != nil {
			return err
		}
	}
	a.logf("SETTINGS", "self_mode=%t", enabled)
	return nil
}
func (a *App) SelfModeEnabled() bool {
	if a == nil {
		return false
	}
	a.settingsMu.RLock()
	defer a.settingsMu.RUnlock()
	return a.SelfMode
}
func (a *App) AutoReadEnabled() bool {
	if a == nil {
		return false
	}
	a.settingsMu.RLock()
	defer a.settingsMu.RUnlock()
	return a.AutoRead
}
func (a *App) IsOwner(number string) bool {
	if a == nil {
		return false
	}
	number = normalizeNumber(number)
	a.ownersMu.RLock()
	defer a.ownersMu.RUnlock()
	return a.Owners[number]
}
func (a *App) IsAdmin(number string) bool {
	if a == nil {
		return false
	}
	number = normalizeNumber(number)
	a.ownersMu.RLock()
	defer a.ownersMu.RUnlock()
	return a.Owners[number] || a.Admins[number]
}
func (a *App) OwnerNumbers() []string {
	if a == nil {
		return nil
	}
	a.ownersMu.RLock()
	defer a.ownersMu.RUnlock()
	out := make([]string, 0, len(a.Owners))
	for n := range a.Owners {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
func (a *App) SetOwnerNumbers(numbers []string) error {
	if a == nil {
		return fmt.Errorf("app tidak tersedia")
	}
	next := make(map[string]bool)
	for _, n := range numbers {
		n = normalizeNumber(n)
		if len(n) >= 8 && len(n) <= 15 {
			next[n] = true
		}
	}
	if len(next) == 0 {
		return fmt.Errorf("minimal satu nomor owner yang valid harus tersisa")
	}
	encoded := make([]string, 0, len(next))
	for n := range next {
		encoded = append(encoded, n)
	}
	sort.Strings(encoded)
	if a.DB != nil {
		if _, err := a.DB.Exec(`INSERT INTO app_settings(key,value,updated_at) VALUES('owner_numbers',?,CURRENT_TIMESTAMP) ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_at=CURRENT_TIMESTAMP`, strings.Join(encoded, ",")); err != nil {
			return err
		}
	}
	a.ownersMu.Lock()
	a.Owners = next
	a.ownersMu.Unlock()
	return nil
}
func (a *App) LoadPersistedOwners() error {
	if a == nil || a.DB == nil {
		return nil
	}
	var raw string
	err := a.DB.QueryRow(`SELECT value FROM app_settings WHERE key='owner_numbers'`).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	parts := strings.Split(raw, ",")
	next := make(map[string]bool)
	for _, n := range parts {
		if n = normalizeNumber(n); len(n) >= 8 && len(n) <= 15 {
			next[n] = true
		}
	}
	if len(next) > 0 {
		a.ownersMu.Lock()
		a.Owners = next
		a.ownersMu.Unlock()
	}
	return nil
}
func (a *App) Now() time.Time {
	zone := "Asia/Jakarta"
	if a != nil && strings.TrimSpace(a.Timezone) != "" {
		zone = a.Timezone
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		loc = time.Local
	}
	return time.Now().In(loc)
}
func normalizeNumber(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
func (a *App) CanonicalSender(ev *events.Message) types.JID {
	if ev == nil {
		return types.JID{}
	}
	primary := ev.Info.Sender
	alt := ev.Info.SenderAlt
	if isLIDJID(primary) && !alt.IsEmpty() && isPhoneJID(alt) {
		return alt
	}
	if primary.IsEmpty() && !alt.IsEmpty() {
		return alt
	}
	return primary
}
func (a *App) CanonicalSenderUser(ev *events.Message) string {
	jid := a.CanonicalSender(ev)
	if jid.User != "" {
		return normalizeNumber(jid.User)
	}
	return normalizeNumber(ev.Info.Sender.User)
}
func isLIDJID(j types.JID) bool {
	return strings.Contains(strings.ToLower(j.Server), "lid")
}
func isPhoneJID(j types.JID) bool {
	s := strings.ToLower(j.Server)
	return s == "s.whatsapp.net" || strings.HasSuffix(s, ".s.whatsapp.net")
}

type RuntimeLog struct {
	Time     time.Time
	Category string
	Message  string
}

func (a *App) logf(level, format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	line := fmt.Sprintf("[LOGS] [%s] %s", level, message)
	fmt.Println(line)
	if a == nil {
		return
	}
	a.logsMu.Lock()
	a.logs = append(a.logs, RuntimeLog{Time: time.Now(), Category: level, Message: message})
	if len(a.logs) > 2000 {
		a.logs = append([]RuntimeLog(nil), a.logs[len(a.logs)-2000:]...)
	}
	a.logsMu.Unlock()
}
func (a *App) Logf(level, format string, args ...any) {
	a.logf(level, format, args...)
}
func (a *App) RuntimeLogs(limit int) []RuntimeLog {
	if a == nil {
		return nil
	}
	a.logsMu.RLock()
	defer a.logsMu.RUnlock()
	if limit <= 0 || limit > len(a.logs) {
		limit = len(a.logs)
	}
	out := make([]RuntimeLog, limit)
	copy(out, a.logs[len(a.logs)-limit:])
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}
func (a *App) SetDebug(enabled bool) {
	if a == nil {
		return
	}
	a.debug.Store(enabled)
	a.logf("DEBUG", "debug logging enabled=%t", enabled)
}
func (a *App) DebugEnabled() bool { return a != nil && a.debug.Load() }
func (a *App) LogPluginEvent(action, name string, err error) {
	if err != nil {
		a.logf("PLUGIN", "%s %s failed: %v", action, name, err)
		return
	}
	a.logf("PLUGIN", "%s %s ok", action, name)
}
func (a *App) RegisterEvents() {
	if a == nil || a.WA == nil {
		a.logf("ERROR", "cannot register events: WhatsApp client is nil")
		return
	}
	if !a.eventsRegistered.CompareAndSwap(false, true) {
		a.logf("EVENT", "WhatsApp event handler already registered")
		return
	}
	a.WA.AddEventHandler(a.onEvent)
	a.logf("EVENT", "WhatsApp event handler registered")
}
func (a *App) onEvent(evt interface{}) {
	if a == nil {
		return
	}
	a.eventsSeen.Add(1)
	switch v := evt.(type) {
	case *events.Connected:
		a.logf("CONNECTION", "connected")
	case *events.Disconnected:
		a.logf("CONNECTION", "disconnected")
	case *events.LoggedOut:
		a.logf("CONNECTION", "logged out; session must be linked again")
	case *events.NewsletterJoin:
		a.logf("NEWSLETTER", "joined channel jid=%s metadata=%v", v.ID, v.ThreadMeta.Name)
	case *events.NewsletterLeave:
		a.logf("NEWSLETTER", "left channel jid=%s role=%s", v.ID, v.Role)
	case *events.NewsletterMuteChange:
		a.logf("NEWSLETTER", "mute state changed channel=%s state=%s", v.ID, v.Mute)
	case *events.NewsletterLiveUpdate:
		a.logf("NEWSLETTER", "live update channel=%s messages=%d", v.JID, len(v.Messages))
		for _, item := range v.Messages {
			if item == nil {
				continue
			}
			a.logf("NEWSLETTER", "message channel=%s id=%s serverID=%d type=%s views=%d reactions=%v", v.JID, item.MessageID, item.MessageServerID, item.Type, item.ViewsCount, item.ReactionCounts)
			if item.MessageServerID != 0 && item.MessageID != "" {
				ch, sid, mid := v.JID, item.MessageServerID, item.MessageID
				go func() {
					if err := a.SendNewsletterReaction(a.waCtx(), ch, sid, "", mid); err != nil {
						a.logf("NEWSLETTER", "reaction failed channel=%s serverID=%d: %v", ch, sid, err)
					} else {
						a.logf("NEWSLETTER", "reacted channel=%s serverID=%d emoji=", ch, sid)
					}
				}()
			}
		}
	case *events.GroupInfo:
		a.handleGroupInfo(v)
	case *events.Message:
		if v == nil || v.Message == nil {
			return
		}
		a.logf("MESSAGE", "received chat=%s sender=%s fromMe=%t status=%t id=%s", v.Info.Chat, v.Info.Sender, v.Info.IsFromMe, v.Info.Chat.User == "status" && v.Info.Chat.Server == "broadcast", v.Info.ID)
		isStatusMsg := v.Info.Chat.User == "status" && v.Info.Chat.Server == "broadcast"
		isNewsletterMsg := strings.Contains(strings.ToLower(v.Info.Chat.Server), "newsletter")
		if !v.Info.IsFromMe && a.WA != nil && a.WA.IsConnected() && !isNewsletterMsg && (isStatusMsg || a.AutoReadEnabled()) {
			id, ts, chat, sender := v.Info.ID, v.Info.Timestamp, v.Info.Chat, v.Info.Sender
			statusMark := isStatusMsg
			go func() {
				if err := a.WA.MarkRead(a.waCtx(), []types.MessageID{id}, ts, chat, sender); err != nil {
					a.logf("AUTOREAD", "mark read failed chat=%s id=%s: %v", chat, id, err)
				} else if statusMark {
					a.logf("STATUS", "marked read sender=%s id=%s", sender, id)
				}
			}()
		}
		if a.handleRevoke(v) {
			return
		}
		a.cacheRecentMessage(v)
		if !v.Info.IsFromMe && v.Info.Chat.User == "status" && v.Info.Chat.Server == "broadcast" {
			emoji := randomStatusEmoji()
			go func(ev *events.Message, em string) {
				if err := a.reactEvent(a.waCtx(), ev, em); err != nil {
					a.logf("STATUS", "random status reaction failed id=%s: %v", ev.Info.ID, err)
				} else {
					a.logf("STATUS", "reacted to status sender=%s id=%s emoji=%s", ev.Info.Sender, ev.Info.ID, em)
				}
			}(v, emoji)
		}
		if a.DebugEnabled() {
			a.logf("INCOMING", "chat=%s sender=%s fromMe=%t group=%t id=%s",
				v.Info.Chat, v.Info.Sender, v.Info.IsFromMe, v.Info.IsGroup, v.Info.ID)
			a.logf("INCOMING", "protobuf type=%T", v.Message)
		}
		if v.Message.GetPollUpdateMessage() != nil {
			go a.handlePollVote(v)
		}
		if v.Message.GetPollCreationMessage() != nil ||
			v.Message.GetPollCreationMessageV2() != nil ||
			v.Message.GetPollCreationMessageV3() != nil ||
			v.Message.GetPollCreationMessageV5() != nil ||
			v.Message.GetPollCreationMessageV6() != nil {
			a.trackPollCreation(v)
		}
		if v.Message.GetEncReactionMessage() != nil {
			go func(ev *events.Message) {
				reaction, err := a.WA.DecryptReaction(a.waCtx(), ev)
				if err != nil {
					a.logf("REACTION", "encrypted reaction decrypt failed id=%s: %v", ev.Info.ID, err)
				} else {
					a.logf("REACTION", "reaction received chat=%s sender=%s emoji=%s", ev.Info.Chat, ev.Info.Sender, reaction.GetText())
				}
			}(v)
		}
		if v.NewsletterMeta != nil {
			a.logf("NEWSLETTER", "newsletter message edit/update chat=%s id=%s editAt=%s", v.Info.Chat, v.Info.ID, v.NewsletterMeta.EditTS.Format(time.RFC3339))
		}
		a.onInteractiveEvent(v)
		a.onMessage(v)
	case *events.UndecryptableMessage:
		a.handleUndecryptable(v)
	case *events.Receipt:
		a.handleReceipt(v)
	default:
		a.handleAuxiliaryEvent(evt)
		a.logf("EVENT", "received event type=%T", evt)
	}
}
func (a *App) handleReceipt(v *events.Receipt) {
	if a == nil || v == nil {
		return
	}
	isStatus := v.Chat.User == "status" && v.Chat.Server == "broadcast"
	reader := v.MessageSender
	if reader.IsEmpty() {
		reader = v.Sender
	}
	switch v.Type {
	case events.ReceiptTypeRead, events.ReceiptTypeReadSelf:
		if isStatus {
			a.logf("STATUS", "status read by %s ids=%d", reader, len(v.MessageIDs))
		} else {
			a.logf("RECEIPT", "read chat=%s reader=%s ids=%d", v.Chat, reader, len(v.MessageIDs))
		}
	case events.ReceiptTypePlayed:
		if isStatus {
			a.logf("STATUS", "status played by %s ids=%d", reader, len(v.MessageIDs))
		} else {
			a.logf("RECEIPT", "played chat=%s reader=%s ids=%d", v.Chat, reader, len(v.MessageIDs))
		}
	case events.ReceiptTypeDelivered:
		a.logf("RECEIPT", "delivered chat=%s ids=%d", v.Chat, len(v.MessageIDs))
	default:
		a.logf("RECEIPT", "type=%s chat=%s ids=%d", v.Type, v.Chat, len(v.MessageIDs))
	}
}
func randomStatusEmoji() string {
	emojis := []string{"", "", "", "", "", "", "", "", "", ""}
	n, err := crand.Int(crand.Reader, big.NewInt(int64(len(emojis))))
	if err != nil {
		return emojis[0]
	}
	return emojis[n.Int64()]
}
func (a *App) cacheRecentMessage(v *events.Message) {
	if a == nil || v == nil || v.Message == nil || v.Info.ID == "" {
		return
	}
	text := extractMessageText(v.Message)
	if text == "" {
		return
	}
	if len(text) > 4096 {
		text = text[:4096] + "…"
	}
	key := v.Info.Chat.String() + "|" + string(v.Info.ID)
	a.recentMu.Lock()
	defer a.recentMu.Unlock()
	if a.recentMessages == nil {
		a.recentMessages = make(map[string]string)
	}
	if _, exists := a.recentMessages[key]; !exists {
		a.recentOrder = append(a.recentOrder, key)
	}
	a.recentMessages[key] = text
	const maxRecentMessages = 1000
	for len(a.recentOrder) > maxRecentMessages {
		oldest := a.recentOrder[0]
		a.recentOrder = a.recentOrder[1:]
		delete(a.recentMessages, oldest)
	}
}
func (a *App) handleRevoke(v *events.Message) bool {
	if a == nil || v == nil || v.Message == nil {
		return false
	}
	pm := reflectField(reflect.ValueOf(v.Message), "ProtocolMessage")
	if !pm.IsValid() {
		return false
	}
	typ := strings.ToUpper(fmt.Sprint(valueOf(reflectField(pm, "Type"))))
	if !strings.Contains(typ, "REVOKE") {
		return false
	}
	sender := normalizeNumber(v.Info.Sender.User)
	chat := ChatPrivate
	if v.Info.IsGroup {
		chat = ChatGroup
	}
	role := ScopeAll
	if a.IsOwner(sender) {
		role = ScopeOwner
	} else if a.IsAdmin(sender) {
		role = ScopeAdmin
	}
	if !a.AntideleteEnabled(role, chat) {
		a.logf("EVENT", "antidelete disabled for scope %s/%s; ignoring revoke id=%s", role, chat, v.Info.ID)
		return false
	}
	key := reflectField(pm, "Key")
	id := strings.TrimSpace(fmt.Sprint(valueOf(reflectField(key, "ID"))))
	if id == "" || id == "<nil>" {
		return false
	}
	cacheKey := v.Info.Chat.String() + "|" + id
	a.recentMu.RLock()
	original := a.recentMessages[cacheKey]
	a.recentMu.RUnlock()
	if original == "" {
		return false
	}
	_ = a.SendCommandReply(context.Background(), v.Info.Chat, "*ANTI-DELETE*\nPesan yang dihapus:\n"+original)
	a.logf("EVENT", "anti-delete restored text chat=%s message=%s", v.Info.Chat, id)
	return true
}
func (a *App) handleGroupInfo(v *events.GroupInfo) {
	if a == nil || v == nil {
		return
	}
	jid := v.JID
	if v.Name != nil {
		a.logf("GROUP", "name changed group=%s value=%v", jid, v.Name)
	}
	if v.Topic != nil {
		a.logf("GROUP", "description changed group=%s", jid)
	}
	announce := func(label string, users []types.JID) {
		if len(users) == 0 {
			return
		}
		mentions := make([]string, 0, len(users))
		names := make([]string, 0, len(users))
		for _, user := range users {
			mentions = append(mentions, user.String())
			names = append(names, "@"+user.User)
		}
		message := label + strings.Join(names, ", ")
		if err := a.SendCommandReplyMentions(context.Background(), jid, message, mentions); err != nil {
			a.logf("GROUP", "announcement failed group=%s: %v", jid, err)
		}
	}
	announce("*WELCOME*\nSelamat datang ", v.Join)
	announce("", v.Leave)
	announce("Dipromosikan menjadi admin: ", v.Promote)
	announce("ℹTidak lagi menjadi admin: ", v.Demote)
	if v.Delete != nil {
		a.logf("GROUP", "group deleted group=%s", jid)
	}
	if v.NewInviteLink != nil {
		a.logf("GROUP", "invite link changed group=%s", jid)
	}
}
func (a *App) handleAuxiliaryEvent(evt interface{}) {
	if a == nil || evt == nil {
		return
	}
	name := strings.ToLower(reflect.TypeOf(evt).String())
	if !strings.Contains(name, "groupinfo") && !strings.Contains(name, "participant") {
		return
	}
	v := reflect.ValueOf(evt)
	chatValue := reflectField(v, "JID")
	chat, err := types.ParseJID(strings.TrimSpace(fmt.Sprint(valueOf(chatValue))))
	if err != nil || chat.Server != types.GroupServer {
		return
	}
	change := strings.ToLower(fmt.Sprint(valueOf(reflectField(v, "Type"))))
	participants := reflectField(v, "Participants")
	if participants.IsValid() && participants.Kind() == reflect.Slice {
		mentions := make([]string, 0, participants.Len())
		var names []string
		for i := 0; i < participants.Len(); i++ {
			jid := strings.TrimSpace(fmt.Sprint(valueOf(participants.Index(i))))
			if jid == "" || jid == "<nil>" {
				continue
			}
			mentions = append(mentions, jid)
			if parsed, e := types.ParseJID(jid); e == nil {
				names = append(names, "@"+parsed.User)
			}
		}
		if len(mentions) == 0 {
			return
		}
		switch {
		case strings.Contains(change, "add") || strings.Contains(change, "join"):
			_ = a.SendCommandReplyMentions(context.Background(), chat, "*WELCOME!*\nSelamat datang "+strings.Join(names, ", ")+"!\nSilakan baca deskripsi grup dan jaga kenyamanan bersama.", mentions)
		case strings.Contains(change, "remove") || strings.Contains(change, "leave"):
			_ = a.SendCommandReplyMentions(context.Background(), chat, ""+strings.Join(names, ", ")+" telah keluar dari grup.", mentions)
		case strings.Contains(change, "promote"):
			_ = a.SendCommandReplyMentions(context.Background(), chat, ""+strings.Join(names, ", ")+" dipromosikan menjadi admin.", mentions)
		case strings.Contains(change, "demote"):
			_ = a.SendCommandReplyMentions(context.Background(), chat, "ℹ"+strings.Join(names, ", ")+" tidak lagi menjadi admin.", mentions)
		}
	}
}
func reflectField(v reflect.Value, name string) reflect.Value {
	for v.IsValid() && (v.Kind() == reflect.Interface || v.Kind() == reflect.Pointer) {
		if v.IsNil() {
			return reflect.Value{}
		}
		v = v.Elem()
	}
	if !v.IsValid() || v.Kind() != reflect.Struct {
		return reflect.Value{}
	}
	f := v.FieldByName(name)
	if !f.IsValid() || !f.CanInterface() {
		return reflect.Value{}
	}
	return f
}
func valueOf(v reflect.Value) any {
	for v.IsValid() && (v.Kind() == reflect.Interface || v.Kind() == reflect.Pointer) {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	if v.IsValid() && v.CanInterface() {
		return v.Interface()
	}
	return nil
}
func extractMessageText(msg *waE2E.Message) string {
	return extractMessageTextDepth(msg, 0)
}
func extractMessageTextDepth(msg *waE2E.Message, depth int) string {
	if msg == nil || depth > 5 {
		return ""
	}
	if text := msg.GetConversation(); text != "" {
		return strings.TrimSpace(text)
	}
	if ext := msg.GetExtendedTextMessage(); ext != nil && ext.GetText() != "" {
		return strings.TrimSpace(ext.GetText())
	}
	if img := msg.GetImageMessage(); img != nil && img.GetCaption() != "" {
		return strings.TrimSpace(img.GetCaption())
	}
	if video := msg.GetVideoMessage(); video != nil && video.GetCaption() != "" {
		return strings.TrimSpace(video.GetCaption())
	}
	if doc := msg.GetDocumentMessage(); doc != nil && doc.GetCaption() != "" {
		return strings.TrimSpace(doc.GetCaption())
	}
	for _, field := range []string{"EditedMessage", "ViewOnceMessage", "ViewOnceMessageV2", "EphemeralMessage"} {
		var parent reflect.Value
		if field == "EditedMessage" {
			parent = reflectField(reflect.ValueOf(msg), "ProtocolMessage")
		} else {
			parent = reflect.ValueOf(msg)
		}
		nested, ok := valueOf(reflectField(parent, field)).(*waE2E.Message)
		if ok && nested != nil {
			if text := extractMessageTextDepth(nested, depth+1); text != "" {
				return text
			}
		}
	}
	return ""
}
func (a *App) UserHasRole(jid, role string) bool {
	if a == nil || a.DB == nil {
		return false
	}
	var exists int
	err := a.DB.QueryRow(`SELECT 1 FROM user_roles WHERE jid=? AND role=?`, strings.TrimSpace(jid), strings.ToLower(strings.TrimSpace(role))).Scan(&exists)
	return err == nil
}
func (a *App) SetUserRole(jid, role string, enabled bool) error {
	if a == nil || a.DB == nil {
		return fmt.Errorf("database tidak tersedia")
	}
	jid, role = strings.TrimSpace(jid), strings.ToLower(strings.TrimSpace(role))
	if jid == "" || (role != "vip" && role != "premium" && role != "enterprise" && role != "admin") {
		return fmt.Errorf("jid atau role tidak valid (gunakan vip/premium/enterprise/admin)")
	}
	if enabled {
		_, err := a.DB.Exec(`INSERT INTO user_roles(jid,role) VALUES(?,?) ON CONFLICT(jid,role) DO NOTHING`, jid, role)
		return err
	}
	_, err := a.DB.Exec(`DELETE FROM user_roles WHERE jid=? AND role=?`, jid, role)
	return err
}

const DefaultDailyLimit = 1000

func (a *App) UserLimit(jid string) int {
	if a == nil || a.DB == nil {
		return DefaultDailyLimit
	}
	jid = strings.TrimSpace(jid)
	if jid == "" {
		return DefaultDailyLimit
	}
	var remaining, sameDay int
	err := a.DB.QueryRow(`SELECT remaining, date(updated_at)=CURRENT_DATE FROM user_limits WHERE jid=?`, jid).Scan(&remaining, &sameDay)
	if err == sql.ErrNoRows {
		_, _ = a.DB.Exec(`INSERT INTO user_limits(jid,remaining,updated_at) VALUES(?,?,CURRENT_TIMESTAMP) ON CONFLICT(jid) DO UPDATE SET remaining=excluded.remaining,updated_at=CURRENT_TIMESTAMP`, jid, DefaultDailyLimit)
		return DefaultDailyLimit
	}
	if err != nil {
		return DefaultDailyLimit
	}
	if sameDay == 0 {
		_, _ = a.DB.Exec(`UPDATE user_limits SET remaining=?, updated_at=CURRENT_TIMESTAMP WHERE jid=?`, DefaultDailyLimit, jid)
		return DefaultDailyLimit
	}
	return remaining
}
func (a *App) SetUserLimit(jid string, remaining int) error {
	if a == nil || a.DB == nil {
		return fmt.Errorf("database tidak tersedia")
	}
	jid = strings.TrimSpace(jid)
	if jid == "" || remaining < 0 {
		return fmt.Errorf("jid atau limit tidak valid")
	}
	_, err := a.DB.Exec(`INSERT INTO user_limits(jid,remaining,updated_at) VALUES(?,?,CURRENT_TIMESTAMP) ON CONFLICT(jid) DO UPDATE SET remaining=excluded.remaining,updated_at=CURRENT_TIMESTAMP`, jid, remaining)
	return err
}
func (a *App) ConsumeUserLimit(jid string, amount int) error {
	if amount <= 0 {
		return nil
	}
	if a == nil || a.DB == nil {
		return fmt.Errorf("database tidak tersedia")
	}
	jid = strings.TrimSpace(jid)
	if remaining := a.UserLimit(jid); remaining < amount {
		return fmt.Errorf("limit harian tidak cukup (tersisa %d, butuh %d)", remaining, amount)
	}
	res, err := a.DB.Exec(`UPDATE user_limits SET remaining=remaining-?,updated_at=CURRENT_TIMESTAMP WHERE jid=? AND remaining>=?`, amount, jid, amount)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("limit tidak cukup")
	}
	return nil
}
func (a *App) makeCommandContext(chat, senderJID types.JID, sender string, isGroup bool, quote ...*events.Message) *commands.Context {
	isOwner := a.IsOwner(sender)
	isAdmin := a.IsAdmin(sender) || a.UserHasRole(senderJID.String(), "admin")
	var quoted *events.Message
	if len(quote) > 0 {
		quoted = quote[0]
	}
	return &commands.Context{
		Context: context.Background(),
		Prefix:  a.Registry.DisplayPrefix(), QuotedMessage: quoted,
		Chat: chat, Sender: senderJID, SenderID: sender,
		IsGroup: isGroup, IsOwner: isOwner, IsAdmin: isAdmin,
		IsVIP:          a.UserHasRole(senderJID.String(), "vip"),
		IsPremium:      a.UserHasRole(senderJID.String(), "premium"),
		IsEnterprise:   a.UserHasRole(senderJID.String(), "enterprise"),
		LimitRemaining: a.UserLimit(senderJID.String()),
		ConsumeLimit:   func(n int) error { return a.ConsumeUserLimit(senderJID.String(), n) },
		Reply: func(s string) error {
			if quoted != nil {
				return a.SendCommandReplyQuoted(context.Background(), quoted, s)
			}
			return a.SendCommandReply(context.Background(), chat, s)
		},
		ReplyMentions: func(s string, mentions []string) error {
			if quoted != nil {
				return a.SendCommandReplyMentionsQuoted(context.Background(), quoted, s, mentions)
			}
			return a.SendCommandReplyMentions(context.Background(), chat, s, mentions)
		},
		ReplyButtons: func(body, footer string, buttons []commands.ButtonSpec) error {
			nb := make([]NativeFlowButton, 0, len(buttons))
			for _, b := range buttons {
				nb = append(nb, NativeFlowButton{Text: b.Text, ID: b.ID, URL: b.URL, Copy: b.Copy, Phone: b.Phone})
			}
			if quoted != nil {
				return a.SendReplyButtonsQuoted(context.Background(), quoted, body, footer, nb)
			}
			return a.SendReplyButtons(context.Background(), chat, body, footer, nb)
		},
	}
}
func (a *App) onMessage(v *events.Message) {
	if a == nil || v == nil || v.Message == nil || v.Info.IsFromMe {
		return
	}
	a.inMessages.Add(1)
	if (v.Info.Chat.User == "status" && v.Info.Chat.Server == "broadcast") ||
		strings.Contains(strings.ToLower(v.Info.Chat.Server), "newsletter") {
		return
	}
	if a.ViewOnceForwardEnabled() {
		if v.IsViewOnce {
			a.logf("VIEWONCE", "detected via IsViewOnce chat=%s id=%s", v.Info.Chat, v.Info.ID)
			go a.forwardViewOnce(a.waCtx(), v)
		} else if sm := a.Smsg(v); sm != nil && (sm.IsViewOnce || sm.IsViowonce) {
			a.logf("VIEWONCE", "detected via Smsg chat=%s id=%s", sm.Chat, sm.ID)
			go a.forwardViewOnce(a.waCtx(), v)
		}
	}
	go a.trackChat(v.Info.Chat)
	if a.OnMediaMessage != nil && a.OnMediaMessage(v) {
		return
	}
	text := extractMessageText(v.Message)
	if text == "" {
		if a.DebugEnabled() {
			a.logf("MESSAGE", "incoming message has no supported text/caption chat=%s", v.Info.Chat)
		}
		return
	}
	sender := normalizeNumber(v.Info.Sender.User)
	altSender := normalizeNumber(v.Info.SenderAlt.User)
	if sender == "" || a.IsAdmin(altSender) {
		sender = altSender
	}
	if a.SelfModeEnabled() && !a.IsOwner(sender) {
		a.logf("MESSAGE", "ignored in self mode sender=%s chat=%s", sender, v.Info.Chat)
		return
	}
	if a.Registry == nil {
		a.logf("ERROR", "command registry is nil; cannot dispatch %q", text)
		return
	}
	ctx := a.makeCommandContext(v.Info.Chat, v.Info.Sender, sender, v.Info.IsGroup, v)
	if _, used, ok := commands.StripPrefix(text, a.Registry.Prefix); ok {
		ctx.Prefix = used
	}
	if a.DebugEnabled() {
		a.logf("MESSAGE", "text=%q chat=%s sender=%s prefix=%q", text, v.Info.Chat, sender, a.Registry.Prefix)
	}
	if a.OnRawMessage != nil && a.OnRawMessage(v.Info.Chat, sender, text) {
		return
	}
	if !hasConfiguredPrefix(text, a.Registry.Prefix) {
		if a.DebugEnabled() {
			a.logf("MESSAGE", "ignored: prefix not matched text=%q", text)
		}
		return
	}
	a.executeCommand(ctx, text, "text")
}
func stripConfiguredPrefix(message, registryPrefix, appPrefix string) (string, bool) {
	pattern := strings.TrimSpace(registryPrefix)
	if pattern == "" {
		pattern = strings.TrimSpace(appPrefix)
	}
	command, _, ok := stripPrefixForCore(message, pattern)
	return strings.TrimSpace(command), ok
}
func stripPrefixForCore(message, pattern string) (string, string, bool) {
	return commands.StripPrefix(message, pattern)
}
func (a *App) executeCommand(ctx *commands.Context, input, source string) {
	if a == nil || a.Registry == nil || ctx == nil {
		return
	}
	input = strings.TrimSpace(input)
	start := time.Now()
	a.logf("COMMAND", "executing source=%s input=%q", source, input)
	handled, err := a.Registry.Execute(ctx, input)
	if !handled {
		a.logf("COMMAND", "NOT HANDLED source=%s input=%q", source, input)
		return
	}
	a.commandsRun.Add(1)
	if err != nil {
		a.commandErrs.Add(1)
		a.logf("COMMAND", "FAILED source=%s input=%q duration=%s error=%v",
			source, input, time.Since(start), err)
		if ctx.Reply != nil {
			_ = ctx.Reply("Terjadi kesalahan saat menjalankan perintah. Error telah diteruskan ke owner.")
		}
		go a.forwardErrorToOwner(input, source, err)
		return
	}
	a.logf("COMMAND", "SUCCESS source=%s input=%q duration=%s",
		source, input, time.Since(start))
}
func (a *App) forwardErrorToOwner(input, source string, err error) {
	if a == nil || err == nil {
		return
	}
	owners := a.OwnerNumbers()
	if len(owners) == 0 {
		return
	}
	report := fmt.Sprintf("[ERROR REPORT]\nSource: %s\nInput: %s\nError: %v\nTime: %s",
		source, input, err, a.Now().Format(time.RFC3339))
	ctx := a.waCtx()
	for _, num := range owners {
		jid := types.NewJID(num, types.DefaultUserServer)
		if e := a.SendMessage(ctx, jid, report); e != nil {
			a.logf("ERROR", "forward to owner %s failed: %v", num, e)
		}
	}
}
func (a *App) executeButtonFallback(resp InteractiveResponse) {
	if a == nil || a.Registry == nil {
		return
	}
	id := strings.TrimSpace(resp.ButtonID)
	if id == "" {
		a.logf("INTERACTIVE", "response has no button id; display=%q name=%q", resp.DisplayText, resp.ButtonName)
		return
	}
	if !hasConfiguredPrefix(id, a.Registry.Prefix) {
		id = commandPrefixToken(a.Registry.Prefix) + id
	}
	sender := normalizeNumber(resp.SenderAlt.User)
	if sender == "" {
		sender = normalizeNumber(resp.Sender.User)
	}
	if a.SelfModeEnabled() && !a.IsOwner(sender) {
		return
	}
	ctx := a.makeCommandContext(resp.Chat, resp.Sender, sender, resp.Chat.Server == types.GroupServer, resp.Event)
	a.buttonsRun.Add(1)
	a.logf("INTERACTIVE", "dispatch button id=%q chat=%s sender=%s", id, resp.Chat, sender)
	a.executeCommand(ctx, id, "button")
}
func hasConfiguredPrefix(input, configured string) bool {
	_, _, ok := commands.StripPrefix(input, configured)
	return ok
}
func commandPrefixToken(configured string) string {
	return commands.NewRegistry(configured).DisplayPrefix()
}
func (a *App) SendText(ctx context.Context, jid types.JID, text string) error {
	if a == nil || a.WA == nil || !a.WA.IsConnected() {
		return fmt.Errorf("WhatsApp belum terhubung")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	resp, err := a.WA.SendMessage(ctx, jid, &waE2E.Message{Conversation: proto.String(text)})
	if err != nil {
		a.logf("SEND", "text send failed chat=%s: %v", jid, err)
		return err
	}
	a.logf("SEND", "text accepted by WhatsApp server chat=%s id=%s", jid, resp.ID)
	return nil
}
func (a *App) SendTextMentions(ctx context.Context, jid types.JID, text string, mentions []string) error {
	if a == nil || a.WA == nil || !a.WA.IsConnected() {
		return fmt.Errorf("WhatsApp belum terhubung")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	msg := &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text: proto.String(text),
			ContextInfo: &waE2E.ContextInfo{
				MentionedJID: mentions,
			},
		},
	}
	resp, err := a.WA.SendMessage(ctx, jid, msg)
	if err != nil {
		a.logf("SEND", "mention send failed chat=%s: %v", jid, err)
		return err
	}
	a.logf("SEND", "mention message accepted by WhatsApp server chat=%s id=%s mentions=%d", jid, resp.ID, len(mentions))
	return nil
}

type RuntimeStats struct {
	Uptime        time.Duration
	Goroutines    int
	MemoryAlloc   uint64
	MemorySys     uint64
	Messages      uint64
	Commands      uint64
	Buttons       uint64
	CommandErrors uint64
	Events        uint64
	Connected     bool
}

func (a *App) Stats() RuntimeStats {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	stats := RuntimeStats{
		Goroutines:  runtime.NumGoroutine(),
		MemoryAlloc: mem.Alloc,
		MemorySys:   mem.Sys,
	}
	if a == nil {
		return stats
	}
	if !a.Started.IsZero() {
		stats.Uptime = time.Since(a.Started)
	}
	stats.Messages = a.inMessages.Load()
	stats.Commands = a.commandsRun.Load()
	stats.Buttons = a.buttonsRun.Load()
	stats.CommandErrors = a.commandErrs.Load()
	stats.Events = a.eventsSeen.Load()
	stats.Connected = a.WA != nil && a.WA.IsConnected()
	return stats
}
func (a *App) ConnectExisting() error {
	if a == nil || a.WA == nil {
		return fmt.Errorf("WhatsApp client nil")
	}
	a.WA.EnableAutoReconnect = a.AutoReconnect
	if err := a.WA.Connect(); err != nil {
		a.logf("CONNECTION", "connect failed: %v", err)
		return err
	}
	a.logf("CONNECTION", "connect requested; autoReconnect=%t", a.AutoReconnect)
	return nil
}
func (a *App) ConnectQR(ctx context.Context) error {
	if a == nil || a.WA == nil {
		return fmt.Errorf("WhatsApp client nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ch, err := a.WA.GetQRChannel(ctx)
	if err != nil {
		return err
	}
	if err = a.WA.Connect(); err != nil {
		return err
	}
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case item, ok := <-ch:
				if !ok {
					return
				}
				switch item.Event {
				case "code":
					a.logf("AUTH", "scan QR berikut dengan WhatsApp")
					a.pairing.Store(&PairingInfo{Code: item.Code, Kind: "qr", ExpiresAt: time.Now().Add(3 * time.Minute)})
					qrterminal.GenerateHalfBlock(item.Code, qrterminal.L, os.Stdout)
				case "success":
					a.logf("AUTH", "device linked successfully")
				case "timeout":
					a.logf("AUTH", "QR expired; restart bot")
				case "error":
					a.logf("AUTH", "QR error: %v", item.Error)
				default:
					a.logf("AUTH", "QR event=%s", item.Event)
				}
			}
		}
	}()
	return nil
}
func (a *App) ConnectPairing(ctx context.Context, phone string) error {
	if a == nil || a.WA == nil {
		return fmt.Errorf("WhatsApp client nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	phone = normalizeNumber(phone)
	if len(phone) < 10 || len(phone) > 15 {
		return fmt.Errorf("nomor pairing tidak valid: gunakan kode negara dan 10-15 digit, contoh 6281234567890")
	}
	if a.WA.Store.ID != nil {
		return fmt.Errorf("perangkat sudah memiliki sesi terdaftar; gunakan ConnectExisting agar sesi lama tetap dipakai")
	}
	ch, err := a.WA.GetQRChannel(ctx)
	if err != nil {
		return fmt.Errorf("prepare pairing channel: %w", err)
	}
	if err = a.WA.Connect(); err != nil {
		return fmt.Errorf("connect before pairing: %w", err)
	}
	select {
	case <-ctx.Done():
		a.WA.Disconnect()
		return ctx.Err()
	case item, ok := <-ch:
		if !ok {
			return fmt.Errorf("pairing event channel closed before QR readiness")
		}
		if item.Event != "code" {
			if item.Error != nil {
				return fmt.Errorf("WhatsApp connection not ready (%s): %w", item.Event, item.Error)
			}
			return fmt.Errorf("WhatsApp connection not ready: expected initial code event, received %q", item.Event)
		}
	}
	code, err := a.WA.PairPhone(ctx, phone, false, whatsmeow.PairClientChrome, "Chrome (Linux)")
	if err != nil {
		return fmt.Errorf("gagal meminta pairing code untuk nomor %s: %w", phone, err)
	}
	a.pairing.Store(&PairingInfo{Code: code, Kind: "pairing", ExpiresAt: time.Now().Add(3 * time.Minute)})
	a.logf("PAIRING", "kode pairing: %s", code)
	a.logf("PAIRING", "buka WhatsApp > Perangkat tertaut > Tautkan perangkat > Tautkan dengan nomor telepon")
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case item, ok := <-ch:
				if !ok {
					return
				}
				switch item.Event {
				case "success":
					a.logf("AUTH", "pairing berhasil; perangkat tertaut")
					return
				case "timeout":
					a.logf("AUTH", "kode pairing kedaluwarsa; jalankan ulang untuk meminta kode baru")
					return
				case "error":
					a.logf("AUTH", "pairing error: %v", item.Error)
					return
				}
			}
		}
	}()
	return nil
}
func (a *App) Linked() bool {
	if a == nil || a.WA == nil || a.WA.Store == nil {
		return false
	}
	return a.WA.Store.ID != nil
}
func (a *App) DevicePhone() string {
	if a == nil || a.WA == nil || a.WA.Store == nil || a.WA.Store.ID == nil {
		return ""
	}
	return a.WA.Store.ID.User
}
func (a *App) Disconnect() {
	if a != nil && a.WA != nil && a.WA.IsConnected() {
		a.WA.Disconnect()
		a.logf("CONNECTION", "disconnect requested")
	}
}
