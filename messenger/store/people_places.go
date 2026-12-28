package store

import (
	"context"
	"database/sql"
	"encoding/json"
)

// PlacesAmong are, of some workspaces, those each of some people is a member
// of now.
func (store *Store) PlacesAmong(ctx context.Context, places []string, people []int64) (map[int64][]string, error) {
	in, err := json.Marshal(append([]string{}, places...))
	if err != nil {
		return nil, err
	}
	asked, err := json.Marshal(append([]int64{}, people...))
	if err != nil {
		return nil, err
	}
	return placesBy[int64](store.db.QueryContext(ctx, `SELECT user, workspace FROM workspace_members
		WHERE user IN (SELECT value FROM json_each(?1)) AND workspace IN (SELECT value FROM json_each(?2)) AND left_at IS NULL
		ORDER BY workspace`, string(asked), string(in)))
}

// PlacesShared are, for each of some accounts, the workspaces they and someone
// are both members of now; those they are in themselves where they share none.
func (store *Store) PlacesShared(ctx context.Context, id string, accounts []string) (map[string][]string, error) {
	asked, err := json.Marshal(append([]string{}, accounts...))
	if err != nil {
		return nil, err
	}
	return placesBy[string](store.db.QueryContext(ctx, `WITH mine AS (
			SELECT who.account_id AS account, m.workspace, EXISTS (SELECT 1 FROM workspace_members AS has JOIN users AS u ON u.pk = has.user
				WHERE u.id = ?1 AND has.workspace = m.workspace AND has.left_at IS NULL) AS shared
			FROM users AS who JOIN workspace_members AS m ON m.user = who.pk AND m.left_at IS NULL
			JOIN workspaces AS w ON w.id = m.workspace AND w.deleted_at IS NULL
			WHERE who.account_id IN (SELECT value FROM json_each(?2)))
		SELECT account, workspace FROM mine
		WHERE shared OR account NOT IN (SELECT account FROM mine WHERE shared) ORDER BY account, workspace`, id, string(asked)))
}

// placesBy reads rows of whom and a workspace of theirs.
func placesBy[Whom comparable](rows *sql.Rows, err error) (map[Whom][]string, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	places := map[Whom][]string{}
	for rows.Next() {
		var whom Whom
		place := ""
		if err := rows.Scan(&whom, &place); err != nil {
			return nil, err
		}
		places[whom] = append(places[whom], place)
	}
	return places, rows.Err()
}
