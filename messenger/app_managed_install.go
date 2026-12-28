package messenger

import (
	"context"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/appdoc"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Installing an app its manager manages, by the manager's own token
// (apps.managedInstall). A manager installed in a workspace installs it there. One
// installed over the whole organization installs an app that may be over the
// organization too, and adds it to workspaces: to all of them where none is named,
// or the organization is, and then to those made later — unless told not to
// (exclude_future_workspaces) —, or to those named alone. Installed again it keeps
// what it is in, and is added to more; it is taken out of none.

// mostManagedTeams is how many workspaces one call names at most.
const mostManagedTeams = 100

// managedTarget is where a call installs an app.
type managedTarget struct {
	// whole is the whole organization, named by its ID.
	whole bool
	teams []store.Workspace
}

// managedTargets reads which of the organization's workspaces a call names
// (team_id, or team_ids up to a hundred). Its person must be in each it names in a
// list.
func (w *web) managedTargets(ctx context.Context, me caller, call *slackapi.Call) (managedTarget, error) {
	target, named := managedTarget{}, []string(nil)
	given, err := structured(call, "team_ids", &named)
	one := arg(call, "team_id")
	switch {
	case err != nil, given && len(named) == 0, len(named) > mostManagedTeams,
		slices.ContainsFunc(named, func(id string) bool { return !strings.HasPrefix(id, "T") }):
		return target, slackapi.Refuse("invalid_arguments")
	case one != "" && given:
		return target, slackapi.Refuse("specify_team_id_or_team_ids")
	case one != "" && one == me.workspace.Org:
		target.whole = true
		return target, nil
	case one != "":
		named = []string{one}
	}
	all, _, err := orgPlaces(ctx, me)
	if err != nil {
		return target, err
	}
	for _, id := range named {
		at := slices.IndexFunc(all, func(place store.Workspace) bool { return place.ID == id })
		if at < 0 {
			return target, slackapi.Refuse("restricted_action")
		}
		if !slices.ContainsFunc(target.teams, func(place store.Workspace) bool { return place.ID == id }) {
			target.teams = append(target.teams, all[at])
		}
	}
	return target, nil
}

// managedInstall installs an app its manager manages: a bot's token only installs
// it again where it is.
func (w *web) managedInstall(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, manifest, err := w.managedApp(ctx, call)
	if err != nil {
		return nil, err
	}
	// Read into their own lists: the manifest's stay what it asks.
	var bots []string
	users := manifest.OAuth.Scopes.User
	if given, err := structured(call, "bot_scopes", &bots); err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	} else if !given {
		bots = manifest.OAuth.Scopes.Bot
	}
	var asked []string
	if given, err := structured(call, "user_scopes", &asked); err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	} else if given {
		if me.bot != "" {
			return nil, slackapi.Refuse("user_scopes_not_allowed_for_bot_token")
		}
		users = asked
	}
	if !within(bots, manifest.OAuth.Scopes.Bot) || !within(users, manifest.OAuth.Scopes.User) {
		return nil, slackapi.Refuse("scopes_exceed_app_config")
	}
	target, err := w.managedTargets(ctx, me, call)
	if err != nil {
		return nil, err
	}
	asks, reason, err := managedApproval(me, call)
	if err != nil {
		return nil, err
	}
	answer, given, tokens := managedInstallAnswer{AppID: app.ID, TeamID: me.workspace.ID}, grant{bot: bots, user: users}, map[string]string{}
	if me.installation.Workspace == "" {
		answer.TeamID = me.workspace.Org
	}
	if me.installation.Workspace == "" && manifest.Settings.OrgDeploy {
		given.org, given.alone = true, true
		tokens, err = w.managedOverOrg(ctx, me, app, manifest, given, target, !flag(call, "exclude_future_workspaces"))
	} else {
		tokens, err = w.managedInPlaces(ctx, me, app, manifest, given, target)
	}
	if err != nil {
		return w.managedRefused(ctx, app, given, asks, reason, err)
	}
	answer.APIAccessTokens = managedAccessTokensWire{BotAccessToken: tokens["bot"], UserAccessToken: tokens["user"]}
	if app.Socket {
		token := newSecret("xapp-1-"+app.ID+"-", 32)
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			return writer.AddToken(token, store.Token{Kind: "app", App: app.ID, Scopes: []string{"connections:write"}}, w.now())
		}); err != nil {
			return nil, err
		}
		answer.AppLevelToken = token
	}
	return slackapi.Answer(answer), nil
}

// managedApproval is whether a call asks the administrators for what it may not
// install by itself (request_approval), and why (approval_request_reason).
func managedApproval(me caller, call *slackapi.Call) (bool, string, error) {
	asks, reason := flag(call, "request_approval"), strings.TrimSpace(arg(call, "approval_request_reason"))
	switch {
	case asks && me.bot != "":
		return false, "", slackapi.Refuse("request_approval_not_allowed_for_bot_token")
	case len([]rune(reason)) > mostAppReason:
		return false, "", slackapi.Refuse("invalid_arguments")
	case strings.ContainsAny(reason, "<>"):
		return false, "", slackapi.Refuse("invalid_approval_request_reason")
	}
	return asks, reason, nil
}

// approvalNeeded is that only a workspace's administrators install an app there,
// and who would by a manager's token.
type approvalNeeded struct {
	error
	there caller
}

func (one *approvalNeeded) Unwrap() error { return one.error }

// managedRefused is a refusal to install a managed app, as the method words those
// an administrator's decision could change, with where a person may install it or
// ask for it themselves. One that asks (asks) asks the administrators of the first
// workspace that refused it, once: it waits for them from then on, and the same call
// installs the app when they have approved it. Adding an app to every workspace at
// once waits for nobody's answer, as it is the organization's administrators' alone
// to do: nothing is asked for it.
func (w *web) managedRefused(ctx context.Context, app store.App, given grant, asks bool, reason string, err error) (slackapi.Result, error) {
	needed := &approvalNeeded{}
	if errors.As(err, &needed) {
		there, address := needed.there, slackapi.Result{"oauth_authorize_url": Prefix + "oauth/v2/authorize?client_id=" + app.ClientID}
		waits, err := there.data.AppRequestOf(ctx, there.workspace.ID, app.ID, there.user.PK)
		set, unread := settingsOf(ctx, there.data, there.workspace.ID)
		switch {
		case err != nil || unread != nil:
			return nil, errors.Join(err, unread)
		case !waits && !set.AppRequests:
			return address, slackapi.Refuse("app_approval_request_denied")
		case !waits && !asks:
			return address, slackapi.Refuse("app_approval_request_eligible")
		case !waits:
			if reason == "" {
				reason = w.managedReason(ctx, there)
			}
			if address["request_id"], err = w.askForApp(ctx, there, app, slices.Concat(given.bot, given.user), reason); err != nil {
				return nil, err
			}
		}
		return address, slackapi.Refuse("app_approval_request_pending")
	}
	as := map[string]string{"app_approval_required": "app_approval_request_eligible", "app_restricted": "app_approval_request_denied"}
	refusal := &slackapi.Error{}
	if !errors.As(err, &refusal) || as[refusal.Code] == "" {
		return nil, err
	}
	return slackapi.Result{"oauth_authorize_url": Prefix + "oauth/v2/authorize?client_id=" + app.ClientID}, slackapi.Refuse(as[refusal.Code])
}

// managedReason is why an app is asked for where its call doesn't say: which app
// asks for it, and for whom.
func (w *web) managedReason(ctx context.Context, me caller) string {
	manager, person := me.app, me.user.ID
	if app, err := me.data.AppByID(ctx, me.app); err == nil {
		manager = app.Name
	}
	if one, err := me.data.PersonByID(ctx, me.workspace, me.user.ID); err == nil {
		person = one.Name()
	}
	if w.callerLanguage(ctx, me) == "ko" {
		return manager + " 앱이 " + person + "님을 대신해 요청했습니다."
	}
	return "Asked for by " + manager + ", for " + person + "."
}

// managedInPlaces installs an app in workspaces by themselves: a manager of one
// workspace in that one, whichever its call names; one over the organization, of an
// app that can't be installed so, in those named.
func (w *web) managedInPlaces(ctx context.Context, me caller, app store.App, manifest appdoc.Manifest, given grant, target managedTarget) (map[string]string, error) {
	for _, place := range target.teams {
		if err := w.inPlace(ctx, me, place); err != nil && me.bot == "" {
			return nil, err
		}
	}
	teams := target.teams
	if me.installation.Workspace != "" || len(teams) == 0 {
		teams = []store.Workspace{me.workspace}
	}
	tokens := map[string]string{}
	for _, place := range teams {
		there := me
		there.workspace = place
		installed, err := me.data.InstallationIn(ctx, app.ID, place)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		if me.bot != "" && err != nil {
			return nil, slackapi.Refuse("bot_can_only_reinstall")
		}
		// Again for no more than it has there asks nobody; anything else is
		// an installation as any other, by the token's person.
		if again := err == nil && within(given.bot, installed.BotScopes) && within(given.user, installed.UserScopes); !again {
			if err := w.mayInstallThere(ctx, there, app.ID, given.bot, given.user); err != nil {
				return nil, err
			}
		}
		if _, tokens, err = w.install(ctx, there, app, manifest, given); err != nil {
			return nil, err
		}
	}
	return tokens, nil
}

// managedOverOrg installs an app over the whole organization, or again, and adds it
// to workspaces: every one, and those made later (later), for an administrator of
// the organization alone; each named as its own rules let the token's person
// install it there. A bot's token adds it to none it isn't in, and more than its
// bot was given over the organization is the organization's administrators' to give.
func (w *web) managedOverOrg(ctx context.Context, me caller, app store.App, manifest appdoc.Manifest, given grant, target managedTarget, later bool) (map[string]string, error) {
	installed, err := me.data.OrgInstallation(ctx, app.ID, me.workspace.Org)
	fresh := errors.Is(err, store.ErrNotFound)
	if err != nil && !fresh {
		return nil, err
	}
	if fresh && me.bot != "" {
		return nil, slackapi.Refuse("bot_can_only_reinstall")
	}
	target.whole = target.whole || fresh && len(target.teams) == 0
	if target.whole {
		if target.teams, _, err = orgPlaces(ctx, me); err != nil {
			return nil, err
		}
	}
	more := slices.DeleteFunc(slices.Clone(target.teams), func(place store.Workspace) bool { return !fresh && installed.Covers(place.ID) })
	wider := !fresh && !within(given.bot, installed.BotScopes)
	if me.bot != "" && len(more) > 0 {
		return nil, slackapi.Refuse("bot_can_only_reinstall")
	}
	// A scope more for the one bot it has over the organization reaches every
	// workspace it is in: no approval of one workspace's allows that, so it isn't
	// said that one could be asked for.
	if target.whole || wider {
		if err := overseesOrg(ctx, me, me.workspace.Org); err != nil {
			return nil, errorsAs(err, "not_an_admin", map[bool]string{true: "installation_denied", false: "app_approval_required"}[wider])
		}
	}
	if !target.whole && me.bot == "" {
		for _, place := range target.teams {
			there := me
			there.workspace = place
			if err := w.mayInstallThere(ctx, there, app.ID, given.bot, given.user); err != nil {
				return nil, err
			}
		}
	}
	one, tokens, err := w.install(ctx, me, app, manifest, given)
	if err != nil {
		return nil, err
	}
	if len(more) > 0 {
		if err := w.changeTeams(ctx, me, one, more, true); err != nil {
			return nil, err
		}
	}
	if target.whole && later {
		err = w.forNewTeams(ctx, me, one, true)
	}
	return tokens, err
}

// inPlace refuses naming a workspace the token's person isn't in.
func (w *web) inPlace(ctx context.Context, me caller, place store.Workspace) error {
	person, err := me.data.PersonByID(ctx, place, me.user.ID)
	if err != nil || !person.Here() {
		return errors.Join(found(err, "restricted_action"), slackapi.Refuse("restricted_action"))
	}
	return nil
}

// mayInstallThere refuses installing an app in a workspace by a manager's
// token: its person must be there and no guest, and the workspace must let
// them install it, as by their own hands (mayInstall); its bot goes by the
// workspace's rule for its members. Only its administrators installing apps is an
// approvalNeeded.
func (w *web) mayInstallThere(ctx context.Context, there caller, app string, bot, user []string) error {
	person, err := there.data.PersonByID(ctx, there.workspace, there.user.ID)
	if err != nil || !person.Here() || isGuest(person.Role) {
		return errors.Join(found(err, "restricted_action"), slackapi.Refuse("restricted_action"))
	}
	err = w.mayInstall(ctx, there, app, bot, user)
	if refusal := (&slackapi.Error{}); errors.As(err, &refusal) && refusal.Code == "app_approval_required" {
		return &approvalNeeded{error: err, there: there}
	}
	return err
}
