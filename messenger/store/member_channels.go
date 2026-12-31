package store

import (
	"context"
	"encoding/json"
)

// MemberChannel is a channel, public or private, a person is in, and whether
// someone else reads it. Stays is one another workspace of theirs has them in too:
// they are in it whatever they are in this one.
type MemberChannel struct {
	PK           int64
	Channel      Channel
	Reads, Stays bool
}

// thereBy says of a channel someone is in, its row at c and theirs in it at cm, that
// they are in it by one workspace alone: it is there, and in no other they are a
// member of, or that let them in as its guest (let_in.go). One the whole organization
// shares, or placed nowhere (channel_places.go), is in each of theirs. Where they are
// a guest is none that has them in it by itself: one nobody knows who let them into is
// asked about in each. What changes what they are in that workspace is of these alone.
func thereBy(user, workspace string) string {
	return `(` + placedIn(workspace) + `
		AND NOT EXISTS (SELECT 1 FROM workspace_members AS tm JOIN workspaces AS tw ON tw.id = tm.workspace AND tw.org = c.org AND tw.deleted_at IS NULL
			WHERE tm.user = ` + user + ` AND tm.workspace != ` + workspace + ` AND tm.left_at IS NULL
				AND (tm.role NOT IN ` + guestRoles + ` OR ` + letBy("tm.workspace") + `) AND ` + sharedBy("tm.workspace") + `))`
}

// placedIn says of a channel, its row at c, that it is one of a workspace's: placed in
// it, or the whole organization's.
func placedIn(workspace string) string {
	return `c.kind IN ('public', 'private') AND c.org = (SELECT org FROM workspaces WHERE id = ` + workspace + `) AND ` + sharedBy(workspace)
}

// sharedBy is that of a workspace of its organization.
func sharedBy(workspace string) string {
	return `(c.org_wide = 1 OR NOT EXISTS (SELECT 1 FROM conversation_workspaces WHERE conversation = c.pk)
		OR EXISTS (SELECT 1 FROM conversation_workspaces WHERE conversation = c.pk AND workspace = ` + workspace + `))`
}

// ofPlace are the channels someone is in, their row at cm, that are a workspace's to
// say of: those they are in by it alone (thereBy), and those it let them into.
func ofPlace(user, workspace string) string {
	return `(` + thereBy(user, workspace) + ` OR ` + letBy(workspace) + ` AND ` + guestIn(workspace) + `)`
}

// MemberChannels are the channels a person is in by a workspace (ofPlace),
// archived ones too, by their names; Reads says which of them a viewer reads.
func (store *Store) MemberChannels(ctx context.Context, workspace string, person, viewer int64) ([]MemberChannel, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT c.pk, c.id, c.name, c.kind, c.archived_at IS NOT NULL, `+store.readableHere("?3")+`, NOT `+thereBy("?2", "?1")+`
		FROM conversation_members AS cm JOIN conversations AS c ON c.pk = cm.conversation
		WHERE cm.user = ?2 AND `+ofPlace("?2", "?1")+` AND c.erased_at IS NULL ORDER BY c.name, c.pk`, workspace, person, viewer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	channels := []MemberChannel{}
	for rows.Next() {
		one := MemberChannel{}
		if err := rows.Scan(&one.PK, &one.Channel.ID, &one.Channel.Name, &one.Channel.Kind, &one.Channel.Archived, &one.Reads, &one.Stays); err != nil {
			return nil, err
		}
		one.Channel.PK = one.PK
		channels = append(channels, one)
	}
	return channels, rows.Err()
}

// ChannelsElsewhere counts the channels of a workspace a person is in by another alone:
// none of its own to say of (ofPlace).
func (store *Store) ChannelsElsewhere(ctx context.Context, workspace string, person int64) (int, error) {
	count := 0
	err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM conversation_members AS cm JOIN conversations AS c ON c.pk = cm.conversation
		WHERE cm.user = ?2 AND `+placedIn("?1")+` AND NOT `+ofPlace("?2", "?1")+` AND c.erased_at IS NULL`, workspace, person).Scan(&count)
	return count, err
}

// GroupsUnseen are those of some IDs that name a user group a guest isn't
// shown: any but one called on in a conversation they are in, whose handle
// what they read there keeps.
func (store *Store) GroupsUnseen(ctx context.Context, guest int64, ids []string) ([]string, error) {
	asked, err := json.Marshal(append([]string{}, ids...))
	if err != nil {
		return nil, err
	}
	return store.accounts(ctx, `SELECT g.id FROM usergroups AS g WHERE g.id IN (SELECT value FROM json_each(?2)) AND NOT EXISTS (
		SELECT 1 FROM conversation_members AS cm JOIN messages AS m INDEXED BY messages_marked ON m.conversation = cm.conversation AND m.marks != 0 AND m.deleted_at IS NULL
		WHERE cm.user = ?1 AND m.marks & 16 != 0 AND instr(m.text, '<!subteam^' || g.id) > 0)`, guest, string(asked))
}
