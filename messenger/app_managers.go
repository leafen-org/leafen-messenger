package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/appdoc"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Manager apps, as the Web API has them: an app holding
// app_configurations:write takes up another app of its organization whose owner
// its person's token is (apps.connectManager), then changes, exports and
// deletes it with its own tokens (apps.manifest.update/export/delete), hearing
// managed_app_deleted when it goes; it lets one go (apps.disconnectManager),
// and only the first app that managed one may take it up again. An app that
// manages others, or one kept from being managed, isn't taken up.

var managerScopes = []string{"app_configurations:read", "app_configurations:write", "managed_apps:install"}

// managedApp is an app as its manager's token calls on it: the apps it
// manages, nothing else.
func (w *web) managedApp(ctx context.Context, call *slackapi.Call) (caller, store.App, appdoc.Manifest, error) {
	manifest := appdoc.Manifest{}
	me, err := appMe(call)
	if err != nil {
		return me, store.App{}, manifest, err
	}
	app, err := me.data.AppByID(ctx, arg(call, "app_id"))
	if err == nil && (app.Deleted || app.Org != me.workspace.Org) {
		err = store.ErrNotFound
	}
	if err != nil {
		return me, app, manifest, found(err, "invalid_app_id")
	}
	if manager, _, err := me.data.AppManager(ctx, app.ID); err != nil {
		return me, app, manifest, err
	} else if manager != me.app {
		return me, app, manifest, slackapi.Refuse("no_permission")
	}
	return me, app, manifest, json.Unmarshal([]byte(app.Manifest), &manifest)
}

// managerTarget is the app a manager call names, one of the organization's.
func managerTarget(ctx context.Context, me caller, call *slackapi.Call) (store.App, error) {
	id := arg(call, "app_id")
	if id == "" {
		return store.App{}, &slackapi.Error{Code: "missing_argument", Detail: "app_id"}
	}
	app, err := me.data.AppByID(ctx, id)
	if err != nil || app.Deleted || app.Org != me.workspace.Org {
		return app, slackapi.Refuse("app_not_found")
	}
	return app, nil
}

func (w *web) connectManager(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := appMe(call)
	if err != nil {
		return nil, err
	}
	if _, err := me.data.PersonByID(ctx, me.workspace, me.user.ID); err != nil {
		return nil, slackapi.Refuse("no_permission")
	}
	app, err := managerTarget(ctx, me, call)
	if err != nil {
		return nil, err
	}
	// Owned by the token's person; one they don't own is none of theirs.
	all, err := me.data.Standings(ctx, app.ID, me.user.PK)
	if err != nil {
		return nil, err
	}
	if !tends(all) || !all[0].LooksAfter {
		return nil, slackapi.Refuse("app_not_found")
	}
	manifest := appdoc.Manifest{}
	if json.Unmarshal([]byte(app.Manifest), &manifest) != nil || app.ID == me.app ||
		slices.ContainsFunc(append(manifest.OAuth.Scopes.Bot, manifest.OAuth.Scopes.User...), func(scope string) bool { return slices.Contains(managerScopes, scope) }) {
		return nil, slackapi.Refuse("app_not_eligible")
	}
	now, first, err := me.data.AppManager(ctx, app.ID)
	switch {
	case err != nil:
		return nil, err
	case now == me.app:
		return nil, slackapi.Refuse("app_already_managed")
	case now != "" || first != "" && first != me.app:
		return nil, slackapi.Refuse("app_managed_by_other_manager_app")
	}
	return slackapi.Result{}, me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SetAppManager(app.ID, me.app); err != nil {
			return err
		}
		return w.audit(writer, me, "app_manager_connected", map[string]any{"type": "app", "app": map[string]any{"id": app.ID, "name": app.Name}}, map[string]any{"manager": me.app})
	})
}

func (w *web) disconnectManager(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := appMe(call)
	if err != nil {
		return nil, err
	}
	app, err := managerTarget(ctx, me, call)
	if err != nil {
		return nil, err
	}
	now, _, err := me.data.AppManager(ctx, app.ID)
	switch {
	case err != nil:
		return nil, err
	case now == "":
		return nil, slackapi.Refuse("app_not_managed")
	case now != me.app:
		return nil, slackapi.Refuse("app_not_owned_by_manager_app")
	}
	return slackapi.Result{}, me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SetAppManager(app.ID, ""); err != nil {
			return err
		}
		return w.auditApp(writer, me, app, "app_manager_disconnected", map[string]any{"manager": me.app})
	})
}

// tellManagerDeleted tells the app managing one it was deleted (Slack's
// managed_app_deleted: its ID alone — the manager keeps what it needs).
func (w *web) tellManagerDeleted(ctx context.Context, data *store.Store, app store.App) {
	manager, _, err := data.AppManager(ctx, app.ID)
	if err != nil || manager == "" {
		return
	}
	installed, err := w.apps.installed(ctx)
	if err != nil {
		return
	}
	for _, one := range installed {
		if one.app.ID != manager || one.installation.Org != app.Org || one.installation.BotUser == 0 {
			continue
		}
		if hears, _ := one.manifest.Hears("managed_app_deleted"); hears {
			w.apps.tell(ctx, one, realtime.Event{"type": "managed_app_deleted", "app_id": app.ID, "event_ts": store.TS(w.now().UnixMicro())}, one.bot.ID, true)
		}
		return
	}
}

// managedRevoke takes an app its manager manages, installed over the whole
// organization, out of the workspaces it names — one it isn't added to passed
// over — and, asked so, no longer adds it to those made from now on
// (exclude_future_workspaces). It stays installed over the organization, in none
// of them if need be; one installed in a workspace by itself isn't taken out so.
// The manager's token must be of the whole organization itself: that it manages
// the app is what lets it, whoever its person is.
func (w *web) managedRevoke(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, manifest, err := w.managedApp(ctx, call)
	if err != nil {
		return nil, errorsAs(err, "no_permission", "app_not_owned_by_manager_app")
	}
	if me.installation.Workspace != "" {
		return nil, slackapi.Refuse("not_allowed_token_type")
	}
	var named []string
	switch given, err := structured(call, "team_ids", &named); {
	case err != nil, given && len(named) == 0, len(named) > 100:
		return nil, slackapi.Refuse("invalid_arguments")
	case !given:
		return nil, &slackapi.Error{Code: "missing_argument", Detail: "team_ids"}
	}
	all, _, err := orgPlaces(ctx, me)
	if err != nil {
		return nil, err
	}
	teams := []store.Workspace{}
	for _, id := range named {
		if !strings.HasPrefix(id, "T") {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		at := slices.IndexFunc(all, func(place store.Workspace) bool { return place.ID == id })
		if at < 0 {
			return nil, slackapi.Refuse("team_not_found")
		}
		teams = append(teams, all[at])
	}
	installation, err := me.data.OrgInstallation(ctx, app.ID, me.workspace.Org)
	if errors.Is(err, store.ErrNotFound) {
		if !manifest.Settings.OrgDeploy {
			return nil, slackapi.Refuse("app_not_org_aware")
		}
		return nil, slackapi.Refuse("app_not_org_installed")
	} else if err != nil {
		return nil, err
	}
	if flag(call, "exclude_future_workspaces") {
		if err := w.forNewTeams(ctx, me, installation, false); err != nil {
			return nil, err
		}
	}
	return slackapi.Result{}, w.changeTeams(ctx, me, installation, teams, false)
}

// managedPermissions sets who may use an app its manager manages: once,
// the same again answered as done.
func (w *web) managedPermissions(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, _, err := w.managedApp(ctx, call)
	if err != nil {
		return nil, err
	}
	access := store.AppAccess{Kind: arg(call, "permissions")}
	if access.Kind != "everyone" && access.Kind != "app_owner" && access.Kind != "specific_users" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if _, err := structured(call, "user_ids", &access.Users); err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if _, err := structured(call, "usergroup_ids", &access.Usergroups); err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	named := len(access.Users) + len(access.Usergroups)
	switch {
	case access.Kind == "specific_users" && named == 0:
		return nil, slackapi.Refuse("named_entities_required")
	case access.Kind != "specific_users" && named > 0:
		return nil, slackapi.Refuse("named_entities_not_allowed")
	case named > 200:
		return nil, slackapi.Refuse("too_many_named_entities")
	}
	for _, id := range access.Users {
		if person, err := me.data.PersonByID(ctx, me.workspace, id); err != nil || person.Role == "" {
			return nil, slackapi.Refuse("user_not_found")
		}
	}
	for _, id := range access.Usergroups {
		if _, err := w.administeredGroup(ctx, me, id); err != nil {
			return nil, slackapi.Refuse("usergroup_not_found")
		}
	}
	slices.Sort(access.Users)
	slices.Sort(access.Usergroups)
	kept, err := me.data.AppAccessOf(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	if kept.Kind != "" {
		if kept.Kind == access.Kind && slices.Equal(kept.Users, access.Users) && slices.Equal(kept.Usergroups, access.Usergroups) {
			return slackapi.Result{}, nil
		}
		return nil, slackapi.Refuse("acl_already_set")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SetAppAccess(app.ID, access); err != nil {
			return err
		}
		now := appReach{kind: access.Kind, users: access.Users, groups: access.Usergroups}
		return w.auditReach(ctx, writer, me, app, "app_permissions_changed", map[string]any{"manager": me.app}, appReach{}, now)
	}); err != nil {
		return nil, err
	}
	w.apps.forget()
	return slackapi.Result{}, nil
}

// mayUse says whether a person may use an app its manager set an access for.
func (w *web) mayUse(ctx context.Context, me caller, app string) bool {
	access, err := me.data.AppAccessOf(ctx, app)
	if err != nil {
		return false
	}
	switch access.Kind {
	case "", "everyone":
		return true
	case "app_owner":
		owners, err := me.data.Collaborators(ctx, app)
		return err == nil && slices.Contains(owners, me.user.PK)
	}
	if slices.Contains(access.Users, me.user.ID) {
		return true
	}
	for _, id := range access.Usergroups {
		if group, err := me.data.Usergroup(ctx, me.workspace.Org, id); err == nil && slices.Contains(group.Users, me.user.ID) {
			return true
		}
	}
	return false
}
