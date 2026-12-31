package messenger

import (
	"context"
	"slices"
	"sort"
	"strconv"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// One day's activity of a workspace's members and channels, as Slack's
// admin.analytics.members.activity and admin.analytics.channels.activity
// hand out what its analytics dashboard shows: each member's or channel's
// counts of that UTC day — the newest whole one unless a date is asked —,
// in the order of their IDs, a page at a time, with the days there are data
// for. They read the same days the analytics pages do (analytics.go).

func (w *web) registerAnalyticsActivity(api *slackapi.API) {
	api.Handle(adminAnalyticsMembersActivityMethod, reading(w.membersActivity))
	api.Handle(adminAnalyticsChannelsActivityMethod, reading(w.channelsActivity))
	api.Handle(adminAnalyticsMessagesActivityMethod, reading(w.messagesActivity))
}

// activityDay is the day a call asks about, and the days there are data
// for: from the first day anything was used up to yesterday.
func (w *web) activityDay(ctx context.Context, me caller, call *slackapi.Call) (day int64, dates activityDatesWire, err error) {
	last := w.lastWholeDay()
	first, err := me.data.FirstUseDay(ctx)
	if err != nil {
		return 0, dates, err
	}
	if first == 0 || first > last {
		first = last
	}
	dates = activityDatesWire{StartDate: dayText(first), EndDate: dayText(last)}
	day = last
	if words := arg(call, "date"); words != "" {
		at, err := time.Parse(dayLayout, words)
		if err != nil {
			return 0, dates, slackapi.Refuse("invalid_arguments")
		}
		day = store.Day(at)
	}
	if day > last {
		return 0, dates, slackapi.Refuse("data_not_available_for_date")
	}
	if day < first {
		return 0, dates, slackapi.Refuse("date_before_created_date")
	}
	return day, dates, nil
}

// activityPage is a page's size and where it starts (the ID after which).
func activityPage(call *slackapi.Call, most int) (int, string, error) {
	limit := 100
	if words := arg(call, "limit"); words != "" {
		n, err := strconv.Atoi(words)
		if err != nil || n < 1 || n > most {
			return 0, "", slackapi.Refuse("invalid_arguments")
		}
		limit = n
	}
	return limit, arg(call, "cursor"), nil
}

// memberTypes are the kinds of member the filter names, by the roles of each.
var memberTypes = map[string][]string{
	"regular_members": {"member"}, "single_channel_guests": {"single_channel_guest"}, "multi_channel_guests": {"multi_channel_guest"},
	"workspace_owners": {"owner", "primary_owner"}, "workspace_admins": {"admin"}, "org_owners": {"primary_owner"}, "org_admins": {},
	"frontline_members": {}, "invited": {},
}

func (w *web) membersActivity(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	day, dates, err := w.activityDay(ctx, me, call)
	if err != nil {
		return nil, err
	}
	limit, after, err := activityPage(call, 500)
	if err != nil {
		return nil, err
	}
	roles := map[string]bool{}
	kinds := listed(call, "member_types")
	if len(kinds) > 9 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	for _, kind := range kinds {
		one, ok := memberTypes[kind]
		if !ok {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		for _, role := range one {
			roles[role] = true
		}
	}
	only := listed(call, "user_ids")
	if len(only) > 500 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	people, err := workspacePeople(ctx, me)
	if err != nil {
		return nil, err
	}
	used, err := w.membersUse(ctx, me, useScope{me.workspace.ID}, day, day)
	if err != nil {
		return nil, err
	}
	members := []memberActivityWire{}
	for pk, one := range people {
		if (len(kinds) > 0 && !roles[one.Role]) || (len(only) > 0 && !slices.Contains(only, one.ID)) {
			continue
		}
		// One who came after the day, or had left before it, wasn't there.
		if store.Day(time.Unix(one.JoinedAt, 0)) > day || (one.LeftAt != 0 && store.Day(time.Unix(one.LeftAt, 0)) < day) {
			continue
		}
		use := used[pk]
		active := 0
		if use.Days > 0 {
			active = 1
		}
		members = append(members, memberActivityWire{UserID: one.ID, TeamID: me.workspace.ID, EnterpriseID: me.workspace.Org,
			DateCreated: one.JoinedAt, AccountType: roleWords[one.Role], IsAdmin: isAdmin(one.Role), IsOwner: one.Role == "owner" || one.Role == "primary_owner",
			IsPrimaryOwner: one.Role == "primary_owner", IsRestricted: one.Role == "multi_channel_guest", IsUltraRestricted: one.Role == "single_channel_guest",
			DateLastActive: use.Clients.LastActive, ActiveDayCount: active, MessageCount: use.Posted, ReactionCount: use.Reacted, FilesAddedCount: use.Files})
	}
	sort.Slice(members, func(a, b int) bool { return members[a].UserID < members[b].UserID })
	shown, next := activityAfter(members, func(one memberActivityWire) string { return one.UserID }, after, limit)
	return slackapi.Answer(membersActivityAnswer{Date: dayText(day), AvailableDateRange: dates, Members: shown, TotalCount: len(members), ResponseMetadata: moreAfter(next)}), nil
}

func (w *web) channelsActivity(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	day, dates, err := w.activityDay(ctx, me, call)
	if err != nil {
		return nil, err
	}
	limit, after, err := activityPage(call, 500)
	if err != nil {
		return nil, err
	}
	privacy := arg(call, "privacy")
	if privacy == "" {
		privacy = "public"
	}
	if privacy != "public" && privacy != "private" && privacy != "all" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	only := listed(call, "channel_ids")
	if len(only) > 500 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	all, err := me.data.WorkspaceChannels(ctx, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	used, err := me.data.ChannelsUse(ctx, day, day)
	if err != nil {
		return nil, err
	}
	asked := []int64{}
	for _, channel := range all {
		asked = append(asked, channel.PK)
	}
	written, err := me.data.MessagesWritten(ctx, asked, store.DayTime(day).UnixMicro(), store.DayTime(day+1).UnixMicro())
	if err != nil {
		return nil, err
	}
	channels := []channelActivityWire{}
	for _, channel := range all {
		if (privacy != "all" && channel.Kind != privacy) || (len(only) > 0 && !slices.Contains(only, channel.ID)) {
			continue
		}
		use := used[channel.PK]
		channels = append(channels, channelActivityWire{ChannelID: channel.ID, TeamID: me.workspace.ID, MessageCount: max(written[channel.PK], use.Posted),
			MemberMessageCount: use.Posted, MembersWhoPosted: use.Posters, ReactionCount: use.Reactions,
			MembersWhoReacted: use.Reactors, MembersWhoViewed: use.Viewers})
	}
	// A channel named that is none of the workspace's channels is refused,
	// as the Web API refuses an ID that isn't one.
	for _, id := range only {
		if !slices.ContainsFunc(all, func(channel store.ChannelRef) bool { return channel.ID == id }) {
			return nil, slackapi.Refuse("invalid_arguments")
		}
	}
	shown, next := activityAfter(channels, func(one channelActivityWire) string { return one.ChannelID }, after, limit)
	return slackapi.Answer(channelsActivityAnswer{Date: dayText(day), AvailableDateRange: dates, Channels: shown, TotalCount: len(channels), ResponseMetadata: moreAfter(next)}), nil
}

// activityAfter is a page of rows in their IDs' order: those after the
// cursor's ID, as many as the limit, and the cursor of the page after it
// ("" for none).
func activityAfter[Row any](rows []Row, id func(Row) string, after string, limit int) ([]Row, string) {
	start := 0
	if after != "" {
		start = sort.Search(len(rows), func(at int) bool { return id(rows[at]) > after })
	}
	end := min(start+limit, len(rows))
	next := ""
	if end < len(rows) {
		next = id(rows[end-1])
	}
	return rows[start:end], next
}

// moreAfter says where the next page begins, "" for the last one, which says
// nothing of it.
func moreAfter(next string) *conversationsCursorWire {
	if next == "" {
		return nil
	}
	return &conversationsCursorWire{NextCursor: next}
}

// messagesActivity is what became of a channel's messages written between
// two times (the last seven days unless asked), as Slack's
// admin.analytics.messages.activity: for each, the newest first, how many
// people reacted, shared it and read up to it, the readers by the kind of
// device they last came from; the clicks aren't counted here, nor
// departments.
func (w *web) messagesActivity(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.anyChannel(ctx, me, arg(call, "channel"))
	if err != nil {
		return nil, err
	}
	if !slices.Contains(w.channelPlaces(ctx, me, channel), me.workspace.ID) {
		return nil, slackapi.Refuse("channel_not_found")
	}
	now := w.now()
	from, to := now.Add(-7*24*time.Hour).UnixMicro(), now.UnixMicro()
	for name, into := range map[string]*int64{"oldest_ts": &from, "latest_ts": &to} {
		if words := arg(call, name); words != "" {
			at, ok := store.ParseTS(words)
			if !ok {
				return nil, slackapi.Refuse("invalid_arguments")
			}
			*into = at
		}
	}
	limit := 50
	if words := arg(call, "limit"); words != "" {
		if limit, err = strconv.Atoi(words); err != nil || limit < 1 || limit > 100 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
	}
	var before int64
	if cursor := arg(call, "cursor"); cursor != "" {
		at, ok := store.ParseTS(cursor)
		if !ok {
			return nil, slackapi.Refuse("invalid_cursor")
		}
		before = at
	}
	found, err := me.data.MessagesActivity(ctx, channel.PK, from, to, before, limit+1)
	if err != nil {
		return nil, err
	}
	next := ""
	if len(found) > limit {
		found, next = found[:limit], store.TS(found[limit-1].TS)
	}
	activities := []messageActivityWire{}
	for _, one := range found {
		activities = append(activities, messageActivityWire{ChannelID: channel.ID, Timestamp: store.TS(one.TS), Reactions: one.Reactors, Shares: one.Sharers, Views: one.Views,
			ViewsClient: messageViewsWire{Desktop: one.Desktop, Mobile: one.Mobile, Web: one.Views - one.Desktop - one.Mobile}, ByDepartment: []string{},
			ByOrg: []messageOrgStatsWire{{TeamID: me.workspace.ID, Views: one.Views, Reactions: one.Reactors, Shares: one.Sharers}}})
	}
	return slackapi.Answer(messagesActivityAnswer{MessageActivities: activities, ResponseMetadata: moreAfter(next)}), nil
}
