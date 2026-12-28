package store

import (
	"context"
	"time"
)

// A copy of another server's channel stays shared while the invitation it
// was taken by stands — accepted, or approved. Its sharing ends as that is
// revoked: its host took this server off it, or one of the two
// organizations disconnected the other. Archived then, it is frozen: never
// brought back here. One archived here while it is still shared is only
// archived, and may be brought back.

// copyFrozen is whether a conversation (c) is such a frozen copy.
const copyFrozen = `c.host_server IS NOT NULL AND c.archived_at IS NOT NULL AND NOT EXISTS (SELECT 1 FROM connect_invites
		WHERE conversation = c.pk AND direction = 'incoming' AND status IN ('accepted', 'approved'))`

// stepFrozenCopies keeps every copy archived before as it was taken then:
// frozen, its sharing ended.
const stepFrozenCopies = `
UPDATE connect_invites SET status = 'revoked' WHERE direction = 'incoming' AND status IN ('accepted', 'approved')
	AND conversation IN (SELECT pk FROM conversations WHERE host_server IS NOT NULL AND archived_at IS NOT NULL);
`

// keptShared is what an invitation keeps of itself (accepting) as it is revoked
// with the sharing it began: when that was, 0 where it only waited on an
// approval, so that it is said to have been taken still.
const keptShared = `CASE WHEN json_valid(accepting) THEN json_set(accepting, '$.shared_at', iif(status = 'approved', ifnull(decided_at, created_at), 0)) ELSE accepting END`

// EndCopy ends a copy's sharing here: the invitation it was taken by is
// revoked, and what it was shared by from here where this server opened it too
// (openings.go) — no server is given any of it after.
func (w *Writer) EndCopy(conversation int64, at time.Time) error {
	_, err := w.exec(`UPDATE connect_invites SET accepting = `+keptShared+`, status = 'revoked', decided_at = ? WHERE conversation = ?
		AND (status = 'approved' OR status = 'accepted' AND direction = 'incoming')`, at.Unix(), conversation)
	return err
}

// EndedWith are the direct messages and groups with people of a server, by
// their IDs, that ended as theirs and this one's organizations were disconnected.
func (store *Store) EndedWith(ctx context.Context, server string) (map[int64]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT DISTINCT c.pk, c.id FROM remote_users AS r JOIN conversation_members AS cm ON cm.user = r.user
		JOIN conversations AS c ON c.pk = cm.conversation WHERE r.server = ? AND c.kind IN ('im', 'mpim') AND c.archived_at IS NOT NULL`, server)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ended := map[int64]string{}
	for rows.Next() {
		var pk int64
		var id string
		if err := rows.Scan(&pk, &id); err != nil {
			return nil, err
		}
		ended[pk] = id
	}
	return ended, rows.Err()
}
