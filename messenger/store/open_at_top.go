package store

import (
	"context"
	"encoding/json"
)

// Whom a canvas or a list at a conversation's top is named to. Its tab is
// told to whoever may open it (MayReadFile), one by one. What is said to
// all of a conversation at once — the line telling a canvas there was updated,
// the word another server is sent of it — names it only where the
// conversation has it: everyone who reads that may open it.

// openToPlace says that everyone who reads a conversation (its row at place)
// may open a canvas or a list (its file's at said): it is the conversation's own
// or was given to it; everyone in the organization may open it, and the
// conversation is shared with no other; or only its members read the
// conversation, and it was given to each of them.
const openToPlace = `(said.home IS place.pk
	OR EXISTS (SELECT 1 FROM file_access AS let WHERE let.file = said.pk AND let.conversation = place.pk)
	OR said.everyone != '' AND place.host_server IS NULL AND NOT EXISTS (SELECT 1 FROM connect_invites AS other WHERE other.conversation = place.pk AND other.status = 'approved')
	OR place.kind != 'public' AND NOT EXISTS (SELECT 1 FROM conversation_members AS one WHERE one.conversation = place.pk AND one.user IS NOT said.user
		AND NOT EXISTS (SELECT 1 FROM file_access AS let WHERE let.file = said.pk AND let.user = one.user)))`

// shutThere says, of a canvas or a list another server keeps, that its tab in a
// conversation kept here is shut: its server said the conversation doesn't have
// it (ShutTabs).
const shutThere = `EXISTS (SELECT 1 FROM conversation_tabs AS top WHERE top.conversation = place.pk AND top.target = said.id AND top.hidden = 1)`

// namesShut says, of a message at m, that it tells of a canvas those who read
// it can't all open: it is read without the canvas's title.
const namesShut = `(m.subtype = 'canvas_update' AND json_valid(m.metadata) AND EXISTS (SELECT 1 FROM files AS said, conversations AS place
	WHERE said.id = m.metadata ->> '$.canvas' AND place.pk = m.conversation AND (said.hidden = 1
		OR CASE WHEN EXISTS (SELECT 1 FROM remote_canvases WHERE file = said.id) THEN ` + shutThere + ` ELSE NOT ` + openToPlace + ` END)))`

// OpenTo says whether everyone who reads a conversation may open a canvas or
// a list.
func (store *Store) OpenTo(ctx context.Context, file, conversation int64) (bool, error) {
	var open bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files AS said, conversations AS place WHERE said.pk = ? AND place.pk = ? AND `+openToPlace+`)`,
		file, conversation).Scan(&open)
	return open, err
}

// GivenThere are the channels a server keeps that a canvas or a list, by its
// ID, is given to here, by their IDs.
func (store *Store) GivenThere(ctx context.Context, file, server string) ([]string, error) {
	return store.accounts(ctx, `SELECT c.id FROM files AS f JOIN file_access AS a ON a.file = f.pk JOIN conversations AS c ON c.pk = a.conversation
		WHERE f.id = ? AND c.host_server = ? AND c.archived_at IS NULL`, file, server)
}

// ShutTab says of a tab for a canvas or a list another server keeps whether
// its conversation doesn't have it: it is then told to that server's people
// alone, whose own server says which of them may open it.
func (w *Writer) ShutTab(conversation int64, file string, shut bool) error {
	_, err := w.exec(`UPDATE conversation_tabs SET hidden = iif(?1, 1, NULL) WHERE conversation = ?2 AND target = ?3 AND kind IN ('canvas', 'list') AND ifnull(hidden, 0) != ?1`, shut, conversation, file)
	return err
}

// ShutTabs keeps which conversations have a canvas or a list another server
// keeps, as that server says it (given, by their IDs), and answers those where
// that changed.
func (w *Writer) ShutTabs(file string, given []string) ([]string, error) {
	kept, err := json.Marshal(given)
	if err != nil {
		return nil, err
	}
	return texts(w.ctx, w.tx, `UPDATE conversation_tabs SET hidden = iif(hidden = 1, NULL, 1) WHERE target = ?1 AND kind IN ('canvas', 'list')
		AND ifnull(hidden, 0) = (SELECT c.id IN (SELECT value FROM json_each(?2)) FROM conversations AS c WHERE c.pk = conversation)
		RETURNING (SELECT c.id FROM conversations AS c WHERE c.pk = conversation)`, file, string(kept))
}

// CopiesOf are the copies of other servers' channels some accounts' people are
// in, each by its ID with those accounts.
func (store *Store) CopiesOf(ctx context.Context, accounts []string) (map[string][]string, error) {
	named, err := json.Marshal(accounts)
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT c.id, u.account_id FROM users AS u JOIN conversation_members AS m ON m.user = u.pk JOIN conversations AS c ON c.pk = m.conversation
		WHERE u.account_id IN (SELECT value FROM json_each(?)) AND c.host_server IS NOT NULL AND c.archived_at IS NULL`, string(named))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	copies := map[string][]string{}
	for rows.Next() {
		var id, account string
		if err := rows.Scan(&id, &account); err != nil {
			return nil, err
		}
		copies[id] = append(copies[id], account)
	}
	return copies, rows.Err()
}
