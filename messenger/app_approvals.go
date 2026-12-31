package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/appdoc"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Apps those who look after a workspace's (app_approvers.go) look at first:
// where only they install apps, a member asks for one, they hear of it
// (app_request_cards.go), and they approve it — for everyone, as long as it
// asks for no more than it did — or restrict it, which keeps it out even where
// everyone installs apps.

func (w *web) registerAppApprovals(api *slackapi.API) {
	api.Handle(appsRequestsAddMethod, changing(w.appAsked))
	api.Handle(adminAppsRequestsListMethod, reading(w.appPolicies("requested")))
	api.Handle(adminAppsApprovedListMethod, reading(w.appPolicies("approved")))
	api.Handle(adminAppsRestrictedListMethod, reading(w.appPolicies("restricted")))
	api.Handle(adminAppsRequestsCancelMethod, changing(w.appAskCanceled))
	api.Handle(adminAppsApproveMethod, changing(w.appDecided("approved")))
	api.Handle(adminAppsRestrictMethod, changing(w.appDecided("restricted")))
	api.Handle(adminAppsClearResolutionMethod, changing(w.appDecided("")))
	api.Handle(adminAppsUninstallMethod, changing(w.adminUninstall))
	w.registerOrgApps(api)
	w.registerAppAccess(api)
}

// mayInstall refuses whoever may not install an app that asks for scopes, for
// its bot and for people, in their workspace.
func (w *web) mayInstall(ctx context.Context, me caller, app string, bot, user []string) error {
	if err := w.mayGiveMore(ctx, me, app, bot); err != nil {
		return err
	}
	scopes := slices.Concat(bot, user)
	if approves, err := w.approvesAppsHere(ctx, me); err != nil || approves {
		return err
	}
	said, err := me.data.AppPolicyOf(ctx, me.workspace.ID, app)
	if err != nil {
		return err
	}
	switch {
	case said.Status == "restricted":
		return slackapi.Refuse("app_restricted")
	case said.Status == "approved" && within(scopes, said.Scopes):
		return nil
	}
	if err := w.allowed(ctx, me, false, func(set rules) string { return set.Apps }); err != nil {
		refusal := &slackapi.Error{}
		if errors.As(err, &refusal) && refusal.Code == "restricted_action" {
			return slackapi.Refuse("app_approval_required")
		}
		return err
	}
	return nil
}

// askedScopes are all a manifest asks for, for its bot and for people.
func askedScopes(manifest appdoc.Manifest) []string {
	return bothScopes(manifest.OAuth.Scopes.Bot, manifest.OAuth.Scopes.User)
}

// bothScopes are an app's bot's scopes and a person's, one of both named once.
func bothScopes(bot, user []string) []string {
	return slices.Concat(bot, slices.DeleteFunc(slices.Clone(user), func(scope string) bool { return slices.Contains(bot, scope) }))
}

// appHere is an app of the caller's organization, whoever looks after it.
func (w *web) appHere(ctx context.Context, me caller, id string) (store.App, appdoc.Manifest, error) {
	manifest := appdoc.Manifest{}
	app, err := me.data.AppByID(ctx, id)
	if err == nil && (app.Deleted || app.Org != me.workspace.Org) {
		err = store.ErrNotFound
	}
	if err != nil {
		return app, manifest, found(err, "invalid_app_id")
	}
	return app, manifest, json.Unmarshal([]byte(app.Manifest), &manifest)
}

// appAsked is a member asking the administrators for an app.
func (w *web) appAsked(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, _, err := w.appMaker(ctx, call)
	if err != nil {
		return nil, err
	}
	app, manifest, err := w.appHere(ctx, me, arg(call, "app_id"))
	if err != nil {
		return nil, err
	}
	scopes := askedScopes(manifest)
	refusal := &slackapi.Error{}
	if err := w.mayInstall(ctx, me, app.ID, manifest.OAuth.Scopes.Bot, manifest.OAuth.Scopes.User); err == nil {
		return nil, slackapi.Refuse("already_allowed")
	} else if !errors.As(err, &refusal) || refusal.Code != "app_approval_required" {
		return nil, err
	}
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	reason := strings.TrimSpace(arg(call, "message"))
	switch {
	case !set.AppRequests:
		return nil, slackapi.Refuse("app_requests_off")
	case set.AppReasons && reason == "":
		return nil, slackapi.Refuse("message_required")
	case len([]rune(reason)) > mostAppReason:
		return nil, slackapi.Refuse("message_too_long")
	}
	_, err = w.askForApp(ctx, me, app, scopes, reason)
	return slackapi.Result{}, err
}

// askingApp is how someone who may not install an app stands: whether they
// asked for it already, may ask, and have to say why.
type askingApp struct{ requested, may, reason bool }

func appAsking(ctx context.Context, me caller, app string) (askingApp, error) {
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return askingApp{}, err
	}
	requested, err := me.data.AppRequestOf(ctx, me.workspace.ID, app, me.user.PK)
	return askingApp{requested: requested, may: set.AppRequests, reason: set.AppReasons}, err
}

// mostAppReason is how long the reason of a request for an app is at most.
const mostAppReason = 1000

// askForApp keeps the caller's request for an app in their workspace, and tells
// those who look after its apps: its ID, as the Web API writes one.
func (w *web) askForApp(ctx context.Context, me caller, app store.App, scopes []string, reason string) (string, error) {
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return "", err
	}
	before, asked := []store.RequestCard(nil), store.AppPolicy{Org: me.workspace.Org, Workspace: me.workspace.ID, App: app.ID, Scopes: scopes,
		RequestedBy: me.user.PK, Reason: reason, CreatedAt: w.now().Unix()}
	if err := me.data.Write(ctx, func(writer *store.Writer) (err error) {
		asked.ID, before, err = writer.AskApp(asked)
		return err
	}); err != nil {
		return "", err
	}
	w.endCards(ctx, me, before)
	w.tellAppRequest(ctx, me, set, app, asked)
	w.toAdministrators(ctx, me, realtime.Event{"type": "app_requested", "app_request": map[string]any{"app": map[string]any{"id": app.ID, "name": app.Name}}})
	w.tellAppRequested(ctx, me, app, asked)
	return appRequestID(asked.ID), nil
}

// tellAppRequested tells the administrators' apps — those installed in the
// workspace it was asked for in, or over the organization — of a member's
// request for one, as the Events API's app_requested.
func (w *web) tellAppRequested(ctx context.Context, me caller, app store.App, asked store.AppPolicy) {
	manifest := appdoc.Manifest{}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{asked.RequestedBy})
	if err != nil || json.Unmarshal([]byte(app.Manifest), &manifest) != nil {
		return
	}
	waiting, err := appRequest(ctx, me, asked, manifest, people)
	if err != nil {
		return
	}
	request := slackapi.Fields(waiting)
	delete(request, "date_created")
	request["enterprise"] = nil
	request["app"] = map[string]any{"id": app.ID, "name": app.Name, "description": manifest.Display.Description,
		"is_granular_bot_app": true, "is_app_directory_approved": false, "is_internal": appSource(app, me) == "internal"}
	w.tellOrgApps(ctx, me, realtime.Event{"type": "app_requested", "app_request": request}, hearing{scope: readsApps, where: around(me.workspace.ID)})
}

// appRequest is a member's request for an app that waits, but for the app, as
// the Web API lists it: who asks, for which workspace, what the app asks for,
// why, and what the administrators said of it before, if they did.
func appRequest(ctx context.Context, me caller, one store.AppPolicy, manifest appdoc.Manifest, people map[int64]store.Person) (appRequestWire, error) {
	who := people[one.RequestedBy]
	request := appRequestWire{ID: appRequestID(one.ID), Message: one.Reason, DateCreated: one.CreatedAt, Scopes: scopesAsked(manifest, one.Scopes),
		Team: appRequestTeamWire{ID: me.workspace.ID, Name: me.workspace.Name, Domain: me.workspace.Domain},
		User: appRequestUserWire{ID: who.ID, Name: who.RealName, Email: who.Profile.Email}}
	said, err := me.data.AppPolicyOf(ctx, me.workspace.ID, one.App)
	if err != nil {
		return request, err
	}
	if said.Status != "" {
		request.PreviousResolution = &appResolutionWire{Status: said.Status, Scopes: scopesAsked(manifest, said.Scopes)}
	}
	return request, nil
}

// scopesAsked are scopes an app asks for as the Web API lists them: each with
// whether it is for its bot or for people.
func scopesAsked(manifest appdoc.Manifest, names []string) []appScopeWire {
	scopes := []appScopeWire{}
	for _, name := range names {
		kind := "user"
		if slices.Contains(manifest.OAuth.Scopes.Bot, name) {
			kind = "bot"
		}
		scopes = append(scopes, appScopeWire{Name: name, TokenType: kind})
	}
	return scopes
}

// appRequestID is a request's ID as the Web API writes one, and back.
func appRequestID(id int64) string { return "Ar" + strconv.FormatInt(id, 10) }

func appRequestArg(call *slackapi.Call) (int64, bool) {
	number, found := strings.CutPrefix(arg(call, "request_id"), "Ar")
	id, err := strconv.ParseInt(number, 10, 64)
	return id, found && err == nil
}

func (w *web) appPolicies(status string) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.appApproverOf(ctx, call)
		if err != nil {
			return nil, err
		}
		after, _ := strconv.Atoi(arg(call, "cursor"))
		limit, err := number(call, "limit", 100)
		if err != nil || limit < 1 || limit > 1000 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		list, err := me.data.AppPolicies(ctx, me.workspace.ID, status, max(0, after), limit+1)
		if err != nil {
			return nil, err
		}
		next := ""
		if len(list) > limit {
			list, next = list[:limit], strconv.Itoa(max(0, after)+limit)
		}
		requests, decided := []appRequestWire{}, []decidedAppWire{}
		for _, one := range list {
			app, manifest, err := w.appHere(ctx, me, one.App)
			refusal := &slackapi.Error{}
			if errors.As(err, &refusal) {
				continue // deleted since
			}
			if err != nil {
				return nil, err
			}
			people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{one.RequestedBy, one.DecidedBy})
			if err != nil {
				return nil, err
			}
			object := appObject(app, manifest)
			if status == "requested" {
				request, err := appRequest(ctx, me, one, manifest, people)
				if err != nil {
					return nil, err
				}
				request.App = &object
				requests = append(requests, request)
				continue
			}
			decided = append(decided, decidedAppWire{App: object, Scopes: scopesAsked(manifest, one.Scopes), DateUpdated: one.DecidedAt,
				LastResolvedBy: decidedByWire{ActorType: "user", ActorID: people[one.DecidedBy].ID}})
		}
		cursor := conversationsCursorWire{NextCursor: next}
		switch status {
		case "requested":
			return slackapi.Answer(appRequestsAnswer{AppRequests: requests, ResponseMetadata: cursor}), nil
		case "approved":
			return slackapi.Answer(approvedAppsAnswer{ApprovedApps: decided, ResponseMetadata: cursor}), nil
		}
		return slackapi.Answer(restrictedAppsAnswer{RestrictedApps: decided, ResponseMetadata: cursor}), nil
	}
}

// appDecided says yes to an app or keeps it out, named itself or by a
// request for it; "" takes back what was said.
func (w *web) appDecided(status string) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.appApproverOf(ctx, call)
		if err != nil {
			return nil, err
		}
		one := store.AppPolicy{App: arg(call, "app_id")}
		if arg(call, "request_id") != "" {
			id, ok := appRequestArg(call)
			if !ok {
				return nil, slackapi.Refuse("request_not_found")
			}
			if one, err = me.data.AppRequest(ctx, me.workspace.ID, id); err != nil {
				return nil, found(err, "request_not_found")
			}
		}
		app, manifest, err := w.appHere(ctx, me, one.App)
		if err != nil {
			return nil, err
		}
		if len(one.Scopes) == 0 {
			one.Scopes = askedScopes(manifest)
		}
		one.Org, one.Workspace, one.App, one.Status = me.workspace.Org, me.workspace.ID, app.ID, status
		one.DecidedBy, one.DecidedAt = me.user.PK, w.now().Unix()
		action := map[string]string{"approved": "app_approved", "restricted": "app_restricted", "": "app_resolution_cleared"}[status]
		answered := []store.AppPolicy{}
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			if answered, err = writer.DecideApp(one); err != nil {
				return err
			}
			return w.audit(writer, me, action, map[string]any{"type": "app", "app": map[string]any{"id": app.ID, "name": app.Name}}, nil)
		}); err != nil {
			return nil, err
		}
		w.settleApp(ctx, me, app, status, answered)
		w.sendToWorkspace(ctx, me, appsChangedTold())
		return slackapi.Result{}, nil
	}
}

func (w *web) appAskCanceled(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.appApproverOf(ctx, call)
	if err != nil {
		return nil, err
	}
	id, ok := appRequestArg(call)
	if !ok {
		return nil, slackapi.Refuse("request_not_found")
	}
	cards := []store.RequestCard{}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		asked, err := writer.AppAsked(me.workspace.ID, id)
		if err != nil {
			return err
		}
		if cards, err = writer.CancelApp(me.workspace.ID, id, me.user.PK, w.now()); err != nil {
			return err
		}
		return w.auditApp(writer, me, asked, "app_request_canceled", nil)
	}); err != nil {
		return nil, found(err, "request_not_found")
	}
	w.endCards(ctx, me, cards)
	w.sendToWorkspace(ctx, me, appsChangedTold())
	return slackapi.Result{}, nil
}

// adminUninstall takes an app out of the workspace — one installed over the
// whole organization out of it alone, or, as its administrators name the
// organization (enterprise_id), out of the whole of it.
func (w *web) adminUninstall(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	installation, err := installationOf(ctx, me, arg(call, "app_id"))
	if err != nil {
		return nil, found(err, "app_not_installed")
	}
	if installation.Workspace == "" && arg(call, "enterprise_id") != me.workspace.Org {
		if !installation.Covers(me.workspace.ID) {
			return nil, slackapi.Refuse("app_not_installed")
		}
		return slackapi.Result{}, w.changeTeams(ctx, me, installation, []store.Workspace{me.workspace}, false)
	}
	if installation.Workspace == "" {
		if me, err = w.orgAdmin(ctx, call); err != nil {
			return nil, err
		}
	}
	return slackapi.Result{}, w.uninstall(ctx, me, uninstalledByUser, mayTakeOut, installation)
}
