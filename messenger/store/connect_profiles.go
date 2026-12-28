package store

import "context"

// sharedNow says a conversation (c) goes on with another server: one keeps
// it, or it is kept here and shared.
const sharedNow = `c.archived_at IS NULL AND (c.host_server IS NOT NULL
	OR EXISTS (SELECT 1 FROM connect_invites WHERE conversation = c.pk AND status = 'approved' AND direction = 'outgoing'))`

// MetServers are the servers whose people someone here is in a conversation
// with, as SharesWith and MeetsPeopleOf judge one: those a conversation of
// theirs is shared with or kept by, and the homes of those in it.
func (store *Store) MetServers(ctx context.Context, user int64) ([]string, error) {
	return store.accounts(ctx, `WITH shared AS MATERIALIZED (SELECT c.pk, c.host_server FROM conversation_members AS m JOIN conversations AS c ON c.pk = m.conversation
			WHERE m.user = ? AND `+sharedNow+`)
		SELECT host_server FROM shared WHERE host_server IS NOT NULL
		UNION SELECT i.server FROM shared JOIN connect_invites AS i ON i.conversation = shared.pk WHERE i.status = 'approved' AND i.direction = 'outgoing' AND i.server IS NOT NULL
		UNION SELECT coalesce((SELECT h.server FROM remote_names AS h WHERE h.user = r.user AND h.home = 1), r.server)
			FROM shared JOIN conversation_members AS o ON o.conversation = shared.pk JOIN remote_users AS r ON r.user = o.user`, user)
}

// MetOutside are the people of an organization in a conversation that goes
// on with another server.
func (store *Store) MetOutside(ctx context.Context, org string) ([]User, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT u.pk, u.id FROM users AS u WHERE u.kind = 'person' AND u.pk IN (
		SELECT m.user FROM conversations AS c JOIN conversation_members AS m ON m.conversation = c.pk WHERE c.org = ? AND `+sharedNow+`) ORDER BY u.pk`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []User{}
	for rows.Next() {
		var one User
		if err := rows.Scan(&one.PK, &one.ID); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// KnownIn are the organizations here someone of another server is known in.
func (store *Store) KnownIn(ctx context.Context, user int64) ([]string, error) {
	return store.accounts(ctx, `SELECT org FROM profiles WHERE user = ?`, user)
}
