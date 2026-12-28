package store

import "context"

// FilePlace is where a file shows: a message it is on (TS), or a
// conversation's tab it is (TS 0).
type FilePlace struct {
	Conversation int64
	TS           int64
}

// FilePlaces are where a file shows — the messages it is on, then the tabs
// it is —, the oldest first.
func (store *Store) FilePlaces(ctx context.Context, file int64, id string) ([]FilePlace, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT conversation, ts FROM (
			SELECT conversation, ts, shared_at AS at FROM file_shares WHERE file = ?
			UNION ALL SELECT conversation, 0, created_at FROM conversation_tabs WHERE target = ?)
		ORDER BY at`, file, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	places := []FilePlace{}
	for rows.Next() {
		place := FilePlace{}
		if err := rows.Scan(&place.Conversation, &place.TS); err != nil {
			return nil, err
		}
		places = append(places, place)
	}
	return places, rows.Err()
}

// StandsElsewhere says whether a file is anywhere but on one message: on
// another that is still there, a tab, waiting in one still to be sent, in a
// canvas, a list or a comment, or given to someone. Its owner is told so, never
// where: they may not read all of those.
func (store *Store) StandsElsewhere(ctx context.Context, file File, conversation, ts int64) (bool, error) {
	var stands bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM file_shares AS s JOIN messages AS m ON m.conversation = s.conversation AND m.ts = s.ts
			WHERE s.file = ?1 AND m.deleted_at IS NULL AND NOT (s.conversation = ?3 AND s.ts = ?4))
		OR EXISTS (SELECT 1 FROM conversation_tabs WHERE target = ?2)
		OR EXISTS (SELECT 1 FROM scheduled_files AS w JOIN scheduled_messages AS s ON s.id = w.scheduled WHERE w.file = ?1 AND s.sent_ts IS NULL AND s.deleted_at IS NULL)
		OR EXISTS (SELECT 1 FROM canvas_files AS h JOIN files AS k ON k.pk = h.canvas WHERE h.file = ?1 AND k.deleted_at IS NULL)
		OR EXISTS (SELECT 1 FROM list_files AS h JOIN list_items AS i ON i.pk = h.item JOIN files AS k ON k.pk = i.list WHERE h.file = ?1 AND k.deleted_at IS NULL)
		OR EXISTS (SELECT 1 FROM comment_files WHERE file = ?1)
		OR EXISTS (SELECT 1 FROM file_access WHERE file = ?1 AND user IS NOT NULL)`, file.PK, file.ID, conversation, ts).Scan(&stands)
	return stands, err
}
