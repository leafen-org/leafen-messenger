package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
)

// People have one group direct message between them, found by the set of them
// (mpim_sets) while it is one: made a channel, others may be added to it, so
// opening the group anew makes another. Which channel it became stays known
// until then: a server of before this would take the new one for that channel.

// peopleSet is what a set of people is kept by, whoever is named first.
func peopleSet(members []int64) string {
	set := slices.Clone(members)
	slices.Sort(set)
	kept, _ := json.Marshal(slices.Compact(set))
	return string(kept)
}

// groupOfPeople is the group direct message of an organization's set of people.
const groupOfPeople = `SELECT c.id FROM mpim_sets AS s JOIN conversations AS c ON c.pk = s.conversation AND c.kind = 'mpim' WHERE s.org = ? AND s.fingerprint = ?`

// GroupMessage is the group direct message of exactly these people in an
// organization, ErrNotFound when they have none.
func (store *Store) GroupMessage(ctx context.Context, org string, members []int64) (string, error) {
	return store.ofPeople(ctx, groupOfPeople, org, members)
}

// GroupMadeChannel is the channel the group direct message of these people was
// made, ErrNotFound when it was none, or they have a group again.
func (store *Store) GroupMadeChannel(ctx context.Context, org string, members []int64) (string, error) {
	return store.ofPeople(ctx, `SELECT c.id FROM mpim_sets AS s JOIN conversations AS c ON c.pk = s.conversation AND c.kind != 'mpim' WHERE s.org = ? AND s.fingerprint = ?`, org, members)
}

func (store *Store) ofPeople(ctx context.Context, query, org string, members []int64) (string, error) {
	var id string
	err := store.db.QueryRowContext(ctx, query, org, peopleSet(members)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

// keepGroupOf has a group direct message be the one of its people, in place of
// one that was theirs and is a channel now.
func (w *Writer) keepGroupOf(org string, members []int64, conversation int64) error {
	if _, err := w.exec(`DELETE FROM mpim_sets WHERE org = ? AND fingerprint = ? AND conversation IN (SELECT pk FROM conversations WHERE kind != 'mpim')`,
		org, peopleSet(members)); err != nil {
		return err
	}
	_, err := w.exec(`INSERT INTO mpim_sets (org, fingerprint, conversation) VALUES (?, ?, ?)`, org, peopleSet(members), conversation)
	return err
}

// LetGroupGo has a group be no more the one of these people: another server
// says it is a channel now, before the one that keeps it did.
func (w *Writer) LetGroupGo(org string, members []int64, group string) error {
	_, err := w.exec(`DELETE FROM mpim_sets WHERE org = ? AND fingerprint = ? AND conversation = (SELECT pk FROM conversations WHERE id = ?)`, org, peopleSet(members), group)
	return err
}

// GroupToChannel turns a group direct message into a private channel of a
// name, placed in a workspace: its people, messages and files stay.
func (w *Writer) GroupToChannel(conversation int64, name, workspace string) error {
	result, err := w.exec(`UPDATE conversations SET kind = 'private', name = ?, group_name = '' WHERE pk = ? AND kind = 'mpim'`, name, conversation)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil || changed == 0 {
		return err
	}
	if _, err = w.exec(`INSERT OR IGNORE INTO conversation_workspaces (conversation, workspace) VALUES (?, ?)`, conversation, workspace); err != nil {
		return err
	}
	return w.LetInHere(workspace, conversation)
}
