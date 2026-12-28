package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What the audit log keeps of who may use an app or a function of it, in which
// channels, and of how it connects, changed: what was said before and what is said
// from then on, each as it is at that very change. Whoever and whatever is named
// is kept by ID and by the name it went by then, so the record still says who once
// they are gone. A change refused is never written, and one that changes nothing
// isn't either.

// appReach is whom something is said to be for, and in which channels where that is
// said of it.
type appReach struct {
	kind                       string
	users, groups, teams, orgs []string
	mode                       string
	channels                   []string
}

// plain is a reach without what its kind doesn't go by, and nothing said for what
// that means.
func (said appReach) plain() appReach {
	switch said.kind {
	case "", "everyone":
		said = appReach{kind: "everyone", mode: said.mode, channels: said.channels}
	case "named_entities", "named_entities_exclude", "specific_users":
	default:
		said = appReach{kind: said.kind, mode: said.mode, channels: said.channels}
	}
	if said.mode == "all_channels" || said.kind == "no_one" {
		said.mode = ""
	}
	if said.mode == "" {
		said.channels = nil
	}
	for _, list := range []*[]string{&said.users, &said.groups, &said.teams, &said.orgs, &said.channels} {
		*list = slices.Sorted(slices.Values(*list))
	}
	return said
}

func aclReach(acl store.AdminAppACL) appReach {
	return appReach{kind: acl.Kind, users: acl.Users, groups: acl.Usergroups, mode: acl.ChannelMode, channels: acl.Channels}
}

func (said whom) reach() appReach {
	return appReach{kind: said.Type, users: said.Users, teams: said.Teams, orgs: said.Orgs}
}

// auditReach writes that whom an app, or what more says of it, is for changed,
// where it did.
func (w *web) auditReach(ctx context.Context, writer *store.Writer, me caller, app store.App, action string, more map[string]any, was, now appReach) error {
	was, now = was.plain(), now.plain()
	if reflect.DeepEqual(was, now) {
		return nil
	}
	details := map[string]any{}
	for name, value := range more {
		details[name] = value
	}
	names := w.namesOf(ctx, me, was, now)
	details["previous_value"], details["new_value"] = names(was), names(now)
	return w.auditApp(writer, me, app, action, details)
}

// namesOf is how the log keeps two reaches: everyone and everything they name by
// its ID and its name now, a name that can't be read left out.
func (w *web) namesOf(ctx context.Context, me caller, was, now appReach) func(appReach) map[string]any {
	people, err := me.data.PeopleByID(ctx, me.workspace, slices.Concat(was.users, now.users))
	if err != nil {
		people = nil
	}
	places := map[string]string{}
	if len(was.teams)+len(now.teams) > 0 {
		all, _ := me.data.Workspaces(ctx)
		for _, one := range all {
			places[one.ID] = one.Name
		}
	}
	groups, channels := map[string]string{}, map[string]string{}
	for _, id := range slices.Concat(was.groups, now.groups) {
		if one, err := me.data.Usergroup(ctx, me.workspace.Org, id); err == nil {
			groups[id] = one.Name
		}
	}
	for _, id := range slices.Concat(was.channels, now.channels) {
		if one, err := me.data.AnyChannel(ctx, me.user.PK, me.workspace.Org, id); err == nil {
			channels[id] = one.Name
		}
	}
	named := func(ids []string, name func(string) string) []map[string]string {
		list := []map[string]string{}
		for _, id := range ids {
			one := map[string]string{"id": id}
			if called := name(id); called != "" {
				one["name"] = called
			}
			list = append(list, one)
		}
		return list
	}
	of := func(names map[string]string) func(string) string { return func(id string) string { return names[id] } }
	return func(said appReach) map[string]any {
		kept := map[string]any{"permission_type": said.kind}
		for _, part := range []struct {
			as   string
			ids  []string
			name func(string) string
		}{{"users", said.users, func(id string) string { person := people[id]; return person.Name() }}, {"usergroups", said.groups, of(groups)}, {"teams", said.teams, of(places)},
			{"organizations", said.orgs, func(id string) string {
				if id != me.workspace.Org {
					return ""
				}
				return w.orgNamed(ctx, me)
			}}, {"channels", said.channels, of(channels)}} {
			if len(part.ids) > 0 {
				kept[part.as] = named(part.ids, part.name)
			}
		}
		if said.mode != "" {
			kept["channel_restriction_mode"] = said.mode
		}
		return kept
	}
}

// auditConfig writes that one of the settings an app connects or is used by
// changed, where it did.
func (w *web) auditConfig(writer *store.Writer, me caller, app store.App, setting string, was, now any) error {
	before, err := json.Marshal(was)
	if err != nil {
		return err
	}
	after, err := json.Marshal(now)
	if err != nil || string(before) == string(after) {
		return err
	}
	return w.auditApp(writer, me, app, "app_config_changed", map[string]any{"setting": setting, "previous_value": json.RawMessage(before), "new_value": json.RawMessage(after)})
}

// keepACL has who may use an app and where changed, by what is said of it at that
// very change: nothing else is written meanwhile, so what is read there is what it
// was.
func (w *web) keepACL(ctx context.Context, me caller, app store.App, change func(store.AdminAppACL) (store.AdminAppACL, error)) (store.AdminAppACL, error) {
	acl := store.AdminAppACL{}
	err := me.data.Write(ctx, func(writer *store.Writer) error {
		was, err := me.data.AdminAppACLOf(ctx, app.ID, app.Org)
		if err == nil {
			acl, err = change(was)
		}
		if err == nil {
			err = writer.SetAdminAppACL(app.ID, app.Org, acl)
		}
		if err != nil {
			return err
		}
		return w.auditReach(ctx, writer, me, app, "app_permissions_changed", nil, aclReach(was), aclReach(acl))
	})
	if err == nil {
		w.apps.forget()
	}
	return acl, err
}

// keepFunctionAccess has one of the two things said of a function changed (of: by
// its makers, or by an administrator), by what is said of it at that very change,
// and answers the function as it is then.
func (w *web) keepFunctionAccess(ctx context.Context, me caller, one aFunction, action string, of func(*functionAccess) **whom, change func(whom) (whom, error)) (aFunction, error) {
	err := me.data.Write(ctx, func(writer *store.Writer) error {
		said, err := me.data.FunctionAccessOf(ctx, one.app.ID, one.callback)
		if err != nil {
			return err
		}
		one.access = functionAccess{}
		if said != "" {
			_ = json.Unmarshal([]byte(said), &one.access)
		}
		at, was := of(&one.access), whom{Type: "everyone"}
		if *at != nil {
			was = **at
		}
		now, err := change(was)
		if err != nil {
			return err
		}
		*at = &now
		kept, err := json.Marshal(one.access)
		if err != nil {
			return err
		}
		if err := writer.SetFunctionAccess(one.id(), one.app.ID, one.callback, one.function.Title, string(kept)); err != nil {
			return err
		}
		function := map[string]any{"function": map[string]string{"id": one.id(), "callback_id": one.callback, "name": cmpOr(one.function.Title, one.callback)}}
		return w.auditReach(ctx, writer, me, one.app, action, function, was.reach(), now.reach())
	})
	return one, err
}

// forNewTeams says whether an app installed over the whole organization is added
// to the workspaces made in it from then on.
func (w *web) forNewTeams(ctx context.Context, me caller, installation store.Installation, on bool) error {
	app, err := me.data.AppByID(ctx, installation.App)
	if err != nil {
		return err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		was, err := me.data.InstallationByID(ctx, installation.ID)
		if errors.Is(err, store.ErrNotFound) {
			return slackapi.Refuse("app_not_installed")
		} else if err != nil {
			return err
		}
		if err := writer.SetForNewTeams(installation.ID, on); err != nil || was.ForNewTeams == on {
			return err
		}
		action := "org_app_future_workspace_install_enabled"
		if !on {
			action = "org_app_future_workspace_install_disabled"
		}
		return w.auditApp(writer, me, app, action, nil)
	}); err != nil {
		return err
	}
	w.apps.forget()
	return nil
}
