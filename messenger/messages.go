package messenger

// Messages: reading a conversation's view a page at a time
// (conversations.history) — each message as message_object.go shows it —,
// posting (chat.postMessage)
// and putting what is posted on the live line, and the reader's place in each
// conversation (conversations.mark, client.counts) — split from
// conversations.go, which keeps the conversations themselves.

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/richtext"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// usersOf are the people a page of messages names: their senders, their
// editors, their threads' writers, their repliers and those who reacted.
func usersOf(page []store.Stored) []int64 {
	var pks []int64
	for _, message := range page {
		pks = append(pks, message.User)
		if message.EditedBy != 0 {
			pks = append(pks, message.EditedBy)
		}
		if message.ParentUser != 0 {
			pks = append(pks, message.ParentUser)
		}
		pks = append(pks, message.ReplyUsers...)
		for _, reaction := range message.Reactions {
			pks = append(pks, reaction.Users...)
		}
	}
	return pks
}

func (w *web) conversationsHistory(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if !readable(me, channel) {
		return nil, slackapi.Refuse("not_in_channel")
	}
	limit := 100
	if text := arg(call, "limit"); text != "" {
		if n, err := strconv.Atoi(text); err == nil && n > 0 {
			limit = min(n, 999)
		}
	}
	bounds, err := historyRange(call)
	if err != nil {
		return nil, err
	}
	page, more, err := me.data.History(ctx, channel.PK, bounds, limit)
	if err != nil {
		return nil, err
	}
	next := ""
	if more && len(page) > 0 {
		next = store.TS(page[len(page)-1].TS)
		if bounds.FromOldest {
			next = forwardCursor + store.TS(page[0].TS)
		}
	}
	if flag(call, "brief") {
		messages, err := w.messageObjects(ctx, me, channel, page, true)
		if err != nil {
			return nil, err
		}
		answer := slackapi.Result{"messages": messages, "has_more": more, "response_metadata": conversationsCursorWire{NextCursor: next}}
		// Read from a time, what was said since in a thread begun before it is in
		// none of them: those threads come beside the first page.
		if bounds.After > 0 && arg(call, "cursor") == "" {
			err = w.threadsRepliedTo(ctx, me, channel, bounds, answer)
		}
		return answer, err
	}
	read, err := w.messagesRead(ctx, me, channel, page)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(conversationsHistoryAnswer{Messages: read.records, HasMore: more, PinCount: read.pins, ResponseMetadata: nextPage(next)}), nil
}

// messageRecords are a conversation's messages as the Web API answers them to
// their caller: with their files, what the caller did with them, and the
// organization of a writer of another server's.
func (w *web) messageRecords(ctx context.Context, me caller, channel store.Channel, page []store.Stored) ([]messageWire, error) {
	read, err := w.messagesRead(ctx, me, channel, page)
	return read.records, err
}

// messageObjects are messageRecords as the fields of JSON objects — or, for
// an agent (brief), as it reads them.
func (w *web) messageObjects(ctx context.Context, me caller, channel store.Channel, page []store.Stored, brief bool) ([]map[string]any, error) {
	read, err := w.messagesRead(ctx, me, channel, page)
	if err != nil {
		return nil, err
	}
	messages := make([]map[string]any, 0, len(read.records))
	for _, record := range read.records {
		messages = append(messages, slackapi.Fields(record))
	}
	if brief {
		// Each with where it is, so what is said of it can point there.
		links := map[string]string{}
		for _, message := range page {
			links[store.TS(message.TS)] = messagePermalink(channel.ID, message)
		}
		for _, message := range messages {
			message["permalink"] = links[message["ts"].(string)]
			withCards(ctx, me, message, true)
		}
		messages = briefedAll(messages, read.people)
	}
	return messages, nil
}

// mostThreadsTold is how many threads answered since a time are said beside what
// was written since, and mostOfThread how much of each one's first message.
const (
	mostThreadsTold = 50
	mostOfThread    = 300
)

// threadsRepliedTo puts beside what an agent reads of a conversation from a time
// on the threads that began before it and were answered since: each one's first
// message, how many replies came since and the last one's time, for it to read.
func (w *web) threadsRepliedTo(ctx context.Context, me caller, channel store.Channel, bounds store.Range, answer slackapi.Result) error {
	threads, more, err := me.data.ThreadsRepliedTo(ctx, channel.PK, bounds, mostThreadsTold)
	if err != nil || len(threads) == 0 {
		return err
	}
	times := []int64{}
	since := map[string]store.ThreadRepliedTo{}
	for _, one := range threads {
		times = append(times, one.Thread)
		since[store.TS(one.Thread)] = one
	}
	first, err := me.data.MessagesAt(ctx, channel.PK, times)
	if err != nil {
		return err
	}
	slices.SortFunc(first, func(a, b store.Stored) int {
		return cmp.Compare(since[store.TS(b.TS)].Latest, since[store.TS(a.TS)].Latest)
	})
	said, err := w.messageObjects(ctx, me, channel, first, true)
	if err != nil {
		return err
	}
	for _, one := range said {
		thread := since[one["ts"].(string)]
		one["new_replies"], one["latest_reply"] = thread.Replies, store.TS(thread.Latest)
		// One without words is told by what it holds: its cards' words, or its files.
		beside := []string{"thread_ts", "reactions"}
		if words, ok := one["text"].(string); ok {
			one["text"], beside = shortened(words, mostOfThread), append(beside, "cards", "files")
		} else if words, ok := one["cards"].(string); ok {
			one["cards"], beside = shortened(words, mostOfThread), append(beside, "files")
		}
		for _, name := range beside {
			delete(one, name)
		}
	}
	answer["threads_with_new_replies"] = said
	if more {
		answer["more_threads_with_new_replies"] = true
	}
	return nil
}

// pageRead is a page of a conversation's messages as one person reads
// them, the people they name, and how many of the conversation's messages
// are pinned.
type pageRead struct {
	records []messageWire
	people  map[int64]store.Person
	pins    int
}

func (w *web) messagesRead(ctx context.Context, me caller, channel store.Channel, page []store.Stored) (pageRead, error) {
	people, err := me.data.PeopleByPK(ctx, me.workspace, usersOf(page))
	if err != nil {
		return pageRead{}, err
	}
	marked, err := w.marksOf(ctx, me, channel)
	if err != nil {
		return pageRead{}, err
	}
	records := make([]messageWire, 0, len(page))
	for _, message := range page {
		if message.Deleted && message.ReplyCount == 0 {
			continue
		}
		record := messageRecord(message, people, me.workspace.ID)
		marked.mark(&record, message.TS)
		w.filesOn(ctx, message, &record, people)
		records = append(records, record)
	}
	if err := w.threadsMarked(ctx, me, channel, records); err != nil {
		return pageRead{}, err
	}
	if err := w.rootsOn(ctx, me, channel, records); err != nil {
		return pageRead{}, err
	}
	err = writersTeams(ctx, me.data, people, records)
	for at := range records {
		records[at].goesOut(me.app != "")
	}
	return pageRead{records: records, people: people, pins: marked.pinned()}, err
}

// nextPage is where an answer says its next page starts, nil after the last.
func nextPage(cursor string) *conversationsCursorWire {
	if cursor == "" {
		return nil
	}
	return &conversationsCursorWire{NextCursor: cursor}
}

// forwardCursor begins a next_cursor that reads on toward the newest, after
// a page read from the oldest; one without it reads back from its time.
const forwardCursor = "a"

// historyRange is the part of a conversation conversations.history reads:
// latest and oldest bound it (each taking a message at it only with inclusive),
// a page read from oldest alone starts there and reads on, and a cursor carries
// the way the last page read.
func historyRange(call *slackapi.Call) (store.Range, error) {
	bounds, err := timeBounds(call)
	if err != nil {
		return bounds, err
	}
	bounds.FromOldest = bounds.After > 0 && bounds.Before == 0
	if cursor := arg(call, "cursor"); cursor != "" {
		text, forward := strings.CutPrefix(cursor, forwardCursor)
		ts, ok := store.ParseTS(text)
		if !ok {
			return bounds, slackapi.Refuse("invalid_cursor")
		}
		if forward {
			bounds.After, bounds.AfterIn, bounds.FromOldest = ts, false, true
		} else {
			bounds.Before, bounds.BeforeIn, bounds.FromOldest = ts, false, false
		}
	}
	return bounds, nil
}

// timeBounds are a call's latest and oldest, as the Web API's history and
// replies take them: each bounds what is read, taking a message at it only with
// inclusive.
func timeBounds(call *slackapi.Call) (store.Range, error) {
	bounds := store.Range{}
	inclusive := flag(call, "inclusive")
	for _, bound := range []struct {
		name, refusal string
		at            *int64
		in            *bool
	}{
		{"latest", "invalid_ts_latest", &bounds.Before, &bounds.BeforeIn},
		{"oldest", "invalid_ts_oldest", &bounds.After, &bounds.AfterIn},
	} {
		text := arg(call, bound.name)
		// Zero bounds nothing, however it is written ("0", "0.000000" — a
		// conversation's last_read before anything is read).
		if strings.Trim(text, "0.") == "" {
			continue
		}
		if !strings.Contains(text, ".") {
			text += ".000000"
		}
		ts, ok := store.ParseTS(text)
		if !ok {
			return bounds, slackapi.Refuse(bound.refusal)
		}
		*bound.at, *bound.in = ts, inclusive
	}
	return bounds, nil
}

// maxText is the most a message's text may hold.
const maxText = 40000

func (w *web) chatPostMessage(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.placeToPost(ctx, me, call)
	if err != nil {
		return nil, err
	}
	return w.postAs(ctx, me, channel, call)
}

// placeToPost is the conversation a call posts in: one its caller is in, by
// its ID or a channel's name with its #; an app's bot may post in a public one it isn't in when granted that, and to a
// person by their ID.
func (w *web) placeToPost(ctx context.Context, me caller, call *slackapi.Call) (store.Channel, error) {
	channel, err := w.conversation(ctx, me, call)
	if named := arg(call, "channel"); err != nil && (me.app != "" || strings.HasPrefix(named, "#")) {
		channel, err = w.placeNamed(ctx, me, named, err)
	}
	if err != nil {
		return channel, err
	}
	if channel.Archived {
		return channel, slackapi.Refuse("is_archived")
	}
	if !channel.IsMember && (channel.Kind != "public" || call.Token == nil || !call.Token.Scopes["chat:write.public"]) {
		return channel, slackapi.Refuse("not_in_channel")
	}
	return channel, nil
}

// placeNamed is where an app means when it names a channel by its name
// (#general) or a person by their ID.
func (w *web) placeNamed(ctx context.Context, me caller, named string, not error) (store.Channel, error) {
	if strings.HasPrefix(named, "U") || strings.HasPrefix(named, "W") {
		person, err := me.person(ctx, named)
		if err != nil || person.Role == "" || person.Deactivated {
			return store.Channel{}, not
		}
		return w.directBetween(ctx, me, person.PK)
	}
	pk, err := me.data.ChannelNamed(ctx, me.workspace.Org, strings.ToLower(strings.TrimPrefix(named, "#")), append([]string{me.workspace.ID}, me.placeIDs()...)...)
	if err != nil || pk == 0 {
		return store.Channel{}, not
	}
	channel, err := me.data.ChannelByPK(ctx, me.user.PK, pk)
	if err != nil || channel.Kind != "public" && !channel.IsMember {
		return store.Channel{}, not
	}
	return channel, nil
}

// postAs posts a call's message in a conversation as its caller: a person,
// an app's bot or an app acting for someone.
func (w *web) postAs(ctx context.Context, me caller, channel store.Channel, call *slackapi.Call) (slackapi.Result, error) {
	text, blocks, attachments, err := saidArg(call)
	// What it forwards may be all it says (takeAlong).
	if refusal := (*slackapi.Error)(nil); asRefusal(err, &refusal) && refusal.Code == "no_text" && call.Args["forwards"] != nil {
		err = nil
	}
	if err != nil {
		return nil, err
	}
	said := saying{text: text, blocks: blocks, attachments: attachments, client: arg(call, "client_msg_id"), broadcast: flag(call, "reply_broadcast"),
		plain: keepsLinks(call)}
	if thread := arg(call, "thread_ts"); thread != "" {
		var ok bool
		if said.thread, ok = store.ParseTS(thread); !ok {
			return nil, slackapi.Refuse("invalid_thread_ts")
		}
	}
	// A person's own screen that lost the answer sends it again: it is
	// answered with the message that stands, and nobody hears of it twice.
	said.once = said.client != "" && me.app == "" && call.Person.App.ID == ""
	if said.once {
		if answer, err := w.saidAlready(ctx, me, channel, said.client, flag(call, "sent_already")); answer != nil || err != nil {
			return answer, err
		}
	}
	if said.metadata, err = saidByApp(ctx, me, call); err != nil {
		return nil, err
	}
	taken, err := w.takeAlong(ctx, me, channel, call, &said)
	if err != nil {
		return nil, err
	}
	if call.Method == chatMeMessageMethod {
		said.subtype = "me_message"
	} else if call.Method == webhookPosts {
		said.subtype = "bot_message"
	}
	var dropped string
	said.written = func() {
		if dropped != "" {
			w.live.Send([]string{me.account.UserID}, draftDeleted(dropped))
		}
		if me.bot != "" {
			w.statusOver(ctx, me, channel, said.thread)
		}
	}
	posted, object, err := w.say(ctx, me, channel, said, func(writer *store.Writer, ts int64) error {
		if err := w.shareAlong(writer, me, channel, ts, taken); err != nil || me.app != "" {
			return err
		}
		var err error
		if dropped, err = dropSentDraft(writer, call, said, me.user.PK, channel.PK, w.now()); err != nil {
			return err
		}
		return writer.ReadOwn(channel.PK, me.user.PK, ownThread(said.thread, said.broadcast), ts)
	})
	// The first was still being kept as this one came.
	if errors.Is(err, store.ErrSentAlready) {
		return w.saidAlready(ctx, me, channel, said.client, false)
	}
	if err != nil {
		return nil, err
	}
	w.tellAlong(ctx, me, channel, taken)
	w.followSaid(ctx, me, channel, posted, said.plain)
	// /me is answered where and when alone.
	if call.Method == chatMeMessageMethod {
		return slackapi.Answer(chatMeMessageAnswer{Channel: channel.ID, TS: store.TS(posted.TS)}), nil
	}
	return slackapi.Answer(chatPostMessageAnswer{Channel: channel.ID, TS: store.TS(posted.TS), Message: object}), nil
}

// saidByApp is what a message an app posts says besides its words, as its
// metadata: another name and picture than its bot's, where it was granted
// that, and what it tells other apps (metadata).
func saidByApp(ctx context.Context, me caller, call *slackapi.Call) (string, error) {
	kept := map[string]string{}
	// What an app writes for a person is theirs, and says which app wrote it.
	via, id := viaOf(ctx, me, call)
	if via != "" {
		kept["via"] = via
	}
	if id != "" {
		kept["via_app"] = id
	}
	if me.app == "" {
		if via == "" {
			return "", nil
		}
		raw, err := json.Marshal(kept)
		return string(raw), err
	}
	if call.Token != nil && call.Token.Scopes["chat:write.customize"] || call.Token == nil {
		for _, name := range []string{"username", "icon_emoji", "icon_url"} {
			if word := arg(call, name); word != "" && len(word) <= 2000 && (name != "icon_url" || richtext.Opens(word)) {
				kept[name] = word
			}
		}
	}
	// What is posted to an incoming webhook's address is told by its app's name, not its bot's.
	if call.Method == webhookPosts {
		app, err := me.data.AppByID(ctx, me.app)
		if err != nil {
			return "", err
		}
		kept["username"] = app.Name
	}
	if event, given, err := metadataArg(call); err != nil {
		return "", err
	} else if given && event == "" {
		return "", slackapi.Refuse("invalid_metadata_format")
	} else if given {
		kept["event"] = event
	}
	if me.function != "" {
		kept["function"] = me.function
	}
	if len(kept) == 0 {
		return "", nil
	}
	raw, err := json.Marshal(kept)
	return string(raw), err
}

func (w *web) clientCounts(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	waits, calls, err := me.data.UnreadThreads(ctx, me.user.PK)
	if err != nil {
		return nil, err
	}
	works, err := me.data.HasThreadSession(ctx, me.user.PK, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	threads := clientThreadsWire{HasUnreads: waits, MentionCount: calls, HasAgentSessions: works}
	if arg(call, "only") == "threads" {
		return slackapi.Answer(clientCountsAnswer{Threads: threads}), nil
	}
	unreads, err := me.data.Unreads(ctx, me.user.PK)
	if err != nil {
		return nil, err
	}
	mentioned, err := me.data.Mentions(ctx, me.user.PK, me.user.ID)
	if err != nil {
		return nil, err
	}
	answer := clientCountsAnswer{Channels: []clientUnreadWire{}, Ims: []clientUnreadWire{}, Mpims: []clientUnreadWire{}, Threads: threads}
	// One they were put in and haven't looked at calls on them, with nothing in it unread.
	invites, err := me.data.UnreadInvites(ctx, me.user.PK)
	if err != nil {
		return nil, err
	}
	for _, invite := range invites {
		mentioned[invite.ID] = max(1, mentioned[invite.ID])
		if !slices.ContainsFunc(unreads, func(one store.Unread) bool { return one.Conversation == invite.Conversation }) {
			unreads = append(unreads, invite)
		}
	}
	for _, unread := range unreads {
		list := &answer.Channels
		switch unread.Kind {
		case "im":
			list = &answer.Ims
		case "mpim":
			list = &answer.Mpims
		}
		*list = append(*list, clientUnreadWire{
			ID: unread.ID, LastRead: store.TS(unread.LastRead), Latest: store.TS(unread.Latest),
			HasUnreads: unread.Count > 0 || mentioned[unread.ID] > 0, UnreadCount: unread.Count, MentionCount: mentioned[unread.ID],
		})
	}
	return slackapi.Answer(answer), nil
}
