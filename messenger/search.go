package messenger

import (
	"context"
	"encoding/json"
	"maps"
	"strconv"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Search, as the Web API answers it: search.messages, search.files and
// search.all read what the person typed with its modifiers — words, "a phrase",
// -a word left out, in:#channel, in:@person (a direct message) or a section of
// the person's own sidebar (in:<!section^ID>), from:@person
// or from:me, to:@person or to:me (said to them in a direct message),
// with:@person (naming them, in their direct messages or in threads they
// replied in), before:, after:, on: and during: a day (YYYY-MM-DD, today,
// yesterday), a month (YYYY-MM, or by its name, the last one of it) or a year,
// has:link, has:reaction, has:pin, has:file, has::emoji: and hasmy::emoji:,
// is:thread, is:dm, is:saved, is:todo, in:activity, type: a kind of file
// (search_kept.go), each of them left out with a "-" before it (-from:me) — and
// answer a page (count, page) by relevance (sort=score, the shared search
// engine's ranking) or time (sort=timestamp, sort_dir asc or desc), with how
// many in all.

func (w *web) registerSearch(api *slackapi.API) {
	api.Handle(searchMessagesMethod, reading(w.searchMessages))
	api.Handle(searchFilesMethod, reading(w.searchFiles))
	api.Handle(searchAllMethod, reading(w.searchAll))
}

// paging reads a search's count (default 20, at most 100) and page (from 1).
func paging(call *slackapi.Call) (int, int, error) {
	count, page := 20, 1
	if text := arg(call, "count"); text != "" {
		var err error
		if count, err = strconv.Atoi(text); err != nil || count < 1 {
			return 0, 0, slackapi.Refuse("invalid_arguments")
		}
		count = min(count, 100)
	}
	if text := arg(call, "page"); text != "" {
		var err error
		if page, err = strconv.Atoi(text); err != nil || page < 1 || page > mostPages {
			return 0, 0, slackapi.Refuse("invalid_arguments")
		}
	}
	return count, page, nil
}

// mostPages is how many pages of a search may be read.
const mostPages = 100

// messageMatches finds a search's messages and writes them as Slack's
// search.messages does, each with its pin and the reader's save as
// conversations.history has it, for what the reader may do with it there.
func (w *web) messageMatches(ctx context.Context, me caller, call *slackapi.Call, read typed) (searchGroupWire, error) {
	count, page, err := paging(call)
	if err != nil {
		return searchGroupWire{}, err
	}
	if read.none {
		return searchGroup(nil, count, page, 0, false), nil
	}
	query := read.query
	query.Limit, query.Offset = count, (page-1)*count
	query.Order = store.SearchRelevant
	// A short list under the search box shows no total and asks for none.
	query.Count = arg(call, "total") != "false"
	if arg(call, "sort") == "timestamp" {
		query.Order = store.SearchRecent
		query.Oldest = arg(call, "sort_dir") == "asc"
	}
	found, err := me.data.SearchPage(ctx, me.user.PK, query)
	if err != nil {
		return searchGroupWire{}, err
	}
	if err := me.data.Gather(ctx, found.Messages); err != nil {
		return searchGroupWire{}, err
	}
	users := usersOf(found.Messages)
	people, err := me.data.PeopleByPK(ctx, me.workspace, users)
	if err != nil {
		return searchGroupWire{}, err
	}
	brief := flag(call, "brief")
	channels, marked := map[int64]store.Channel{}, map[int64]marks{}
	matches := make([]map[string]any, 0, len(found.Messages))
	for _, message := range found.Messages {
		channel, ok := channels[message.Conversation]
		if !ok {
			if channel, err = me.data.ChannelByPK(ctx, me.user.PK, message.Conversation); err != nil {
				continue
			}
			channels[message.Conversation] = channel
			if !brief {
				if marked[channel.PK], err = w.marksOf(ctx, me, channel); err != nil {
					return searchGroupWire{}, err
				}
			}
		}
		record := messageRecord(message, people, me.workspace.ID)
		marked[channel.PK].mark(&record, message.TS)
		w.filesOn(ctx, message, &record, people)
		object := slackapi.Fields(record)
		if person, ok := people[message.User]; ok && record.Username != nil && *record.Username != "" {
			// The name an app wrote it under stays its writer's.
			object["username"] = *record.Username
		} else if ok {
			object["username"] = person.Name()
		} else if id, name := writtenBy(message, person); id == slackbotID {
			object["username"] = name
		}
		maps.Copy(object, slackapi.Fields(searchMessageMatchWire{Channel: matchChannel(channel), IID: matchID(channel.ID, message.TS),
			InOwnWords: found.Kept[message.ID] && query.Lines != (store.LineWords{}), Score: matchScore(query.Offset + len(matches)), Permalink: messagePermalink(channel.ID, message)}))
		if brief {
			withCards(ctx, me, object, mayAssist(call, "search:read.files") == nil)
			object = briefed(object, nil)
		}
		matches = append(matches, object)
	}
	return searchGroup(matches, count, page, found.Total, found.More), nil
}

// fileMatches finds the files a person may see by the same words and
// modifiers: whose names, titles (or a canvas's words) hold them, where they
// were shared, who shared them and when. What a file has no word on — in a
// thread, with a reaction or a pin, with someone — finds none of them.
func (w *web) fileMatches(ctx context.Context, me caller, call *slackapi.Call, read typed) (searchGroupWire, error) {
	count, page, err := paging(call)
	if err != nil {
		return searchGroupWire{}, err
	}
	query, some := fileQuery(me, read)
	if !some {
		return searchGroup(nil, count, page, 0, false), nil
	}
	query.Limit, query.Offset, query.Oldest = count, (page-1)*count, arg(call, "sort_dir") == "asc"
	found, err := me.data.Files(ctx, query)
	if err != nil {
		return searchGroupWire{}, err
	}
	files := found.Files
	users := []int64{}
	for _, file := range files {
		users = append(users, file.User)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, users)
	if err != nil {
		return searchGroupWire{}, err
	}
	// Each whole, as files.info has it.
	matches := make([]map[string]any, 0, len(files))
	for _, file := range files {
		object, err := w.wholeFile(ctx, me, file, people)
		if err != nil {
			return searchGroupWire{}, err
		}
		matches = append(matches, slackapi.Fields(object))
	}
	return searchGroup(matches, count, page, found.Total, found.More), nil
}

// fileQuery is what a search asks of files; some is false where what it
// types can find none.
func fileQuery(me caller, read typed) (query store.FileQuery, some bool) {
	asked := read.query
	nothing := len(asked.Words) == 0 && len(asked.Phrases) == 0 && len(asked.Clauses) == 0 && len(asked.In) == 0 && len(asked.From) == 0 && asked.After == 0 && asked.Before == 0 &&
		asked.Has&store.MarkFile == 0
	nothing = nothing && len(asked.Kinds) == 0
	if read.none || nothing || asked.Threads || asked.With != 0 || len(asked.To) > 0 || asked.Has&^store.MarkFile != 0 || asked.OfMessages() {
		return query, false
	}
	query = ofFiles(asked)
	query.Viewer, query.Org = me.user.PK, me.workspace.Org
	query.Words, query.Phrases, query.Clauses = asked.Words, asked.Phrases, asked.Clauses
	query.Without, query.WithoutPhrases = asked.Without, asked.WithoutPhrases
	query.Kept = store.Kept{NoBots: asked.NoBots, Joined: asked.Joined, Live: asked.Live, Places: asked.Places}
	for _, one := range asked.Except {
		switch {
		case one.Has == store.MarkFile && len(one.Kinds) == 0:
			// Every file is one.
			return query, false
		case one.Threads, one.With != 0, len(one.To) > 0, one.Has&^store.MarkFile != 0, one.OfMessages() && !one.Talks:
			// No file is one.
		default:
			left := ofFiles(one)
			left.Talks = one.Talks
			query.Except = append(query.Except, left)
		}
	}
	return query, true
}

// ofFiles is where, whose, of what kinds and of which days a search asks its
// files to be.
func ofFiles(asked store.Query) store.FileQuery {
	return store.FileQuery{In: asked.In, By: asked.From, Kinds: asked.Kinds, After: asked.After / 1_000_000, Before: asked.Before / 1_000_000}
}

func (w *web) searchMessages(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, read, err := w.searchCall(ctx, call)
	if err != nil {
		return nil, err
	}
	messages, err := w.messageMatches(ctx, me, call, read)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(searchMessagesAnswer{Query: arg(call, "query"), Messages: messages}), nil
}

func (w *web) searchFiles(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, read, err := w.searchCall(ctx, call)
	if err != nil {
		return nil, err
	}
	files, err := w.fileMatches(ctx, me, call, read)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(searchFilesAnswer{Query: arg(call, "query"), Files: files}), nil
}

func (w *web) searchAll(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, read, err := w.searchCall(ctx, call)
	if err != nil {
		return nil, err
	}
	if flag(call, "kinds") {
		return w.searchKinds(ctx, me, call)
	}
	messages, err := w.messageMatches(ctx, me, call, read)
	if err != nil {
		return nil, err
	}
	files, err := w.fileMatches(ctx, me, call, read)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(searchAllAnswer{Query: arg(call, "query"), Messages: messages, Files: files, Posts: searchPostsWire{Matches: []map[string]any{}}}), nil
}

// searchCall is a search's caller and what they typed, read.
func (w *web) searchCall(ctx context.Context, call *slackapi.Call) (caller, typed, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, typed{}, err
	}
	text := strings.TrimSpace(arg(call, "query"))
	if text == "" {
		return me, typed{}, slackapi.Refuse("no_query")
	}
	read, err := w.parseQuery(ctx, me, text)
	if err != nil {
		return me, read, err
	}
	return me, read, keptTo(call, &read)
}

// keptTo is what the results' own filters keep a search to, beside what is
// typed (ours: the Web API has no method that asks for them), and in what words
// their screen says the lines a search finds by those (lines).
func keptTo(call *slackapi.Call, read *typed) error {
	read.query.NoBots, read.query.Joined = flag(call, "exclude_bots"), flag(call, "only_my_channels")
	if flag(call, "exact") {
		read.query.Phrases, read.query.Words = append(read.query.Phrases, read.query.Words...), nil
		read.query.WithoutPhrases, read.query.Without = append(read.query.WithoutPhrases, read.query.Without...), nil
	}
	if lines := arg(call, "lines"); lines != "" && (len(lines) > mostLineWords || json.Unmarshal([]byte(lines), &read.query.Lines) != nil) {
		return slackapi.Refuse("invalid_arguments")
	}
	return nil
}

// mostLineWords is how long the words of a screen's lines may be, in bytes.
const mostLineWords = 4000
