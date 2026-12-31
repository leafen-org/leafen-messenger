package messenger

import (
	"context"
	"errors"
	"slices"

	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Who looks after a workspace's apps: hears of the members' requests for one,
// approves and restricts them, and installs one without asking. Its owners do,
// alone as a workspace begins; and with them those the owners chose
// (settings.AppManagers): its administrators, or people and user groups.

// approvesApps says whether someone of a workspace looks after its apps, by its
// settings.
func approvesApps(ctx context.Context, me caller, set settings, person store.Person) (bool, error) {
	switch {
	case isOwner(person.Role):
		return true, nil
	case set.AppManagers == "owners":
		return false, nil
	case set.AppManagers != "chosen":
		return isAdmin(person.Role), nil
	case person.Role == "" || isGuest(person.Role):
		return false, nil
	case slices.Contains(set.AppManagersChosen, person.ID):
		return true, nil
	}
	return me.data.InAnyUsergroup(ctx, me.workspace.Org, person.PK, set.AppManagersChosen)
}

// approvesAppsHere says whether the caller looks after the apps of the
// workspace they are in.
func (w *web) approvesAppsHere(ctx context.Context, me caller) (bool, error) {
	person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return false, err
	}
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return false, err
	}
	return approvesApps(ctx, me, set, person)
}

// appApproverOf is a call's caller as one who looks after their workspace's
// apps. A request it names is of its own workspace where the call names none
// (team_id), as the line that told of it stands in a person's direct messages,
// which are of all their workspaces.
func (w *web) appApproverOf(ctx context.Context, call *slackapi.Call) (caller, error) {
	if id, named := appRequestArg(call); named && arg(call, "team_id") == "" {
		if data := w.service.Data(); data != nil {
			if place, err := data.AppRequestPlace(ctx, id); err != nil {
				return caller{}, err
			} else if place != "" {
				call.Args["team_id"] = place
			}
		}
	}
	me, admin, err := w.appMaker(ctx, call)
	if err != nil {
		return me, err
	}
	approves, err := w.approvesAppsHere(ctx, me)
	switch {
	case err != nil:
	case !approves && admin:
		err = slackapi.Refuse("restricted_action")
	case !approves:
		err = slackapi.Refuse("not_an_admin")
	}
	return me, err
}

// mayChangeApps refuses a change of how a workspace's apps are looked after to
// whoever may not make it: who looks after them is its owners' to choose, how
// members ask them for one, and what its guests use of them, theirs.
func (w *web) mayChangeApps(ctx context.Context, me caller, was, set settings) error {
	if set.AppManagers != was.AppManagers || !slices.Equal(set.AppManagersChosen, was.AppManagersChosen) {
		if err := w.ownerOnly(ctx, me); err != nil {
			return err
		}
	}
	if !appSettingsDiffer(was, set) {
		return nil
	}
	approves, err := w.approvesAppsHere(ctx, me)
	if err == nil && !approves {
		err = slackapi.Refuse("restricted_action")
	}
	return err
}

// appManagers says who looks after the apps as some settings have it, by name:
// a value of theirs alone tells nobody that every administrator approves apps
// from then on.
func (asked *question) appManagers(set settings) (settingRead, error) {
	switch {
	case set.AppManagers == "":
		return settingRead{list: &meant.Listed{As: asked.say("소유자와 관리자", "Owners and admins")}}, nil
	case set.AppManagers != "chosen" || len(set.AppManagersChosen) == 0:
		return settingRead{list: &meant.Listed{As: asked.say("워크스페이스 소유자만", "Workspace owners only")}}, nil
	}
	named, err := asked.settingNames(set.AppManagersChosen, false)
	return settingRead{list: &meant.Listed{As: asked.say("소유자와 선택한 멤버 또는 그룹", "Owners and the members or groups you choose"), Ones: named}}, err
}

// appSettingsDiffer says whether any of those changed.
func appSettingsDiffer(was, set settings) bool {
	return set.AppManagers != was.AppManagers || !slices.Equal(set.AppManagersChosen, was.AppManagersChosen) ||
		set.AppRequests != was.AppRequests || set.AppReasons != was.AppReasons || set.AppsChannel != was.AppsChannel || set.GuestsBuiltIn != was.GuestsBuiltIn
}

// appCommands are the commands and shortcuts of the workspace's apps the
// caller may use: none for a guest it keeps to the messenger's own, which own
// says, and no shortcut for a guest of one channel.
func (w *web) appCommands(ctx context.Context, me caller) (commands []store.SlashCommand, shortcuts []store.Shortcut, own bool, err error) {
	person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err == nil && isGuest(person.Role) {
		var set settings
		if set, err = settingsOf(ctx, me.data, me.workspace.ID); err == nil && set.GuestsBuiltIn {
			return nil, nil, true, nil
		}
	}
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, nil, false, err
	}
	commands, shortcuts, err = me.data.Commands(ctx, me.workspace)
	if person.Role == "single_channel_guest" {
		shortcuts = nil
	}
	return commands, shortcuts, false, err
}
