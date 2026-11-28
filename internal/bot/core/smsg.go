package core

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
)

// SMessage is a normalized, read-only view of an incoming WhatsApp event.
// It deliberately does not expose decrypted ephemeral media or bypass view-once.
type SMessage struct {
	Event      *events.Message
	Chat       types.JID
	Sender     types.JID
	JID        string
	LID        string
	PushName   string
	Name       string
	ID         string
	Text       string
	IsGroup    bool
	IsOwner    bool
	IsAdmin    bool
	IsBot      bool
	IsEdited   bool
	IsDelete   bool
	IsViewOnce bool
	IsViowonce bool // legacy spelling alias for IsViewOnce
	IsPoll     bool
}

func (a *App) Smsg(ev *events.Message) *SMessage {
	if a == nil || ev == nil {
		return nil
	}
	sender := normalizeNumber(ev.Info.Sender.User)
	alt := normalizeNumber(ev.Info.SenderAlt.User)
	if sender == "" || a.IsAdmin(alt) {
		sender = alt
	}
	pushName := strings.TrimSpace(fmt.Sprint(valueOf(reflectField(reflect.ValueOf(ev.Info), "PushName"))))
	if pushName == "<nil>" {
		pushName = ""
	}
	name := pushName
	if name == "" {
		name = sender
	}
	lid := ""
	if strings.Contains(strings.ToLower(ev.Info.Sender.Server), "lid") {
		lid = ev.Info.Sender.String()
	} else if strings.Contains(strings.ToLower(ev.Info.SenderAlt.Server), "lid") {
		lid = ev.Info.SenderAlt.String()
	}
	return &SMessage{
		Event: ev, Chat: ev.Info.Chat, Sender: ev.Info.Sender,
		JID: ev.Info.Sender.String(), LID: lid, PushName: pushName, Name: name, ID: string(ev.Info.ID),
		Text: extractMessageText(ev.Message), IsGroup: ev.Info.IsGroup,
		IsOwner: a.IsOwner(sender), IsAdmin: a.IsAdmin(sender),
		IsBot: ev.Info.IsFromMe, IsEdited: isEditedMessage(ev), IsDelete: isRevokeMessage(ev),
		IsViewOnce: isViewOnceMessage(ev), IsViowonce: isViewOnceMessage(ev), IsPoll: hasMessageField(ev, "PollUpdateMessage"),
	}
}

func isRevokeMessage(ev *events.Message) bool {
	if ev == nil || ev.Message == nil {
		return false
	}
	pm := reflectField(reflect.ValueOf(ev.Message), "ProtocolMessage")
	return strings.Contains(strings.ToUpper(strings.TrimSpace(toString(valueOf(reflectField(pm, "Type"))))), "REVOKE")
}
func isEditedMessage(ev *events.Message) bool {
	if ev == nil {
		return false
	}
	if ev.IsEdit {
		return true
	}
	if ev.Message == nil {
		return false
	}
	pm := reflectField(reflect.ValueOf(ev.Message), "ProtocolMessage")
	return strings.Contains(strings.ToUpper(strings.TrimSpace(toString(valueOf(reflectField(pm, "Type"))))), "MESSAGE_EDIT") || hasMessageField(ev, "EditedMessage")
}

func hasMessageField(ev *events.Message, name string) bool {
	if ev == nil || ev.Message == nil {
		return false
	}
	return valueOf(reflectField(reflect.ValueOf(ev.Message), name)) != nil
}
func isViewOnceMessage(ev *events.Message) bool {
	if ev == nil {
		return false
	}
	// HyperMeow unwraps ephemeral wrappers and exposes these event flags.
	if ev.IsViewOnce || ev.IsViewOnceV2 || ev.IsViewOnceV2Extension {
		return true
	}
	if ev.Message == nil {
		return false
	}
	return hasTruthyField(reflect.ValueOf(ev.Message), map[string]bool{"ViewOnce": true, "IsViewOnce": true, "IsViowonce": true, "ViewOnceMessage": true, "ViewOnceMessageV2": true, "ViewOnceMessageV2Extension": true}, 0) || hasTruthyField(reflect.ValueOf(ev), map[string]bool{"IsViewOnce": true, "IsViowonce": true}, 0)
}
func hasTruthyField(v reflect.Value, names map[string]bool, depth int) bool {
	if !v.IsValid() || depth > 6 {
		return false
	}
	for v.Kind() == reflect.Interface || v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return false
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return false
	}
	t := v.Type()
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		name := t.Field(i).Name
		if names[name] {
			x := valueOf(f)
			switch z := x.(type) {
			case bool:
				if z {
					return true
				}
			case string:
				if z != "" {
					return true
				}
			default:
				if x != nil {
					return true
				}
			}
		}
		if f.Kind() == reflect.Struct || f.Kind() == reflect.Pointer || f.Kind() == reflect.Interface {
			if hasTruthyField(f, names, depth+1) {
				return true
			}
		}
	}
	return false
}
func toString(v any) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}
