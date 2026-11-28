package plugins

import (
	"context"

	"mountstore/internal/bot/lib"
)

// init re-wires the libInstagramStalk / libTikTokStalk wrappers in features.go
// to call the actual lib package. We can't import lib from features.go without
// a cycle so we keep the wrappers and override them through a small indirection.
func init() {
	libInstagramStalk = func(ctx context.Context, handle string) (string, error) {
		res, err := lib.InstagramStalkAccount(ctx, handle)
		if err != nil {
			return "", err
		}
		return lib.InstagramFormatStalk(res), nil
	}
	libTikTokStalk = func(ctx context.Context, handle string) (string, error) {
		res, err := lib.TikTokStalkAccount(ctx, handle)
		if err != nil {
			return "", err
		}
		return lib.TikTokFormatStalk(res), nil
	}
}
