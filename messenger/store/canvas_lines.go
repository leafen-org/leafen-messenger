package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// stepCanvasLines keeps who last edited each line of a canvas, and when: a
// row for a line written since it was so, by its section's ID, and one for
// all those it was made with (section ""). A line of a canvas from before,
// not edited since, has none: who wrote it isn't known.
const stepCanvasLines = `
CREATE TABLE canvas_lines (
	canvas INTEGER NOT NULL REFERENCES canvases(file) ON DELETE CASCADE,
	section TEXT NOT NULL,
	edited_by INTEGER NOT NULL REFERENCES users(pk),
	edited_at INTEGER NOT NULL,
	PRIMARY KEY (canvas, section)
) STRICT, WITHOUT ROWID;
`

// LineEdit is who last edited a line of a canvas, and when.
type LineEdit struct {
	By int64
	At int64
	// Made says the line is as the canvas was made with it.
	Made bool
}

// CanvasLineEdit is a line's last edit as it is kept: its own, or — for a
// line not edited since — that the canvas was made; ErrNotFound for one
// whose nobody knows.
func (store *Store) CanvasLineEdit(ctx context.Context, canvas int64, section string) (LineEdit, error) {
	edit := LineEdit{}
	err := store.db.QueryRowContext(ctx, `SELECT edited_by, edited_at, section = '' FROM canvas_lines WHERE canvas = ? AND section IN (?, '') ORDER BY section DESC LIMIT 1`,
		canvas, section).Scan(&edit.By, &edit.At, &edit.Made)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return edit, err
}

// SettledCanvas is a canvas's document as it was last settled, its newest
// version; one never settled, as it was made.
func (store *Store) SettledCanvas(ctx context.Context, canvas int64) ([]byte, error) {
	var state []byte
	err := store.db.QueryRowContext(ctx, `SELECT ifnull((SELECT state FROM canvas_versions WHERE canvas = c.file AND base IS NULL ORDER BY version DESC LIMIT 1), c.state)
		FROM canvases AS c WHERE c.file = ?`, canvas).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return state, err
}

// CanvasMadeBy keeps that every line a new canvas has is its maker's.
func (w *Writer) CanvasMadeBy(canvas, by int64, at time.Time) error {
	_, err := w.exec(`INSERT INTO canvas_lines (canvas, section, edited_by, edited_at) VALUES (?, '', ?, ?)`, canvas, by, at.Unix())
	return err
}

// CanvasLinesEdited keeps who edited some lines of a canvas, and forgets
// those that are gone.
func (w *Writer) CanvasLinesEdited(canvas int64, edited, gone []string, by, at int64) error {
	for _, section := range gone {
		if _, err := w.exec(`DELETE FROM canvas_lines WHERE canvas = ? AND section = ?`, canvas, section); err != nil {
			return err
		}
	}
	for _, section := range edited {
		if _, err := w.exec(`INSERT INTO canvas_lines (canvas, section, edited_by, edited_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (canvas, section) DO UPDATE SET edited_by = excluded.edited_by, edited_at = excluded.edited_at`, canvas, section, by, at); err != nil {
			return err
		}
	}
	return nil
}
