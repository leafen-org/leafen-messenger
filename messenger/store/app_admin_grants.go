package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Apps an organization's primary owner let administer it: the Web API's admin
// methods, for an app's token, are open by a grant alone — made as its primary
// owner installs the app over the whole organization, from the screens — and to
// the tokens given for that yes alone. A scope written on a token opens none:
// tokens of before, and whoever else's, stay as they were.

// stepAdminGrants keeps those grants, which of them each token is of, and what
// of it a yes waiting for its app holds. One ends as whoever gave it is the
// organization's primary owner no more, whichever way that comes about, and
// stays ended if they are again.
const stepAdminGrants = `
CREATE TABLE app_admin_grants (
	id TEXT PRIMARY KEY,
	org TEXT NOT NULL REFERENCES organizations(id),
	app TEXT NOT NULL REFERENCES apps(id),
	installation TEXT NOT NULL REFERENCES app_installations(id),
	user INTEGER NOT NULL REFERENCES users(pk),
	scopes TEXT NOT NULL,
	granted_at INTEGER NOT NULL,
	ended_at INTEGER,
	ended_why TEXT NOT NULL DEFAULT '',
	ended_told INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE INDEX app_admin_grants_installation ON app_admin_grants(installation) WHERE ended_at IS NULL;
CREATE INDEX app_admin_grants_owner ON app_admin_grants(org, user) WHERE ended_at IS NULL;
CREATE INDEX app_admin_grants_untold ON app_admin_grants(org) WHERE ended_at IS NOT NULL AND ended_told = 0;
ALTER TABLE tokens ADD COLUMN admin_grant TEXT REFERENCES app_admin_grants(id);
CREATE INDEX tokens_admin_grant ON tokens(admin_grant) WHERE admin_grant IS NOT NULL;
ALTER TABLE oauth_grants ADD COLUMN admin_scopes TEXT NOT NULL DEFAULT '';
CREATE TRIGGER org_members_admin_grants_end AFTER UPDATE OF role, deactivated_at ON org_members
	WHEN old.role = 'primary_owner' AND (new.role != 'primary_owner' OR new.deactivated_at IS NOT NULL)
BEGIN UPDATE app_admin_grants SET ended_at = unixepoch(), ended_why = 'primary_owner_changed'
	WHERE org = old.org AND user = old.user AND ended_at IS NULL; END;
CREATE TRIGGER org_members_admin_grants_gone AFTER DELETE ON org_members WHEN old.role = 'primary_owner'
BEGIN UPDATE app_admin_grants SET ended_at = unixepoch(), ended_why = 'primary_owner_changed'
	WHERE org = old.org AND user = old.user AND ended_at IS NULL; END;
`

// AdminGrant is an organization's primary owner's yes to an app administering
// it: what of it, by whom and when.
type AdminGrant struct {
	ID, Org, App, Installation string
	// Name is the app's.
	Name   string
	User   int64
	Scopes []string
	At     int64
	// Why it ended, of one that did: "primary_owner_changed" or
	// "app_uninstalled".
	Why string
}

// KeepAdminGrant keeps a grant, or none (false) unless, as it is written, its
// installation is over the whole organization and whoever gives it is the
// organization's primary owner.
func (w *Writer) KeepAdminGrant(one AdminGrant) (bool, error) {
	err := w.one(`INSERT INTO app_admin_grants (id, org, app, installation, user, scopes, granted_at)
		SELECT ?1, i.org, i.app, i.id, m.user, ?4, ?5 FROM app_installations AS i JOIN org_members AS m ON m.org = i.org
		WHERE i.id = ?2 AND i.workspace IS NULL AND i.uninstalled_at IS NULL AND m.user = ?3 AND m.role = 'primary_owner' AND m.deactivated_at IS NULL`,
		one.ID, one.Installation, one.User, strings.Join(one.Scopes, ","), one.At)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// Administers are the administrators' scopes a token is of a grant for, nil for
// none: the grant stands, for the token's own app and person, its installation
// is still over the whole organization, and that person still its primary owner.
// What the token was given is for the caller to hold it to besides.
func (store *Store) Administers(ctx context.Context, token Token) ([]string, error) {
	if token.AdminGrant == "" || token.Kind != "user" || token.User == 0 {
		return nil, nil
	}
	var kept string
	err := store.db.QueryRowContext(ctx, `SELECT g.scopes FROM app_admin_grants AS g JOIN app_installations AS i ON i.id = g.installation
		JOIN org_members AS m ON m.org = i.org AND m.user = g.user
		WHERE g.id = ? AND g.ended_at IS NULL AND g.app = ? AND g.installation = ? AND g.user = ? AND g.org = i.org
			AND i.workspace IS NULL AND i.uninstalled_at IS NULL AND m.role = 'primary_owner' AND m.deactivated_at IS NULL`,
		token.AdminGrant, token.App, token.Installation, token.User).Scan(&kept)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return scopes(kept), err
}

// AdminGrants are the grants that stand in an organization, the latest first:
// those a token is still there for.
func (store *Store) AdminGrants(ctx context.Context, org string) ([]AdminGrant, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+adminGrantColumns+` FROM app_admin_grants AS g
		WHERE org = ? AND ended_at IS NULL AND EXISTS (SELECT 1 FROM tokens AS t WHERE t.admin_grant = g.id AND t.revoked_at IS NULL)
		ORDER BY granted_at DESC, id`, org)
	return adminGrants(rows, err)
}

// endAdminGrants ends those of an installation.
func (w *Writer) endAdminGrants(installation string, at time.Time) error {
	_, err := w.exec(`UPDATE app_admin_grants SET ended_at = ?, ended_why = 'app_uninstalled' WHERE installation = ? AND ended_at IS NULL`, at.Unix(), installation)
	return err
}

// EndedAdminGrants are an organization's grants that ended and nothing said so
// of yet, which something says now.
func (w *Writer) EndedAdminGrants(org string) ([]AdminGrant, error) {
	ended, err := adminGrants(w.tx.QueryContext(w.ctx, `SELECT `+adminGrantColumns+` FROM app_admin_grants AS g
		WHERE org = ? AND ended_at IS NOT NULL AND ended_told = 0 ORDER BY granted_at, id`, org))
	if err != nil || len(ended) == 0 {
		return nil, err
	}
	_, err = w.exec(`UPDATE app_admin_grants SET ended_told = 1 WHERE org = ? AND ended_at IS NOT NULL AND ended_told = 0`, org)
	return ended, err
}

const adminGrantColumns = `id, org, app, (SELECT name FROM apps WHERE id = g.app), installation, user, scopes, granted_at, ended_why`

func adminGrants(rows *sql.Rows, err error) ([]AdminGrant, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []AdminGrant{}
	for rows.Next() {
		one, kept := AdminGrant{}, ""
		if err := rows.Scan(&one.ID, &one.Org, &one.App, &one.Name, &one.Installation, &one.User, &kept, &one.At, &one.Why); err != nil {
			return nil, err
		}
		one.Scopes = scopes(kept)
		list = append(list, one)
	}
	return list, rows.Err()
}
