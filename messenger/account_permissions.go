package messenger

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What each kind of account may do, as an administrator edits it on the 역할 및
// 권한 › 계정 유형 table (⋯ › 권한 편집): a permission's kinds are those it
// begins with (account_types.go) until the workspace keeps its own
// (account_permissions, a workspace setting), and a kind it no longer has is
// refused what it does (accountMay) — in front of the methods that alone do it,
// as the guests' rule is (guests.go), and where the doing is when more ways
// come to it: @channel and @here in what is said, whatever says it (maySay, a
// change of a message), and a public channel made, whatever makes it
// (conversationsCreate). A permission is narrowed or given back; the
// workspace's primary owner keeps every one.

// accountPermissionsKey is the workspace setting that keeps the kinds each
// permission was edited to.
const accountPermissionsKey = "account_permissions"

// accountDoing is what a permission refuses: its methods, each where it
// applies to the call, and the error the Web API answers. One with no methods
// is refused where it is done.
type accountDoing struct {
	methods map[string]func(w *web, ctx context.Context, me caller, call *slackapi.Call) bool
	refusal string
}

func always(*web, context.Context, caller, *slackapi.Call) bool { return true }

// ofAnyChannelKind applies to an administrator's call about a channel of a
// kind, one they aren't in too.
func ofAnyChannelKind(kind string) func(*web, context.Context, caller, *slackapi.Call) bool {
	return func(w *web, ctx context.Context, me caller, call *slackapi.Call) bool {
		channel, err := w.anyChannel(ctx, me, channelsID(call))
		return err == nil && channel.Kind == kind
	}
}

// ofChannelKind applies to a call about a channel of a kind.
func ofChannelKind(kind string) func(*web, context.Context, caller, *slackapi.Call) bool {
	return func(w *web, ctx context.Context, me caller, call *slackapi.Call) bool {
		channel, err := w.conversation(ctx, me, call)
		return err == nil && channel.Kind == kind
	}
}

// accountDoings are the permissions the table's ⋯ edits and what each does.
var accountDoings = map[string]accountDoing{
	"create_public_channel": {nil, "restricted_action"},
	"remove_from_public_channel": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{
		"conversations.kick": ofChannelKind("public"), "admin.conversations.kick": ofAnyChannelKind("public")}, "restricted_action"},
	"remove_from_private_channel": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{
		"conversations.kick": ofChannelKind("private"), "admin.conversations.kick": ofAnyChannelKind("private")}, "restricted_action"},
	"public_to_private":   {nil, "restricted_action"},
	"private_to_public":   {nil, "restricted_action"},
	"group_dm_to_private": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{"conversations.mpimToPrivate": always}, "restricted_action"},
	"disable_usergroups": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{
		"usergroups.disable": always, "usergroups.enable": always}, "permission_denied"},
	"edit_usergroups": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{
		"usergroups.update": always, "usergroups.users.update": always}, "permission_denied"},
	"delete_emoji": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{"emoji.remove": always, "admin.emoji.remove": always}, "restricted_action"},
	"archive_channel": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{
		"conversations.archive": always, "admin.conversations.archive": always, "admin.conversations.bulkArchive": always}, "restricted_action"},
	"unarchive_channel": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{
		"conversations.unarchive": always, "admin.conversations.unarchive": always}, "restricted_action"},
	"manage_channel_workflows": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{
		"workflows.featured.add": always, "workflows.featured.remove": always, "workflows.featured.set": always,
		"workflows.bookmarks.add": always, "workflows.bookmarks.remove": always, "workflows.bookmarks.set": always}, "restricted_action"},
	"edit_posting_permissions": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{"admin.conversations.setConversationPrefs": always}, "restricted_action"},
	"delete_app_messages":      {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{"chat.delete": appsMessage}, "cant_delete_message"},
	"use_at_channel":           {nil, "restricted_action"},
	"canvas_templates": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{
		"canvases.setTemplate": func(_ *web, _ context.Context, _ caller, call *slackapi.Call) bool { return flag(call, "template") }}, "restricted_action"},
	"update_full_name": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{
		"users.profile.set": profileNames("real_name", "first_name", "last_name")}, "restricted_action"},
	"update_display_name": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{
		"users.profile.set": profileNames("display_name")}, "restricted_action"},
	"edit_profile_photo": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{
		"users.setPhoto": always, "users.deletePhoto": always}, "restricted_action"},
}

// appsMessage applies to a deletion of an app's or a bot's message.
func appsMessage(w *web, ctx context.Context, me caller, call *slackapi.Call) bool {
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return false
	}
	ts, ok := store.ParseTS(arg(call, "ts"))
	if !ok {
		return false
	}
	message, err := me.data.Message(ctx, channel.PK, ts)
	return err == nil && message.Bot != ""
}

// callsHere finds @channel or @here in what a message says, its words as
// they are kept — written, or said by its blocks (the Web API's row of its own;
// @everyone is its own too).
var callsHere = regexp.MustCompile(`<!(?:here|channel)(?:\|[^>]*)?>`)

// mayCallHere refuses @channel and @here in what is said to whose kind may
// not call them.
func (w *web) mayCallHere(ctx context.Context, me caller, channel store.Channel, text string) error {
	if !callsHere.MatchString(text) {
		return nil
	}
	kept, err := keptIn(ctx, me, channel, "use_at_channel")
	if err == nil && kept {
		err = slackapi.Refuse(accountDoings["use_at_channel"].refusal)
	}
	return err
}

// profileNames applies to a change of one's own profile that sets one of
// some fields (by name, or in the profile given whole).
func profileNames(fields ...string) func(*web, context.Context, caller, *slackapi.Call) bool {
	return func(_ *web, _ context.Context, me caller, call *slackapi.Call) bool {
		if user := arg(call, "user"); user != "" && user != me.user.ID {
			return false
		}
		if slices.Contains(fields, arg(call, "name")) {
			return true
		}
		given := map[string]any{}
		if _, err := structured(call, "profile", &given); err != nil {
			return false
		}
		return slices.ContainsFunc(fields, func(field string) bool { _, ok := given[field]; return ok })
	}
}

// accountPermissionsOf are the kinds each permission a workspace edited has;
// one kept as given back whole (accountTypesSet keeps none now) is edited no more.
func accountPermissionsOf(ctx context.Context, data *store.Store, workspace string) (map[string][]string, error) {
	set := map[string][]string{}
	kept, err := data.WorkspaceSetting(ctx, workspace, accountPermissionsKey)
	if err != nil || kept == "" {
		return set, err
	}
	if err := json.Unmarshal([]byte(kept), &set); err != nil {
		return set, err
	}
	for _, row := range accountRows(firstRules(), firstSettings(), nil) {
		if kinds, edited := set[row.Key]; edited && givenWhole(row, kinds) {
			delete(set, row.Key)
		}
	}
	return set, nil
}

// givenWhole says whether a permission has every kind it may be edited for,
// as it began.
func givenWhole(row accountRowWire, kinds []string) bool {
	return !slices.ContainsFunc(row.Kinds, func(kind string) bool { return !slices.Contains(kinds, kind) })
}

// permitting puts each edited permission in front of the methods it does:
// a person whose kind it no longer has is refused them.
func (w *web) permitting(api *slackapi.API) {
	byMethod := map[string][]string{}
	for key, doing := range accountDoings {
		for name := range doing.methods {
			byMethod[name] = append(byMethod[name], key)
		}
	}
	for _, name := range api.Names() {
		keys := byMethod[name]
		if len(keys) == 0 || !api.Personal(name) {
			continue
		}
		slices.Sort(keys)
		api.Guard(name, func(ctx context.Context, call *slackapi.Call) error { return w.permitted(ctx, name, keys, call) })
	}
}

func (w *web) permitted(ctx context.Context, name string, keys []string, call *slackapi.Call) error {
	me, role, err := w.roleCalling(ctx, call)
	if err != nil || role == "" || role == "primary_owner" {
		return err
	}
	for _, key := range keys {
		doing := accountDoings[key]
		if kept, err := w.kindKeptHere(ctx, me, key, call); err != nil {
			return err
		} else if kept && doing.methods[name](w, ctx, me, call) {
			return slackapi.Refuse(doing.refusal)
		}
	}
	return nil
}

// ofProfile are the permissions about a person's own profile, which stands in
// each of their workspaces.
var ofProfile = []string{"update_full_name", "update_display_name", "edit_profile_photo"}

// kindKeptHere says whether a permission is kept from the kind of account the
// caller has where what a call is about stands: one about their profile in any of
// their workspaces, a canvas's in any it is in, the rest in the one it is made in.
func (w *web) kindKeptHere(ctx context.Context, me caller, key string, call *slackapi.Call) (bool, error) {
	places := []string{me.workspace.ID}
	switch {
	case slices.Contains(ofProfile, key):
		places = me.heldBy(nil)
	case key == "canvas_templates":
		var err error
		if places, err = fileHolds(ctx, me, arg(call, "canvas_id")); err != nil {
			return false, err
		}
	}
	return kindKeptIn(ctx, me, places, key)
}

// kindKeptIn says whether any of some workspaces keeps a permission from the kind
// of account the caller has there.
func kindKeptIn(ctx context.Context, me caller, places []string, key string) (bool, error) {
	for _, place := range places {
		set, err := accountPermissionsOf(ctx, me.data, place)
		if err != nil {
			return false, err
		}
		if len(set) == 0 {
			continue
		}
		role, err := me.data.RoleIn(ctx, place, me.user.PK)
		if err != nil {
			return false, err
		}
		if role != "" && role != "primary_owner" && kindKept(set, role, key) {
			return true, nil
		}
	}
	return false, nil
}

// accountMay refuses what a permission does to a person whose kind of
// account the workspace no longer gives it, where it is done: an app's bot,
// another server's person and the messenger itself are no kind of account,
// and are never refused here.
func (w *web) accountMay(ctx context.Context, me caller, key string) error {
	kept, err := keptFrom(ctx, me, key)
	if err == nil && kept {
		err = slackapi.Refuse(accountDoings[key].refusal)
	}
	return err
}

// keptFrom says whether a permission is kept from a person as accountMay
// refuses it, where a screen is told what it may offer.
func keptFrom(ctx context.Context, me caller, key string) (bool, error) {
	if !me.accounted() {
		return false, nil
	}
	return kindKeptIn(ctx, me, []string{me.workspace.ID}, key)
}

// keptIn is the same of what is done in a channel, by the workspace it is in.
func keptIn(ctx context.Context, me caller, channel store.Channel, key string) (bool, error) {
	if !me.accounted() {
		return false, nil
	}
	me, _, err := asIn(ctx, me, channel)
	if err != nil {
		return false, err
	}
	return keptFrom(ctx, me, key)
}

// accounted says whether the caller is a person with a kind of account here.
func (me caller) accounted() bool {
	return me.bot == "" && me.remote == "" && !me.unjudged() && me.user.PK != 0
}

// withheldFrom are the table's rows a person's kind of account has no more,
// by what the workspace edited, its rules and its settings: what their
// screens offer goes by it. A row their kind never had is not among them until
// the row is edited, for more than the kind may let them — a channel's
// managers take people out of it.
func withheldFrom(ctx context.Context, me caller, set rules, settled settings) ([]string, error) {
	withheld := []string{}
	role, err := me.data.RoleIn(ctx, me.workspace.ID, me.user.PK)
	if err != nil || role == "" || role == "primary_owner" {
		return withheld, err
	}
	edited, err := accountPermissionsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	now := accountRows(set, settled, edited)
	for at, began := range firstAccountRows(firstRules(), firstSettings()) {
		if kindKept(edited, role, began.Key) || slices.Contains(began.Allowed, role) && !slices.Contains(now[at].Allowed, role) {
			withheld = append(withheld, began.Key)
		}
	}
	slices.Sort(withheld)
	return withheld, nil
}

// kindKept is whether a workspace's edited permissions keep one from a kind
// of account.
func kindKept(set map[string][]string, role, key string) bool {
	kinds, edited := set[key]
	return edited && !slices.Contains(kinds, role)
}

// accountTypesSet is the messenger's own admin.accountTypes.set: the kinds a
// permission of the table has (kinds), among those it may be edited for —
// the primary owner's always.
func (w *web) accountTypesSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	key := arg(call, "permission")
	set, err := rulesOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	settled, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	var row accountRowWire
	for _, one := range accountRows(set, settled, nil) {
		if one.Key == key {
			row = one
		}
	}
	if row.Key == "" || row.Rule != "" || row.Setting != "" || len(row.Kinds) == 0 {
		return nil, slackapi.Refuse("invalid_permission")
	}
	kinds := []string{"primary_owner"}
	for _, kind := range strings.Split(arg(call, "kinds"), ",") {
		kind = strings.TrimSpace(kind)
		if kind == "" || kind == "primary_owner" {
			continue
		}
		if !slices.Contains(row.Kinds, kind) {
			return nil, slackapi.Refuse("invalid_kinds")
		}
		kinds = append(kinds, kind)
	}
	w.settingMu.Lock()
	defer w.settingMu.Unlock()
	edited, err := accountPermissionsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	before, _ := json.Marshal(edited[key])
	// Given back whole, it is as it began: edited no more.
	if edited[key] = kinds; givenWhole(row, kinds) {
		delete(edited, key)
	}
	kept, err := json.Marshal(edited)
	if err != nil {
		return nil, err
	}
	now, _ := json.Marshal(kinds)
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SetWorkspaceSetting(me.workspace.ID, accountPermissionsKey, string(kept)); err != nil {
			return err
		}
		return w.audit(writer, me, "pref.account_permission", map[string]any{"type": "workspace", "workspace": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}},
			map[string]any{"permission": key, "previous_value": json.RawMessage(before), "new_value": json.RawMessage(now)})
	}); err != nil {
		return nil, err
	}
	w.tellTeamPref(ctx, me, accountPermissionsKey, nil)
	return slackapi.Answer(accountTypeSetAnswer{Permission: key, Kinds: kinds}), nil
}
