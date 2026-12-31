package messenger

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// The company's groups by the Web API's administrators' methods
// (admin.usergroups.*, where a company group is an IdP group): connected to
// workspaces and channels by the organization's administrators, called on by a
// handle its workspace's administrators give it, and never changed in who is in
// it or what it is called, which the server says. The messenger's own pages
// read them listed (admin.idpGroups.*), which the Web API hasn't.

func (w *web) registerIdPGroups(api *slackapi.API) {
	api.Handle(adminIdpGroupsListMethod, reading(w.idpGroupsList))
	api.Handle(adminIdpGroupsMembersMethod, reading(w.idpGroupMembers))
	api.Handle(adminUsergroupsAddTeamsMethod, changing(w.adminGroupTeams))
	api.Handle(adminUsergroupsRemoveTeamsMethod, changing(w.adminGroupTeamsOff))
	api.Handle(adminUsergroupsListChannelsMethod, reading(w.adminGroupChannels))
	api.Handle(adminUsergroupsAddChannelsMethod, changing(w.adminGroupChannelsAdd))
	api.Handle(adminUsergroupsRemoveChannelsMethod, changing(w.adminGroupChannelsDrop))
}

// paged reads a call's cursor and limit: how many to pass over, and how many
// to answer.
func paged(call *slackapi.Call, usual, most int) (skip, limit int, err error) {
	if cursor := arg(call, "cursor"); cursor != "" {
		if skip, err = strconv.Atoi(cursor); err != nil || skip < 0 {
			return 0, 0, slackapi.Refuse("invalid_cursor")
		}
	}
	if limit, err = number(call, "limit", usual); err != nil || limit < 1 || limit > most {
		return 0, 0, slackapi.Refuse("invalid_limit")
	}
	return skip, limit, nil
}

// idpGroupsList are the company's groups the caller may see, by name, with
// where each is connected and whether it may be called on; can_connect says
// whether they may connect them.
func (w *web) idpGroupsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	skip, limit, err := paged(call, 50, 200)
	if err != nil {
		return nil, err
	}
	looks, err := w.looksAfterOrg(ctx, me)
	if err != nil {
		return nil, err
	}
	seen, err := w.seenCompanyGroups(ctx, me)
	if err != nil {
		return nil, err
	}
	if words := strings.ToLower(arg(call, "query")); words != "" {
		seen = slices.DeleteFunc(slices.Clone(seen), func(one companyGroup) bool { return !strings.Contains(strings.ToLower(one.Name), words) })
	}
	total := len(seen)
	seen = seen[min(skip, total):min(skip+limit, total)]
	kept, err := w.keptAsSeen(ctx, me, seen)
	if err != nil {
		return nil, err
	}
	links, err := me.data.GroupWorkspaces(ctx, me.workspace.Org, "")
	if err != nil {
		return nil, err
	}
	groups := make([]companyGroupWire, 0, len(seen))
	for _, one := range seen {
		group := kept[one.ID]
		groups = append(groups, companyGroupWire{ID: group.ID, Name: one.Name, Handle: group.Handle, Description: group.Description,
			IsVisible: group.On && group.Handle != "", UserCount: one.Members, ChannelCount: group.Channels, Teams: connectedTeams(links, group.ID)})
	}
	next := ""
	if skip+limit < total {
		next = strconv.Itoa(skip + limit)
	}
	return slackapi.Answer(companyGroupsAnswer{Groups: groups, CanConnect: looks, TotalCount: total, ResponseMetadata: conversationsCursorWire{NextCursor: next}}), nil
}

// keptAsSeen are the messenger's own of some company groups the caller sees,
// by the company's ID: one seen for the first time is given its ID, and its
// people are taken up from then on.
func (w *web) keptAsSeen(ctx context.Context, me caller, seen []companyGroup) (map[string]store.CompanyUsergroup, error) {
	read := func() (map[string]store.CompanyUsergroup, bool, error) {
		groups, err := me.data.CompanyUsergroups(ctx, me.workspace.Org)
		if err != nil {
			return nil, false, err
		}
		kept := map[string]store.CompanyUsergroup{}
		for _, one := range groups {
			kept[one.Company] = one
		}
		return kept, !slices.ContainsFunc(seen, func(one companyGroup) bool { return kept[one.ID].ID == "" }), nil
	}
	kept, whole, err := read()
	if err != nil || whole {
		return kept, err
	}
	// Which of them some of the organization's own people are in, for the
	// server's administrator sees the others too.
	own, err := me.data.OwnAccounts(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	among, err := w.checks.CompanyGroupsAmong(ctx, own)
	if err != nil {
		return nil, err
	}
	shown := map[string]bool{}
	for _, one := range among {
		shown[one.ID] = true
	}
	if _, err := w.keepCompanyGroups(ctx, me.data, me.workspace.Org, calledAmong(seen, among), shown); err != nil {
		return nil, err
	}
	w.companyGroups.begin()
	kept, _, err = read()
	return kept, err
}

// connectedTeams are the workspaces a company group is connected to, as the
// messenger's pages show them.
func connectedTeams(links []store.GroupWorkspace, group string) []companyGroupTeamWire {
	teams := []companyGroupTeamWire{}
	for _, link := range links {
		if link.Usergroup == group && link.State != "leaving" {
			teams = append(teams, companyGroupTeamWire{ID: link.Workspace, AutoProvision: link.Required, DateConnected: link.LinkedAt})
		}
	}
	return teams
}

// idpGroupMembers are the organization's people in a company group, by name;
// outside_count is how many more are in it and not in the organization yet,
// for whoever sees the whole of it, and guest_count how many of it are guests
// of the server, whom connecting it brings nowhere.
func (w *web) idpGroupMembers(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, group, err := w.groupOf(ctx, call)
	if err != nil {
		return nil, err
	}
	if group.Company == "" {
		return nil, slackapi.Refuse("invalid_usergroup")
	}
	skip, limit, err := paged(call, 50, 200)
	if err != nil {
		return nil, err
	}
	found, err := me.data.GroupMembers(ctx, me.workspace.Org, group.ID, arg(call, "query"), skip, limit+1)
	if err != nil {
		return nil, err
	}
	next := ""
	if len(found) > limit {
		found, next = found[:limit], strconv.Itoa(skip+limit)
	}
	members := make([]companyGroupMemberWire, 0, len(found))
	for _, one := range found {
		members = append(members, companyGroupMemberWire{ID: one.ID, Name: one.Name, Email: one.Email})
	}
	seen, err := w.seenCompanyGroups(ctx, me)
	if err != nil {
		return nil, err
	}
	outside := 0
	if at := slices.IndexFunc(seen, func(one companyGroup) bool { return one.ID == group.Company }); at >= 0 {
		outside = max(0, seen[at].Members-len(group.Users))
	}
	guests := 0
	if outside > 0 {
		if guests, err = w.companyGroupGuests(ctx, group.Company); err != nil {
			return nil, err
		}
	}
	return slackapi.Answer(companyGroupMembersAnswer{Members: members, OutsideCount: max(0, outside-guests), GuestCount: guests,
		ResponseMetadata: conversationsCursorWire{NextCursor: next}}), nil
}

// companyGroupGuests is how many of a company group's people are guests of
// the server.
func (w *web) companyGroupGuests(ctx context.Context, company string) (int, error) {
	guests := 0
	for after := ""; ; {
		page, err := w.checks.Accounts(ctx, account.AccountsWanted{Groups: []string{company}, After: after, Most: account.MostAccounts})
		if err != nil {
			return 0, err
		}
		for _, one := range page {
			if one.Guest {
				guests++
			}
		}
		if len(page) < account.MostAccounts {
			return guests, nil
		}
		after = page[len(page)-1].After()
	}
}

// administratorsGroup is a user group as the administrators' methods show
// it: where it is one of, and what may be changed of it, beside what
// everyone reads.
func (w *web) administratorsGroup(ctx context.Context, me caller, group store.Usergroup) (administeredGroupWire, error) {
	teams, required := []string{}, false
	if group.Company == "" {
		of, err := me.data.UsergroupWorkspaces(ctx, group.ID)
		if err != nil {
			return administeredGroupWire{}, err
		}
		teams = of
	} else {
		links, err := me.data.GroupWorkspaces(ctx, me.workspace.Org, group.ID)
		if err != nil {
			return administeredGroupWire{}, err
		}
		for _, link := range links {
			if link.State != "leaving" {
				teams, required = append(teams, link.Workspace), required || link.Required
			}
		}
	}
	read, users := usergroupObject(me.workspace, group, true), filled(group.Users)
	if group.Company != "" {
		// Off, it isn't called on; it is there all the same.
		read.DateDelete = 0
	}
	return administeredGroupWire{
		AutoType: read.AutoType, CreatedBy: read.CreatedBy, DateCreate: read.DateCreate, DateDelete: read.DateDelete, DateUpdate: read.DateUpdate, DeletedBy: read.DeletedBy,
		Description: read.Description, Handle: read.Handle, ID: read.ID, IsExternal: read.IsExternal, IsIDPGroup: read.IsIDPGroup, IsMembershipLocked: read.IsMembershipLocked,
		IsSubteam: read.IsSubteam, IsUsergroup: read.IsUsergroup, Name: read.Name, Prefs: usergroupPrefsWire{Channels: filled(group.Channels), Groups: []string{}},
		TeamID: read.TeamID, UpdatedBy: read.UpdatedBy, UserCount: read.UserCount, Users: &users,
		Teams: filled(teams), AutoProvision: required, ChannelCount: len(group.Channels), EnterpriseID: me.workspace.Org, IsOrgLevel: true,
		IsVisible: group.DisabledAt == 0, IsEditingRestricted: group.Company != "",
	}, nil
}

// adminCompanyGroupChanged is admin.usergroups.update of a company group:
// its handle, its description and whether it is visible — may be called on;
// its name is the server's.
func (w *web) adminCompanyGroupChanged(ctx context.Context, me caller, group store.Usergroup, call *slackapi.Call) (slackapi.Result, error) {
	if name, given := call.Args["name"].(string); given && strings.TrimSpace(name) != group.Name {
		return nil, slackapi.Refuse("restricted_action")
	}
	change := companyChange{}
	if handle, given := call.Args["handle"].(string); given {
		handle = strings.TrimPrefix(strings.TrimSpace(handle), "@")
		switch {
		case utf8.RuneCountInString(handle) > handleForm.most:
			return nil, slackapi.Refuse("handle_too_long")
		case slices.Contains([]string{"here", "channel", "everyone", "admins", "owners"}, handle):
			return nil, slackapi.Refuse("forbidden_handle")
		case handle == "" && group.DisabledAt == 0:
			return nil, slackapi.Refuse("visible_group_needs_handle")
		case handle != "" && !handleForm.MatchString(handle):
			return nil, slackapi.Refuse("bad_handle")
		}
		change.handle = &handle
	}
	if description, given := call.Args["description"].(string); given {
		if description = strings.TrimSpace(description); utf8.RuneCountInString(description) > 140 {
			return nil, slackapi.Refuse("description_too_long")
		}
		change.description = &description
	}
	if call.Args["is_visible"] != nil {
		on := flag(call, "is_visible")
		change.on = &on
	}
	kept, err := w.changeCompanyGroup(ctx, me, group, change)
	if err != nil {
		return nil, err
	}
	object, err := w.administratorsGroup(ctx, me, kept)
	return slackapi.Answer(administeredSubteamAnswer{Subteam: object}), err
}

// companyUsergroupChanged is usergroups.update of a company group, as the
// messenger's own screens change one that may be called on: its handle, its
// description and the channels its people start in, by an administrator.
func (w *web) companyUsergroupChanged(ctx context.Context, me caller, group store.Usergroup, call *slackapi.Call) (slackapi.Result, error) {
	if err := w.mayChangeCompanyGroup(ctx, me); err != nil {
		return nil, err
	}
	asked := group
	if err := readUsergroup(call, &asked); err != nil {
		return nil, err
	}
	if asked.Name != group.Name {
		return nil, slackapi.Refuse("permission_denied")
	}
	kept, err := w.changeCompanyGroup(ctx, me, group, companyChange{handle: &asked.Handle, description: &asked.Description})
	if err != nil {
		return nil, err
	}
	if _, given := call.Args["channels"]; given {
		channels, err := w.groupChannels(ctx, me, listed(call, "channels"), group.Channels)
		if err != nil {
			return nil, err
		}
		if kept, err = w.setCompanyGroupChannels(ctx, me, kept, channels); err != nil {
			return nil, err
		}
	}
	return slackapi.Answer(usergroupAnswer{Usergroup: usergroupObject(me.workspace, kept, true)}), nil
}

// mayChangeCompanyGroup refuses whoever isn't their workspace's
// administrator: a company group is nobody's here to change but theirs,
// whatever the workspace lets its members do with the groups they make.
func (w *web) mayChangeCompanyGroup(ctx context.Context, me caller) error {
	self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err == nil && !isAdmin(self.Role) {
		err = slackapi.Refuse("permission_denied")
	}
	return err
}

// setCompanyGroupChannels makes channels those a company group's people
// start in, and puts its people there in a while.
func (w *web) setCompanyGroupChannels(ctx context.Context, me caller, group store.Usergroup, channels []store.Channel) (store.Usergroup, error) {
	pks, ids := []int64{}, []string{}
	for _, channel := range channels {
		pks, ids = append(pks, channel.PK), append(ids, channel.ID)
	}
	if len(without(ids, group.Channels))+len(without(group.Channels, ids)) == 0 {
		return group, nil
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		return changeGroup(writer, me, group, w.now(), func() error { return writer.SetUsergroupChannels(group.ID, pks) })
	}); err != nil {
		return group, err
	}
	w.companyGroups.soon(ctx)
	kept, err := me.data.Usergroup(ctx, me.workspace.Org, group.ID)
	if err == nil && kept.DisabledAt == 0 {
		kept, err = w.tellGroup(ctx, me, group.ID, subteamUpdatedEvent)
	}
	w.companyGroupsChanged(ctx, me)
	return kept, err
}

// groupTeams are the workspaces a call about a user group names (team_ids),
// those that aren't the organization's refused together, named back.
func (w *web) groupTeams(ctx context.Context, me caller, call *slackapi.Call) ([]store.Workspace, slackapi.Result, error) {
	given := listed(call, "team_ids")
	if len(given) == 0 {
		return nil, nil, slackapi.Refuse("no_team_ids_given")
	}
	if len(given) > mostAtOnce {
		return nil, nil, slackapi.Refuse("invalid_arguments")
	}
	places, wrong := []store.Workspace{}, []string{}
	for _, id := range given {
		if place, err := w.orgWorkspace(ctx, me, id); err != nil {
			wrong = append(wrong, id)
		} else {
			places = append(places, place)
		}
	}
	if len(wrong) > 0 {
		return nil, slackapi.Answer(adminGroupTeamsAnswer{Errors: wrong}), slackapi.Refuse("invalid_team_ids")
	}
	return places, nil, nil
}

func workspaceIDs(workspaces []store.Workspace) []string {
	ids := make([]string, 0, len(workspaces))
	for _, one := range workspaces {
		ids = append(ids, one.ID)
	}
	return ids
}

// adminGroupTeams is Slack's admin.usergroups.addTeams: a company group is
// connected to workspaces, required ones with auto_provision — one connected
// already is made required or no longer by it —, and a group made here is
// one of them too.
func (w *web) adminGroupTeams(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, group, err := w.adminGroup(ctx, call)
	if err != nil {
		return nil, err
	}
	places, wrong, err := w.groupTeams(ctx, me, call)
	if err != nil {
		return wrong, err
	}
	if group.Company == "" {
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.GroupInWorkspaces(group.ID, workspaceIDs(places)) }); err != nil {
			return nil, err
		}
		_, err := w.tellGroup(ctx, me, group.ID, subteamUpdatedEvent)
		return slackapi.Result{}, err
	}
	links, err := w.connectable(ctx, me, group)
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		for _, place := range places {
			required, action := flag(call, "auto_provision"), "usergroup_workspace_connected"
			if at := slices.IndexFunc(links, func(one store.GroupWorkspace) bool { return one.Workspace == place.ID && one.State != "leaving" }); at >= 0 {
				if call.Args["auto_provision"] == nil || links[at].Required == required {
					continue
				}
				action = map[bool]string{true: "usergroup_workspace_required", false: "usergroup_workspace_optional"}[required]
			}
			if err := writer.ConnectGroupWorkspace(group.ID, place.ID, required, me.user.PK, w.now()); err != nil {
				return err
			}
			if err := w.audit(writer, me, action, groupEntity(group), map[string]any{"team_id": place.ID, "team_name": place.Name, "auto_provision": required}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	w.companyGroups.soon(ctx)
	w.companyGroupsChanged(ctx, me)
	return slackapi.Result{}, nil
}

// connectable are the workspaces a company group is connected to, for the
// organization's administrators, who alone connect it.
func (w *web) connectable(ctx context.Context, me caller, group store.Usergroup) ([]store.GroupWorkspace, error) {
	if looks, err := w.looksAfterOrg(ctx, me); err != nil {
		return nil, err
	} else if !looks {
		return nil, slackapi.Refuse("restricted_action")
	}
	return me.data.GroupWorkspaces(ctx, me.workspace.Org, group.ID)
}

// adminGroupTeamsOff is Slack's admin.usergroups.removeTeams: a company
// group is disconnected from workspaces, which takes its people out of them,
// and a group made here is one of them no longer.
func (w *web) adminGroupTeamsOff(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, group, err := w.adminGroup(ctx, call)
	if err != nil {
		return nil, err
	}
	places, wrong, err := w.groupTeams(ctx, me, call)
	if err != nil {
		return wrong, err
	}
	if group.Company == "" {
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.GroupOutOfWorkspaces(group.ID, workspaceIDs(places)) }); err != nil {
			return nil, err
		}
		_, err := w.tellGroup(ctx, me, group.ID, subteamUpdatedEvent)
		return slackapi.Result{}, err
	}
	if _, err := w.connectable(ctx, me, group); err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		for _, place := range places {
			if err := writer.DisconnectGroupWorkspace(group.ID, place.ID); errors.Is(err, store.ErrNotFound) {
				continue
			} else if err != nil {
				return err
			}
			if err := w.audit(writer, me, "usergroup_workspace_disconnected", groupEntity(group), map[string]any{"team_id": place.ID, "team_name": place.Name}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	w.companyGroups.soon(ctx)
	w.companyGroupsChanged(ctx, me)
	return slackapi.Result{}, nil
}
