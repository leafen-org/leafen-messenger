package messenger

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"sync"

	"golang.org/x/image/draw"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A picture that stays (files_staying.go) is seen as its colours alone: drawn
// blurredSide pixels a side here, before it goes out, and as large as it is by
// the screens. One that can't be drawn small is a plain grey.

const (
	blurredSide = 16
	// blurredMost is the largest picture read to be drawn small, in bytes, and
	// blurredKept how many drawn are held for the next to ask.
	blurredMost = 64 << 20
	blurredKept = 4096
)

// blurredPictures are those drawn, by the file and its bytes.
type blurredPictures struct {
	mu    sync.Mutex
	drawn map[string][]byte
	// turns lets a few be drawn at a time: each is read whole.
	turns chan struct{}
}

func newBlurredPictures() *blurredPictures {
	return &blurredPictures{drawn: map[string][]byte{}, turns: make(chan struct{}, 2)}
}

func (pictures *blurredPictures) known(key string) ([]byte, bool) {
	pictures.mu.Lock()
	defer pictures.mu.Unlock()
	drawn, ok := pictures.drawn[key]
	return drawn, ok
}

// blurred is a picture's PNG drawn small, or an error where its bytes can't be
// read now.
func (w *web) blurred(ctx context.Context, data *store.Store, file store.File) ([]byte, error) {
	key := file.ID + ":" + file.StoredKey
	if drawn, ok := w.blurs.known(key); ok {
		return drawn, nil
	}
	select {
	case w.blurs.turns <- struct{}{}:
		defer func() { <-w.blurs.turns }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if drawn, ok := w.blurs.known(key); ok {
		return drawn, nil
	}
	from, _, err := w.bytesOf(ctx, data, file)
	if err != nil {
		return nil, err
	}
	defer from.Close()
	read, err := io.ReadAll(io.LimitReader(from, blurredMost+1))
	if err != nil {
		return nil, err
	}
	drawn := small(read)
	w.blurs.mu.Lock()
	defer w.blurs.mu.Unlock()
	if len(w.blurs.drawn) >= blurredKept {
		clear(w.blurs.drawn)
	}
	w.blurs.drawn[key] = drawn
	return drawn, nil
}

// small is a picture drawn blurredSide pixels along its longer side.
func small(read []byte) []byte {
	var drawn draw.Image = image.NewRGBA(image.Rect(0, 0, 1, 1))
	drawn.Set(0, 0, color.Gray{0xdd})
	if len(read) <= blurredMost {
		if picture, _, err := decodeWithin(read); err == nil {
			size := picture.Bounds()
			wide, high := size.Dx(), size.Dy()
			longer := max(wide, high)
			to := image.Rect(0, 0, max(1, wide*min(blurredSide, longer)/longer), max(1, high*min(blurredSide, longer)/longer))
			drawn = image.NewRGBA(to)
			draw.BiLinear.Scale(drawn, to, picture, size, draw.Src, nil)
		}
	}
	var written bytes.Buffer
	_ = png.Encode(&written, drawn)
	return written.Bytes()
}

// serveBlurred answers a picture that stays with that of its colours.
func (w *web) serveBlurred(response http.ResponseWriter, request *http.Request, data *store.Store, file store.File) {
	drawn, err := w.blurred(request.Context(), data, file)
	if err != nil {
		http.NotFound(response, request)
		return
	}
	header := response.Header()
	header.Set("Content-Type", "image/png")
	header.Set("Cache-Control", "private, no-store")
	header.Set("X-Content-Type-Options", "nosniff")
	_, _ = response.Write(drawn)
}
