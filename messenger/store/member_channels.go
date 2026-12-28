package store

import (
	"context"
	"encoding/json"
)

// MemberChannel is a channel, public or private, a person is in, and whether
// someone else reads it.
type MemberChannel struct {
	PK      int64
	Channel Channel
	Reads   bool
}

// MemberChannels are the channels of an organization a person is in, archived
// ones too, by their names; Reads says which of them a viewer reads.
func (store *Store) MemberChannels(ctx context.Context, org string, person, viewer int64) ([]MemberChannel, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT c.pk, c.id, c.name, c.kind, c.archived_at IS NOT NULL, `+store.readableHere("?3")+`
		FROM conversation_members AS cm JOIN conversations AS c ON c.pk = cm.conversation
		WHERE cm.user = ?2 AND c.org = ?1 AND c.kind IN ('public', 'private') AND c.erased_at IS NULL ORDER BY c.name, c.pk`, org, person, viewer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	channels := []MemberChannel{}
	for rows.Next() {
		one := MemberChannel{}
		if err := rows.Scan(&one.PK, &one.Channel.ID, &one.Channel.Name, &one.Channel.Kind, &one.Channel.Archived, &one.Reads); err != nil {
			return nil, err
		}
		one.Channel.PK = one.PK
		channels = append(channels, one)
	}
	return channels, rows.Err()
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
