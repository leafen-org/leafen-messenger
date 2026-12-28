package store

import (
	"context"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Who someone brought over may be: whoever here goes by the same name or has
// the same address. It is never sure — two people share a name, and an address
// is only what someone's account says —, so it is told to whoever may say who
// they are, and settles nothing by itself.

// Alike finds who of some people may be another: those with their address
// first, then those of their name.
type Alike struct {
	mails, names map[string][]Person
}

// AlikeAmong has some people told apart by what they are called.
func AlikeAmong(people []Person) Alike {
	alike := Alike{mails: map[string][]Person{}, names: map[string][]Person{}}
	for _, person := range people {
		if mail := sameMail(person.Profile.Email); mail != "" {
			alike.mails[mail] = append(alike.mails[mail], person)
		}
		for _, name := range calledSame(person.RealName, person.DisplayName) {
			alike.names[name] = append(alike.names[name], person)
		}
	}
	return alike
}

// To are those who may be someone of an address and some names, each once.
func (alike Alike) To(email string, names ...string) []Person {
	found, seen := []Person{}, map[int64]bool{}
	add := func(people []Person) {
		for _, person := range people {
			if !seen[person.PK] {
				seen[person.PK] = true
				found = append(found, person)
			}
		}
	}
	if mail := sameMail(email); mail != "" {
		add(alike.mails[mail])
	}
	for _, name := range calledSame(names...) {
		add(alike.names[name])
	}
	return found
}

func sameMail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// calledSame are names as they are the same: in one case and one way of
// writing their letters, one space between their words; each once.
func calledSame(names ...string) []string {
	same := []string{}
	for _, name := range names {
		name = strings.Join(strings.Fields(strings.ToLower(norm.NFC.String(name))), " ")
		if name != "" && (len(same) == 0 || same[0] != name) {
			same = append(same, name)
		}
	}
	return same
}

// UnclaimedPeople are those Unclaimed says, without how much each wrote.
func (store *Store) UnclaimedPeople(ctx context.Context, workspace Workspace) ([]Person, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+personColumns+unclaimedFrom, workspace.Org, workspace.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	people := []Person{}
	for rows.Next() {
		person, err := scanPerson(rows.Scan)
		if err != nil {
			return nil, err
		}
		people = append(people, person)
	}
	return people, rows.Err()
}

// Importers are those who opened the imports into a workspace.
func (store *Store) Importers(ctx context.Context, workspace Workspace) ([]int64, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT DISTINCT created_by FROM import_jobs
		WHERE org = ?1 AND created_by IS NOT NULL AND json_valid(progress) AND ifnull(json_extract(progress, '$.workspace'), '') IN ('', ?2)`, workspace.Org, workspace.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	people := []int64{}
	for rows.Next() {
		var one int64
		if err := rows.Scan(&one); err != nil {
			return nil, err
		}
		people = append(people, one)
	}
	return people, rows.Err()
}

// ToldUnread says whether a line the messenger's bot wrote a person of a kind
// (its metadata's told) waits to be read in a conversation.
func (store *Store) ToldUnread(ctx context.Context, conversation, user int64, told string) (bool, error) {
	waits := false
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM conversation_members AS cm JOIN messages AS m ON m.conversation = cm.conversation AND m.ts > cm.last_read
		WHERE cm.conversation = ?1 AND cm.user = ?2 AND m.deleted_at IS NULL AND m.metadata != '' AND json_valid(m.metadata) AND json_extract(m.metadata, '$.told') = ?3)`,
		conversation, user, told).Scan(&waits)
	return waits, err
}
