package messenger

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/appdoc"
	"leafen.org/leafen/leafen-messenger/messenger/ids"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// An app that administers an organization: its primary owner lets it, as they
// install it over the whole organization, by hand from the screens. What they
// said yes to is a grant (store.AdminGrant), and the tokens given for that yes
// alone have it: they call the Web API's administrators' methods, by the scopes
// granted, as that owner would. Whatever else gives an app a token — another
// administrator's yes, one for a workspace, an agent's, a manager app's, the
// CLI's — gives none, and its administrators' scopes open nothing.

// adminScopes are the administrators' scopes an app asks for that open
// something here.
func adminScopes(asked []string) []string {
	return slices.DeleteFunc(slices.Clone(asked), func(scope string) bool { return !slices.Contains(slackapi.AdminScopes(), scope) })
}

// byHand says whether a person makes a call themselves, signed in: no token's,
// no agent's by its connection's key, no installed app's, and none of the
// messenger's own.
func byHand(call *slackapi.Call) bool {
	return call.Authed && call.As == nil && call.Token == nil && call.Person.SessionID != "" && !call.Person.Key() && call.Person.App.ID == ""
}

// mayGrantAdmin says whether the caller's yes to installing an app over their
// whole organization would let it administer it.
func (w *web) mayGrantAdmin(ctx context.Context, call *slackapi.Call, me caller) (bool, error) {
	if !byHand(call) {
		return false, nil
	}
	role, err := me.data.OrgRole(ctx, me.workspace.Org, me.user.PK)
	return role == "primary_owner", err
}

// administersOf is what an app asks to administer and whether the caller's yes
// opens it, for the page that asks them for one; nil for an app that asks for
// none of it.
func (w *web) administersOf(ctx context.Context, call *slackapi.Call, me caller, manifest appdoc.Manifest, asked []string) (*appAdministersWire, error) {
	said := appAdministersWire{Scopes: adminScopes(asked), Heard: []string{}, Nothing: []string{}}
	for _, scope := range asked {
		if slackapi.Administers(scope) && !slices.Contains(said.Scopes, scope) {
			said.Nothing = append(said.Nothing, scope)
		}
	}
	if len(said.Scopes)+len(said.Nothing) == 0 {
		return nil, nil
	}
	after, err := looksAfter(ctx, me.data, me.workspace, me.user.PK)
	if err != nil {
		return nil, err
	}
	// An administrator's token hears what they are asked, whatever it opens (hearsAs).
	for event, scope := range map[string]string{"app_requested": readsApps, "invite_requested": readsInvites} {
		if _, asPerson := manifest.Hears(event); after && asPerson && slices.Contains(said.Scopes, scope) {
			said.Heard = append(said.Heard, scope)
		}
	}
	slices.Sort(said.Heard)
	if manifest.Settings.OrgDeploy && len(said.Scopes) > 0 {
		said.Opens, err = w.mayGrantAdmin(ctx, call, me)
	}
	return &said, err
}

// adminYes are the administrators' scopes a yes grants an app that asks some
// for whoever says it: those they are for, where it is given over the whole
// organization (org) by its primary owner, by hand; none otherwise.
func (w *web) adminYes(ctx context.Context, call *slackapi.Call, me caller, org bool, asked []string) ([]string, error) {
	scopes := adminScopes(asked)
	if !org || len(scopes) == 0 {
		return nil, nil
	}
	if may, err := w.mayGrantAdmin(ctx, call, me); err != nil || !may {
		return nil, err
	}
	return scopes, nil
}

// grantAdmin keeps the grant of a yes as the app is installed, and is what its
// token is given for it: "" for none — whoever said yes may have handed the
// organization on since.
func (w *web) grantAdmin(writer *store.Writer, me caller, app store.App, installation store.Installation, scopes []string, at time.Time) (string, error) {
	if len(scopes) == 0 {
		return "", nil
	}
	id, err := ids.Named("Ag", 12)
	if err != nil {
		return "", err
	}
	kept, err := writer.KeepAdminGrant(store.AdminGrant{ID: id, Installation: installation.ID, User: me.user.PK, Scopes: scopes, At: at.Unix()})
	if err != nil || !kept {
		return "", err
	}
	return id, w.auditApp(writer, me, app, "app_admin_access_granted", map[string]any{"scopes": scopes})
}

// adminEnded records each grant of the caller's organization the write just
// ended (who for nobody), and names their apps: a way that may end one says so
// by this, in the same write.
func adminEnded(writer *store.Writer, org string, who store.AuditedPerson, at time.Time) ([]map[string]any, error) {
	ended, err := writer.EndedAdminGrants(org)
	apps := []map[string]any{}
	for _, one := range ended {
		if err != nil {
			return nil, err
		}
		by, failed := writer.AuditedPerson(org, one.User)
		if failed != nil {
			return nil, failed
		}
		app := appEntity(store.App{ID: one.App, Name: one.Name})
		err = auditAs(writer, org, "", who, "app_admin_access_ended", app, map[string]any{"scopes": one.Scopes, "reason": one.Why, "granted_by": auditedUser(by)["user"]}, at)
		apps = append(apps, map[string]any{"id": one.App, "name": one.Name})
	}
	return apps, err
}

// adminEnded is that for what the caller did.
func (w *web) adminEnded(writer *store.Writer, me caller) ([]map[string]any, error) {
	who := me.audited()
	if who.Name == "" && me.user.PK != 0 {
		found, err := writer.AuditedPerson(me.workspace.Org, me.user.PK)
		if err != nil {
			return nil, err
		}
		who = found
	}
	return adminEnded(writer, me.workspace.Org, who, w.now())
}

// adminEndedIn is that for those someone gave in the organizations of the
// workspaces they were in, as their account goes: nobody's doing here.
func adminEndedIn(writer *store.Writer, places []store.Workspace) error {
	for _, place := range places {
		// Said once, an organization's have nothing left to say.
		if _, err := adminEnded(writer, place.Org, store.AuditedPerson{}, time.Now()); err != nil {
			return err
		}
	}
	return nil
}

// ownerPassed records that an organization or a workspace of it was handed on,
// with the apps its primary owner let administer it that do no longer.
func (w *web) ownerPassed(writer *store.Writer, me caller, to store.Person, details map[string]any) error {
	apps, err := w.adminEnded(writer, me)
	if err != nil {
		return err
	}
	if len(apps) > 0 {
		details["apps_no_longer_administering"] = apps
	}
	return w.audit(writer, me, "owner_transferred", userEntity(to), details)
}

// administering is what an installation's people's tokens may do, an
// administrator's scopes as far as they are open, and those with who opened
// them last and when, as the administrators' list of apps says it; nil for none.
func administering(ctx context.Context, me caller, one store.Installation) ([]string, map[string]any, error) {
	if one.Workspace != "" || !slices.ContainsFunc(one.UserScopes, slackapi.Administers) {
		return openScopes(one.UserScopes, nil), nil, nil
	}
	standing, err := me.data.AdminGrants(ctx, one.Org)
	if err != nil {
		return nil, nil, err
	}
	standing = slices.DeleteFunc(standing, func(grant store.AdminGrant) bool { return grant.Installation != one.ID })
	if len(standing) == 0 {
		return openScopes(one.UserScopes, nil), nil, nil
	}
	open := []string{}
	for _, grant := range standing {
		open = append(open, grant.Scopes...)
	}
	people, err := me.data.PeopleByPK(ctx, store.Workspace{Org: one.Org}, []int64{standing[0].User})
	if err != nil {
		return nil, nil, err
	}
	who := people[standing[0].User]
	return openScopes(one.UserScopes, open), map[string]any{"scopes": slices.Compact(slices.Sorted(slices.Values(open))), "date": standing[0].At,
		"by": map[string]any{"id": who.ID, "name": who.Name()}}, nil
}

// scopesOf is what an app is told a token it was given may do, of the scopes
// said yes to: an administrator's only where its owner's grant opens it.
func scopesOf(ctx context.Context, data *store.Store, token string, scopes []string) (string, error) {
	if !slices.ContainsFunc(scopes, slackapi.Administers) {
		return strings.Join(scopes, ","), nil
	}
	kept, err := data.TokenByValue(ctx, token)
	if err != nil {
		return "", err
	}
	granted, err := data.Administers(ctx, kept)
	return strings.Join(openScopes(scopes, granted), ","), err
}

// openScopes are scopes without an administrator's that aren't granted.
func openScopes(scopes, granted []string) []string {
	return slices.DeleteFunc(slices.Clone(scopes), func(scope string) bool { return slackapi.Administers(scope) && !slices.Contains(granted, scope) })
}

// throughApp is an installation as the audit log names the app what was done was
// done through: by its bot, or by a person's token, of some scopes.
func throughApp(one store.Installation, bot bool, scopes []string) store.Through {
	app := store.Through{App: one.App, Place: cmp.Or(one.Workspace, one.Org), Scopes: scopes}
	if bot {
		app.Scopes, app.BotScopes = nil, scopes
	}
	return app
}

// readThrough is the file as a record of what someone read is written in it:
// through their app, where it was one's token or an address given it that did.
func readThrough(data *store.Store, me caller) *store.Store {
	if me.app == "" {
		return data
	}
	scopes := openScopes(me.installation.UserScopes, nil)
	if me.bot != "" {
		scopes = me.installation.BotScopes
	}
	return data.Through(throughApp(me.installation, me.bot != "", scopes))
}

// overseer is whom a call of an administrators' method is made as, by a token
// granted its scope: the primary owner who granted it, as they call it from the
// screens — of their whole organization, in the workspace it names where they
// are in that one —, not where the app is added to.
func (w *web) overseer(ctx context.Context, data *store.Store, installation store.Installation, user int64, scopes []string, method string, args map[string]any) (caller, error) {
	places, err := data.MemberOf(ctx, user)
	if err != nil {
		return caller{}, err
	}
	places = slices.DeleteFunc(places, func(one store.Workspace) bool { return one.Org != installation.Org })
	if len(places) == 0 {
		return caller{}, slackapi.Refuse("account_inactive")
	}
	me, err := w.callerOf(ctx, data, places[0].ID, user)
	if err != nil {
		return caller{}, err
	}
	if paused, err := data.AccessPaused(ctx, installation.Org, user); err != nil {
		return caller{}, err
	} else if paused {
		return caller{}, slackapi.Refuse("access_paused")
	}
	me.itself, me.workspaces, me.acting, me.installation = false, places, installation.App, installation
	me.data = data.Through(throughApp(installation, false, scopes))
	team, _ := args["team_id"].(string)
	if team == "" && orgTeamMethods[method] {
		return me, &slackapi.Error{Code: "missing_argument", Detail: "team_id"}
	}
	if place, in := me.in(team); in {
		me.workspace, me.named = place, true
	}
	return me, nil
}

// placeAdminCalls has a token's calls of administrators' methods made as the
// owner who granted it them (overseer), whatever becomes of its others
// (refused, why the app itself reaches nothing for them; nil for it does).
func (w *web) placeAdminCalls(ctx context.Context, data *store.Store, token *slackapi.Token, kept store.Token, installation store.Installation, refused error) {
	others := token.Placed
	token.Placed = func(method string, args map[string]any) (any, error) {
		if slackapi.AdminMethod(method) {
			// What it doesn't find isn't there, wherever the app is added to.
			token.Refused = nil
			return w.overseer(ctx, data, installation, kept.User, kept.Scopes, method, args)
		}
		if refused != nil || others == nil {
			return token.As, refused
		}
		return others(method, args)
	}
}
