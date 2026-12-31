package messenger

import (
	"context"
	"errors"
	"fmt"

	"github.com/reearth/ygo/crdt"
	ygowebsocket "github.com/reearth/ygo/provider/websocket"

	"leafen.org/leafen/leafen-messenger/messenger/canvasdoc"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What the messenger's file can't take — a disk with no room, a file held by
// something else — isn't lost of a canvas, and isn't said to be kept:
//
//   - what people write in it waits in its room, which goes on taking it and
//     is tried again until it is kept, whoever has left by then; its screens
//     are told (canvasUnsavedFrame) and say so;
//   - what the server changes in it itself, for a call, an app or a workflow,
//     is kept first and then brought in (edit): refused, it changed nothing,
//     and asked again is in it once.

// canvasUnsavedFrame is the tag of the frame that tells a canvas's screens
// that what they wrote isn't kept yet, "unsaved", or is, "saved" (canvas/unsaved.ts).
const canvasUnsavedFrame = ygowebsocket.ServerFrameTagMin

var errCanvasNotKept = errors.New("messenger: a canvas's changes aren't kept yet")

// noteStore remembers why what a canvas's room took couldn't be kept, until
// it is.
func (rooms *canvasRooms) noteStore(id string, err error) {
	rooms.mu.Lock()
	defer rooms.mu.Unlock()
	if err == nil {
		delete(rooms.refused, id)
	} else {
		rooms.refused[id] = err
	}
}

// keepNow has what a canvas's room took kept at once, and answers why it
// couldn't be.
func (rooms *canvasRooms) keepNow(ctx context.Context, id string) error {
	if rooms.server.FlushRoom(ctx, id) {
		return nil
	}
	rooms.mu.Lock()
	cause := rooms.refused[id]
	rooms.mu.Unlock()
	if cause == nil {
		return errors.Join(errCanvasNotKept, ctx.Err())
	}
	return fmt.Errorf("%w: %w", errCanvasNotKept, cause)
}

// edit has the server change a canvas's document as someone, or as nobody
// (0), and says whether anything in it changed: change makes it in a copy of
// it as it stands, what its room took last in it; that is kept, and then
// brought into the room, so whoever has it open sees it at once.
// store.ErrNotFound for a canvas no longer there.
func (rooms *canvasRooms) edit(ctx context.Context, data *store.Store, file store.File, by int64, change func(*crdt.Doc) error) (bool, error) {
	// What others wrote is kept, and theirs, before it: first with its screens
	// writing on, however long that takes, and then once more with none.
	before := func() error {
		if err := rooms.keepNow(ctx, file.ID); err != nil {
			return err
		}
		rooms.settleOthers(ctx, data, file, by)
		return nil
	}
	if err := before(); err != nil {
		return false, err
	}
	size := rooms.sizeOf(file.ID)
	size.edit.Lock()
	defer size.edit.Unlock()
	if err := before(); err != nil {
		return false, err
	}
	state, err := data.CanvasState(ctx, file.PK)
	if err != nil {
		return false, err
	}
	doc, updates := crdt.New(), [][]byte{}
	if size.writer != 0 {
		doc = crdt.New(crdt.WithClientID(size.writer))
	}
	if err := crdt.ApplyUpdateV1(doc, state, nil); err != nil {
		return false, err
	}
	if canvasdoc.Measure(doc).Deep > canvasdoc.Deepest {
		return false, canvasdoc.ErrTooDeep
	}
	size.writer = doc.ClientID()
	doc.OnUpdate(func(update []byte, _ any) { updates = append(updates, update) })
	if err := change(doc); err != nil || len(updates) == 0 {
		return false, err
	}
	if err := data.Write(ctx, func(w *store.Writer) error {
		return w.AddCanvasUpdates(file.PK, updates, by, rooms.web.now())
	}); err != nil {
		return false, err
	}
	// How large it is now is measured as a screen's next edit comes.
	rooms.keepSize(size, canvasdoc.Size{}, false)
	for _, update := range updates {
		if err := rooms.server.ApplyStored(context.WithoutCancel(ctx), file.ID, update); err != nil {
			// It is kept: a room begun anew reads it. Closing this one waits for
			// its screens' edits, which wait for this.
			guard.Failed("canvas change brought into its room", err)
			guard.Go("canvas room closed to be read again", func() { rooms.close(file.ID) })
			break
		}
	}
	rooms.noteEdit(file.ID, by)
	return true, nil
}

// sayLost says in the server's output which canvases' text went with their
// rooms, closed as the server stops: it was in the server's memory alone.
func (rooms *canvasRooms) sayLost() {
	rooms.mu.Lock()
	defer rooms.mu.Unlock()
	for id, err := range rooms.refused {
		guard.Logged().Error("messenger: a canvas's text is lost as the server stops: it couldn't be saved", "canvas", id, "error", err)
	}
	clear(rooms.refused)
}
