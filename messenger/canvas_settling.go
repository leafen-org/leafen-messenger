package messenger

import (
	"bytes"
	"context"
	"sync"
	"time"

	"leafen.org/leafen/internal/searchengine"
	"leafen.org/leafen/leafen-messenger/messenger/canvasdoc"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// settleAfter is how long after an edit a canvas's title and words are read
// again from its document.
const settleAfter = time.Second

// canvasTurn is one canvas's settling, and how many wait for it or have it.
type canvasTurn struct {
	sync.Mutex
	taken int
}

// settleSoon reads a canvas's title and words again a moment after an edit;
// edits coming one after another are read together, at most settleAfter
// after the first.
func (rooms *canvasRooms) settleSoon(id string) {
	rooms.mu.Lock()
	defer rooms.mu.Unlock()
	if rooms.settling[id] == nil {
		rooms.settling[id] = guard.After(settleAfter, "canvas settled", func() { rooms.settle(id) })
	}
}

// settleOthers settles a canvas at once before a person's edit comes after
// someone else's, so the version the other was making stays theirs.
func (rooms *canvasRooms) settleOthers(ctx context.Context, data *store.Store, file store.File, by int64) {
	if by == 0 {
		return
	}
	if record, err := data.CanvasOf(ctx, file.PK); err == nil && record.EditedBy != 0 && record.EditedBy != by {
		rooms.settle(file.ID)
	}
}

// settle reads what a canvas's document says of itself — its title, its
// words, which of its lines were edited — and keeps it with its file,
// telling whoever it reaches when the title changed, and whoever has it on
// their screen when it begins otherwise.
func (rooms *canvasRooms) settle(id string) { rooms.settleAs(id, true) }

// settleAs settles a canvas, its lines that say something else since the
// last time edited by who edited it last — or by nobody, for what the server
// changed on its own (edited).
func (rooms *canvasRooms) settleAs(id string, edited bool) {
	defer rooms.settleTurn(id)()
	rooms.mu.Lock()
	if timer := rooms.settling[id]; timer != nil {
		timer.Stop()
		delete(rooms.settling, id)
	}
	rooms.mu.Unlock()
	data := rooms.web.service.Data()
	if data == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	file, err := data.FileByID(ctx, id)
	if err != nil || file.Deleted {
		return
	}
	record, state, err := canvasEdited(ctx, data, file.PK)
	if err != nil {
		return
	}
	canvas, err := canvasdoc.Read(state)
	if err != nil {
		return
	}
	standing, _, err := filesStanding(ctx, data, file, canvas, record.EditedBy)
	if err != nil {
		return
	}
	lines, gone, begins, err := linesEdited(ctx, data, file.PK, state, canvas)
	guard.Failed("whose a canvas's lines are", err)
	if !edited || record.EditedBy == 0 {
		lines = nil
	}
	title, words, renamed := canvasdoc.TitleText(canvas.Title), canvasdoc.Words(canvas.Blocks), false
	rooms.tellMentions(ctx, data, file, canvas, record.EditedBy)
	alerts, err := rooms.web.canvasCaught(ctx, data, file, record.EditedBy, record.Words, words)
	guard.Failed("canvas looked over", err)
	searchengine.LoadKoreanFor(title, words)
	if err := data.Write(ctx, func(w *store.Writer) error {
		if renamed, err = w.SettleCanvas(file.PK, title, words, state, time.Unix(record.EditedAt, 0)); err != nil {
			return err
		}
		if err := w.HoldInCanvas(file.PK, standing); err != nil {
			return err
		}
		if err := w.CanvasLinesEdited(file.PK, lines, gone, record.EditedBy, record.EditedAt); err != nil {
			return err
		}
		return keepCaught(w, file, alerts)
	}); err != nil {
		return
	}
	if len(alerts) > 0 {
		rooms.web.fileCaught(ctx, data, file, alerts)
	}
	// Apps hear every change of it, as Slack's file_change; the screens, a
	// new title.
	var accounts []string
	if renamed {
		if accounts, err = data.FileAccounts(ctx, file.PK); err != nil {
			accounts = nil
		}
	}
	said := rooms.web.fileSaid(fileChangeEvent, id)
	said.File.Title = &title
	changed := fileEvent(said)
	rooms.web.placeFileEvent(ctx, data, file, "", nil, changed)
	rooms.web.live.Send(accounts, changed)
	if renamed {
		rooms.web.tellServers(ctx, data, id, changed)
	}
	if begins {
		rooms.web.tellWatching(ctx, data, file, fileEvent(fileEventWire{Type: canvasChangedEvent, FileID: id}))
	}
}

// settleTurn has a canvas settled one time after another, each from where
// the last one left it, until the function it answers is called.
func (rooms *canvasRooms) settleTurn(id string) (done func()) {
	rooms.mu.Lock()
	turn := rooms.turns[id]
	if turn == nil {
		turn = &canvasTurn{}
		rooms.turns[id] = turn
	}
	turn.taken++
	rooms.mu.Unlock()
	turn.Lock()
	return func() {
		turn.Unlock()
		rooms.mu.Lock()
		defer rooms.mu.Unlock()
		if turn.taken--; turn.taken == 0 {
			delete(rooms.turns, id)
		}
	}
}

// settled has what was just written in a canvas settled: once it answers,
// what is kept beside its document says it too.
func (rooms *canvasRooms) settled(ctx context.Context, id string) {
	rooms.server.FlushRoom(ctx, id)
	rooms.mu.Lock()
	waits := rooms.settling[id] != nil
	rooms.mu.Unlock()
	if waits {
		rooms.settle(id)
	} else {
		// One under way ends first.
		rooms.settleTurn(id)()
	}
}

// canvasEdited is a canvas's document and who edited it last: all of it that
// isn't settled yet is theirs, for another's edit has it settled before
// (settleOthers). One kept while it was read has it read again.
func canvasEdited(ctx context.Context, data *store.Store, canvas int64) (store.Canvas, []byte, error) {
	record, err := data.CanvasOf(ctx, canvas)
	for {
		if err != nil {
			return record, nil, err
		}
		state, err := data.CanvasState(ctx, canvas)
		if err != nil {
			return record, nil, err
		}
		after, err := data.CanvasOf(ctx, canvas)
		if err != nil || after.EditedBy == record.EditedBy {
			return record, state, err
		}
		record = after
	}
}

// linesEdited are the lines of a canvas that say something else than when it
// was last settled, and those gone since; and whether it begins otherwise, as
// its cards draw it.
func linesEdited(ctx context.Context, data *store.Store, canvas int64, state []byte, now canvasdoc.Canvas) (edited, gone []string, begins bool, err error) {
	before, err := data.SettledCanvas(ctx, canvas)
	if err != nil || bytes.Equal(before, state) {
		return nil, nil, false, err
	}
	was, err := canvasdoc.Read(before)
	if err != nil {
		return nil, nil, false, err
	}
	edited, gone = canvasdoc.Edited(was.Blocks, now.Blocks)
	return edited, gone, !canvasdoc.SameBeginning(was.Blocks, now.Blocks), nil
}
