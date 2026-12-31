package messenger

import (
	"context"
	"encoding/json"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A workspace's rules, as its administrators set them in the settings and
// permissions: who may invite, add emoji, make apps and groups, call everyone;
// how long one's own message may be changed; and how long messages and files
// are kept. One never set is as a new workspace's begins.
type rules struct {
	// Invites, Emoji, Apps, Groups, Deletes and Everyone are who may: "all"
	// (every full member) or "admins". Deletes is one's own messages,
	// Everyone @channel, @here and @everyone.
	Invites  string `json:"invites"`
	Emoji    string `json:"emoji"`
	Apps     string `json:"apps"`
	Groups   string `json:"groups"`
	Deletes  string `json:"deletes"`
	Everyone string `json:"everyone"`
	// Edits is for how many minutes one's message may be changed: -1 for
	// good, 0 never.
	Edits int `json:"edits"`
	// KeepMessages and KeepFiles are for how many days they are kept, 0 for
	// good.
	KeepMessages int `json:"keep_messages"`
	KeepFiles    int `json:"keep_files"`
	// AutoReplies is who may change the automated messages and channel
	// prefixes: "all" or "admins".
	AutoReplies string `json:"auto_replies"`
	// SecondFactor asks every person of the workspace to sign in with a
	// second factor — a rule stricter than the server's, which each service may
	// keep.
	SecondFactor bool `json:"second_factor"`
	// PublicFiles lets members make a file's link for anyone; turned off, every
	// link of the organization's files is taken away (files_public.go).
	PublicFiles bool `json:"public_file_sharing"`
}

const rulesKey = "rules"

func firstRules() rules {
	return rules{Invites: "all", Emoji: "all", Apps: "all", Groups: "all", Deletes: "all", Everyone: "all", Edits: -1, AutoReplies: "all", PublicFiles: true}
}

// rulesOf are a workspace's rules now.
func rulesOf(ctx context.Context, data *store.Store, workspace string) (rules, error) {
	set := firstRules()
	kept, err := data.WorkspaceSetting(ctx, workspace, rulesKey)
	if err != nil || kept == "" {
		return set, err
	}
	return set, json.Unmarshal([]byte(kept), &set)
}

// allowed refuses what a rule keeps to the administrators.
func (w *web) allowed(ctx context.Context, me caller, admin bool, rule func(rules) string) error {
	if admin {
		return nil
	}
	set, err := rulesOf(ctx, me.data, me.workspace.ID)
	if err == nil && rule(set) == "admins" {
		err = slackapi.Refuse("restricted_action")
	}
	return err
}

func (w *web) registerAdmin(api *slackapi.API) {
	api.Handle(adminRulesGetMethod, reading(w.rulesGet))
	api.Handle(adminAccountTypesListMethod, reading(w.accountTypesList))
	api.Handle(adminAccountTypesSetMethod, changing(w.accountTypesSet))
	api.Handle(adminRulesSetMethod, changing(w.rulesSet))
	w.registerSettings(api)
	w.registerConversationRetention(api)
	w.registerGroupToChannel(api)
	api.Handle(adminTeamsSettingsInfoMethod, reading(w.teamSettings))
	api.Handle(adminTeamsSettingsSetNameMethod, changing(w.teamNamed))
	api.Handle(adminTeamsSettingsSetDescriptionMethod, changing(w.teamNamed))
	api.Handle(adminTeamsSettingsSetIconMethod, slackapi.Method{Authed: true, Effect: slackapi.Changing, MaxBody: photoMost + 1<<20, Run: w.teamIconSet})
	api.Handle(adminUsersListMethod, reading(w.adminUsers))
	api.Handle(adminUsersSetAdminMethod, changing(w.roleSet("admin")))
	api.Handle(adminUsersSetOwnerMethod, changing(w.roleSet("owner")))
	api.Handle(adminUsersSetRegularMethod, changing(w.roleSet("member")))
	api.Handle(adminUsersSetGuestMethod, changing(w.guestSet))
	api.Handle(adminUsersChannelsMethod, reading(w.memberChannels))
	api.Handle(adminUsersSetExpirationMethod, changing(w.guestUntil))
	api.Handle(adminUsersRemoveMethod, changing(w.memberEnds(false)))
	api.Handle(adminUsersRestoreMethod, changing(w.memberEnds(true)))
	w.registerAdminLists(api)
	w.registerAdminPlaces(api)
	w.registerOrgMembers(api)
	w.registerFrontline(api)
	w.registerAdminGroups(api)
	api.Handle(adminUsersDeactivateMethod, changing(w.memberEnds(false)))
	api.Handle(adminLogsListMethod, reading(w.logsList))
	w.registerDownloads(api)
}

func (w *web) rulesGet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	// Another workspace's (team_id) are read by those who look after it, as
	// they are set (rulesSet).
	if team := arg(call, "team_id"); err == nil && team != "" && team != me.workspace.ID {
		me, err = w.adminOf(ctx, call)
	}
	if err != nil {
		return nil, err
	}
	set, err := rulesOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	answer := workspaceRulesAnswer{Rules: workspaceRulesWire(set)}
	// Whoever may turn the approval of invitations on hears first how many of
	// the members' links that turns off.
	if admin, err := me.data.PersonByID(ctx, me.workspace, me.user.ID); err != nil {
		return nil, err
	} else if isAdmin(admin.Role) && set.Invites != "admins" {
		links, err := membersLinks(ctx, me.data, me.workspace, w.now())
		if err != nil {
			return nil, err
		}
		ending := len(links)
		answer.MemberInviteLinks = &ending
	}
	return slackapi.Answer(answer), nil
}

// rulesSet changes the rules a call names; the rest stay. Having the
// administrators approve each invitation from then on turns the links members
// made off for good (invite_approval.go).
func (w *web) rulesSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	w.settingMu.Lock()
	defer w.settingMu.Unlock()
	set, err := rulesOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	was := set
	if given, err := structured(call, "rules", &set); err != nil || !given {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	for _, who := range []string{set.Invites, set.Emoji, set.Apps, set.Groups, set.Deletes, set.Everyone, set.AutoReplies} {
		if who != "all" && who != "admins" {
			return nil, slackapi.Refuse("invalid_arguments")
		}
	}
	if set.Edits < -1 || set.Edits > 60*24*365 || set.KeepMessages < 0 || set.KeepMessages > 36_500 || set.KeepFiles < 0 || set.KeepFiles > 36_500 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	// How long messages and files are kept, and asking everyone for a second
	// factor, are the owners' to change (owners.go).
	if set.KeepMessages != was.KeepMessages || set.KeepFiles != was.KeepFiles || set.SecondFactor != was.SecondFactor {
		if err := w.ownerOnly(ctx, me); err != nil {
			return nil, err
		}
	}
	// Who installs apps without asking is theirs who look after them.
	if set.Apps != was.Apps {
		if approves, err := w.approvesAppsHere(ctx, me); err != nil {
			return nil, err
		} else if !approves {
			return nil, slackapi.Refuse("restricted_action")
		}
	}
	// Whoever asks everyone for a second factor has one already, so the rule
	// never shuts out the one who set it.
	if set.SecondFactor && !was.SecondFactor {
		if has, err := w.people.hasSecondFactor(ctx, me.account.UserID); err != nil {
			return nil, err
		} else if !has {
			return nil, slackapi.Refuse("two_factor_setup_required")
		}
	}
	kept, err := json.Marshal(set)
	if err != nil {
		return nil, err
	}
	shown, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	before := prefsOf(was, shown)
	if was.KeepMessages != set.KeepMessages {
		shown.Retention = nil
	}
	links := []int64{}
	if was.PublicFiles && !set.PublicFiles {
		if links, err = publicIn(ctx, me.data, me.workspace); err != nil {
			return nil, err
		}
	}
	ended := []int64{}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SetWorkspaceSetting(me.workspace.ID, rulesKey, string(kept)); err != nil {
			return err
		}
		if was.Invites != "admins" && set.Invites == "admins" {
			if ended, err = endMembersLinks(ctx, writer, me, w.now()); err != nil {
				return err
			}
		}
		for _, file := range links {
			if _, err := writer.RevokePublic(file); err != nil {
				return err
			}
		}
		// keep_messages set anew is every kind's again (settings.Retention).
		if was.KeepMessages != set.KeepMessages {
			if err := clearRetention(ctx, writer, me); err != nil {
				return err
			}
		}
		return auditPrefs(writer, me, before, prefsOf(set, shown), w.now())
	}); err != nil {
		return nil, err
	}
	w.tellTeamPref(ctx, me, rulesKey, set)
	if len(ended) > 0 {
		w.invitesChanged(ctx, me, ended...)
	}
	if set.SecondFactor && !was.SecondFactor {
		w.dropWithoutSecondFactor(ctx, me)
	}
	if was.PublicFiles != set.PublicFiles {
		w.tellTeamPref(ctx, me, "disallow_public_file_urls", !set.PublicFiles)
	}
	// What a message's menu offers its writer, for the screens open now.
	if was.Edits != set.Edits {
		w.tellTeamPref(ctx, me, "msg_edit_window_mins", set.Edits)
	}
	if was.Deletes != set.Deletes {
		w.tellTeamPref(ctx, me, "allow_message_deletion", set.Deletes != "admins")
	}
	return slackapi.Answer(workspaceRulesAnswer{Rules: workspaceRulesWire(set)}), nil
}

func (w *web) logsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.ownerOf(ctx, call)
	if err != nil {
		return nil, err
	}
	before, err := number(call, "cursor", 0)
	if err != nil {
		return nil, slackapi.Refuse("invalid_cursor")
	}
	// Narrowed, where asked, to what was done to things of some kinds
	// (auditActions), by someone, between two times.
	ask := store.AuditAsk{Actor: arg(call, "actor"), Before: int64(before)}
	if action := arg(call, "action"); action != "" {
		ask.Actions = []string{action}
	}
	for _, kind := range listed(call, "kinds") {
		names, known := auditActions[kind]
		if !known {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		ask.Actions = append(ask.Actions, strings.Fields(names)...)
	}
	for name, kept := range map[string]*int64{"oldest": &ask.Oldest, "latest": &ask.Latest} {
		at, err := number(call, name, 0)
		if err != nil {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		*kept = int64(at)
	}
	if ask.Limit, err = number(call, "limit", 50); err != nil || ask.Limit < 1 || ask.Limit > 1000 {
		return nil, slackapi.Refuse("invalid_limit")
	}
	if ask.Place, err = auditReach(ctx, me, isOwner); err != nil {
		return nil, err
	}
	list, next, err := auditedLike(ctx, me, ask)
	entries := []auditLogWire{}
	for _, one := range list {
		entry := auditLogWire{ID: one.ID, At: one.At, Action: one.Action, Actor: json.RawMessage(one.Actor), Entity: json.RawMessage(one.Entity), Details: json.RawMessage(one.Details)}
		if one.App != "" {
			entry.App = json.RawMessage(one.App)
		}
		entries = append(entries, entry)
	}
	// One of several workspaces' alone says so (partial).
	return slackapi.Answer(auditLogsAnswer{Entries: entries, Partial: ask.Place != "", HasMore: next != 0, ResponseMetadata: conversationsCursorWire{NextCursor: cursorWords(next)}}), err
}

// The admin.teams.settings methods are about the workspace a call names
// (team_id): looked after by its administrators or its organization's
// (adminIn), one of no such ID team_not_found.

func (w *web) teamSettings(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	description, err := me.data.WorkspaceAbout(ctx, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	defaults, err := me.data.DefaultChannels(ctx, me.workspace.ID)
	return slackapi.Answer(adminTeamSettingsAnswer{Team: adminTeamSettingsWire{ID: me.workspace.ID, Name: me.workspace.Name, Domain: me.workspace.Domain,
		Icon: teamIcon(me.workspace), Description: description, EnterpriseID: me.workspace.Org, DefaultChannels: filled(defaults), URL: w.workspaceURL(me.workspace.Domain)}}), err
}

// teamIcon is a workspace's picture as the Web API says one: one size here.
func teamIcon(workspace store.Workspace) teamIconWire {
	address := photoURL(store.Profile{PhotoKey: workspace.Icon})
	if address == "" {
		return teamIconWire{ImageDefault: true}
	}
	return teamIconWire{Image34: address, Image44: address, Image68: address, Image88: address, Image102: address, Image132: address,
		Image230: address, ImageOriginal: address}
}

// teamIconSet gives the workspace the picture a call uploads, or with none
// takes it away.
func (w *web) teamIconSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	key := ""
	if !flag(call, "clear") {
		// The Web API's is given by its address (image_url); here it is
		// uploaded, and a call with neither lacks it as that one would.
		if uploaded := call.Request != nil && call.Request.MultipartForm != nil && len(call.Request.MultipartForm.File["image"]) > 0; !uploaded && arg(call, "image_url") == "" {
			return nil, &slackapi.Error{Code: "invalid_arguments", Messages: []string{slackapi.MissingField("image_url")}}
		}
		if key, err = w.keepPhoto(ctx, call); err != nil {
			return nil, err
		}
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SetWorkspaceIcon(me.workspace.ID, key); err != nil {
			return err
		}
		return w.audit(writer, me, "workspace_icon_changed", map[string]any{"type": "workspace", "workspace": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}}, nil)
	})
	if err != nil {
		w.dropPhoto(ctx, me.data, key)
		return nil, err
	}
	w.dropPhoto(ctx, me.data, me.workspace.Icon)
	w.people.forgetAll()
	me.workspace.Icon = key
	w.sendToWorkspace(ctx, me, realtime.Event(slackapi.Fields(teamIconChangeEventWire{Type: teamIconChangeEvent, Icon: teamIcon(me.workspace)})))
	return slackapi.Answer(teamIconAnswer{Icon: teamIcon(me.workspace)}), nil
}

// teamNamed changes a workspace's name, or what it says of itself.
func (w *web) teamNamed(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	was, err := me.data.WorkspaceAbout(ctx, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	name, about := me.workspace.Name, arg(call, "description")
	if call.Method == adminTeamsSettingsSetNameMethod {
		if name = arg(call, "name"); name == "" || len([]rune(name)) > 80 {
			return nil, slackapi.Refuse("invalid_name")
		}
		about = was
	} else if len([]rune(about)) > 250 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	// Only a new name is a renaming: what the workspace says of itself changes
	// quietly, and apps hear no team_rename for it.
	renamed := name != me.workspace.Name
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.NameWorkspace(me.workspace.ID, name, about); err != nil {
			return err
		}
		if about != was {
			return auditPref(writer, me, "description", was, about, w.now())
		} else if !renamed {
			return nil
		}
		return w.audit(writer, me, "workspace_renamed", placeEntity(store.Workspace{ID: me.workspace.ID, Name: name}),
			map[string]any{"previous_value": me.workspace.Name, "new_value": name})
	}); err != nil {
		return nil, err
	}
	w.people.forgetAll()
	if !renamed {
		w.sendToWorkspace(ctx, me, workspaceChanged(workspaceChangedEventWire{}, me.workspace.ID))
		return slackapi.Result{}, nil
	}
	w.sendToWorkspace(ctx, me, realtime.Event{"type": "team_rename", "name": name, placesKey: []string{me.workspace.ID}})
	return slackapi.Result{}, nil
}
