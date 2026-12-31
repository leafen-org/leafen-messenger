package messenger

import (
	"context"
	"errors"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/appdoc"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// An app installed over a whole organization (an org-ready app): an
// administrator of the organization installs it once, and it reaches the
// workspaces they add it to — at its installing, up to five, or later from the
// organization's installed apps —, told team_access_granted of each and
// team_access_revoked of one it is taken out of. Its tokens read those
// workspaces alone (store.WithinInstallation); a call it makes names the one it
// is about (team_id), and one it isn't added to is not granted to it.

func (w *web) registerOrgApps(api *slackapi.API) {
	// The messenger's own, for its screens: the organization's installed
	// apps, and adding one installed over it to workspaces or taking it out of
	// them.
	api.Handle(adminAppsInstalledListMethod, reading(w.adminInstalledApps))
	api.Handle(adminAppsTeamsAddMethod, changing(w.adminAppTeams(true)))
	api.Handle(adminAppsTeamsRemoveMethod, changing(w.adminAppTeams(false)))
}

// What an agent's person is asked before it adds such an app to workspaces
// or takes it out of them, as of any app an administrator decides on.
func init() {
	adminQuestions["admin.apps.teams.add"] = asking{ko: "앱을 워크스페이스에 추가", en: "Add an app to workspaces", about: (*question).appTeams}
	adminQuestions["admin.apps.teams.remove"] = asking{ko: "앱을 워크스페이스에서 제거", en: "Take an app out of workspaces", about: (*question).appTeams}
}

// mostTeamsAtInstall is how many workspaces an app installed over an
// organization is added to as it is installed.
const mostTeamsAtInstall = 5

// orgTeamMethods are those an installation over a whole organization calls
// about one of its workspaces, naming it (team_id): without it they are refused
// missing_argument.
var orgTeamMethods = map[string]bool{"bots.info": true, "chat.scheduledMessages.list": true, "conversations.create": true, "conversations.list": true,
	"files.list": true, "migration.exchange": true, "reactions.list": true, "search.all": true, "search.files": true, "search.messages": true,
	"team.accessLogs": true, "team.billableInfo": true, "team.integrationLogs": true, "team.profile.get": true, "users.conversations": true,
	"users.list": true, "usergroups.users.update": true, "usergroups.users.list": true, "usergroups.update": true, "usergroups.list": true,
	"usergroups.create": true, "usergroups.disable": true, "usergroups.enable": true}

// reachesFor is an installation over a whole organization as its token for a
// person reaches, and the workspaces it does: of those it is added to, the ones
// they are in — not one they were taken out of or left, nor one they never came
// into, whose people their own sign-in doesn't list either.
func reachesFor(ctx context.Context, data *store.Store, installation store.Installation, user int64) (store.Installation, []store.Workspace, error) {
	if installation.Workspace != "" || len(installation.Teams) == 0 {
		return installation, nil, nil
	}
	reached, err := data.MemberOf(ctx, user)
	if err != nil {
		return installation, nil, err
	}
	reached = slices.DeleteFunc(reached, func(one store.Workspace) bool { return !installation.Covers(one.ID) })
	if len(reached) == 0 {
		return installation, nil, slackapi.Refuse("account_inactive")
	}
	installation.Teams = nil
	for _, one := range reached {
		installation.Teams = append(installation.Teams, one.ID)
	}
	return installation, reached, nil
}

// everywhere says whether an app installed over a whole organization is added
// to every workspace of it, and the person its token is for was taken out of
// none.
func (me caller) everywhere(ctx context.Context) (bool, error) {
	all, err := me.data.Workspaces(ctx)
	if err != nil {
		return false, err
	}
	out := []string{}
	if me.bot == "" {
		if out, err = me.data.OutOf(ctx, me.user.PK); err != nil {
			return false, err
		}
	}
	return !slices.ContainsFunc(all, func(one store.Workspace) bool {
		return one.Org == me.installation.Org && (!me.installation.Covers(one.ID) || slices.Contains(out, one.ID))
	}), nil
}

// workspaceOf is the workspace an installation's calls are made in: its own,
// or, over a whole organization, the first it is added to (the
// organization's first while it is added to none).
func (w *web) workspaceOf(ctx context.Context, data *store.Store, installation store.Installation) (store.Workspace, error) {
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return store.Workspace{}, err
	}
	for _, workspace := range workspaces {
		if installation.Covers(workspace.ID) {
			return workspace, nil
		}
	}
	if first := slices.IndexFunc(workspaces, func(one store.Workspace) bool { return installation.Workspace == "" && one.Org == installation.Org }); first >= 0 {
		return workspaces[first], nil
	}
	return store.Workspace{}, slackapi.Refuse("team_not_found")
}

// placeOrgCalls places each call a token of an installation over a whole
// organization makes where it names (team_id): in one of the workspaces it
// reaches, read there alone — one it isn't added to, or its person is out of,
// is not granted to it. A conversation it finds in none of them is not granted
// either while the app isn't in every workspace: it can't tell where the
// conversation is.
func (w *web) placeOrgCalls(ctx context.Context, token *slackapi.Token, me caller, reaches store.Installation) {
	if me.installation.Workspace != "" || me.app == "" {
		return
	}
	token.Placed = func(method string, args map[string]any) (any, error) {
		team, _ := args["team_id"].(string)
		// What this one names is where the app it manages goes, not where it calls.
		if method == appsManagedInstallMethod {
			return me, nil
		}
		if team == "" {
			if orgTeamMethods[method] {
				return me, &slackapi.Error{Code: "missing_argument", Detail: "team_id"}
			}
			return me, nil
		}
		if !reaches.Covers(team) {
			return me, slackapi.Refuse("team_access_not_granted")
		}
		place, err := w.orgWorkspace(ctx, me, team)
		if err != nil {
			return me, err
		}
		there := me
		there.workspace, there.data = place, me.data.Within(team)
		if len(me.reached) > 0 {
			there.reached = []store.Workspace{place}
		}
		return there, nil
	}
	token.Refused = func(err error) error {
		refusal := &slackapi.Error{}
		if !errors.As(err, &refusal) || refusal.Code != "channel_not_found" {
			return err
		}
		if everywhere, failed := me.everywhere(ctx); failed == nil && !everywhere {
			return slackapi.Refuse("team_access_not_granted")
		}
		return err
	}
}

// installationOf is an app's installation where the caller is: their
// workspace's, or the organization's (added to it or not).
func installationOf(ctx context.Context, me caller, app string) (store.Installation, error) {
	one, err := me.data.InstallationIn(ctx, app, me.workspace)
	if errors.Is(err, store.ErrNotFound) {
		return me.data.OrgInstallation(ctx, app, me.workspace.Org)
	}
	return one, err
}

// orgTeams are the organization's workspaces a call names (team_ids —
// team_id is the one it is made in), none of another's; at most most of
// them, 0 for any number.
func (w *web) orgTeams(ctx context.Context, me caller, call *slackapi.Call, most int) ([]store.Workspace, error) {
	named := listed(call, "team_ids")
	if most > 0 && len(named) > most {
		return nil, slackapi.Refuse("too_many_teams")
	}
	found := []store.Workspace{}
	for _, id := range named {
		place, err := w.orgWorkspace(ctx, me, id)
		if err != nil {
			return nil, err
		}
		found = append(found, place)
	}
	return found, nil
}

// changeTeams adds an installation over a whole organization to workspaces
// of it, or takes it out of them, and tells it of those it now reaches or
// no longer does — and the organization's other apps of those it was taken out
// of.
func (w *web) changeTeams(ctx context.Context, me caller, installation store.Installation, teams []store.Workspace, add bool) error {
	ids := []string{}
	for _, one := range teams {
		ids = append(ids, one.ID)
	}
	changed := []string{}
	app, err := me.data.AppByID(ctx, installation.App)
	if err != nil {
		return err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		action := "app_added_to_workspaces"
		if add {
			changed, err = writer.AddTeams(installation.ID, ids, me.user.PK, w.now())
		} else {
			action = "app_removed_from_workspaces"
			changed, err = writer.RemoveTeams(installation.ID, ids)
		}
		if err != nil || len(changed) == 0 {
			return err
		}
		return w.audit(writer, me, action, map[string]any{"type": "app", "app": map[string]any{"id": app.ID, "name": app.Name}}, map[string]any{"team_ids": changed})
	}); err != nil {
		return err
	}
	if len(changed) == 0 {
		return nil
	}
	w.apps.forget()
	kind := "team_access_granted"
	if !add {
		kind = "team_access_revoked"
	}
	w.tellApp(ctx, installation, realtime.Event{"type": kind, "team_ids": changed})
	if !add {
		for _, team := range changed {
			w.tellAppTakenOut(ctx, me, app, installation.Org, team)
		}
	}
	w.sendToOrg(ctx, me, appsChangedTold())
	return nil
}

// adminAppTeams adds an app installed over the organization to workspaces
// of it (add) or takes it out of them, as its administrators may. Adding,
// default_for_future_teams says whether each workspace made in the
// organization from now on gets it too (default for future workspaces), which
// may be all that is asked.
func (w *web) adminAppTeams(add bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.orgAdmin(ctx, call)
		if err != nil {
			return nil, err
		}
		installation, err := me.data.OrgInstallation(ctx, arg(call, "app_id"), me.workspace.Org)
		if err != nil {
			return nil, found(err, "app_not_installed")
		}
		teams, err := w.orgTeams(ctx, me, call, 0)
		if err != nil {
			return nil, err
		}
		_, said := call.Args["default_for_future_teams"]
		if len(teams) == 0 && !(add && said) {
			return nil, &slackapi.Error{Code: "missing_argument", Detail: "team_ids"}
		}
		if add && said {
			if err := w.forNewTeams(ctx, me, installation, flag(call, "default_for_future_teams")); err != nil {
				return nil, err
			}
		}
		if len(teams) == 0 {
			w.sendToOrg(ctx, me, appsChangedTold())
			return slackapi.Result{}, nil
		}
		return slackapi.Result{}, w.changeTeams(ctx, me, installation, teams, add)
	}
}

// addToNewTeam adds the apps installed over an organization that each new
// workspace of it gets (default for future workspaces) to one just made,
// telling each it may reach it now.
func (w *web) addToNewTeam(ctx context.Context, me caller, org, team string) error {
	installations, err := me.data.Installations(ctx, org, "")
	if err != nil {
		return err
	}
	for _, one := range installations {
		if one.Workspace != "" || !one.ForNewTeams {
			continue
		}
		place, err := w.orgWorkspace(ctx, me, team)
		if err != nil {
			return err
		}
		if err := w.changeTeams(ctx, me, one, []store.Workspace{place}, true); err != nil {
			return err
		}
	}
	return nil
}

// adminInstalledApps are the apps installed in the caller's workspace or
// over its whole organization, as its administrators see them: where each
// is installed (the workspaces one over the organization is added to) and
// what it was granted — and, of one they may see that of (mayOversee), who its
// settings and what it hears are open to (app_access.go). To the organization's administrators,
// asking for every one (every), those of all its workspaces.
func (w *web) adminInstalledApps(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if refusal := (*slackapi.Error)(nil); errors.As(err, &refusal) && refusal.Code == "not_an_admin" {
		me, err = w.orgAdmin(ctx, call)
	}
	if err != nil {
		return nil, err
	}
	installations, err := me.data.Installations(ctx, me.workspace.Org, "")
	if err != nil {
		return nil, err
	}
	role, err := me.data.OrgRole(ctx, me.workspace.Org, me.user.PK)
	if err != nil {
		return nil, err
	}
	every := isAdmin(role) && flag(call, "every")
	standings, err := me.data.AllStandings(ctx, me.workspace.Org, me.user.PK)
	if err != nil {
		return nil, err
	}
	rows := []installedAppWire{}
	for _, one := range installations {
		if one.Workspace != "" && one.Workspace != me.workspace.ID && !every {
			continue
		}
		app, manifest, err := w.appHere(ctx, me, one.App)
		if err != nil {
			continue
		}
		object := appObject(app, manifest)
		object.CanDelete = ofSole(standings[app.ID]) && !tends(standings[app.ID])
		if bots, err := me.data.PeopleByPK(ctx, me.workspace, []int64{one.BotUser}); err == nil {
			if bot, ok := bots[one.BotUser]; ok {
				image := photoURL(bot.Profile)
				object.Image = &image
			}
		}
		said, err := me.data.AppPolicyOf(ctx, me.workspace.ID, app.ID)
		if err != nil {
			return nil, err
		}
		scopes, administers, err := administering(ctx, me, one)
		if err != nil {
			return nil, err
		}
		row := installedAppWire{App: object, IsEnterpriseInstall: one.Workspace == "", TeamIDs: filled(one.Places()), DefaultForFutureTeams: one.ForNewTeams,
			Scopes: filled(slices.Concat(one.BotScopes, scopes)), DateInstalled: one.InstalledAt, Resolution: said.Status,
			OrgDeployEnabled: manifest.Settings.OrgDeploy, Source: appSource(app, me), Administers: administers}
		// The app that manages it, if one does (app_managers.go), by its name.
		if manager, _, err := me.data.AppManager(ctx, app.ID); err == nil && manager != "" {
			if them, err := me.data.AppByID(ctx, manager); err == nil {
				row.ManagerApp = &namedWire{ID: them.ID, Name: them.Name}
			}
		}
		if every && (len(manifest.Features.Unfurls) > 0 || manifest.Features.RichPreviews != nil && manifest.Features.RichPreviews.Active) && maySayForAll(ctx, me, app) == nil {
			config, err := me.data.AdminAppConfigOf(ctx, app.ID, me.workspace.Org)
			if err != nil {
				return nil, err
			}
			row.RichLinkPreviewType = cmpOr(config.Preview, "default_to_global_setting")
		}
		if mayOversee(standings[app.ID], nil) == nil {
			if row.Access, err = w.appAccess(ctx, me, app, manifest); err != nil {
				return nil, err
			}
		}
		rows = append(rows, row)
	}
	return slackapi.Answer(installedAppsAnswer{InstalledApps: rows, CanManageOrg: isAdmin(role), EnterpriseID: me.workspace.Org}), nil
}

// orgInstallInfo says, of an app whoever looks after it reads, whether they
// may install it over their whole organization — one that may be
// (org_deploy_enabled), by its administrators — and the organization's name;
// nothing of one that may not be.
func (w *web) orgInstallInfo(ctx context.Context, me caller, manifest appdoc.Manifest) (*bool, *string) {
	if !manifest.Settings.OrgDeploy {
		return nil, nil
	}
	role, err := me.data.OrgRole(ctx, me.workspace.Org, me.user.PK)
	can, named := err == nil && isAdmin(role), w.orgNamed(ctx, me)
	return &can, &named
}

// appSource is where an installed app comes from, as the organization's
// installed apps say it: made in the organization (internal), or brought from
// another (distributed). A server has no marketplace to bring one from.
func appSource(app store.App, me caller) string {
	if app.Org == me.workspace.Org {
		return "internal"
	}
	return "distributed"
}
