package store

import "context"

// FilePlace is where a file shows: a message it is on (TS), or a
// conversation's tab it is (TS 0).
type FilePlace struct {
	Conversation int64
	TS           int64
}

// shownOn is each message a file, s.file, shows on: one that was deleted has it
// no more, though what was on it is still known to a hold.
const shownOn = `file_shares AS s JOIN messages AS m ON m.conversation = s.conversation AND m.ts = s.ts AND m.deleted_at IS NULL`

// FilePlaces are where a file shows — the messages it is on, then the tabs
// it is —, the oldest first.
func (store *Store) FilePlaces(ctx context.Context, file int64, id string) ([]FilePlace, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT conversation, ts FROM (
			SELECT s.conversation, s.ts, s.shared_at AS at FROM `+shownOn+` WHERE s.file = ?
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

// FileStands are the conversations a file is read by way of: those with a
// message it was on, deleted since or not — who reads there opens it still —,
// those it was given to, the one it is the own one of, and those it is a tab of.
func (store *Store) FileStands(ctx context.Context, file int64, id string) ([]int64, error) {
	return store.numbers(ctx, `SELECT conversation FROM file_shares WHERE file = ?1
		UNION SELECT conversation FROM file_access WHERE file = ?1 AND conversation IS NOT NULL
		UNION SELECT home FROM files WHERE pk = ?1 AND home IS NOT NULL
		UNION SELECT conversation FROM conversation_tabs WHERE target = ?2`, file, id)
}

// StandsElsewhere says whether a file is anywhere but on one message: on
// another that is still there, a tab, waiting in one still to be sent, in a
// canvas, a list or a comment, or given to someone. Its owner is told so, never
// where: they may not read all of those.
func (store *Store) StandsElsewhere(ctx context.Context, file File, conversation, ts int64) (bool, error) {
	var stands bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM `+shownOn+`
			WHERE s.file = ?1 AND NOT (s.conversation = ?3 AND s.ts = ?4))
		OR EXISTS (SELECT 1 FROM conversation_tabs WHERE target = ?2)
		OR EXISTS (SELECT 1 FROM scheduled_files AS w JOIN scheduled_messages AS s ON s.id = w.scheduled WHERE w.file = ?1 AND s.sent_ts IS NULL AND s.deleted_at IS NULL)
		OR EXISTS (SELECT 1 FROM canvas_files AS h JOIN files AS k ON k.pk = h.canvas WHERE h.file = ?1 AND k.deleted_at IS NULL)
		OR EXISTS (SELECT 1 FROM list_files AS h JOIN list_items AS i ON i.pk = h.item JOIN files AS k ON k.pk = i.list WHERE h.file = ?1 AND k.deleted_at IS NULL)
		OR EXISTS (SELECT 1 FROM comment_files WHERE file = ?1)
		OR EXISTS (SELECT 1 FROM file_access WHERE file = ?1 AND user IS NOT NULL)`, file.PK, file.ID, conversation, ts).Scan(&stands)
	return stands, err
}
