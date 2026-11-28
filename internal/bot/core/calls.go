package core

import (
	"context"
	"errors"

	"github.com/purpshell/meowcaller"
)

// StartCall places a WhatsApp audio or video call through Meowcaller.
// The target may be a phone number in international format.
func (a *App) StartCall(ctx context.Context, target string, video bool) (*meowcaller.Call, error) {
	if a == nil || a.WA == nil {
		return nil, errors.New("WhatsApp client belum diinisialisasi")
	}
	if a.Calls == nil {
		return nil, errors.New("fitur panggilan belum tersedia: Meowcaller upstream belum kompatibel dengan client HyperMeow")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	target = normalizeNumber(target)
	if len(target) < 10 || len(target) > 15 {
		return nil, errors.New("nomor target panggilan tidak valid")
	}
	if !a.WA.IsConnected() {
		return nil, errors.New("WhatsApp belum terhubung")
	}
	if video {
		return a.Calls.CallWithOptions(ctx, target, meowcaller.CallOptions{Video: true})
	}
	return a.Calls.Call(ctx, target)
}

// StartGroupCall starts an audio group call with the supplied phone numbers.
func (a *App) StartGroupCall(ctx context.Context, targets ...string) (*meowcaller.Call, error) {
	if a == nil || a.WA == nil {
		return nil, errors.New("WhatsApp client belum diinisialisasi")
	}
	if a.Calls == nil {
		return nil, errors.New("fitur panggilan belum tersedia: Meowcaller upstream belum kompatibel dengan client HyperMeow")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if !a.WA.IsConnected() {
		return nil, errors.New("WhatsApp belum terhubung")
	}
	if len(targets) == 0 {
		return nil, errors.New("minimal satu target panggilan diperlukan")
	}
	normalized := make([]string, 0, len(targets))
	for _, target := range targets {
		target = normalizeNumber(target)
		if len(target) < 10 || len(target) > 15 {
			return nil, errors.New("salah satu nomor target panggilan tidak valid")
		}
		normalized = append(normalized, target)
	}
	return a.Calls.GroupCall(ctx, normalized...)
}

// OnIncomingCall registers a callback for incoming WhatsApp calls.
// The bot does not answer calls automatically.
func (a *App) OnIncomingCall(handler func(*meowcaller.Call)) error {
	if a == nil || a.Calls == nil {
		return errors.New("fitur panggilan belum tersedia: Meowcaller upstream belum kompatibel dengan client HyperMeow")
	}
	if handler == nil {
		return errors.New("handler panggilan tidak boleh nil")
	}
	a.Calls.OnIncomingCall(handler)
	return nil
}
