package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
)

// A person may be in several workspaces, have left one and be in another. Read
// by one workspace (PersonByID, PeopleByPK) they are as it has them; whoever
// meets them is in several too, and has them as a workspace they share does —
// one someone is a member of still, whatever others they left —: only where
// none is left have they left the reader. The reads here, a page of people
// (PeoplePage) and an event of someone (MetBy) go by that.

// metAt is the workspace someone (u) is read by, for one who is in several:
// one they are a member of still before one they left — the workspace asked in
// before the others, these in their order —, and the one asked in where they
// were in none. places is the parameter of the workspaces, a JSON list, and
// workspace that of the one asked in.
func metAt(places, workspace string) string {
	return `ifnull((SELECT place.value FROM json_each(` + places + `) AS place
		JOIN workspace_members AS has ON has.workspace = place.value AND has.user = u.pk
		ORDER BY has.left_at IS NOT NULL, place.value != ` + workspace + `, place.key LIMIT 1), ` + workspace + `)`
}

// PersonMet is PersonByID for one who is in the given workspaces: the person
// as the one of them they share has them.
func (store *Store) PersonMet(ctx context.Context, workspace Workspace, places []string, id string) (Person, error) {
	shared, err := json.Marshal(append([]string{}, places...))
	if err != nil {
		return Person{}, err
	}
	person, err := scanPerson(store.db.QueryRowContext(ctx, `SELECT `+personColumns+`
		FROM users AS u LEFT JOIN profiles AS p ON p.user = u.pk AND p.org = ?1
		LEFT JOIN workspace_members AS wm ON wm.user = u.pk AND wm.workspace = `+metAt("?3", "?2")+`
		WHERE u.id = ?4`, workspace.Org, workspace.ID, string(shared), id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return person, ErrNotFound
	}
	return person, err
}

// PeopleMet is PeopleByPK for one who is in the given workspaces.
func (store *Store) PeopleMet(ctx context.Context, workspace Workspace, places []string, pks []int64) (map[int64]Person, error) {
	found := map[int64]Person{}
	asked := slices.DeleteFunc(slices.Clone(pks), func(pk int64) bool { return pk == 0 })
	if len(asked) == 0 {
		return found, nil
	}
	numbers, err := json.Marshal(asked)
	if err != nil {
		return nil, err
	}
	shared, err := json.Marshal(append([]string{}, places...))
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT `+personColumns+`
		FROM users AS u LEFT JOIN profiles AS p ON p.user = u.pk AND p.org = ?1
		LEFT JOIN workspace_members AS wm ON wm.user = u.pk AND wm.workspace = `+metAt("?3", "?2")+`
		WHERE u.pk IN (SELECT value FROM json_each(?4))`, workspace.Org, workspace.ID, string(shared), string(numbers))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		person, err := scanPerson(rows.Scan)
		if err != nil {
			return nil, err
		}
		found[person.PK] = person
	}
	return found, rows.Err()
}

// LeftSome says whether someone left a workspace and is in another still:
// those who meet them don't all have them the same.
func (store *Store) LeftSome(ctx context.Context, id string) (bool, error) {
	var some bool
	err := store.db.QueryRowContext(ctx, `SELECT count(wm.left_at) > 0 AND count(*) > count(wm.left_at)
		FROM users AS u JOIN workspace_members AS wm ON wm.user = u.pk JOIN workspaces AS w ON w.id = wm.workspace AND w.deleted_at IS NULL
		WHERE u.id = ?`, id).Scan(&some)
	return some, err
}

// MetBy is the workspace each of some accounts has someone by, as PersonMet
// reads them: "" for whoever shares none with them, nor did.
func (store *Store) MetBy(ctx context.Context, id string, accounts []string) (map[string]Workspace, error) {
	asked, err := json.Marshal(append([]string{}, accounts...))
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT who.account_id, ifnull(w.id, ''), ifnull(w.org, '') FROM users AS who
		LEFT JOIN workspaces AS w ON w.id = (SELECT mine.workspace FROM workspace_members AS mine
			JOIN workspaces AS place ON place.id = mine.workspace AND place.deleted_at IS NULL
			JOIN workspace_members AS has ON has.workspace = mine.workspace AND has.user = (SELECT pk FROM users WHERE id = ?1)
			WHERE mine.user = who.pk AND mine.left_at IS NULL ORDER BY has.left_at IS NOT NULL, place.created_at, place.rowid LIMIT 1)
		WHERE who.account_id IN (SELECT value FROM json_each(?2))`, id, string(asked))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	met := map[string]Workspace{}
	for rows.Next() {
		account, workspace := "", Workspace{}
		if err := rows.Scan(&account, &workspace.ID, &workspace.Org); err != nil {
			return nil, err
		}
		met[account] = workspace
	}
	return met, rows.Err()
}
