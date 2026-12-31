package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/appdoc"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// An app as the apps' lists and pages read it (contracts/messenger-apps-wire.json):
// its line in a list, and as apps.info answers whoever looks after it, how it
// is made and where it is installed beside it.

// appObject is an app as its line in a list shows it.
func appObject(app store.App, manifest appdoc.Manifest) appObjectWire {
	home := manifest.Features.AppHome
	object := appObjectWire{ID: app.ID, Name: app.Name, Description: manifest.Display.Description, LongDescription: manifest.Display.LongDescription,
		BackgroundColor: manifest.Display.BackgroundColor, Created: app.CreatedAt, Updated: app.UpdatedAt, Home: home.Home, Messages: home.Messages,
		MessagesReadOnly: home.ReadOnly, Assistant: manifest.Features.Assistant != nil,
		UserConnections: manifest.Features.UserConnections != nil && manifest.Features.UserConnections.Enabled, CodeChannels: codeChannelsOn(manifest)}
	// An agent's Messages tab says what it is, what to ask it and what it does.
	if agent := manifest.Features.Agent; agent != nil {
		tasks := home.Tasks == nil || *home.Tasks
		object.Agent = &appAgentWire{Description: agent.Description, SuggestedPrompts: filled(agent.Prompts), Actions: filled(agent.Actions), Tasks: tasks}
	}
	return object
}

// appsList are the organization's apps: each with where it is installed and
// whether the caller looks after it, and what those here offer people; to a
// guest, those they use alone (guestApps).
func (w *web) appsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return nil, err
	}
	apps, err := me.data.Apps(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	installations, err := me.data.Installations(ctx, me.workspace.Org, "")
	if err != nil {
		return nil, err
	}
	bots := []int64{}
	for _, one := range installations {
		bots = append(bots, one.BotUser)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, bots)
	if err != nil {
		return nil, err
	}
	all, err := me.data.AllStandings(ctx, me.workspace.Org, me.user.PK)
	if err != nil {
		return nil, err
	}
	objects := []appObjectWire{}
	for _, app := range apps {
		manifest := appdoc.Manifest{}
		_ = json.Unmarshal([]byte(app.Manifest), &manifest)
		object := appObject(app, manifest)
		manages := tends(all[app.ID])
		object.CanManage = &manages
		for _, one := range installations {
			if one.App == app.ID && one.Covers(me.workspace.ID) {
				object.IsInstalled = true
				if bot, ok := people[one.BotUser]; ok {
					image := photoURL(bot.Profile)
					object.BotUser, object.Image = bot.ID, &image
				}
			}
		}
		object.SettingsKept = object.IsInstalled && !manages && (isAdmin(person.Role) || slices.ContainsFunc(all[app.ID], func(at store.Standing) bool { return at.LooksAfter }))
		object.CanDelete = !manages && ofSole(all[app.ID])
		object.SettingsKept = object.SettingsKept || object.CanDelete
		// One nobody here uses is its makers', and theirs who may delete it.
		if manages || object.IsInstalled || object.CanDelete {
			objects = append(objects, object)
		}
	}
	commands, shortcuts, _, err := w.appCommands(ctx, me)
	if err != nil {
		return nil, err
	}
	offered, entries := []appCommandWire{}, []appShortcutWire{}
	for _, one := range commands {
		offered = append(offered, appCommandWire{AppID: one.App, Command: one.Command, Description: one.Description, UsageHint: one.UsageHint})
	}
	for _, one := range shortcuts {
		entries = append(entries, appShortcutWire{AppID: one.App, CallbackID: one.Callback, Type: one.Kind, Name: one.Name, Description: one.Description})
	}
	steps, err := w.appStepObjects(ctx, me)
	if err != nil {
		return nil, err
	}
	top, err := w.topAgents(ctx, me, objects, installations)
	if err != nil {
		return nil, err
	}
	previews, err := linkPreviews(ctx, me)
	if err != nil {
		return nil, err
	}
	if isGuest(person.Role) {
		seen, err := keptFor(ctx, me, slices.Collect(maps.Values(people)))
		if err != nil {
			return nil, err
		}
		objects, steps = guestApps(objects, seen, commands, shortcuts), nil
		top = top.among(objects)
	}
	return slackapi.Answer(appsListAnswer{Apps: objects, Commands: offered, Shortcuts: entries, Steps: filled(steps), TopAgents: top, LinkPreviews: previews}), nil
}

// appsInfo is an app as whoever looks after it sees it, its secrets with it.
func (w *web) appsInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	if result, guest, err := w.guestAppInfo(ctx, call); guest || err != nil {
		return result, err
	}
	me, app, manifest, err := w.app(ctx, call)
	refusal := &slackapi.Error{}
	if errors.As(err, &refusal) && refusal.Code == "no_permission" {
		if object, err := w.appOutside(ctx, me, app); err != nil {
			return nil, err
		} else if object != nil {
			return slackapi.Answer(appInfoAnswer{App: *object}), nil
		}
	}
	if err != nil {
		return nil, err
	}
	object := appObject(app, manifest)
	manages, named := true, appdoc.Username(manifest.BotName())
	object.Manifest, object.CanManage, object.BotDefaultName = &manifest, &manages, &named
	if err := keptAgent(ctx, me, app, manifest, &object); err != nil {
		return nil, err
	}
	credentials := w.credentials(app)
	verified := app.VerifiedURL != "" && app.VerifiedURL == manifest.Settings.Events.URL
	object.Credentials, object.IsVerified = &credentials, &verified
	if err := w.appLevelInfo(ctx, me, app, &object); err != nil {
		return nil, err
	}
	look, err := me.data.Collaborators(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, look)
	if err != nil {
		return nil, err
	}
	object.Collaborators = []string{}
	for _, user := range look {
		if person, ok := people[user]; ok {
			object.Collaborators = append(object.Collaborators, person.ID)
		}
	}
	refusal = &slackapi.Error{}
	if err := w.mayInstall(ctx, me, app.ID, manifest.OAuth.Scopes.Bot, manifest.OAuth.Scopes.User); errors.As(err, &refusal) {
		asks, err := appAsking(ctx, me, app.ID)
		if err != nil {
			return nil, err
		}
		object.MayNotInstall, object.IsRequested, object.MayRequest, object.NeedsReason = refusal.Code, &asks.requested, &asks.may, &asks.reason
	} else if err != nil {
		return nil, err
	}
	object.CanInstallOrg, object.OrgName = w.orgInstallInfo(ctx, me, manifest)
	if object.Administers, err = w.administersOf(ctx, call, me, manifest, manifest.OAuth.Scopes.User); err != nil {
		return nil, err
	}
	installation, err := installationOf(ctx, me, app.ID)
	if errors.Is(err, store.ErrNotFound) {
		return slackapi.Answer(appInfoAnswer{App: object}), nil
	} else if err != nil {
		return nil, err
	}
	place := appInstallationWire{ID: installation.ID, Installed: installation.InstalledAt, BotID: installation.Bot, BotScopes: filled(installation.BotScopes),
		UserScopes: filled(installation.UserScopes), IsOrg: installation.Workspace == "", TeamIDs: filled(installation.Places()),
		IsBehind: !within(manifest.OAuth.Scopes.Bot, installation.BotScopes) || !within(manifest.OAuth.Scopes.User, installation.UserScopes)}
	if object.Granted, err = grantedHere(ctx, me, installation, manifest); err != nil {
		return nil, err
	}
	bots, err := me.data.PeopleByPK(ctx, me.workspace, []int64{installation.BotUser})
	if err != nil {
		return nil, err
	}
	if bot, ok := bots[installation.BotUser]; ok {
		image := photoURL(bot.Profile)
		place.BotUser, object.Image = bot.ID, &image
	}
	if place.Webhooks, err = w.hookLines(ctx, me, installation.ID); err != nil {
		return nil, err
	}
	object.Installation = &place
	return slackapi.Answer(appInfoAnswer{App: object}), nil
}

// appOutside is an app as someone reads it who may not open its settings: what it
// is, nothing of how it is made. Whoever uses it does, and whoever may delete it,
// installed or not; to anyone else there is none.
func (w *web) appOutside(ctx context.Context, me caller, app store.App) (*appObjectWire, error) {
	all, err := me.data.Standings(ctx, app.ID, me.user.PK)
	if err != nil {
		return nil, err
	}
	manifest := appdoc.Manifest{}
	if one, err := w.used(ctx, me, app.ID); err == nil {
		app, manifest = one.app, one.manifest
	} else if !ofSole(all) {
		return nil, nil
	} else if err := json.Unmarshal([]byte(app.Manifest), &manifest); err != nil {
		return nil, err
	}
	object := appObject(app, manifest)
	object.CanDelete = ofSole(all)
	if one, err := me.data.InstallationIn(ctx, app.ID, me.workspace); err == nil {
		object.IsInstalled = true
		if object.Granted, err = grantedHere(ctx, me, one, manifest); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	return &object, w.keptSettings(ctx, me, &object)
}

// grantedHere is what an installation lets its app do, as its conversation says
// it to whoever reads it there: administering only as far as it was let.
func grantedHere(ctx context.Context, me caller, one store.Installation, manifest appdoc.Manifest) (*appGrantedWire, error) {
	scopes, _, err := administering(ctx, me, one)
	return &appGrantedWire{BotScopes: filled(one.BotScopes), UserScopes: filled(scopes), UnfurlDomains: filled(manifest.Features.Unfurls)}, err
}
