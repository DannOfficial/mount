package core

import (
	"context"
	"errors"
	"strings"

	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	"google.golang.org/protobuf/proto"
)

// SendContact sends a native WhatsApp contact card (vCard), not a wa.me URL.
func (a *App) SendContact(ctx context.Context, chat types.JID, displayName, phone string) error {
	if a == nil || a.WA == nil || !a.WA.IsConnected() {
		return errors.New("WhatsApp belum terhubung")
	}
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return errors.New("nomor kontak kosong")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	name := strings.TrimSpace(displayName)
	if name == "" {
		name = phone
	}
	vcard := "BEGIN:VCARD\nVERSION:3.0\nFN:" + strings.ReplaceAll(name, "\n", " ") + "\nTEL;type=CELL;type=VOICE;waid=" + phone + ":+" + phone + "\nEND:VCARD"
	msg := &waE2E.Message{ContactMessage: &waE2E.ContactMessage{DisplayName: proto.String(name), Vcard: proto.String(vcard)}}
	_, err := a.WA.SendMessage(ctx, chat, msg)
	if err != nil {
		a.logf("SEND", "contact send failed chat=%s: %v", chat, err)
	} else {
		a.logf("SEND", "contact card sent chat=%s phone=%s", chat, phone)
	}
	return err
}
