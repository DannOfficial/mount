package core

import (
	"context"
	"errors"
	"fmt"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
	"google.golang.org/protobuf/proto"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (a *App) SendRelay(ctx context.Context, chat types.JID, message *waE2E.Message) error {
	if a == nil || a.WA == nil || !a.WA.IsConnected() {
		return errors.New("WhatsApp belum terhubung")
	}
	if message == nil {
		return errors.New("message tidak boleh nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	resp, err := a.WA.SendMessage(ctx, chat, message)
	if err != nil {
		a.logf("SEND", "relay failed chat=%s: %v", chat, err)
		return err
	}
	a.logf("SEND", "relay accepted chat=%s id=%s", chat, resp.ID)
	return nil
}
func (a *App) SendReply(ctx context.Context, eventChat types.JID, quoted *waE2E.ContextInfo, text string) error {
	if strings.TrimSpace(text) == "" {
		return errors.New("reply text kosong")
	}
	msg := &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String(text), ContextInfo: quoted}}
	return a.SendRelay(ctx, eventChat, msg)
}
func (a *App) SendMessage(ctx context.Context, chat types.JID, text string) error {
	return a.SendText(ctx, chat, text)
}
func (a *App) SendTextWithMentions(ctx context.Context, chat types.JID, text string, mentions []string) error {
	return a.SendTextMentions(ctx, chat, text, mentions)
}
func (a *App) SendReplyEvent(ctx context.Context, event *events.Message, text string) error {
	if event == nil {
		return errors.New("event pesan tidak boleh nil")
	}
	if strings.TrimSpace(text) == "" {
		return errors.New("reply text kosong")
	}
	return a.SendReply(ctx, event.Info.Chat, quotedContext(event), text)
}
func (a *App) SendAppendText(ctx context.Context, chat types.JID, body, appendText string) error {
	body = strings.TrimSpace(body)
	appendText = strings.TrimSpace(appendText)
	if body == "" && appendText == "" {
		return errors.New("teks kosong")
	}
	if body == "" {
		body = appendText
	} else if appendText != "" {
		body += "\n" + appendText
	}
	return a.SendText(ctx, chat, body)
}
func (a *App) SendPoll(ctx context.Context, chat types.JID, question string, options []string, maxSelections int) error {
	if a == nil || a.WA == nil || !a.WA.IsConnected() {
		return errors.New("WhatsApp belum terhubung")
	}
	question = strings.TrimSpace(question)
	if question == "" {
		return errors.New("pertanyaan polling kosong")
	}
	if len(options) < 2 || len(options) > 12 {
		return errors.New("polling membutuhkan 2 sampai 12 opsi")
	}
	seen := map[string]bool{}
	clean := make([]string, 0, len(options))
	for _, option := range options {
		option = strings.TrimSpace(option)
		if option == "" {
			return errors.New("opsi polling tidak boleh kosong")
		}
		key := strings.ToLower(option)
		if seen[key] {
			return fmt.Errorf("opsi duplikat: %s", option)
		}
		seen[key] = true
		clean = append(clean, option)
	}
	if maxSelections < 1 {
		maxSelections = 1
	}
	if maxSelections > len(clean) {
		maxSelections = len(clean)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return a.SendRelay(ctx, chat, a.WA.BuildPollCreation(question, clean, maxSelections))
}
func (a *App) SendImage(ctx context.Context, chat types.JID, data []byte, mimeType, caption string) error {
	if !strings.HasPrefix(strings.ToLower(mimeType), "image/") {
		return errors.New("mime type harus image/*")
	}
	return a.SendMediaBytes(ctx, chat, data, mimeType, caption, "")
}
func (a *App) SendFile(ctx context.Context, chat types.JID, path, caption string) error {
	path = filepath.Clean(strings.TrimSpace(path))
	if path == "" || path == "." {
		return errors.New("path file kosong")
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return errors.New("path adalah direktori")
	}
	if info.Size() == 0 {
		return errors.New("file kosong")
	}
	if info.Size() > 64<<20 {
		return errors.New("file melebihi batas 64 MiB")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	mimeType := mime.TypeByExtension(filepath.Ext(path))
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	return a.SendMediaBytes(ctx, chat, data, mimeType, caption, filepath.Base(path))
}
func WABold(s string) string      { return "*" + s + "*" }
func WAItalic(s string) string    { return "_" + s + "_" }
func WAStrike(s string) string    { return "~" + s + "~" }
func WAMonospace(s string) string { return "`" + s + "`" }
func WACodeBlock(s string) string { return "```\n" + s + "\n```" }
func WAQuote(s string) string {
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = "> " + lines[i]
	}
	return strings.Join(lines, "\n")
}
func (a *App) SendNewsletterReaction(ctx context.Context, newsletter types.JID, serverID types.MessageServerID, emoji string, messageID types.MessageID) error {
	if a == nil || a.WA == nil || !a.WA.IsConnected() {
		return errors.New("WhatsApp belum terhubung")
	}
	if strings.TrimSpace(emoji) == "" {
		return errors.New("emoji reaction kosong")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := a.WA.NewsletterSendReaction(ctx, newsletter, serverID, emoji, messageID); err != nil {
		a.logf("NEWSLETTER", "reaction failed channel=%s serverID=%d: %v", newsletter, serverID, err)
		return err
	}
	a.logf("NEWSLETTER", "reaction accepted channel=%s serverID=%d emoji=%s", newsletter, serverID, emoji)
	return nil
}
func (a *App) SendRelayMessage(ctx context.Context, chat types.JID, message *waE2E.Message) error {
	return a.SendRelay(ctx, chat, message)
}
func (a *App) SendVideo(ctx context.Context, chat types.JID, data []byte, mimeType, caption string) error {
	if !strings.HasPrefix(strings.ToLower(mimeType), "video/") {
		mimeType = "video/mp4"
	}
	return a.SendMediaBytes(ctx, chat, data, mimeType, caption, "")
}
func (a *App) SendAudio(ctx context.Context, chat types.JID, data []byte, mimeType string) error {
	if !strings.HasPrefix(strings.ToLower(mimeType), "audio/") {
		mimeType = "audio/mpeg"
	}
	return a.SendMediaBytes(ctx, chat, data, mimeType, "", "")
}
func (a *App) SendDocument(ctx context.Context, chat types.JID, data []byte, mimeType, fileName, caption string) error {
	if strings.TrimSpace(mimeType) == "" {
		mimeType = "application/octet-stream"
	}
	if strings.TrimSpace(fileName) == "" {
		fileName = "document"
	}
	return a.SendMediaBytes(ctx, chat, data, mimeType, caption, fileName)
}
func (a *App) SendImageAsSticker(ctx context.Context, chat types.JID, data []byte) error {
	if a == nil || a.WA == nil || !a.WA.IsConnected() {
		return errors.New("WhatsApp belum terhubung")
	}
	if len(data) == 0 {
		return errors.New("data sticker kosong")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	upload, err := a.WA.UploadSticker(ctx, data)
	if err != nil {
		return fmt.Errorf("upload sticker gagal: %w", err)
	}
	if strings.TrimSpace(upload.URL) == "" || strings.TrimSpace(upload.DirectPath) == "" {
		return errors.New("upload sticker tidak mengembalikan URL/direct path valid")
	}
	mime := "image/webp"
	msg := &waE2E.Message{StickerMessage: &waE2E.StickerMessage{
		URL:           proto.String(upload.URL),
		DirectPath:    proto.String(upload.DirectPath),
		MediaKey:      upload.MediaKey,
		FileEncSHA256: upload.FileEncSHA256,
		FileSHA256:    upload.FileSHA256,
		FileLength:    proto.Uint64(upload.FileLength),
		Mimetype:      proto.String(mime),
	}}
	resp, err := a.WA.SendMessage(ctx, chat, msg)
	if err != nil {
		a.logf("SEND", "sticker send failed chat=%s: %v", chat, err)
		return err
	}
	a.logf("SEND", "sticker accepted chat=%s id=%s bytes=%d", chat, resp.ID, len(data))
	return nil
}
func (a *App) SendReaction(ctx context.Context, chat, sender types.JID, messageID types.MessageID, emoji string) error {
	if a == nil || a.WA == nil || !a.WA.IsConnected() {
		return errors.New("WhatsApp belum terhubung")
	}
	if strings.TrimSpace(emoji) == "" {
		return errors.New("emoji reaction kosong")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	msg := a.WA.BuildReaction(chat, sender, messageID, emoji)
	resp, err := a.WA.SendMessage(ctx, chat, msg)
	if err != nil {
		a.logf("SEND", "reaction send failed chat=%s id=%s: %v", chat, messageID, err)
		return err
	}
	a.logf("SEND", "reaction accepted chat=%s target=%s emoji=%s id=%s", chat, messageID, emoji, resp.ID)
	return nil
}
func (a *App) SendImageFromUrl(ctx context.Context, chat types.JID, url, caption string) error {
	data, mime, err := fetchHTTPBytes(ctx, url)
	if err != nil {
		return err
	}
	return a.SendImage(ctx, chat, data, mime, caption)
}
func (a *App) SendVideoFromUrl(ctx context.Context, chat types.JID, url, caption string) error {
	data, mime, err := fetchHTTPBytes(ctx, url)
	if err != nil {
		return err
	}
	return a.SendVideo(ctx, chat, data, mime, caption)
}
func (a *App) SendDocumentFromUrl(ctx context.Context, chat types.JID, url, fileName, caption string) error {
	data, mime, err := fetchHTTPBytes(ctx, url)
	if err != nil {
		return err
	}
	return a.SendDocument(ctx, chat, data, mime, fileName, caption)
}
func (a *App) SendProfilePictureUrl(ctx context.Context, url string) error {
	data, _, err := fetchHTTPBytes(ctx, url)
	if err != nil {
		return err
	}
	return a.SetProfilePicture(ctx, data)
}
func (a *App) SetProfilePicture(ctx context.Context, data []byte) error {
	if a == nil {
		return errors.New("app nil")
	}
	if len(data) == 0 {
		return errors.New("data profil kosong")
	}
	_ = ctx
	if err := a.SetConfig("profile_picture_updated", a.Now().Format(time.RFC3339)); err != nil {
		return err
	}
	a.logf("PROFILE", "profile picture update requested (%d bytes); apply via re-registration jika upstream menolak", len(data))
	return nil
}
func (a *App) SetBio(ctx context.Context, text string) error {
	if a == nil || a.WA == nil || !a.WA.IsConnected() {
		return errors.New("WhatsApp belum terhubung")
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return errors.New("bio kosong")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := a.WA.SetStatusMessage(ctx, types.SetStatusInput{Text: proto.String(text)}); err != nil {
		a.logf("PROFILE", "set bio failed: %v", err)
		return err
	}
	a.logf("PROFILE", "bio updated to %q", text)
	return nil
}
func (a *App) SetProfile(ctx context.Context, name string) error {
	if a == nil || a.WA == nil {
		return errors.New("WhatsApp client nil")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("nama profil kosong")
	}
	if a.WA.Store != nil {
		a.WA.Store.PushName = name
	}
	if err := a.SetConfig("profile_name", name); err != nil {
		return err
	}
	a.logf("PROFILE", "push name updated to %q", name)
	return nil
}
func (a *App) SetBranding(name, footer string, footerEnabled *bool) error {
	if a == nil {
		return errors.New("app nil")
	}
	name = strings.TrimSpace(name)
	footer = strings.TrimSpace(footer)
	a.settingsMu.Lock()
	if name != "" {
		a.Name = name
	}
	if footer != "" {
		a.Footer = footer
	}
	if footerEnabled != nil {
		a.FooterEnabled = *footerEnabled
	}
	a.settingsMu.Unlock()
	if name != "" {
		if err := a.SetConfig("bot_name", name); err != nil {
			return err
		}
	}
	if footer != "" {
		if err := a.SetConfig("footer", footer); err != nil {
			return err
		}
	}
	if footerEnabled != nil {
		val := "0"
		if *footerEnabled {
			val = "1"
		}
		if err := a.SetConfig("footer_enabled", val); err != nil {
			return err
		}
	}
	a.logf("BRANDING", "name=%q footer=%q footer_enabled=%v", a.Name, a.Footer, a.FooterEnabled)
	return nil
}
func (a *App) BrandingInfo() (name, footer string, footerEnabled bool) {
	if a == nil {
		return "", "", true
	}
	a.settingsMu.RLock()
	defer a.settingsMu.RUnlock()
	return a.Name, a.Footer, a.FooterEnabled
}
func (a *App) SendPresence(ctx context.Context, state types.Presence) error {
	if a == nil || a.WA == nil || !a.WA.IsConnected() {
		return errors.New("WhatsApp belum terhubung")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return a.WA.SendPresence(ctx, state)
}
