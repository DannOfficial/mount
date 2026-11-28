package core

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"

	whatsmeow "github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
)

// SendMediaBytes uploads plaintext using HyperMeow's real MediaType constants.
// Do not pass "image"/"video"/"audio" to Upload: those are MIME categories,
// while Upload requires WhatsApp's key-derivation labels (MediaImage, etc.).
func (a *App) SendMediaBytes(ctx context.Context, chat types.JID, data []byte, mimeType, caption, fileName string) error {
	if a == nil || a.WA == nil || !a.WA.IsConnected() {
		return errors.New("WhatsApp belum terhubung")
	}
	if len(data) == 0 {
		return errors.New("data media kosong")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	contentType := normalizeMediaMIME(mimeType, fileName, data)
	kind := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))

	var (
		uploadType  whatsmeow.MediaType
		messageName string
	)
	switch {
	case strings.HasPrefix(kind, "image/"):
		uploadType, messageName = whatsmeow.MediaImage, "ImageMessage"
	case strings.HasPrefix(kind, "video/"):
		uploadType, messageName = whatsmeow.MediaVideo, "VideoMessage"
	case strings.HasPrefix(kind, "audio/"):
		uploadType, messageName = whatsmeow.MediaAudio, "AudioMessage"
	default:
		uploadType, messageName = whatsmeow.MediaDocument, "DocumentMessage"
	}

	uploadResp, err := a.WA.Upload(ctx, data, uploadType)
	if err != nil {
		return fmt.Errorf("upload %s gagal (mime=%s, bytes=%d): %w", uploadType, contentType, len(data), err)
	}
	if strings.TrimSpace(uploadResp.URL) == "" || strings.TrimSpace(uploadResp.DirectPath) == "" {
		return errors.New("upload WhatsApp tidak mengembalikan URL/direct path media yang valid")
	}

	// Build the concrete protobuf sub-message while tolerating minor generated
	// field differences between HyperMeow revisions.
	message := &waE2E.Message{}
	messageValue := reflect.ValueOf(message).Elem()
	mediaField := messageValue.FieldByName(messageName)
	if !mediaField.IsValid() || mediaField.Kind() != reflect.Pointer || mediaField.Type().Elem().Kind() != reflect.Struct {
		return fmt.Errorf("protobuf WhatsApp tidak memiliki field %s", messageName)
	}
	mediaValue := reflect.New(mediaField.Type().Elem()).Elem()

	setProtoField(mediaValue, "URL", reflect.ValueOf(uploadResp.URL))
	setProtoField(mediaValue, "DirectPath", reflect.ValueOf(uploadResp.DirectPath))
	setProtoField(mediaValue, "MediaKey", reflect.ValueOf(uploadResp.MediaKey))
	setProtoField(mediaValue, "FileEncSHA256", reflect.ValueOf(uploadResp.FileEncSHA256))
	setProtoField(mediaValue, "FileSHA256", reflect.ValueOf(uploadResp.FileSHA256))
	setProtoField(mediaValue, "FileLength", reflect.ValueOf(uploadResp.FileLength))
	setProtoField(mediaValue, "Mimetype", reflect.ValueOf(contentType))
	setProtoField(mediaValue, "Caption", reflect.ValueOf(caption))
	setProtoField(mediaValue, "FileName", reflect.ValueOf(fileName))
	setProtoField(mediaValue, "Title", reflect.ValueOf(fileName))
	setProtoField(mediaValue, "PTT", reflect.ValueOf(false))
	setProtoField(mediaValue, "Ptt", reflect.ValueOf(false))

	mediaField.Set(mediaValue.Addr())
	sendResp, sendErr := a.WA.SendMessage(ctx, chat, message)
	if sendErr != nil {
		a.logf("SEND", "media send failed chat=%s mime=%s bytes=%d: %v", chat, contentType, len(data), sendErr)
		return fmt.Errorf("upload berhasil tetapi pengiriman pesan media gagal: %w", sendErr)
	}
	a.logf("SEND", "media accepted by WhatsApp server chat=%s id=%s mime=%s bytes=%d", chat, sendResp.ID, contentType, len(data))
	return nil
}

func normalizeMediaMIME(input, fileName string, data []byte) string {
	if parsed, _, err := mime.ParseMediaType(strings.TrimSpace(input)); err == nil && parsed != "" && parsed != "application/octet-stream" {
		return parsed
	}
	if ext := strings.ToLower(filepath.Ext(fileName)); ext != "" {
		if guessed := mime.TypeByExtension(ext); guessed != "" {
			if parsed, _, err := mime.ParseMediaType(guessed); err == nil && parsed != "" {
				return parsed
			}
		}
	}
	if len(data) > 0 {
		if detected, _, err := mime.ParseMediaType(http.DetectContentType(data)); err == nil && detected != "" {
			return detected
		}
	}
	if parsed, _, err := mime.ParseMediaType(strings.TrimSpace(input)); err == nil && parsed != "" {
		return parsed
	}
	return "application/octet-stream"
}

func setProtoField(dst reflect.Value, name string, src reflect.Value) {
	field := dst.FieldByName(name)
	if !field.IsValid() || !field.CanSet() || !src.IsValid() {
		return
	}
	// Preserve byte slices as slices; dereference ordinary pointer values.
	if src.Kind() == reflect.Pointer || src.Kind() == reflect.Interface {
		if src.IsNil() {
			return
		}
		src = src.Elem()
	}
	if field.Kind() == reflect.Pointer {
		if src.Type().AssignableTo(field.Type().Elem()) {
			p := reflect.New(field.Type().Elem())
			p.Elem().Set(src)
			field.Set(p)
		} else if src.Type().ConvertibleTo(field.Type().Elem()) {
			p := reflect.New(field.Type().Elem())
			p.Elem().Set(src.Convert(field.Type().Elem()))
			field.Set(p)
		}
		return
	}
	if src.Type().AssignableTo(field.Type()) {
		field.Set(src)
	} else if src.Type().ConvertibleTo(field.Type()) {
		field.Set(src.Convert(field.Type()))
	}
}
