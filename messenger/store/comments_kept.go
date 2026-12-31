package store

import (
	"context"
	"encoding/json"
	"time"
)

// What is said of a canvas or a list may be deleted or changed under a hold,
// as a message may, and leaves whoever reads it at once; what it said stays
// here for the export of a case, as a message's does in message_edits.

// stepCommentsKept keeps what comments said before they were changed or
// deleted, while a hold covers them, with who did it and when. One whose
// comment is gone names it alone: neither it nor its thread is there to be
// referred to. Files are the numbers of those in it.
const stepCommentsKept = `
CREATE TABLE file_comments_kept (
	id INTEGER PRIMARY KEY,
	comment TEXT NOT NULL,
	file INTEGER NOT NULL REFERENCES files(pk) ON DELETE CASCADE,
	anchor TEXT NOT NULL,
	quote TEXT NOT NULL,
	thread TEXT NOT NULL,
	user INTEGER NOT NULL REFERENCES users(pk),
	text TEXT NOT NULL,
	blocks TEXT NOT NULL,
	files TEXT NOT NULL DEFAULT '[]',
	created_at INTEGER NOT NULL,
	until INTEGER NOT NULL,
	by INTEGER REFERENCES users(pk),
	deleted INTEGER NOT NULL
) STRICT;
CREATE INDEX file_comments_kept_file ON file_comments_kept(file, created_at, id);
`

// heldComment says whether a hold in force covers a comment, c: one its
// custodian wrote in its span, or one on a canvas or a list it covers.
var heldComment = `(EXISTS (SELECT 1 FROM legal_holds AS h JOIN legal_hold_custodians AS k ON k.hold = h.id
		WHERE h.released_at IS NULL AND k.user = c.user AND h.org = (SELECT org FROM files WHERE pk = c.file)
			AND (h.starts_at IS NULL OR c.created_at >= h.starts_at * 1000) AND (h.ends_at IS NULL OR c.created_at < h.ends_at * 1000))
	OR EXISTS (SELECT 1 FROM files AS f WHERE f.pk = c.file AND ` + heldFile + `))`

// keepComments keeps what the comments a condition is true of (said of the
// comment, c) say, those a hold covers, before they are changed or deleted by
// someone (0 for nobody: they go with their canvas).
func (w *Writer) keepComments(which string, by int64, at time.Time, deleted bool, args ...any) error {
	_, err := w.exec(`INSERT INTO file_comments_kept (comment, file, anchor, quote, thread, user, text, blocks, files, created_at, until, by, deleted)
		SELECT c.id, c.file, c.anchor, c.quote, ifnull(c.thread, ''), c.user, c.text, c.blocks,
			(SELECT json_group_array(file) FROM (SELECT file FROM comment_files WHERE comment = c.id ORDER BY place)), c.created_at, ?, nullif(?, 0), ?
		FROM file_comments AS c WHERE `+which+` AND `+heldComment+` ORDER BY c.created_at, c.id`, append([]any{at.UnixMilli(), by, deleted}, args...)...)
	return err
}

// DropReleasedComments lets go of what holds that are no longer kept of
// comments, some at once, and says how much went.
func (w *Writer) DropReleasedComments(limit int) (int64, error) {
	result, err := w.exec(`DELETE FROM file_comments_kept WHERE id IN (SELECT c.id FROM file_comments_kept AS c WHERE NOT `+heldComment+` LIMIT ?)`, limit)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// CommentKept is what a comment said until a time, when someone (By, 0 for
// nobody) changed or deleted it.
type CommentKept struct {
	Comment
	Files   []int64
	Until   int64
	By      int64
	Deleted bool
}

// CommentsKept are what a canvas's or a list's comments said before they were
// changed or deleted, as far as is kept, the oldest first.
func (store *Store) CommentsKept(ctx context.Context, file int64) ([]CommentKept, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT comment, file, anchor, quote, thread, user, text, blocks, files, created_at, until, ifnull(by, 0), deleted
		FROM file_comments_kept WHERE file = ? ORDER BY created_at, comment, id`, file)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	kept := []CommentKept{}
	for rows.Next() {
		one, files := CommentKept{}, ""
		if err := rows.Scan(&one.ID, &one.File, &one.Anchor, &one.Quote, &one.Thread, &one.User, &one.Text, &one.Blocks, &files, &one.CreatedAt, &one.Until, &one.By, &one.Deleted); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(files), &one.Files); err != nil {
			return nil, err
		}
		kept = append(kept, one)
	}
	return kept, rows.Err()
}
