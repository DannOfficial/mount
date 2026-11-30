package plugins

import (
	"context"
	"mountstore/internal/bot/lib"
)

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
