package messenger

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/appdoc"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Who may use an app's function as a step of their workflows, as an app's
// makers say it (functions.distributions.permissions.*, by a configuration
// token of someone who looks after the app) and its organization's
// administrators over them (admin.functions.*): everyone, those who look after
// the app, people, workspaces and organizations named, or, by an administrator,
// no one. Workflow Builder lists a function only to those both let; a function
// nobody spoke of is everyone's.

func (w *web) registerFunctionAccess(api *slackapi.API) {
	api.Handle("functions.distributions.permissions.list", reading(w.distributionList))
	api.Handle("functions.distributions.permissions.set", changing(w.distributionChange("set")))
	api.Handle("functions.distributions.permissions.add", changing(w.distributionChange("add")))
	api.Handle("functions.distributions.permissions.remove", changing(w.distributionChange("remove")))
	api.Handle(adminFunctionsListMethod, reading(w.adminFunctions))
	api.Handle(adminFunctionsPermissionsLookupMethod, reading(w.adminFunctionAccess))
	api.Handle(adminFunctionsPermissionsSetMethod, changing(w.adminFunctionAccessSet))
	api.Handle(functionsWorkflowsStepsListMethod, reading(w.functionSteps))
	api.Handle(functionsWorkflowsStepsResponsesExportMethod, changing(w.functionResponses))
}

// whom is whom something reaches.
type whom struct {
	Type  string   `json:"type"`
	Users []string `json:"user_ids,omitempty"`
	Teams []string `json:"team_ids,omitempty"`
	Orgs  []string `json:"org_ids,omitempty"`
}

// functionAccess is what was said of a function: by its makers, and by an
// administrator.
type functionAccess struct {
	Distribution *whom `json:"distribution,omitempty"`
	Admin        *whom `json:"allowed_by_admin,omitempty"`
}

// aFunction is one of an app's functions.
type aFunction struct {
	app      store.App
	manifest appdoc.Manifest
	callback string
	function appdoc.Function
	access   functionAccess
}

// functionID is the ID of an app's function or workflow, as the Web API names
// one: Fn and ten letters and digits, the same for as long as the app has it.
func functionID(app, callback string) string { return hashedID("Fn", 10, app, callback) }

// hashedID is an ID in Slack's shape that what it is of always gives the same:
// a prefix and as many letters and digits as asked, of at most 32.
func hashedID(prefix string, length int, of ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(of, "\x00")))
	id := []byte(prefix)
	for _, b := range sum[:length] {
		id = append(id, idLetters[int(b)%len(idLetters)])
	}
	return string(id)
}

const idLetters = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"

func (one aFunction) id() string { return functionID(one.app.ID, one.callback) }

// distribution is whom its makers let use it: everyone unless they said.
func (one aFunction) distribution() whom {
	if one.access.Distribution != nil {
		return *one.access.Distribution
	}
	return whom{Type: "everyone"}
}

// functionsOf are an app's functions, with what was said of them.
func functionsOf(ctx context.Context, data *store.Store, app store.App) ([]aFunction, error) {
	manifest := appdoc.Manifest{}
	if err := json.Unmarshal([]byte(app.Manifest), &manifest); err != nil {
		return nil, err
	}
	said, err := data.FunctionAccess(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	list := []aFunction{}
	for callback, function := range manifest.Functions {
		one := aFunction{app: app, manifest: manifest, callback: callback, function: function}
		if access := said[callback]; access != "" {
			_ = json.Unmarshal([]byte(access), &one.access)
		}
		list = append(list, one)
	}
	slices.SortFunc(list, func(a, b aFunction) int { return strings.Compare(a.callback, b.callback) })
	return list, nil
}

// functionNamed is the function a call names: by its ID (function_id), or
// by its callback and its app's ID.
func (w *web) functionNamed(ctx context.Context, me caller, call *slackapi.Call, idArg, callbackArg, appArg string) (aFunction, error) {
	id, callback, appID := arg(call, idArg), arg(call, callbackArg), arg(call, appArg)
	var apps []store.App
	if id == "" {
		if callback == "" || appID == "" {
			return aFunction{}, slackapi.Refuse("function_not_found")
		}
		app, err := me.data.AppByID(ctx, appID)
		if err != nil || app.Deleted || app.Org != me.workspace.Org {
			return aFunction{}, slackapi.Refuse("app_not_found")
		}
		apps = []store.App{app}
	} else {
		var err error
		if apps, err = me.data.Apps(ctx, me.workspace.Org); err != nil {
			return aFunction{}, err
		}
	}
	for _, app := range apps {
		list, err := functionsOf(ctx, me.data, app)
		if err != nil {
			return aFunction{}, err
		}
		for _, one := range list {
			if id != "" && one.id() == id || id == "" && one.callback == callback {
				return one, nil
			}
		}
	}
	return aFunction{}, slackapi.Refuse("function_not_found")
}

// reaches says whether whom is said reaches someone.
func (w *web) reaches(ctx context.Context, me caller, said whom, app string) bool {
	switch said.Type {
	case "everyone", "system":
		return true
	case "app_collaborators":
		look, err := me.data.Collaborators(ctx, app)
		return err == nil && slices.Contains(look, me.user.PK)
	case "named_entities":
		return slices.Contains(said.Users, me.user.ID) || slices.Contains(said.Teams, me.workspace.ID) || slices.Contains(said.Orgs, me.workspace.Org)
	}
	return false
}

// usable says whether someone may make a step of a function in a workflow.
func (w *web) usable(ctx context.Context, me caller, one aFunction) bool {
	if !w.reaches(ctx, me, one.distribution(), one.app.ID) {
		return false
	}
	return one.access.Admin == nil || w.reaches(ctx, me, *one.access.Admin, one.app.ID)
}

// usableStep says whether someone may make a step of an app's function.
func (w *web) usableStep(ctx context.Context, me caller, app store.App, callback string) bool {
	said, err := me.data.FunctionAccessOf(ctx, app.ID, callback)
	if err != nil || said == "" {
		return err == nil
	}
	one := aFunction{app: app, callback: callback}
	_ = json.Unmarshal([]byte(said), &one.access)
	return w.usable(ctx, me, one)
}

// looksAfter is the function a makers' call names, by someone who may change
// its app (mayTend).
func (w *web) looksAfter(ctx context.Context, call *slackapi.Call) (caller, aFunction, error) {
	me, _, err := w.appMaker(ctx, call)
	if err != nil {
		return me, aFunction{}, err
	}
	one, err := w.functionNamed(ctx, me, call, "function_id", "function_callback_id", "function_app_id")
	if err != nil {
		return me, one, err
	}
	if err := mayTend(me.data.Standings(ctx, one.app.ID, me.user.PK)); err != nil {
		return me, one, errorsAs(err, "no_permission", "access_denied")
	}
	return me, one, nil
}

// reachObject answers whom a function's makers let use it, with each person
// named as the Web API names them.
func (w *web) reachObject(ctx context.Context, me caller, call *slackapi.Call, one aFunction) (slackapi.Result, error) {
	said := one.distribution()
	var pks []int64
	switch said.Type {
	case "app_collaborators":
		look, err := me.data.Collaborators(ctx, one.app.ID)
		if err != nil {
			return nil, err
		}
		pks = look
	case "named_entities":
		for _, id := range said.Users {
			if person, err := me.data.PersonByID(ctx, me.workspace, id); err == nil {
				pks = append(pks, person.PK)
			}
		}
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, pks)
	if err != nil {
		return nil, err
	}
	off, err := hiddenFrom(ctx, me, call, pks...)
	if err != nil {
		return nil, err
	}
	users := []map[string]any{}
	for _, pk := range pks {
		if person, ok := people[pk]; ok {
			person = off(pk).from(person)
			users = append(users, map[string]any{"user_id": person.ID, "username": handleOf(person), "email": person.Profile.Email})
		}
	}
	answer := slackapi.Result{"permission_type": said.Type, "distribution_type": said.Type, "users": users}
	if said.Type == "named_entities" {
		answer["team_ids"], answer["org_ids"] = cmpList(said.Teams), cmpList(said.Orgs)
	}
	return answer, nil
}

func cmpList(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

func (w *web) distributionList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, err := w.looksAfter(ctx, call)
	if err != nil {
		return nil, err
	}
	return w.reachObject(ctx, me, call, one)
}

// namedPeople are the people of user_ids, each one of the organization.
func (w *web) namedPeople(ctx context.Context, me caller, call *slackapi.Call) ([]string, error) {
	given := listed(call, "user_ids")
	for _, id := range given {
		if person, err := me.data.PersonByID(ctx, me.workspace, id); err != nil || !person.Here() {
			return nil, slackapi.Refuse("user_not_found")
		}
	}
	return given, nil
}

func (w *web) distributionChange(how string) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	action := map[string]string{"set": "function_distribution_permission_set", "add": "function_distribution_permission_added", "remove": "function_distribution_permission_removed"}[how]
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, one, err := w.looksAfter(ctx, call)
		if err != nil {
			return nil, err
		}
		users, err := w.namedPeople(ctx, me, call)
		if err != nil {
			return nil, err
		}
		made := whom{Type: arg(call, "permission_type")}
		if how == "set" {
			if made.Type == "" {
				return nil, slackapi.Refuse("permission_type_required")
			}
			if !slices.Contains([]string{"everyone", "app_collaborators", "named_entities", "system"}, made.Type) {
				return nil, slackapi.Refuse("invalid_permission_type")
			}
			if made.Type == "named_entities" {
				made.Users, made.Teams, made.Orgs = users, listed(call, "team_ids"), listed(call, "org_ids")
				if len(made.Teams) > 50 || len(made.Orgs) > 50 {
					return nil, slackapi.Refuse("invalid_named_entities")
				}
			}
		}
		one, err = w.keepFunctionAccess(ctx, me, one, action, func(access *functionAccess) **whom { return &access.Distribution }, func(said whom) (whom, error) {
			if how == "set" {
				return made, nil
			}
			if said.Type != "named_entities" {
				return said, slackapi.Refuse("invalid_permission_type")
			}
			said.Users = slices.Clone(said.Users)
			for _, id := range users {
				at := slices.Index(said.Users, id)
				if how == "add" && at < 0 {
					said.Users = append(said.Users, id)
				} else if how == "remove" && at >= 0 {
					said.Users = slices.Delete(said.Users, at, at+1)
				}
			}
			return said, nil
		})
		if err != nil {
			return nil, err
		}
		return w.reachObject(ctx, me, call, one)
	}
}

// adminFunctionObject is a function as admin.functions.list answers it.
func adminFunctionObject(one aFunction) adminFunctionWire {
	parameters := func(list appdoc.Parameters) []adminFunctionParameterWire {
		objects := []adminFunctionParameterWire{}
		for _, p := range list {
			objects = append(objects, adminFunctionParameterWire{Name: p.Name, Type: p.Type, Title: p.Title, Description: p.Description, IsRequired: p.Required})
		}
		return objects
	}
	return adminFunctionWire{ID: one.id(), CallbackID: one.callback, Title: one.function.Title, Description: one.function.Description, Type: "app",
		AppID: one.app.ID, InputParameters: parameters(one.function.Inputs), OutputParameters: parameters(one.function.Outputs),
		DateCreated: one.app.CreatedAt, DateUpdated: one.app.UpdatedAt}
}

func (w *web) adminFunctions(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	apps := listed(call, "app_ids")
	if len(apps) > 50 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	every := flag(call, "include_non_distributed_functions")
	all := []adminFunctionWire{}
	for _, id := range apps {
		app, err := me.data.AppByID(ctx, id)
		if err != nil || app.Deleted || app.Org != me.workspace.Org {
			continue
		}
		if err := seesSaid(ctx, me, app); errors.As(err, new(*slackapi.Error)) {
			continue
		} else if err != nil {
			return nil, err
		}
		list, err := functionsOf(ctx, me.data, app)
		if err != nil {
			return nil, err
		}
		for _, one := range list {
			// Not yet given to anyone beyond those who look after the app.
			if !every && one.distribution().Type == "app_collaborators" {
				continue
			}
			all = append(all, adminFunctionObject(one))
		}
	}
	most := 100
	if given, err := strconv.Atoi(arg(call, "limit")); err == nil && given > 0 {
		most = min(given, 1000)
	}
	from, _ := strconv.Atoi(arg(call, "cursor"))
	from = min(max(from, 0), len(all))
	page, next := all[from:min(from+most, len(all))], ""
	if from+most < len(all) {
		next = strconv.Itoa(from + most)
	}
	return slackapi.Answer(adminFunctionsAnswer{Functions: page, ResponseMetadata: conversationsCursorWire{NextCursor: next}}), nil
}

func (w *web) adminFunctionAccess(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	asked := listed(call, "function_ids")
	if len(asked) > 1000 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	permissions, wrong := map[string]adminFunctionPermissionsWire{}, map[string]string{}
	for _, id := range asked {
		one, err := w.functionNamed(ctx, me, &slackapi.Call{Args: map[string]any{"function_id": id}}, "function_id", "", "")
		if err == nil {
			err = seesSaid(ctx, me, one.app)
		}
		if errors.As(err, new(*slackapi.Error)) {
			wrong[id] = "function_not_found"
			continue
		} else if err != nil {
			return nil, err
		}
		said := one.distribution()
		allowed := whom{Type: "everyone"}
		if one.access.Admin != nil {
			allowed = *one.access.Admin
		}
		permissions[id] = adminFunctionPermissionsWire{Distribution: functionReachWire{Type: said.Type, UserIDs: cmpList(said.Users)},
			AllowedByAdmin:  functionReachWire{Type: allowed.Type, UserIDs: cmpList(allowed.Users)},
			AllowedEntities: functionEntitiesWire{Type: said.Type, UserIDs: cmpList(said.Users), TeamIDs: cmpList(said.Teams), OrgIDs: cmpList(said.Orgs), ChannelIDs: []string{}}}
	}
	return slackapi.Answer(adminFunctionPermissionsAnswer{Permissions: permissions, Errors: wrong}), nil
}

// adminAccessGiven is the function an administrator's call names, and whom it says
// may use it, by one who may say so for every workspace the app is in
// (maySayForAll).
func (w *web) adminAccessGiven(ctx context.Context, me caller, call *slackapi.Call) (aFunction, whom, error) {
	one, err := w.functionNamed(ctx, me, call, "function_id", "", "")
	if err == nil {
		err = maySayForAll(ctx, me, one.app)
	}
	if err != nil {
		return one, whom{}, err
	}
	kind := cmpOr(arg(call, "visibility"), "everyone")
	if !slices.Contains([]string{"everyone", "app_collaborators", "named_entities", "no_one"}, kind) {
		return one, whom{}, slackapi.Refuse("invalid_visibility")
	}
	allowed := whom{Type: kind}
	if kind == "named_entities" {
		if allowed.Users, err = w.namedPeople(ctx, me, call); err != nil {
			return one, allowed, err
		}
		if len(allowed.Users) == 0 || len(allowed.Users) > 200 {
			return one, allowed, slackapi.Refuse("invalid_arguments")
		}
	}
	return one, allowed, nil
}

func (w *web) adminFunctionAccessSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	one, allowed, err := w.adminAccessGiven(ctx, me, call)
	if err != nil {
		return nil, err
	}
	_, err = w.keepFunctionAccess(ctx, me, one, "function_admin_permission_set", func(access *functionAccess) **whom { return &access.Admin }, func(whom) (whom, error) { return allowed, nil })
	return slackapi.Result{}, err
}
