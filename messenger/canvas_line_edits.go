package messenger

import (
	"context"
	"errors"

	"leafen.org/leafen/leafen-messenger/messenger/canvasdoc"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// sectionEdit is who last edited one line of a canvas, and when; nil where
// it isn't known — a line no one touched since the messenger keeps it — or
// the canvas has no such line.
func (w *web) sectionEdit(ctx context.Context, me caller, file store.File, section string) (*canvasSectionEditWire, error) {
	w.canvases.settled(ctx, file.ID)
	edit, err := me.data.CanvasLineEdit(ctx, file.PK, section)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if edit.Made {
		// The canvas's making is every line's that has no edit of its own: only
		// what is a line of it is answered for.
		state, err := me.data.CanvasState(ctx, file.PK)
		if err != nil {
			return nil, goneCanvas(err)
		}
		canvas, err := canvasdoc.Read(state)
		if err != nil {
			return nil, err
		}
		if _, there := canvasdoc.Lines(canvas.Blocks)[section]; !there {
			return nil, nil
		}
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{edit.By})
	if err != nil {
		return nil, err
	}
	person, known := people[edit.By]
	if !known {
		return nil, nil
	}
	return &canvasSectionEditWire{ID: section, Updated: edit.At, UpdatedBy: person.ID}, nil
}
