package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/ids"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A workspace's @admins and @owners: user groups the messenger makes and keeps
// — every admin (owners count as admins) and every owner of the workspace, as
// roles change — while its settings say so, and turns off when they no longer
// do.

// roleGroupsKey is the workspace setting that keeps the two groups' IDs.
const roleGroupsKey = "role_groups"

// roleGroupRoles are who a role group holds.
var roleGroupRoles = map[string][]string{"admins": {"admin", "owner", "primary_owner"}, "owners": {"owner", "primary_owner"}}

// leftPlaces keeps the role groups of the workspaces someone left — on
// their own, taken out with their company group, or their account deleted —
// to those still their admins and owners, as a change of role does (placed).
func (w *web) leftPlaces(ctx context.Context, me caller, places ...string) error {
	all, err := me.data.Workspaces(ctx)
	if err != nil {
		return err
	}
	for _, place := range all {
		if slices.Contains(places, place.ID) {
			there := me
			there.workspace = place
			err = errors.Join(err, w.rolesFollowed(ctx, there))
		}
	}
	return err
}

// leadsCame keeps a workspace's role groups to its admins and owners as some
// people came into it: whoever looks after the organization, and whoever was
// made one before they came, is one from then on.
func (w *web) leadsCame(ctx context.Context, me caller, place store.Workspace, came ...int64) error {
	people, err := me.data.PeopleByPK(ctx, place, came)
	if err != nil {
		return err
	}
	for _, person := range people {
		if isAdmin(person.Role) {
			me.workspace = place
			return w.rolesFollowed(ctx, me)
		}
	}
	return nil
}

// rolesFollowed is syncRoleGroups once a role was changed: a group whose handle
// is another's, such as that of another workspace of the organization, isn't
// kept, which its settings told whoever turned it on; what was done is done.
func (w *web) rolesFollowed(ctx context.Context, me caller) error {
	err := w.syncRoleGroups(ctx, me)
	if refusal := (&slackapi.Error{}); errors.As(err, &refusal) && refusal.Code == "handle_already_exists" {
		return nil
	}
	return err
}

// syncRoleGroups makes a workspace's role groups hold its admins and owners
// now, or turns them off. One whose handle is taken keeps no other from it.
func (w *web) syncRoleGroups(ctx context.Context, me caller) error {
	var taken error
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return err
	}
	kept := map[string]string{}
	if raw, err := me.data.WorkspaceSetting(ctx, me.workspace.ID, roleGroupsKey); err != nil {
		return err
	} else if raw != "" {
		if err := json.Unmarshal([]byte(raw), &kept); err != nil {
			return err
		}
	}
	people, err := me.data.People(ctx, me.workspace)
	if err != nil {
		return err
	}
	for _, kind := range []string{"admins", "owners"} {
		on := map[string]bool{"admins": set.AdminsGroup, "owners": set.OwnersGroup}[kind]
		group, err := me.data.Usergroup(ctx, me.workspace.Org, kept[kind])
		if errors.Is(err, store.ErrNotFound) || kept[kind] == "" {
			group, err = store.Usergroup{}, nil
		}
		if err != nil {
			return err
		}
		if !on {
			if group.ID != "" && group.DisabledAt == 0 {
				if err := me.data.Write(ctx, func(writer *store.Writer) error {
					return changeGroup(writer, me, group, w.now(), func() error { return writer.EnableUsergroup(group, false, w.now()) })
				}); err != nil {
					return err
				}
				w.sendToOrg(ctx, me, realtime.Event{"type": "subteam_updated", "subteam": map[string]any{"id": group.ID, "date_delete": w.now().Unix()}})
			}
			continue
		}
		event := "subteam_updated"
		if group.ID == "" {
			id, err := ids.New(ids.UserGroup)
			if err != nil {
				return err
			}
			group = store.Usergroup{ID: id, Org: me.workspace.Org, Handle: kind, Name: map[string]string{"admins": "Admins", "owners": "Owners"}[kind]}
			kept[kind], event = id, "subteam_created"
			saved, _ := json.Marshal(kept)
			if err := me.data.Write(ctx, func(writer *store.Writer) error {
				return writer.SetWorkspaceSetting(me.workspace.ID, roleGroupsKey, string(saved))
			}); err != nil {
				return err
			}
		} else if group.DisabledAt != 0 {
			if err := me.data.Write(ctx, func(writer *store.Writer) error {
				return changeGroup(writer, me, group, w.now(), func() error { return writer.EnableUsergroup(group, true, w.now()) })
			}); errors.Is(err, store.ErrHandleTaken) {
				taken = slackapi.Refuse("handle_already_exists")
				continue
			} else if err != nil {
				return err
			}
		}
		holds, ids := []store.Person{}, []string{}
		for _, person := range people {
			if !person.Deactivated && person.Kind != "bot" && slices.Contains(roleGroupRoles[kind], person.Role) {
				holds, ids = append(holds, person), append(ids, person.ID)
			}
		}
		// One that holds them already is left as it is.
		if event == "subteam_updated" && group.DisabledAt == 0 && len(without(group.Users, ids)) == 0 && len(without(ids, group.Users)) == 0 {
			continue
		}
		_, err = w.keepUsergroup(ctx, me, group, holds, nil, event)
		if refusal := (&slackapi.Error{}); errors.As(err, &refusal) && refusal.Code == "handle_already_exists" {
			taken = err
		} else if err != nil {
			return err
		}
	}
	return taken
}
