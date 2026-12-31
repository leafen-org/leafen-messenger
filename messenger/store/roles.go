package store

import (
	"context"
	"database/sql"
	"errors"
)

// A person's role is kept twice: in each workspace, and in the organization the
// workspaces are of, whose owners and administrators are so in every one of them
// (personColumns). Whoever makes the first workspace is the organization's primary
// owner, and whoever makes another one of its administrators; those above them
// there give and take the rest (SetOrganizationRole). So a role given in a workspace
// settles both where it is the only one, or isn't given: what someone is in an
// organization of several is nobody's to take in one of them.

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
	held, only, guest, err := w.organizationRole(workspace, user)
	if err != nil {
		return err
	}
	if !only && !guest && outranks(held, role) {
		return ErrOrganizationRole
	}
	if _, err := w.exec(`UPDATE workspace_members SET role = ?, guest_expires_at = ? WHERE workspace = ? AND user = ?`, role, until, workspace.ID, user); err != nil {
		return err
	}
	if !only || !outranks(held, role) {
		return nil
	}
	// Its one workspace is all there is of it to look after.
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
	held, only, guest := "", false, false
	err := store.db.QueryRowContext(ctx, organizationRole, workspace.Org, user, workspace.ID).Scan(&held, &only, &guest)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil && !only && !guest && outranks(held, role), err
}

// organizationRole is the role someone has in an organization, whether it is of
// one workspace, and whether they are a guest of the workspace at ?3: made
// anything else there, one of its owners or administrators loses nothing.
const organizationRole = `SELECT role, (SELECT count(*) FROM workspaces WHERE org = ?1 AND deleted_at IS NULL) = 1,
	EXISTS (SELECT 1 FROM workspace_members WHERE workspace = ?3 AND user = ?2 AND role IN ('multi_channel_guest', 'single_channel_guest'))
	FROM org_members WHERE org = ?1 AND user = ?2 AND deactivated_at IS NULL`

func (w *Writer) organizationRole(workspace Workspace, user int64) (held string, only, guest bool, err error) {
	err = w.row(organizationRole, workspace.Org, user, workspace.ID).Scan(&held, &only, &guest)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, false, nil
	}
	return held, only, guest, err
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
	held, _, _, err := w.organizationRole(Workspace{ID: workspace, Org: org}, user)
	if err != nil || !outranks(held, role) {
		return err
	}
	if err := w.lowerInOrganization(org, user, held, role); !errors.Is(err, ErrOrganizationRole) {
		return err
	}
	return nil
}

// looksAfterFromElsewhere says whether someone is an owner or administrator of a
// workspace's organization and in another workspace of it. One in none comes in
// as what they are let in as (comesAnew).
const looksAfterFromElsewhere = `SELECT EXISTS (SELECT 1 FROM org_members AS om JOIN workspaces AS w ON w.org = om.org AND w.deleted_at IS NULL AND w.id != ?1
		JOIN workspace_members AS wm ON wm.workspace = w.id AND wm.user = om.user AND wm.left_at IS NULL
	WHERE om.user = ?2 AND om.org = (SELECT org FROM workspaces WHERE id = ?1) AND om.role != 'member' AND om.deactivated_at IS NULL)`

// NoGuest says whether someone comes into a workspace as no guest of it: they
// look after its organization, and so after it as well.
func (store *Store) NoGuest(ctx context.Context, workspace string, user int64) (looks bool, err error) {
	err = store.db.QueryRowContext(ctx, looksAfterFromElsewhere, workspace, user).Scan(&looks)
	return looks, err
}

// ComesAs is the role someone let into a workspace as one comes in with: a
// guest's is a member's for one who is no guest of it (NoGuest).
func (w *Writer) ComesAs(workspace string, user int64, role string) (string, error) {
	looks := false
	if !isGuestRole(role) {
		return role, nil
	}
	if err := w.row(looksAfterFromElsewhere, workspace, user).Scan(&looks); err != nil {
		return "", err
	}
	if looks {
		return "member", nil
	}
	return role, nil
}

// LoweredRole is a role someone had in one workspace of an organization, given
// up with theirs in the organization.
type LoweredRole struct{ Workspace, Role string }

// SetOrganizationRole makes someone of an organization its owner, administrator
// or member. Less than they were, they look after no more than that in any of
// its workspaces either: the roles they had there go down with it, those of a
// workspace they are out of too, as they would come back to them. A workspace
// whose primary owner they are stays theirs, for them to hand on. Its primary
// owner is made nothing else (HandOrganizationOn): ErrOrganizationRole. from is
// what they were as this was asked: ErrNotFound where they aren't any more.
func (w *Writer) SetOrganizationRole(org string, user int64, from, role string) ([]LoweredRole, error) {
	if from == "primary_owner" || role != "owner" && role != "admin" && role != "member" {
		return nil, ErrOrganizationRole
	}
	if err := w.one(`UPDATE org_members SET role = ? WHERE org = ? AND user = ? AND role = ? AND deactivated_at IS NULL`, role, org, user, from); err != nil || !outranks(from, role) {
		return nil, err
	}
	above := `user = ?2 AND role IN ('owner', CASE ?3 WHEN 'member' THEN 'admin' END) AND workspace IN (SELECT id FROM workspaces WHERE org = ?1 AND deleted_at IS NULL)`
	rows, err := w.tx.QueryContext(w.ctx, `SELECT workspace, role FROM workspace_members WHERE `+above+` ORDER BY workspace`, org, user, role)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	lowered := []LoweredRole{}
	for rows.Next() {
		one := LoweredRole{}
		if err := rows.Scan(&one.Workspace, &one.Role); err != nil {
			return nil, err
		}
		lowered = append(lowered, one)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	_, err = w.exec(`UPDATE workspace_members SET role = ?3 WHERE `+above, org, user, role)
	return lowered, err
}

// HandOrganizationOn makes someone of an organization its primary owner in
// place of whoever is, who is one of its owners from then on: there is one
// always. ErrNotFound where either isn't what they were any more.
func (w *Writer) HandOrganizationOn(org string, from, to int64) error {
	if err := w.one(`UPDATE org_members SET role = 'owner' WHERE org = ? AND user = ? AND role = 'primary_owner'`, org, from); err != nil {
		return err
	}
	return w.one(`UPDATE org_members SET role = 'primary_owner' WHERE org = ? AND user = ? AND deactivated_at IS NULL`, org, to)
}

// onlyPlaceHeld is the role above a member's someone has in an organization of
// several workspaces, where the one at ?3 is the only one they are still in.
const onlyPlaceHeld = `SELECT om.role FROM org_members AS om WHERE om.org = ?1 AND om.user = ?2 AND om.deactivated_at IS NULL AND om.role != 'member'
	AND (SELECT count(*) FROM workspaces WHERE org = ?1 AND deleted_at IS NULL) > 1
	AND EXISTS (SELECT 1 FROM workspace_members WHERE workspace = ?3 AND user = ?2 AND left_at IS NULL)
	AND NOT EXISTS (SELECT 1 FROM workspace_members AS wm JOIN workspaces AS w ON w.id = wm.workspace
		WHERE w.org = ?1 AND w.deleted_at IS NULL AND wm.workspace != ?3 AND wm.user = ?2 AND wm.left_at IS NULL)`

// OnlyPlaceHeld is what someone is in an organization of several workspaces,
// "" for a member like any other and for one still in another of them than
// this: out of it, in none, they come into one anew as less (comesAnew).
func (store *Store) OnlyPlaceHeld(ctx context.Context, workspace Workspace, user int64) (held string, err error) {
	if err = store.db.QueryRowContext(ctx, onlyPlaceHeld, workspace.Org, user, workspace.ID).Scan(&held); errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return held, err
}

// OwnerOnlyIn says whether an organization of several workspaces has its primary
// owner in this one alone: with it gone, nobody could hand the rest on.
func (store *Store) OwnerOnlyIn(ctx context.Context, workspace Workspace) (bool, error) {
	var owner int64
	err := store.db.QueryRowContext(ctx, `SELECT user FROM org_members WHERE org = ? AND role = 'primary_owner' AND deactivated_at IS NULL`, workspace.Org).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	held, err := store.OnlyPlaceHeld(ctx, workspace, owner)
	return held != "", err
}

// OnlyPlaceHeld is that as it is at this write.
func (w *Writer) OnlyPlaceHeld(workspace Workspace, user int64) (held string, err error) {
	if err = w.row(onlyPlaceHeld, workspace.Org, user, workspace.ID).Scan(&held); errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return held, err
}

// Place is someone's own role in a workspace, whatever theirs in its
// organization is, and until when they are its guest (0 for good).
func (w *Writer) Place(workspace string, user int64) (role string, expires int64, err error) {
	err = w.row(`SELECT role, ifnull(guest_expires_at, 0) FROM workspace_members WHERE workspace = ? AND user = ?`, workspace, user).Scan(&role, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return role, expires, err
}
