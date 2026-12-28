package messenger

import (
	"context"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What the organization's other apps hear of its apps — one installed, deleted
// or taken out of a workspace, one a member asks for — and of the invitations
// asked for there: each app once, however many workspaces it is in.

// The administrators' scopes some of it asks for: what those tell is the
// administrators' to know, so an app hears it by the token of one who granted
// the scope and looks after the workspace it is of, and by nobody else's
// (hearsAs).
const (
	readsApps    = "admin.apps:read"
	readsInvites = "admin.invites:read"
)

// hearing is which of an organization's apps hear something of it.
type hearing struct {
	// scope is what it asks for, "" for none.
	scope string
	// but is the app it is of, which hears of it otherwise.
	but string
	// where says whether an installation reaches it, nil for each that is there.
	where func(store.Installation) bool
}

// tellAppInstalled tells the organization's other apps one was installed.
func (w *web) tellAppInstalled(ctx context.Context, me caller, app store.App) {
	w.tellOrgApps(ctx, me, w.ofApp(ctx, me, app, realtime.Event{"type": "app_installed", "user_id": me.user.ID}), hearing{but: app.ID})
}

// tellAppDeleted tells the organization's other apps one was deleted.
func (w *web) tellAppDeleted(ctx context.Context, me caller, app store.App) {
	w.tellOrgApps(ctx, me, w.ofApp(ctx, me, app, realtime.Event{"type": "app_deleted"}), hearing{scope: readsApps, but: app.ID})
}

// tellAppTakenOut tells the apps installed over the organization, which alone
// hear of it, that another was taken out of a workspace of it, or of all of it
// ("" for the workspace).
func (w *web) tellAppTakenOut(ctx context.Context, me caller, app store.App, org, workspace string) {
	event := w.takenOutOf(ctx, me, app, org, workspace)
	if place, err := w.orgWorkspace(ctx, me, workspace); err == nil {
		me.workspace = place
	}
	w.tellOrgApps(ctx, me, event, hearing{scope: readsApps, but: app.ID, where: func(one store.Installation) bool { return one.Workspace == "" }})
}

// takenOutOf is an app the caller took out of a workspace, or of the whole
// organization, as the Events API's app_uninstalled_team says it: which app, by
// whom, and what it was in.
func (w *web) takenOutOf(ctx context.Context, me caller, app store.App, org, workspace string) realtime.Event {
	event := w.ofApp(ctx, me, app, realtime.Event{"type": "app_uninstalled_team", "user_id": me.user.ID})
	if workspace == "" {
		event["team_id"], event["team_domain"] = org, w.orgNamed(ctx, me)
	} else if place, err := w.orgWorkspace(ctx, me, workspace); err == nil {
		event["team_id"], event["team_domain"] = place.ID, place.Domain
	} else {
		event["team_id"], event["team_domain"] = workspace, ""
	}
	return event
}

// ofApp is an event with the app it is of named in it, and the workspace.
func (w *web) ofApp(ctx context.Context, me caller, app store.App, event realtime.Event) realtime.Event {
	owner := ""
	if people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{app.CreatedBy}); err == nil {
		owner = people[app.CreatedBy].ID
	}
	event["app_id"], event["app_name"], event["app_owner_id"] = app.ID, app.Name, owner
	event["team_id"], event["team_domain"] = me.workspace.ID, me.workspace.Domain
	return event
}

// around says whether an installation is in a workspace, or over all of its
// organization: what administrators are asked there is heard by both.
func around(workspace string) func(store.Installation) bool {
	return func(one store.Installation) bool { return one.Workspace == "" || one.Workspace == workspace }
}

// tellOrgApps tells the organization's apps that hear of it something that
// happened in the caller's workspace.
func (w *web) tellOrgApps(ctx context.Context, me caller, event realtime.Event, to hearing) {
	installed, err := w.apps.installed(ctx)
	if err != nil {
		return
	}
	kind, _ := event["type"].(string)
	told := map[string]bool{to.but: true}
	for _, one := range installed {
		if one.installation.Org != me.workspace.Org || told[one.app.ID] || to.where != nil && !to.where(one.installation) {
			continue
		}
		asBot, asUser := one.manifest.Hears(kind)
		if !asBot && !asUser {
			continue
		}
		one = eventPlace{workspaces: []string{me.workspace.ID}}.toldAt(ctx, me.data, one)
		if asBot && one.installation.BotUser != 0 && (to.scope == "" || slices.Contains(one.installation.BotScopes, to.scope)) {
			told[one.app.ID] = true
			w.apps.tell(ctx, one, worded(kind, event, one.bot.ID), one.bot.ID, true)
			continue
		}
		if !asUser {
			continue
		}
		if person := w.hearsAs(ctx, me, one.installation, to.scope); person != "" {
			told[one.app.ID] = true
			w.apps.tell(ctx, one, worded(kind, event, person), person, false)
		}
	}
}

// hearsAs is whose token an installation hears something of the caller's
// workspace by, which asks for a scope: the first who granted it — for an
// administrator's scope, who looks after that workspace too —, "" for nobody's.
func (w *web) hearsAs(ctx context.Context, me caller, installation store.Installation, scope string) string {
	people, err := me.data.TokenPeopleWith(ctx, installation.ID, scope)
	if err != nil {
		return ""
	}
	for _, person := range people {
		if !w.inUse(ctx, me.data, person) {
			continue
		}
		if !strings.HasPrefix(scope, "admin.") {
			return person.ID
		}
		if after, err := looksAfter(ctx, me.data, me.workspace, person.PK); err == nil && after {
			return person.ID
		}
	}
	return ""
}

// looksAfter says whether someone administers a workspace: one of its admins or
// owners, or of its organization's.
func looksAfter(ctx context.Context, data *store.Store, workspace store.Workspace, person int64) (bool, error) {
	role, err := data.RoleIn(ctx, workspace.ID, person)
	if err != nil || isAdmin(role) {
		return err == nil, err
	}
	role, err = data.OrgRole(ctx, workspace.Org, person)
	return isAdmin(role), err
}
