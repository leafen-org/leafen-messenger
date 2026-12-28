package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Someone whose account the server turned off — its administrator did, or the
// company they log in by — is deactivated in every workspace they are in, and in
// none of their channels, as an administrator there would have them (EndMember);
// the account on again, they have all of it back as it was. users.deactivated_at
// says since when, and they left at that very second the workspaces this took
// them out of: one an administrator took them out of, before it or since, stays
// without them. A workspace's primary owner stays that, deactivated: the
// server's owner hands it on (HandWorkspaceOn), and until then the account isn't
// one to delete (Keeping). Their tokens are left alone, as nothing acts for
// someone whose account is off.
//
// A deleted account's is another matter: its user has a name kept (tomb_name),
// and never comes back (Depart).

// accountOff is true of a user whose account the server turned off.
const accountOff = `u.deactivated_at IS NOT NULL AND u.tomb_name IS NULL AND u.kind = 'person'`

// AccountsOff are the users here whose accounts were off when last looked at,
// by account.
func (store *Store) AccountsOff(ctx context.Context) (map[string]User, error) {
	return store.usersByAccount(ctx, `SELECT u.account_id, u.pk, u.id FROM users AS u WHERE `+accountOff)
}

// AccountsOn are those of some accounts that have a user here in use.
func (store *Store) AccountsOn(ctx context.Context, accounts []string) (map[string]User, error) {
	wanted, err := json.Marshal(append([]string{}, accounts...))
	if err != nil {
		return nil, err
	}
	return store.usersByAccount(ctx, `SELECT u.account_id, u.pk, u.id FROM users AS u
		WHERE u.account_id IN (SELECT value FROM json_each(?)) AND u.deactivated_at IS NULL AND u.kind = 'person'`, string(wanted))
}

func (store *Store) usersByAccount(ctx context.Context, query string, args ...any) (map[string]User, error) {
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[string]User{}
	for rows.Next() {
		account, user := "", User{}
		if err := rows.Scan(&account, &user.PK, &user.ID); err != nil {
			return nil, err
		}
		found[account] = user
	}
	return found, rows.Err()
}

// IsAccountGone says whether someone's account was off when last looked at, or
// is deleted: no workspace has them back meanwhile.
func (store *Store) IsAccountGone(ctx context.Context, user int64) (bool, error) {
	var gone bool
	err := store.db.QueryRowContext(ctx, `SELECT deactivated_at IS NOT NULL FROM users WHERE pk = ?`, user).Scan(&gone)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return gone, err
}

// AccountOff has someone's account be off, and answers the workspaces they are
// deactivated in by it: none where it was off already.
func (w *Writer) AccountOff(user int64, at time.Time) ([]string, error) {
	// A second they left no workspace at.
	var when int64
	if err := w.row(`SELECT max(?2, ifnull((SELECT max(left_at) + 1 FROM workspace_members WHERE user = ?1), 0))`, user, at.Unix()).Scan(&when); err != nil {
		return nil, err
	}
	if err := w.one(`UPDATE users SET deactivated_at = ? WHERE pk = ? AND deactivated_at IS NULL`, when, user); errors.Is(err, ErrNotFound) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	places, err := w.placesOf(user)
	if err != nil {
		return nil, err
	}
	if _, err := w.exec(`UPDATE workspace_members SET left_at = ? WHERE user = ? AND left_at IS NULL`, when, user); err != nil {
		return nil, err
	}
	for _, place := range places {
		if err := w.putAside(place, user); err != nil {
			return nil, err
		}
	}
	_, err = w.exec(`UPDATE workspace_members SET left_at = NULL WHERE user = ? AND left_at = ? AND role = 'primary_owner'`, user, when)
	return places, err
}

// AccountOn has someone's account be on again, and answers the workspaces they
// are back in: none where it wasn't off.
func (w *Writer) AccountOn(user int64, at time.Time) ([]string, error) {
	var when int64
	if err := w.row(`SELECT u.deactivated_at FROM users AS u WHERE u.pk = ? AND `+accountOff, user).Scan(&when); errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if _, err := w.exec(`UPDATE users SET deactivated_at = NULL WHERE pk = ?`, user); err != nil {
		return nil, err
	}
	if _, err := w.exec(`UPDATE workspace_members SET left_at = NULL WHERE user = ? AND left_at = ?`, user, when); err != nil {
		return nil, err
	}
	places, err := w.placesOf(user)
	if err != nil {
		return nil, err
	}
	for _, place := range places {
		if err := w.backIn(place, user, at); err != nil {
			return nil, err
		}
	}
	return places, nil
}

// placesOf are the workspaces someone is in now.
func (w *Writer) placesOf(user int64) ([]string, error) {
	return w.named(`SELECT workspace FROM workspace_members WHERE user = ? AND left_at IS NULL ORDER BY workspace`, user)
}
