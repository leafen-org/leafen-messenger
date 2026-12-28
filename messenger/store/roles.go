package store

import (
	"context"
	"database/sql"
	"errors"
)

// A person's role is kept twice: in each workspace, and in the organization the
// workspaces are of, whose owners and administrators are so in every one of them
// (personColumns). The one in the organization is nobody's to pick: whoever makes
// the first workspace is its primary owner, whoever makes another one of its
// administrators, and a primary owner who hands their last workspace on stays an
// owner. So a role given in a workspace settles both, or isn't given.

// ErrOrganizationRole is a role someone can't be given in a workspace alone:
// theirs in the organization, of several, is higher, and is theirs in each.
var ErrOrganizationRole = errors.New("messenger store: a person's role in the organization is higher")

// SetRole gives a person of a workspace another role, as a guest until a
// time (0 for good).
func (w *Writer) SetRole(workspace Workspace, user int64, role string, expires int64) error {
	var until any
	if expires != 0 {
		until = expires
	}
	if _, err := w.exec(`UPDATE workspace_members SET role = ?, guest_expires_at = ? WHERE workspace = ? AND user = ?`, role, until, workspace.ID, user); err != nil {
		return err
	}
	held, only, err := w.organizationRole(workspace.Org, user)
	switch {
	case err != nil || !outranks(held, role):
		return err
	case only:
		// Its one workspace is all there is of it to look after.
		return w.lowerInOrganization(workspace.Org, user, held, role)
	case !isGuestRole(role):
		return ErrOrganizationRole
	case held == "primary_owner":
		return nil
	}
	// In the organization a guest is a member of nothing more.
	return w.lowerInOrganization(workspace.Org, user, held, role)
}

// GuestUntil says until when a guest of a workspace stays, 0 for good.
func (w *Writer) GuestUntil(workspace string, user, expires int64) error {
	var until any
	if expires != 0 {
		until = expires
	}
	_, err := w.exec(`UPDATE workspace_members SET guest_expires_at = ? WHERE workspace = ? AND user = ?`, until, workspace, user)
	return err
}

// RoleStands says whether SetRole would give someone no such role in a workspace
// (ErrOrganizationRole), for whoever is asked about it first.
func (store *Store) RoleStands(ctx context.Context, workspace Workspace, user int64, role string) (bool, error) {
	held, only := "", false
	err := store.db.QueryRowContext(ctx, organizationRole, workspace.Org, user).Scan(&held, &only)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil && !only && !isGuestRole(role) && outranks(held, role), err
}

// organizationRole is the role someone has in an organization, and whether it is
// of one workspace.
const organizationRole = `SELECT role, (SELECT count(*) FROM workspaces WHERE org = ?1 AND deleted_at IS NULL) = 1
	FROM org_members WHERE org = ?1 AND user = ?2 AND deactivated_at IS NULL`

func (w *Writer) organizationRole(org string, user int64) (held string, only bool, err error) {
	err = w.row(organizationRole, org, user).Scan(&held, &only)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return held, only, err
}

func isGuestRole(role string) bool {
	return role == "multi_channel_guest" || role == "single_channel_guest"
}

// outranks says whether a role in the organization looks after more than one in
// a workspace: its primary owner is an owner there.
func outranks(held, role string) bool {
	level := func(role string) int {
		switch role {
		case "primary_owner", "owner":
			return 2
		case "admin":
			return 1
		}
		return 0
	}
	return level(held) > level(role)
}

// lowerInOrganization has someone's role in an organization be the one they were
// given in a workspace. Its primary owner hands that on, to its oldest
// workspace's: while there is nobody to, it stays theirs (ErrOrganizationRole).
func (w *Writer) lowerInOrganization(org string, user int64, held, role string) error {
	if isGuestRole(role) {
		role = "member"
	}
	var heir int64
	if held == "primary_owner" {
		err := w.row(`SELECT wm.user FROM workspace_members AS wm JOIN workspaces AS w ON w.id = wm.workspace
				JOIN org_members AS om ON om.org = w.org AND om.user = wm.user AND om.deactivated_at IS NULL
			WHERE w.org = ? AND w.deleted_at IS NULL AND wm.role = 'primary_owner' AND wm.left_at IS NULL AND wm.user != ? ORDER BY w.created_at, w.id LIMIT 1`, org, user).Scan(&heir)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrOrganizationRole
		} else if err != nil {
			return err
		}
	}
	if _, err := w.exec(`UPDATE org_members SET role = ? WHERE org = ? AND user = ?`, role, org, user); err != nil || heir == 0 {
		return err
	}
	_, err := w.exec(`UPDATE org_members SET role = 'primary_owner' WHERE org = ? AND user = ?`, org, heir)
	return err
}

// comesAnew has someone who is in none of an organization's workspaces come into
// one as the role they are given, whatever they were in it before: a role kept
// from then would have them back as more than anybody let them in as. With
// nobody to hand it on to, its primary owner's stays theirs.
func (w *Writer) comesAnew(workspace string, user int64, role string) error {
	var org string
	err := w.row(`SELECT w.org FROM workspaces AS w WHERE w.id = ?1 AND NOT EXISTS (SELECT 1 FROM workspace_members AS wm JOIN workspaces AS o ON o.id = wm.workspace
		WHERE o.org = w.org AND o.deleted_at IS NULL AND wm.user = ?2 AND wm.left_at IS NULL)`, workspace, user).Scan(&org)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	held, _, err := w.organizationRole(org, user)
	if err != nil || !outranks(held, role) {
		return err
	}
	if err := w.lowerInOrganization(org, user, held, role); !errors.Is(err, ErrOrganizationRole) {
		return err
	}
	return nil
}
