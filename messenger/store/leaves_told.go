package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// Someone here in a channel another server keeps is in it there too, by that
// server's own word: what it keeps of the channel — its canvases, its lists, the
// files in what is said of them — is open to them for as long as it has them in it.
// So it hears of whoever goes out of one here, however they go: by themselves, as
// their time in it is over, taken out of their workspace, or made a guest of other
// channels. It is written down to go out in the very write that takes them out, and
// nothing more is asked of that server for them before it has heard (LeavesUntold).
//
// And the servers with a copy of a channel kept here have in it whom this one says is,
// and take nobody out of it themselves. The live line tells them of whoever comes and
// goes in sight of the channel (federation_sync.go); of whoever does with nothing said
// in it — taken out of the workspace and back, a guest of fewer channels, one whose
// account is deleted, an app's bot as it is uninstalled, one invited as they come — the
// write that does it tells them (goesFrom, CameInto).

// MemberLeft and MemberJoined are what a server that keeps a channel is told of its
// people here.
const (
	MemberLeft   = "member.left"
	MemberJoined = "member.joined"
)

// toldName is what another organization calls someone it is told of there: by their
// real name, and an app by the one it goes by.
const toldName = `coalesce(iif(u.kind = 'bot', nullif(trim(p.display_name), ''), NULL), nullif(p.real_name, ''), nullif(trim(p.display_name), ''), u.tomb_name, '')`

// telling is how a server that keeps a channel is told of someone here.
type telling struct {
	op string
	// Quiet, no line is said of it in the channel, as none is here.
	quiet bool
	// Asks is of one who wasn't in the copy before: where the server that keeps
	// the channel doesn't let them in, they are in it here no more.
	asks bool
}

// tellKeepers writes down that someone goes out of the conversations which finds —
// asked of the one at c, with their number at ?1 — or is in them now, for the server
// that keeps each. It is asked before they go, and after they are in.
func (w *Writer) tellKeepers(how telling, user int64, which string, args ...any) error {
	yes := map[bool]string{true: `json('true')`, false: `json('false')`}
	said := `json_object('op', '` + how.op + `', 'channel', c.id, 'quiet', ` + yes[how.quiet] + `, 'asks', ` + yes[how.asks] + `,
		'user', json_object('id', u.id, 'name', ` + toldName + `,
			'bot', json(iif(u.kind = 'bot', 'true', 'false'))))`
	told, err := w.exec(`INSERT INTO outbound (target, job, created_at) SELECT 'server:' || c.host_server, `+said+`, unixepoch()
		FROM conversation_members AS cm JOIN conversations AS c ON c.pk = cm.conversation JOIN users AS u ON u.pk = cm.user
		LEFT JOIN profiles AS p ON p.user = u.pk AND p.org = c.org
		WHERE cm.user = ?1 AND c.host_server IS NOT NULL AND u.kind != 'remote' AND (`+which+`)`, append([]any{user}, args...)...)
	if err != nil {
		return err
	}
	rows, err := told.RowsAffected()
	w.tells = w.tells || rows > 0
	return err
}

// tellCopies writes down that someone goes out of the conversations which finds, as in
// tellKeepers, or is in them now, for each server with a copy of one kept here: the
// event of the live line, and quiet, as nothing said in the channel tells of it.
func (w *Writer) tellCopies(event string, user int64, which string, args ...any) error {
	told, err := w.exec(`INSERT INTO outbound (target, job, created_at) SELECT DISTINCT 'server:' || i.server, json_object('channel', c.id, 'quiet', json('true'),
			'event', json_object('type', '`+event+`', 'user', u.id, 'channel', c.id, 'channel_type', iif(c.kind = 'public', 'C', 'G')),
			'names', json_object(u.id, `+toldName+`)), unixepoch()
		FROM conversation_members AS cm JOIN conversations AS c ON c.pk = cm.conversation JOIN users AS u ON u.pk = cm.user
		JOIN connect_invites AS i ON i.conversation = c.pk AND i.status = 'approved' AND i.direction = 'outgoing'
		JOIN remote_servers AS s ON s.id = i.server AND s.trust != 'blocked' LEFT JOIN profiles AS p ON p.user = u.pk AND p.org = c.org
		WHERE cm.user = ?1 AND c.host_server IS NULL AND c.kind IN ('public', 'private') AND (`+which+`)`, append([]any{user}, args...)...)
	if err != nil {
		return err
	}
	rows, err := told.RowsAffected()
	w.tells = w.tells || rows > 0
	return err
}

// goesFrom tells every server there is to tell that someone goes out of the
// conversations which finds with nothing said in them. It is asked before they go.
func (w *Writer) goesFrom(user int64, which string, args ...any) error {
	if err := w.tellKeepers(telling{op: MemberLeft, quiet: true}, user, which, args...); err != nil {
		return err
	}
	return w.tellCopies("member_left_channel", user, which, args...)
}

// isBackIn tells every server there is to tell that someone is in a conversation again
// as they were.
func (w *Writer) isBackIn(conversation, user int64) error {
	if err := w.tellKeepers(telling{op: MemberJoined, quiet: true}, user, `cm.conversation = ?2`, conversation); err != nil {
		return err
	}
	return w.tellCopies("member_joined_channel", user, `cm.conversation = ?2`, conversation)
}

// CameInto tells every server there is to tell that someone is in a conversation now, as
// nothing said in it tells of it: those with a copy of it, or the one that keeps it.
func (w *Writer) CameInto(conversation, user int64) error {
	if err := w.tellKeepers(telling{op: MemberJoined, quiet: true, asks: true}, user, `cm.conversation = ?2`, conversation); err != nil {
		return err
	}
	return w.tellCopies("member_joined_channel", user, `cm.conversation = ?2`, conversation)
}

// JoinedCopy tells the server that keeps a conversation that someone here joined the
// copy of it, which it says in it; false for one kept here.
func (w *Writer) JoinedCopy(conversation, user int64) (bool, error) {
	var copied bool
	if err := w.row(`SELECT host_server IS NOT NULL FROM conversations WHERE pk = ?`, conversation).Scan(&copied); err != nil || !copied {
		return false, err
	}
	return true, w.tellKeepers(telling{op: MemberJoined, asks: true}, user, `cm.conversation = ?2`, conversation)
}

// GoesOut is Leave as someone of this server goes out of a conversation, or is
// taken out of it, here: a server that keeps it is told. One taken out by that
// server's own word is let go by Leave.
func (w *Writer) GoesOut(conversation, user int64) (bool, error) {
	if err := w.tellKeepers(telling{op: MemberLeft}, user, `cm.conversation = ?2`, conversation); err != nil {
		return false, err
	}
	return w.Leave(conversation, user)
}

// SetAside takes someone of another server's out of a conversation kept here as
// that server took them out of its workspace, keeping their place for when they are
// back (WasIn); false when they weren't in it.
func (w *Writer) SetAside(conversation, user int64, workspace string) (bool, error) {
	if _, err := w.exec(`INSERT OR REPLACE INTO conversation_members_aside (user, conversation, workspace, `+keptColumns+`)
		SELECT user, conversation, ?3, `+keptColumns+` FROM conversation_members WHERE user = ?1 AND conversation = ?2`, user, conversation, workspace); err != nil {
		return false, err
	}
	gone, err := w.exec(`DELETE FROM conversation_members WHERE user = ? AND conversation = ?`, user, conversation)
	if err != nil {
		return false, err
	}
	rows, err := gone.RowsAffected()
	return rows > 0, err
}

// WasIn says whether someone's place in a conversation is kept for them.
func (store *Store) WasIn(ctx context.Context, conversation, user int64) (bool, error) {
	var kept bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM conversation_members_aside WHERE user = ? AND conversation = ?)`, user, conversation).Scan(&kept)
	return kept, err
}

// WentOut says whether the last the records have of someone and a channel is that they
// went out of it, by themselves or as another took them out: not one whose place there
// is kept.
func (store *Store) WentOut(ctx context.Context, org, channel, user string) (bool, error) {
	var went bool
	err := store.db.QueryRowContext(ctx, `SELECT action IN ('user_channel_leave', 'guest_channel_leave') FROM audit_events
		WHERE org = ? AND actor ->> '$.user.id' = ? AND action IN ('user_channel_leave', 'guest_channel_leave', 'user_channel_join', 'guest_channel_join')
			AND json_extract(entity, '$.channel.id') = ? ORDER BY created_at DESC, id DESC LIMIT 1`, org, user, channel).Scan(&went)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return went, err
}

// ForgetPlace lets go of someone's place kept in a conversation.
func (w *Writer) ForgetPlace(conversation, user int64) error {
	_, err := w.dropAside(conversation, user)
	return err
}

// ChannelHosts are the servers that keep a channel there is a copy of here.
func (store *Store) ChannelHosts(ctx context.Context) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT DISTINCT host_server FROM conversations WHERE host_server IS NOT NULL AND erased_at IS NULL AND kind IN ('public', 'private')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hosts := []string{}
	for rows.Next() {
		var host string
		if err := rows.Scan(&host); err != nil {
			return nil, err
		}
		hosts = append(hosts, host)
	}
	return hosts, rows.Err()
}

// MembersOf are, of the people of a server, those in each channel kept here and
// shared with it: their IDs there, by the channel's.
func (store *Store) MembersOf(ctx context.Context, server string) (map[string][]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT c.id, r.remote_id FROM remote_users AS r JOIN conversation_members AS m ON m.user = r.user
		JOIN conversations AS c ON c.pk = m.conversation AND c.host_server IS NULL AND c.erased_at IS NULL AND c.kind IN ('public', 'private')
		WHERE r.server = ?1 AND NOT EXISTS (SELECT 1 FROM remote_names AS h WHERE h.user = r.user AND h.home = 1 AND h.server != ?1)
			AND EXISTS (SELECT 1 FROM connect_invites WHERE conversation = c.pk AND server = ?1 AND status = 'approved' AND direction = 'outgoing')
		ORDER BY c.id`, server)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[string][]string{}
	for rows.Next() {
		var channel, user string
		if err := rows.Scan(&channel, &user); err != nil {
			return nil, err
		}
		found[channel] = append(found[channel], user)
	}
	return found, rows.Err()
}

// OursIn are this server's own people and apps in a conversation, by their IDs.
func (store *Store) OursIn(ctx context.Context, conversation int64) (map[string]int64, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT u.id, u.pk FROM conversation_members AS m JOIN users AS u ON u.pk = m.user WHERE m.conversation = ? AND u.kind != 'remote'`, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[string]int64{}
	for rows.Next() {
		var id string
		var user int64
		if err := rows.Scan(&id, &user); err != nil {
			return nil, err
		}
		found[id] = user
	}
	return found, rows.Err()
}

// OthersIn are the people of other servers in a conversation.
func (w *Writer) OthersIn(conversation int64) ([]int64, error) {
	return w.numbers(`SELECT m.user FROM conversation_members AS m JOIN users AS u ON u.pk = m.user WHERE m.conversation = ? AND u.kind = 'remote'`, conversation)
}

// OnTells sets who hears that a kept write left something to tell another server.
// Set it before the store serves.
func (store *Store) OnTells(listen func()) { store.onTells = listen }

// LeavesUntold says whether the server at an address has yet to hear that someone
// here, by their ID, went out of a channel it keeps.
func (store *Store) LeavesUntold(ctx context.Context, address, user string) (bool, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT o.job FROM remote_servers AS s JOIN outbound AS o ON o.target = 'server:' || s.id
		WHERE s.address = ? AND o.job LIKE '{%"`+MemberLeft+`"%' AND instr(o.job, ?) > 0`, address, user)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		// A message may say those words too.
		job, told := "", struct {
			Op   string
			User struct{ ID string }
		}{}
		if err := rows.Scan(&job); err != nil {
			return false, err
		}
		if json.Unmarshal([]byte(job), &told) == nil && told.Op == MemberLeft && told.User.ID == user {
			return true, nil
		}
	}
	return false, rows.Err()
}
