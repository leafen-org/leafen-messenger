package messenger

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// The analytics' metadata, as Slack's admin.analytics.*.metadata: who the
// workspace's members are, what its channels are, and its messages without
// their words (each one's length, reactions and files), a page at a time.

func (w *web) registerAnalyticsMetadata(api *slackapi.API) {
	api.Handle(adminAnalyticsMembersMetadataMethod, reading(w.membersMetadata))
	api.Handle(adminAnalyticsChannelsMetadataMethod, reading(w.channelsMetadata))
	api.Handle(adminAnalyticsMessagesMetadataMethod, reading(w.messagesMetadata))
}

func (w *web) membersMetadata(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	limit, after, err := activityPage(call, 500)
	if err != nil {
		return nil, err
	}
	roles, kinds := map[string]bool{}, listed(call, "member_types")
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
	// Those who left since the day named come too; by default the active.
	var since int64 = -1
	if words := arg(call, "include_deactivated_since"); words != "" {
		at, err := time.Parse(dayLayout, words)
		if err != nil || at.After(w.now()) {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		since = at.Unix()
	}
	query := strings.ToLower(strings.TrimSpace(arg(call, "query")))
	members, err := me.data.Members(ctx, me.workspace)
	if err != nil {
		return nil, err
	}
	rows := []memberMetadataWire{}
	for _, one := range members {
		gone := one.LeftAt != 0 || one.Deactivated
		if one.Kind != "person" || (len(kinds) > 0 && !roles[one.Role]) || (gone && (since < 0 || one.LeftAt < since)) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(one.RealName+" "+one.DisplayName+" "+one.Profile.Email), query) {
			continue
		}
		rows = append(rows, memberMetadataWire{UserID: one.ID, TeamID: me.workspace.ID, EnterpriseID: me.workspace.Org, DateCreated: one.JoinedAt,
			Username: one.DisplayName, RealName: one.RealName, DisplayName: one.DisplayName, UserTitle: one.Profile.Title, Email: one.Profile.Email})
	}
	sort.Slice(rows, func(a, b int) bool { return rows[a].UserID < rows[b].UserID })
	shown, next := activityAfter(rows, func(one memberMetadataWire) string { return one.UserID }, after, limit)
	return slackapi.Answer(membersMetadataAnswer{Members: shown, TotalCount: len(rows), ResponseMetadata: moreAfter(next)}), nil
}

func (w *web) channelsMetadata(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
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
	query := strings.ToLower(strings.TrimSpace(arg(call, "query")))
	all, err := me.data.WorkspaceChannels(ctx, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	// The page's are chosen first, by what is known of them all, and only
	// they are read whole.
	wanted := slices.DeleteFunc(all, func(ref store.ChannelRef) bool {
		return privacy != "all" && ref.Kind != privacy || query != "" && !strings.Contains(strings.ToLower(ref.Name), query)
	})
	page := wanted[sort.Search(len(wanted), func(at int) bool { return wanted[at].ID > after }):]
	next := ""
	if len(page) > limit {
		page, next = page[:limit], page[limit-1].ID
	}
	rows := []channelMetadataWire{}
	for _, ref := range page {
		channel, err := me.data.ChannelByPK(ctx, 0, ref.PK)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		row := channelMetadataWire{ChannelID: channel.ID, TeamID: me.workspace.ID, Name: channel.Name, Topic: channel.Topic, Purpose: channel.Purpose,
			DateCreated: channel.CreatedAt, IsPrivate: channel.Kind == "private", IsOrgShared: len(w.channelPlaces(ctx, me, channel)) > 1}
		members, guests, err := me.data.ChannelHolds(ctx, channel.PK, me.workspace.ID)
		if err != nil {
			return nil, err
		}
		row.TotalMembers, row.FullMembers, row.GuestMembers = members, members-guests, guests
		row.LastPosted = channel.Latest / 1_000_000
		rows = append(rows, row)
	}
	return slackapi.Answer(channelsMetadataAnswer{Channels: rows, TotalCount: len(wanted), Date: dayText(w.lastWholeDay()), ResponseMetadata: moreAfter(next)}), nil
}

// messagesMetadata is a channel's messages without their words, the newest
// first, between two times (all of them by default).
func (w *web) messagesMetadata(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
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
	bounds := store.Range{}
	for name, into := range map[string]*int64{"oldest_ts": &bounds.After, "latest_ts": &bounds.Before} {
		if words := arg(call, name); words != "" {
			at, ok := store.ParseTS(words)
			if !ok {
				return nil, slackapi.Refuse("invalid_arguments")
			}
			*into = at
		}
	}
	if cursor := arg(call, "cursor"); cursor != "" {
		at, ok := store.ParseTS(cursor)
		if !ok {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		bounds.Before = at
	}
	limit := 100
	if words := arg(call, "limit"); words != "" {
		if limit, err = strconv.Atoi(words); err != nil || limit < 1 || limit > 1000 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
	}
	page, more, err := me.data.History(ctx, channel.PK, bounds, limit)
	if err != nil {
		return nil, err
	}
	writers := []int64{}
	for _, one := range page {
		writers = append(writers, one.User)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, writers)
	if err != nil {
		return nil, err
	}
	messages := []messageMetadataWire{}
	for _, one := range page {
		if one.Deleted {
			continue
		}
		row := messageMetadataWire{Type: "message", TS: store.TS(one.TS), UserID: people[one.User].ID, CharacterCount: utf8.RuneCountInString(one.Text),
			DisplayAsBot: one.Bot != "", Subtype: one.Subtype, ClientMsgID: one.ClientMsgID}
		if one.ThreadTS != 0 {
			row.ThreadTS = store.TS(one.ThreadTS)
		}
		reactions := []messageReactionCountWire{}
		for _, reaction := range one.Reactions {
			reactions = append(reactions, messageReactionCountWire{Name: reaction.Name, Count: len(reaction.Users)})
		}
		files := []messageFileMetadataWire{}
		for _, file := range one.Files {
			files = append(files, messageFileMetadataWire{ID: file.ID, Created: file.CreatedAt, Timestamp: file.CreatedAt, Mimetype: file.Mimetype,
				Filetype: file.Filetype, PrettyType: strings.ToUpper(file.Filetype)})
		}
		row.Reactions, row.Files = reactions, files
		messages = append(messages, row)
	}
	next := ""
	if more && len(page) > 0 {
		next = store.TS(page[len(page)-1].TS)
	}
	return slackapi.Answer(messagesMetadataAnswer{Messages: messages, ResponseMetadata: moreAfter(next)}), nil
}
