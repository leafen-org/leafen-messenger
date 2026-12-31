package store

import "context"

// fromOutside is whether the person a column names comes from outside: a guest
// wherever they are, as GuestsAmong counts one, or another server's.
func fromOutside(user string) string {
	return `(EXISTS (SELECT 1 FROM users AS ou WHERE ou.pk = ` + user + ` AND ou.kind = 'remote')
		OR EXISTS (SELECT 1 FROM workspace_members AS wm WHERE wm.user = ` + user + ` AND wm.left_at IS NULL AND wm.role IN ` + guestRoles + `)
		AND NOT EXISTS (SELECT 1 FROM workspace_members AS wm WHERE wm.user = ` + user + ` AND wm.left_at IS NULL AND wm.role NOT IN ` + guestRoles + `))`
}

// readOutside is whether people from outside read the conversation a column
// names, none of this statement's own c: it goes on with another server, or
// waits for one invited by address or by a link anyone may take, a bridge
// carries it to another messenger, or one of them is in it. Someone invited as
// a guest is in it before they come (invitees.go).
func readOutside(conversation string) string {
	return `EXISTS (SELECT 1 FROM conversations AS c WHERE c.pk = ` + conversation + ` AND (
		c.host_server IS NOT NULL AND NOT (` + copyFrozen + `)
		OR EXISTS (SELECT 1 FROM connect_invites AS i WHERE i.conversation = c.pk AND i.direction = 'outgoing' AND (i.status IN ('approved', 'accepted')
			OR i.status = 'pending' AND (i.expires_at = 0 OR i.expires_at > unixepoch())))
		OR EXISTS (SELECT 1 FROM bridges AS b WHERE b.conversation = c.pk AND b.stopped_at IS NULL)
		OR EXISTS (SELECT 1 FROM conversation_members AS cm WHERE cm.conversation = c.pk AND ` + fromOutside("cm.user") + `)))`
}

// ReadOutside says whether people from outside read a conversation.
func (store *Store) ReadOutside(ctx context.Context, conversation int64) (bool, error) {
	return store.says(ctx, `SELECT `+readOutside("?1"), conversation)
}

// FileReadOutside says whether people from outside open a file, or one it
// stands in: a canvas, a list or what is said on one. They do by its link for
// anyone, as its owner, as one it was given to, in a conversation they read
// that it was given to or shared in, and as anyone in the organization where
// it is everyone's.
func (store *Store) FileReadOutside(ctx context.Context, file int64) (bool, error) {
	return store.says(ctx, `SELECT EXISTS (SELECT 1 FROM files AS f WHERE f.deleted_at IS NULL AND f.pk IN (SELECT ?1
			UNION SELECT canvas FROM canvas_files WHERE file = ?1
			UNION SELECT li.list FROM list_files AS lf JOIN list_items AS li ON li.pk = lf.item WHERE lf.file = ?1
			UNION SELECT fc.file FROM comment_files AS cf JOIN file_comments AS fc ON fc.id = cf.comment WHERE cf.file = ?1)
		AND (f.public_at IS NOT NULL OR `+fromOutside("f.user")+`
			OR EXISTS (SELECT 1 FROM file_access AS a WHERE a.file = f.pk AND (a.user IS NOT NULL AND `+fromOutside("a.user")+`
				OR a.conversation IS NOT NULL AND `+readOutside("a.conversation")+`))
			OR f.home IS NOT NULL AND `+readOutside("f.home")+`
			OR f.filetype NOT IN `+givenKinds+` AND EXISTS (SELECT 1 FROM file_shares AS s WHERE s.file = f.pk AND `+readOutside("s.conversation")+`)
			OR f.everyone != '' AND EXISTS (SELECT 1 FROM org_members AS om WHERE om.org = f.org AND om.deactivated_at IS NULL AND `+fromOutside("om.user")+`)))`, file)
}

// SeenOutside says whether people from outside see someone's profile: they
// read a conversation that person is in, or wrote in (sees).
func (store *Store) SeenOutside(ctx context.Context, person int64) (bool, error) {
	return store.says(ctx, `SELECT EXISTS (SELECT 1 FROM conversations AS k
		WHERE (EXISTS (SELECT 1 FROM conversation_members AS m WHERE m.conversation = k.pk AND m.user = ?1)
			OR EXISTS (SELECT 1 FROM messages AS m WHERE m.user = ?1 AND m.conversation = k.pk)) AND `+readOutside("k.pk")+`)`, person)
}

// OutsideIn says whether people from outside read anything in an
// organization: what it shows everyone in it, such as a workspace's name,
// they are shown too.
func (store *Store) OutsideIn(ctx context.Context, org string) (bool, error) {
	return store.says(ctx, `SELECT EXISTS (SELECT 1 FROM conversations AS k WHERE k.org = ?1 AND `+readOutside("k.pk")+`)`, org)
}

func (store *Store) says(ctx context.Context, question string, of ...any) (bool, error) {
	said := false
	err := store.db.QueryRowContext(ctx, question, of...).Scan(&said)
	return said, err
}
