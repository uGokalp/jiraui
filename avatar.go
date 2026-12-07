package main

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"

	"kite/internal/shelf"
)

const freshAvatar = 7 * 24 * time.Hour

type avatarBitmap struct {
	rev int
	n   int
	bm  *ui.Bitmap
}

// avatar is a user's picture, downloaded once and kept on this machine for
// a week. Until it arrives, and for Jira's stock pictures, it is nil and
// the avatar shows initials.
func (a *App) avatar(raw string) *ui.Bitmap {
	if raw == "" || a.client == nil || !a.client.CustomAvatar(raw) {
		return nil
	}
	key := "avatar:" + raw
	e, ok := a.fastRead(key, freshAvatar, false)
	if !ok {
		c := a.client
		e = a.read(key, freshAvatar, false, false, func(ctx context.Context, etag string) (shelf.Result, error) {
			b, et, notMod, err := c.Avatar(ctx, raw, etag)
			if err != nil {
				return shelf.Result{}, err
			}
			if notMod {
				return shelf.Result{NotModified: true, ETag: et}, nil
			}
			return shelf.Result{Body: b, ETag: et}, nil
		})
	}
	if len(e.Body) == 0 {
		return nil
	}
	if d, ok := a.avatars[raw]; ok && d.rev == e.Rev && d.n == len(e.Body) {
		return d.bm
	}
	bm, err := ui.DecodeBitmapScaled(e.Body, 96)
	if err != nil {
		bm = nil
	}
	if a.avatars == nil {
		a.avatars = map[string]avatarBitmap{}
	}
	a.avatars[raw] = avatarBitmap{rev: e.Rev, n: len(e.Body), bm: bm}
	return bm
}
