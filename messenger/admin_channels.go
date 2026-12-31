package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// The workspace's channels as its administrators look after them, as Slack's
// admin.conversations.*: any channel, whether they are in it or not — its
// name, whether it is private or archived, who is in it, who may post there
// and how long its messages are kept. What is said in a private channel they
// aren't in stays unread.

func (w *web) registerAdminChannels(api *slackapi.API) {
	api.Handle(adminConversationsSearchMethod, reading(w.adminChannelsSearch))
	api.Handle(adminConversationsLookupMethod, reading(w.adminChannelsLookup))
	api.Handle(adminConversationsCreateMethod, changing(w.adminChannelsCreate))
	api.Handle(adminConversationsRenameMethod, changing(w.onChannel(func(ctx context.Context, me caller, channel store.Channel, call *slackapi.Call) error {
		name, err := channelName(call)
		if err == nil {
			_, err = w.renameChannel(ctx, me, channel, name)
		}
		return err
	})))
	api.Handle(adminConversationsArchiveMethod, changing(w.onChannel(func(ctx context.Context, me caller, channel store.Channel, _ *slackapi.Call) error {
		return w.adminArchive(ctx, me, channel, true)
	})))
	api.Handle(adminConversationsUnarchiveMethod, changing(w.onChannel(func(ctx context.Context, me caller, channel store.Channel, _ *slackapi.Call) error {
		return w.adminArchive(ctx, me, channel, false)
	})))
	api.Handle(adminConversationsDeleteMethod, changing(w.onChannel(func(ctx context.Context, me caller, channel store.Channel, _ *slackapi.Call) error {
		return w.eraseChannel(ctx, me, channel)
	})))
	api.Handle(adminConversationsBulkArchiveMethod, changing(w.onChannels(func(ctx context.Context, me caller, channel store.Channel) error {
		return w.adminArchive(ctx, me, channel, true)
	})))
	api.Handle(adminConversationsBulkDeleteMethod, changing(w.onChannels(w.eraseChannel)))
	api.Handle(adminConversationsInviteMethod, changing(w.onChannel(w.adminInvite)))
	api.Handle(adminConversationsKickMethod, changing(w.adminKick))
	api.Handle(adminConversationsGetTeamsMethod, reading(w.adminChannelTeams))
	api.Handle(adminConversationsSetTeamsMethod, changing(w.adminSetTeams))
	api.Handle(adminConversationsGetConversationPrefsMethod, reading(w.channelPrefs))
	api.Handle(adminConversationsSetConversationPrefsMethod, changing(w.setChannelPrefs))
	api.Handle(adminConversationsGetCustomRetentionMethod, reading(w.customRetention))
	api.Handle(adminConversationsSetCustomRetentionMethod, changing(w.onChannel(w.keepsChannel(w.setCustomRetention))))
	api.Handle(adminConversationsRemoveCustomRetentionMethod, changing(w.onChannel(w.keepsChannel(func(ctx context.Context, me caller, channel store.Channel, _ *slackapi.Call) error {
		return me.data.Write(ctx, func(writer *store.Writer) error { return w.setRetention(writer, me, channel, nil) })
	}))))
	api.Handle(conversationsRulesMethod, reading(w.conversationsRules))
}

// channelsID is the channel a call of these names.
func channelsID(call *slackapi.Call) string {
	if id := arg(call, "channel_id"); id != "" {
		return id
	}
	return arg(call, "channel")
}

// onChannel is a method that does something to one channel.
func (w *web) onChannel(do func(context.Context, caller, store.Channel, *slackapi.Call) error) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.adminOf(ctx, call)
		if err != nil {
			return nil, err
		}
		channel, err := w.anyChannel(ctx, me, channelsID(call))
		if err != nil {
			return nil, err
		}
		if err := do(ctx, me, channel, call); err != nil {
			return nil, err
		}
		return slackapi.Result{}, nil
	}
}

// mostAtOnce is how many channels one call may name.
const mostAtOnce = 100

// onChannels does something to each channel a call names.
func (w *web) onChannels(do func(context.Context, caller, store.Channel) error) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.adminOf(ctx, call)
		if err != nil {
			return nil, err
		}
		ids := listed(call, "channel_ids")
		if len(ids) == 0 || len(ids) > mostAtOnce {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		not := []adminChannelFailureWire{}
		for _, id := range ids {
			channel, err := w.anyChannel(ctx, me, id)
			if err == nil {
				err = do(ctx, me, channel)
			}
			var refusal *slackapi.Error
			if errors.As(err, &refusal) {
				not = append(not, adminChannelFailureWire{ChannelID: id, Errors: []string{refusal.Code}})
			} else if err != nil {
				return nil, err
			}
		}
		return slackapi.Answer(adminChannelsBulkAnswer{BulkActionID: bulkActionID(), NotAdded: not}), nil
	}
}

func (w *web) adminArchive(ctx context.Context, me caller, channel store.Channel, archive bool) error {
	switch {
	case archive && channel.General:
		return slackapi.Refuse("cant_archive_general")
	case archive && channel.Archived:
		return slackapi.Refuse("already_archived")
	case !archive && !channel.Archived:
		return slackapi.Refuse("not_archived")
	}
	return w.archiveChannel(ctx, me, channel, archive)
}

func (w *web) adminInvite(ctx context.Context, me caller, channel store.Channel, call *slackapi.Call) error {
	people := []store.Person{}
	for _, id := range listed(call, "user_ids") {
		// As the channel's workspaces know them (members.go).
		person, why, err := w.invitee(ctx, me, channel, id)
		if err != nil {
			return err
		} else if why != "" {
			return slackapi.Refuse(why)
		}
		people = append(people, person)
	}
	if len(people) == 0 {
		return slackapi.Refuse("no_user")
	}
	_, err := w.addPeople(ctx, me, channel, people)
	return err
}

func (w *web) adminChannelsSearch(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	limit, err := number(call, "limit", 20)
	if err != nil || limit < 1 || limit > 200 {
		return nil, slackapi.Refuse("invalid_limit")
	}
	after := 0
	if cursor := arg(call, "cursor"); cursor != "" {
		if after, err = strconv.Atoi(cursor); err != nil || after < 0 {
			return nil, slackapi.Refuse("invalid_cursor")
		}
	}
	what := store.ChannelSearch{Words: arg(call, "query"), Sort: map[string]string{"": "name", "name": "name", "member_count": "members", "created": "created", "last_activity_ts": "latest",
		"external_user_count": "outside", "channel_manager_count": "managers"}[arg(call, "sort")], Down: arg(call, "sort_dir") == "desc",
		Workspaces: listed(call, "team_ids")}
	if what.Sort == "" {
		return nil, slackapi.Refuse("invalid_sort")
	}
	for _, kind := range listed(call, "search_channel_types") {
		switch kind {
		case "private":
			what.Kind = "private"
		case "public":
			what.Kind = "public"
		case "archived":
			what.Archived = 1
		case "org_wide":
			what.OrgWide = true
		case "external_shared":
			what.Shared = true
		case "exclude_archived":
			what.Archived = -1
		default:
			return nil, slackapi.Refuse("invalid_search_channel_type")
		}
	}
	if what.Workspaces, err = searchedIn(ctx, me, what.Workspaces); err != nil {
		return nil, err
	}
	channels, count, err := me.data.SearchChannels(ctx, me.user.PK, me.workspace.Org, what, after, limit)
	if err != nil {
		return nil, err
	}
	objects, err := w.adminChannels(ctx, me, channels)
	if err != nil {
		return nil, err
	}
	next := ""
	if after+len(channels) < count {
		next = strconv.Itoa(after + len(channels))
	}
	return slackapi.Answer(adminChannelsAnswer{Conversations: objects, TotalCount: count, NextCursor: next}), nil
}

// adminChannelsLookup are the channels nothing was said in since a time.
func (w *web) adminChannelsLookup(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	since, err := number(call, "last_message_activity_before", 0)
	if err != nil || since <= 0 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	most, err := number(call, "max_member_count", 0)
	if err != nil || most < 0 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	limit, err := number(call, "limit", 100)
	if err != nil || limit < 1 || limit > 1000 {
		return nil, slackapi.Refuse("invalid_limit")
	}
	after, _ := strconv.Atoi(arg(call, "cursor"))
	places, err := searchedIn(ctx, me, nil)
	if err != nil {
		return nil, err
	}
	quiet := store.ChannelSearch{Archived: -1, QuietSince: int64(since) * 1_000_000, MostMembers: most, Workspaces: places}
	channels, count, err := me.data.SearchChannels(ctx, me.user.PK, me.workspace.Org, quiet, max(0, after), limit)
	if err != nil {
		return nil, err
	}
	ids, next := []string{}, ""
	for _, channel := range channels {
		ids = append(ids, channel.ID)
	}
	if after+len(channels) < count {
		next = strconv.Itoa(after + len(channels))
	}
	return slackapi.Answer(adminChannelIDsAnswer{Channels: ids, ResponseMetadata: conversationsCursorWire{NextCursor: next}}), nil
}

func (w *web) adminChannelsCreate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	if utf8.RuneCountInString(arg(call, "description")) > maxTopic {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	// One the whole organization shares takes a name none of its
	// workspaces has.
	if flag(call, "org_wide") {
		every := w.channelPlaces(ctx, me, store.Channel{Org: me.workspace.Org, OrgWide: true})
		if taken, err := me.data.NameTakenIn(ctx, me.workspace.Org, arg(call, "name"), every, 0); err != nil {
			return nil, err
		} else if taken {
			return nil, slackapi.Refuse("name_taken")
		}
	}
	made, err := w.makeConversation(ctx, call, false) // org_wide: in each of its workspaces
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(adminChannelMadeAnswer{ChannelID: made["channel"].(conversationWire).ID}), nil
}

// adminChannelTeams says the workspaces a channel is in — a channel the whole
// organization shares answers default_org_wide_channel for its organization's
// general channel, else every workspace's ID.
func (w *web) adminChannelTeams(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.anyChannel(ctx, me, channelsID(call))
	if err != nil {
		return nil, err
	}
	if channel.Kind != "public" && channel.Kind != "private" {
		return nil, slackapi.Refuse("channel_type_not_supported")
	}
	if channel.OrgWide && channel.General {
		return nil, slackapi.Refuse("default_org_wide_channel")
	}
	return slackapi.Answer(adminChannelTeamsAnswer{TeamIDs: w.channelPlaces(ctx, me, channel)}), nil
}

// adminSetTeams puts a channel in workspaces of its organization:
// target_team_ids are where it is after, org_channel puts it in all of them,
// those made later too. A name already in a workspace it would come into keeps
// it out (name_taken), and the organization's general channel stays everyone's.
// The channel says so, and its people's lists and those of the workspaces it
// came into or left are read again.
func (w *web) adminSetTeams(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.anyChannel(ctx, me, channelsID(call))
	if err != nil {
		return nil, err
	}
	if channel.Kind != "public" && channel.Kind != "private" {
		return nil, slackapi.Refuse("channel_type_not_supported")
	}
	if channel.OrgWide && channel.General {
		return nil, slackapi.Refuse("default_org_wide_channel")
	}
	all, err := me.data.Workspaces(ctx)
	if err != nil {
		return nil, err
	}
	orgWide := flag(call, "org_channel")
	asked := map[string]bool{}
	for _, id := range listed(call, "target_team_ids") {
		asked[id] = true
	}
	if !orgWide && len(asked) == 0 {
		return nil, slackapi.Refuse("missing_argument")
	}
	// The workspaces in the organization's order; one not of it is refused.
	var targets, places []string
	for _, workspace := range all {
		if workspace.Org != channel.Org {
			continue
		}
		places = append(places, workspace.ID)
		if asked[workspace.ID] {
			targets = append(targets, workspace.ID)
			delete(asked, workspace.ID)
		}
	}
	if len(asked) > 0 {
		return nil, slackapi.Refuse("invalid_target_team")
	}
	if team := arg(call, "team_id"); team != "" && !slices.Contains(w.channelPlaces(ctx, me, channel), team) {
		return nil, slackapi.Refuse("invalid_target_team")
	}
	if !orgWide {
		places = targets
	} else {
		targets = nil
	}
	if taken, err := me.data.NameTakenIn(ctx, channel.Org, channel.Name, places, channel.PK); err != nil {
		return nil, err
	} else if taken {
		return nil, slackapi.Refuse("name_taken")
	}
	before := w.channelPlaces(ctx, me, channel)
	missing := func(from, in []string) (left []string) {
		for _, id := range from {
			if !slices.Contains(in, id) {
				left = append(left, id)
			}
		}
		return left
	}
	added, gone := missing(places, before), missing(before, places)
	if err := w.refuseSpreading(ctx, me, channel, added, orgWide); err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, workspace := range all {
		names[workspace.ID] = workspace.Name
	}
	// One deleted since is no workspace it is taken out of now.
	gone = slices.DeleteFunc(gone, func(id string) bool { return names[id] == "" })
	org, err := w.orgName(ctx, me.data, channel.Org, "en") // named as the English line names it
	if err != nil {
		return nil, err
	}
	called := func(ids []string) string {
		said := make([]string, 0, len(ids))
		for _, id := range ids {
			said = append(said, names[id])
		}
		return strings.Join(said, ", ")
	}
	// "Team, another Acme workspace", "Team, Ops, other Acme workspaces".
	of := func(ids []string) string {
		if len(ids) > 1 {
			return called(ids) + ", other " + org + " workspaces."
		}
		return called(ids) + ", another " + org + " workspace."
	}
	// Whose people find a public one now; a private one is only there to be
	// added to.
	text, finds := "", ""
	switch {
	case orgWide && !channel.OrgWide:
		text, finds = "has made #"+channel.Name+" available to all of "+org+".", org
	case len(added) > 1:
		text, finds = "has added #"+channel.Name+" to "+of(added), "those workspaces"
	case len(added) > 0:
		text, finds = "has added #"+channel.Name+" to "+of(added), "that workspace"
	case channel.OrgWide && !orgWide:
		text = "has removed #" + channel.Name + " from all other " + org + " workspaces. It is now in " + called(places) + "."
		if channel.Kind == "public" {
			text += " Only members there can now find and join this channel."
		}
	case len(gone) > 0:
		text = "has removed #" + channel.Name + " from " + of(gone)
	}
	if finds != "" && channel.Kind == "public" {
		text += " Any member of " + finds + " can now find and join this channel."
	}
	if len(added) > 0 && len(gone) > 0 {
		text += " It is no longer in " + called(gone) + "."
	}
	readers, err := me.data.Readers(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	place := func(writer *store.Writer) error {
		if err := writer.PlaceChannel(channel.PK, targets, orgWide); err != nil {
			return err
		}
		return w.audit(writer, me, "channel_moved", channelEntity(channel), map[string]any{"team_ids": places, "org_channel": orgWide})
	}
	now := channel
	if text != "" {
		if now, err = w.saySet(ctx, me, channel, place, "channel_teams", text,
			map[string]string{"team_ids": strings.Join(added, ","), "org_channel": strconv.FormatBool(orgWide && !channel.OrgWide), "org": channel.Org}); err != nil {
			return nil, err
		}
	} else {
		if err := me.data.Write(ctx, place); err != nil {
			return nil, err
		}
		if now, err = me.data.ChannelByPK(ctx, me.user.PK, channel.PK); err != nil {
			return nil, err
		}
	}
	w.tellMoved(ctx, me, now, contextTeam(me, now), readers)
	return slackapi.Result{}, nil
}

// manageable is the channel of a call its caller may set the rules of: an
// administrator those they look after, a channel manager their own.
func (w *web) manageable(ctx context.Context, call *slackapi.Call) (caller, store.Channel, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, store.Channel{}, err
	}
	channel, err := me.data.AnyChannel(ctx, me.user.PK, me.workspace.Org, channelsID(call))
	if err != nil {
		return me, channel, found(err, "channel_not_found")
	}
	may, err := administersChannel(ctx, me, channel)
	if err == nil && !may {
		managers, wrong := me.data.Managers(ctx, channel.PK)
		may, err = slices.Contains(managers, me.user.ID), wrong
	}
	if err != nil || !may {
		// One who can't see the channel isn't told it is there.
		code := "restricted_action"
		if !channel.IsMember && (channel.Kind == "private" || !placedIn(channel, me.workspace.ID)) {
			code = "channel_not_found"
		}
		return me, channel, errors.Join(err, slackapi.Refuse(code))
	}
	return me, channel, nil
}

// jsonOf is a value as JSON, to tell two apart.
func jsonOf(value any) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}

// tellRules has the screens of a channel's people ask anew what its rules let
// them do there, and who manages it.
func (w *web) tellRules(ctx context.Context, data *store.Store, channel store.Channel) {
	if accounts, err := data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, realtime.Event(slackapi.Fields(channelRulesChangedEventWire{Type: channelRulesChangedEvent, Channel: channel.ID})))
	}
}

func (w *web) setChannelPrefs(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.manageable(ctx, call)
	if err != nil {
		return nil, err
	}
	given := map[string]json.RawMessage{}
	if ok, err := structured(call, "prefs", &given); err != nil || !ok {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	before, err := me.data.RulesOfChannel(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	rules, err := channelRulesGiven(before, given)
	if err != nil {
		return nil, err
	}
	if err := w.goByRules(ctx, me, channel, before, rules); err != nil {
		return nil, err
	}
	if _, asked := given["guest_access"]; asked && rules.Guests != nil {
		return slackapi.Result{}, w.guestsGo(ctx, me, channel)
	}
	return slackapi.Result{}, nil
}

// channelRulesGiven are a channel's rules with those a request gives in place
// of theirs; the ones it is given are left as they are.
func channelRulesGiven(rules store.ChannelRules, given map[string]json.RawMessage) (store.ChannelRules, error) {
	for name, raw := range given {
		var err error
		switch name {
		case "who_can_post":
			rules.Post, err = readWho(raw)
		case "can_thread":
			rules.Thread, err = readWho(raw)
		default:
			to := rules.Of(name)
			if to == nil {
				return rules, slackapi.Refuse("invalid_arguments")
			}
			on := store.Switch{Enabled: true}
			err = json.Unmarshal(raw, &on)
			if *to = &on; on.Enabled {
				*to = nil
			}
		}
		if err != nil {
			return rules, slackapi.Refuse("invalid_arguments")
		}
	}
	return rules, nil
}

func (w *web) customRetention(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.anyChannel(ctx, me, channelsID(call))
	if err != nil {
		return nil, err
	}
	days, own, err := me.data.Retention(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	if !own {
		set, err := rulesOf(ctx, me.data, me.workspace.ID)
		return slackapi.Answer(adminChannelRetentionAnswer{DurationDays: set.KeepMessages}), err
	}
	return slackapi.Answer(adminChannelRetentionAnswer{IsPolicyEnabled: true, DurationDays: days}), nil
}

func (w *web) setCustomRetention(ctx context.Context, me caller, channel store.Channel, call *slackapi.Call) error {
	days, err := number(call, "duration_days", -1)
	if err != nil || days < 0 || days > 36_500 {
		return slackapi.Refuse("invalid_arguments")
	}
	return me.data.Write(ctx, func(writer *store.Writer) error { return w.setRetention(writer, me, channel, &days) })
}

// setRetention keeps how long a channel's messages stay, nil for as long as the
// workspace's.
func (w *web) setRetention(writer *store.Writer, me caller, channel store.Channel, days *int) error {
	if err := writer.SetRetention(channel.PK, days); err != nil {
		return err
	}
	return w.audit(writer, me, "channel_retention_changed", channelEntity(channel), map[string]any{"new_value": days})
}
