package core

import (
	"context"
	"errors"
	"fmt"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
	"io"
	"net/http"
	"reflect"
	"strings"
	"time"
)

type viewOnceMedia struct {
	Kind     string
	MimeType string
	Caption  string
	FileName string
	Data     []byte
	Text     string
}

func (a *App) extractViewOnceMedia(ctx context.Context, v *events.Message) viewOnceMedia {
	if a == nil || a.WA == nil || v == nil || v.Message == nil {
		return viewOnceMedia{Kind: "unknown"}
	}
	msg := v.Message
	for _, field := range []string{"ViewOnceMessage", "ViewOnceMessageV2", "ViewOnceMessageV2Extension", "EphemeralMessage"} {
		if nested := messageField(msg, field); nested != nil {
			msg = nested
		}
	}
	out := viewOnceMedia{Kind: "unknown"}
	switch {
	case msg.GetImageMessage() != nil:
		out.Kind = "image"
		im := msg.GetImageMessage()
		out.MimeType = strings.TrimSpace(im.GetMimetype())
		if out.MimeType == "" {
			out.MimeType = "image/jpeg"
		}
		out.Caption = strings.TrimSpace(im.GetCaption())
		if data, err := a.WA.Download(ctx, im); err == nil {
			out.Data = data
		} else {
			a.logf("VIEWONCE", "image download failed id=%s: %v", v.Info.ID, err)
		}
	case msg.GetVideoMessage() != nil:
		out.Kind = "video"
		vm := msg.GetVideoMessage()
		out.MimeType = strings.TrimSpace(vm.GetMimetype())
		if out.MimeType == "" {
			out.MimeType = "video/mp4"
		}
		out.Caption = strings.TrimSpace(vm.GetCaption())
		if data, err := a.WA.Download(ctx, vm); err == nil {
			out.Data = data
		} else {
			a.logf("VIEWONCE", "video download failed id=%s: %v", v.Info.ID, err)
		}
	case msg.GetAudioMessage() != nil:
		out.Kind = "audio"
		am := msg.GetAudioMessage()
		out.MimeType = strings.TrimSpace(am.GetMimetype())
		if out.MimeType == "" {
			out.MimeType = "audio/mpeg"
		}
		if data, err := a.WA.Download(ctx, am); err == nil {
			out.Data = data
		} else {
			a.logf("VIEWONCE", "audio download failed id=%s: %v", v.Info.ID, err)
		}
	case msg.GetDocumentMessage() != nil:
		out.Kind = "document"
		dm := msg.GetDocumentMessage()
		out.MimeType = strings.TrimSpace(dm.GetMimetype())
		if out.MimeType == "" {
			out.MimeType = "application/octet-stream"
		}
		out.FileName = strings.TrimSpace(dm.GetFileName())
		if out.FileName == "" {
			out.FileName = strings.TrimSpace(dm.GetTitle())
		}
		if out.FileName == "" {
			out.FileName = "viewonce-document"
		}
		out.Caption = strings.TrimSpace(dm.GetCaption())
		if data, err := a.WA.Download(ctx, dm); err == nil {
			out.Data = data
		} else {
			a.logf("VIEWONCE", "document download failed id=%s: %v", v.Info.ID, err)
		}
	case msg.GetStickerMessage() != nil:
		out.Kind = "sticker"
		sm := msg.GetStickerMessage()
		out.MimeType = strings.TrimSpace(sm.GetMimetype())
		if out.MimeType == "" {
			out.MimeType = "image/webp"
		}
		if data, err := a.WA.Download(ctx, sm); err == nil {
			out.Data = data
		} else {
			a.logf("VIEWONCE", "sticker download failed id=%s: %v", v.Info.ID, err)
		}
	default:
		if text := extractMessageText(msg); text != "" {
			out.Kind = "text"
			out.Text = text
		}
	}
	return out
}
func messageField(msg *waE2E.Message, field string) *waE2E.Message {
	if msg == nil {
		return nil
	}
	v := reflectField(reflect.ValueOf(msg), field)
	if !v.IsValid() {
		return nil
	}
	if nested, ok := valueOf(v).(*waE2E.Message); ok {
		return nested
	}
	return nil
}
func (a *App) forwardViewOnce(ctx context.Context, v *events.Message) {
	if a == nil || v == nil {
		return
	}
	owners := a.OwnerNumbers()
	if len(owners) == 0 {
		a.logf("VIEWONCE", "no owner numbers configured; view-once id=%s not forwarded", v.Info.ID)
		return
	}
	media := a.extractViewOnceMedia(ctx, v)
	sender := normalizeNumber(v.Info.Sender.User)
	header := fmt.Sprintf("*VIEW ONCE CATCHER*\nDari: %s\nChat: %s\nTipe: %s\n", sender, v.Info.Chat, media.Kind)
	if media.Caption != "" {
		header += "Caption: " + media.Caption + "\n"
	}
	delivered := 0
	for _, owner := range owners {
		jid, err := types.ParseJID(owner + "@s.whatsapp.net")
		if err != nil {
			a.logf("VIEWONCE", "skip owner %s: %v", owner, err)
			continue
		}
		var sendErr error
		switch media.Kind {
		case "text":
			sendErr = a.SendMessage(ctx, jid, header+media.Text)
		case "image":
			if len(media.Data) == 0 {
				sendErr = a.SendMessage(ctx, jid, header+"*(gambar tidak dapat didekripsi)*")
			} else {
				sendErr = a.SendImage(ctx, jid, media.Data, media.MimeType, header+media.Caption)
			}
		case "video":
			if len(media.Data) == 0 {
				sendErr = a.SendMessage(ctx, jid, header+"*(video tidak dapat didekripsi)*")
			} else {
				sendErr = a.SendVideo(ctx, jid, media.Data, media.MimeType, header+media.Caption)
			}
		case "audio":
			if len(media.Data) == 0 {
				sendErr = a.SendMessage(ctx, jid, header+"*(audio tidak dapat didekripsi)*")
			} else {
				sendErr = a.SendAudio(ctx, jid, media.Data, media.MimeType)
			}
		case "document":
			if len(media.Data) == 0 {
				sendErr = a.SendMessage(ctx, jid, header+"*(dokumen tidak dapat didekripsi)*")
			} else {
				sendErr = a.SendDocument(ctx, jid, media.Data, media.MimeType, media.FileName, header+media.Caption)
			}
		case "sticker":
			if len(media.Data) == 0 {
				sendErr = a.SendMessage(ctx, jid, header+"*(sticker tidak dapat didekripsi)*")
			} else {
				sendErr = a.SendImageAsSticker(ctx, jid, media.Data)
			}
		default:
			sendErr = a.SendMessage(ctx, jid, header+"*(tipe media tidak dikenali)*")
		}
		if sendErr != nil {
			a.logf("VIEWONCE", "forward to owner %s failed: %v", owner, sendErr)
			continue
		}
		if media.Kind != "text" && len(media.Data) > 0 {
			_ = a.SendMessage(ctx, jid, header)
		}
		delivered++
	}
	a.logViewOnceCapture(v.Info.Chat.String(), sender, string(v.Info.ID), media.Kind, delivered)
	a.logf("VIEWONCE", "forwarded id=%s type=%s to %d owner(s)", v.Info.ID, media.Kind, delivered)
}
func (a *App) logViewOnceCapture(chat, sender, messageID, mediaType string, delivered int) {
	if a == nil || a.DB == nil {
		return
	}
	target := ""
	if delivered > 0 {
		target = "owners"
	}
	_, _ = a.DB.Exec(`INSERT INTO viewonce_log(chat,sender,message_id,media_type,forwarded_to) VALUES(?,?,?,?,?)`, chat, sender, messageID, mediaType, target)
}
func (a *App) handleUndecryptable(v *events.UndecryptableMessage) {
	if a == nil || v == nil {
		return
	}
	if v.UnavailableType != events.UnavailableTypeViewOnce {
		a.logf("EVENT", "undecryptable message id=%s chat=%s type=%q hosted=%t", v.Info.ID, v.Info.Chat, v.UnavailableType, v.IsHostedUnavailable)
		return
	}
	sender := normalizeNumber(v.Info.Sender.User)
	a.logf("VIEWONCE", "view-once unavailable (media cannot be captured) chat=%s id=%s sender=%s hosted=%t", v.Info.Chat, v.Info.ID, sender, v.IsHostedUnavailable)
	if !a.ViewOnceForwardEnabled() || v.Info.IsFromMe {
		return
	}
	owners := a.OwnerNumbers()
	if len(owners) == 0 {
		a.logf("VIEWONCE", "no owner numbers configured; unavailable view-once id=%s not reported", v.Info.ID)
		return
	}
	header := fmt.Sprintf("*VIEW ONCE (TIDAK TERTANGKAP)*\nDari: %s\nChat: %s\nStatus: media tidak tersedia / tidak terdekripsi (unavailable)\nCatatan: bot tetap meminta pengirim mengirim ulang; jika berhasil, media akan diteruskan otomatis.\n", sender, v.Info.Chat)
	chat, senderJID, id := v.Info.Chat, v.Info.Sender.String(), string(v.Info.ID)
	go func() {
		ctx := a.waCtx()
		delivered := 0
		for _, owner := range owners {
			jid, err := types.ParseJID(owner + "@s.whatsapp.net")
			if err != nil {
				a.logf("VIEWONCE", "skip owner %s: %v", owner, err)
				continue
			}
			if err := a.SendMessage(ctx, jid, header); err == nil {
				delivered++
			} else {
				a.logf("VIEWONCE", "unavailable view-once notify failed owner=%s: %v", owner, err)
			}
		}
		a.logViewOnceCapture(chat.String(), senderJID, id, "view_once_unavailable", delivered)
	}()
}
func (a *App) waCtx() context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	go func() {
		<-ctx.Done()
		cancel()
	}()
	return ctx
}
func fetchHTTPBytes(ctx context.Context, url string) ([]byte, string, error) {
	url = strings.TrimSpace(url)
	if url == "" {
		return nil, "", errors.New("url kosong")
	}
	if !strings.HasPrefix(strings.ToLower(url), "http") {
		return nil, "", errors.New("url harus diawali http:// atau https://")
	}
	reqCtx := ctx
	if reqCtx == nil {
		reqCtx = context.Background()
	}
	reqCtx, cancel := context.WithTimeout(reqCtx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "MountBot/1.0 (+https://github.com/mount-bot)")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, "", fmt.Errorf("HTTP %d saat mengunduh %s", resp.StatusCode, url)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, "", err
	}
	if len(data) == 0 {
		return nil, "", errors.New("file terunduh kosong")
	}
	mime := resp.Header.Get("Content-Type")
	if mime == "" {
		mime = http.DetectContentType(data)
	}
	return data, mime, nil
}
func (a *App) GetConfig(key string) string {
	if a == nil || a.DB == nil {
		return ""
	}
	var v string
	_ = a.DB.QueryRow(`SELECT value FROM bot_config WHERE key=?`, strings.TrimSpace(key)).Scan(&v)
	return v
}
func (a *App) SetConfig(key, value string) error {
	if a == nil || a.DB == nil {
		return errors.New("database tidak tersedia")
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return errors.New("key konfigurasi kosong")
	}
	_, err := a.DB.Exec(`INSERT INTO bot_config(key,value,updated_at) VALUES(?,?,CURRENT_TIMESTAMP) ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_at=CURRENT_TIMESTAMP`, key, value)
	if err == nil {
		a.logf("CONFIG", "%s=%s", key, value)
	}
	return err
}
func (a *App) ConfigBool(key string, fallback bool) bool {
	v := strings.TrimSpace(a.GetConfig(key))
	if v == "" {
		return fallback
	}
	return strings.EqualFold(v, "true") || v == "1" || strings.EqualFold(v, "on")
}
func (a *App) Audit(actor, action, target, detail string) {
	if a == nil || a.DB == nil {
		return
	}
	_, _ = a.DB.Exec(`INSERT INTO audit_log(actor,action,target,detail) VALUES(?,?,?,?)`,
		actor, action, target, detail)
}
func (a *App) ViewOnceForwardEnabled() bool {
	return a.ConfigBool("viewonce_forward", true)
}
func (a *App) SetViewOnceForward(enabled bool) error {
	return a.SetConfig("viewonce_forward", fmt.Sprint(enabled))
}
