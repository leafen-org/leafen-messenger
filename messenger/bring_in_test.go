package messenger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/leafen-messenger/messenger/store"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// A channel that goes from one server (here.test) to another (there.test), and
// who does what on each.
type shared struct {
	t        *testing.T
	from, to *Service
	at, in   http.Handler
	// channel is the channel here, and thing it as it is shared.
	channel string
	list    string
}

const (
	sharesAdmin  = "admin00000000001"
	sharesMember = "member0000000002"
	sharesThird  = "third00000000003"
)

func (one shared) here(who, method string, args map[string]string) map[string]any {
	one.t.Helper()
	return ok(one.t, call(one.t, one.at, who, method, args), method)
}

func (one shared) there(who, method string, args map[string]string) map[string]any {
	one.t.Helper()
	return ok(one.t, call(one.t, one.in, who, method, args), method)
}

func (one shared) put(name, words, channel string) string {
	one.t.Helper()
	got := one.here(sharesAdmin, "files.getUploadURLExternal", map[string]string{"filename": name, "length": strconv.Itoa(len(words))})
	if status, _, body := raw(one.t, one.at, http.MethodPost, strings.TrimPrefix(got["upload_url"].(string), "https://here.test"), words); status != http.StatusOK {
		one.t.Fatalf("the bytes: %d %s", status, body)
	}
	one.here(sharesAdmin, "files.completeUploadExternal", map[string]string{"files": inJSON([]map[string]any{{"id": got["file_id"]}}), "channel_id": channel, "initial_comment": "SECRET file"})
	return got["file_id"].(string)
}

func inJSON(value any) string {
	text, _ := json.Marshal(value)
	return string(text)
}

// channelToShare makes a channel with something of everything in it, none of the
// people's words of which may go: SECRET stands in what stays.
func channelToShare(t *testing.T) shared {
	t.Helper()
	one := shared{t: t}
	named := func(origin string) (http.Handler, *Service) {
		routes, service := serverChecked(t, func(checks *account.Checks) {
			checks.PublicOrigin = func(*http.Request) (string, error) { return origin, nil }
			checks.KnownOrigin = func(*http.Request, bool) string { return origin }
		})
		filesFor(service)
		service.web.seenOrigin.Store(origin)
		return routes, service
	}
	one.at, one.from = named("https://here.test")
	one.in, one.to = named("https://there.test")
	for _, on := range []func(string, string, map[string]string) map[string]any{one.here, one.there} {
		on(sharesAdmin, "admin.teams.create", map[string]string{"team_name": "SECRET team", "team_domain": "team"})
		for _, who := range []string{sharesMember, sharesThird} {
			on(who, "team.info", nil)
		}
	}
	team := one.here(sharesAdmin, "auth.test", nil)["team_id"].(string)
	member := one.here(sharesMember, "auth.test", nil)["user_id"].(string)
	third := one.here(sharesThird, "auth.test", nil)["user_id"].(string)
	channel := one.here(sharesAdmin, "conversations.create", map[string]string{"name": "coffee"})["channel"].(map[string]any)["id"].(string)
	other := one.here(sharesAdmin, "conversations.create", map[string]string{"name": "secret-other"})["channel"].(map[string]any)["id"].(string)
	one.channel = channel
	one.here(sharesAdmin, "conversations.invite", map[string]string{"channel": channel, "users": member + "," + third})
	one.here(sharesAdmin, "conversations.setTopic", map[string]string{"channel": channel, "topic": "Beans, ask <@" + member + "> or see <#" + other + ">"})
	one.here(sharesAdmin, "conversations.setPurpose", map[string]string{"channel": channel, "purpose": "All about coffee https://example.test/beans"})
	one.here(sharesMember, "chat.postMessage", map[string]string{"channel": channel, "text": "SECRET words said"})

	// A list: a column of people, choices, a file, words that call on someone.
	list := one.here(sharesAdmin, "slackLists.create", map[string]string{"name": "Tasks", "channel_id": channel, "schema": inJSON([]map[string]any{
		{"key": "what", "name": "What", "type": "text", "is_primary_column": true}, {"key": "who", "name": "Owner", "type": "user", "options": map[string]any{"format": "multi_entity"}},
		{"key": "state", "name": "State", "type": "select", "options": map[string]any{"choices": []map[string]any{{"value": "todo", "label": "To do", "color": "gray"}, {"value": "done", "label": "Done", "color": "green"}}}},
		{"key": "paper", "name": "Paper", "type": "attachment"}, {"key": "notes", "name": "Notes", "type": "rich_text"}, {"key": "where", "name": "Where", "type": "channel", "options": map[string]any{"format": "multi_entity"}},
		{"key": "due", "name": "Due", "type": "date"}, {"key": "said", "name": "Said", "type": "message"}})})
	one.list = list["list_id"].(string)
	columns := map[string]string{}
	for _, column := range list["list_metadata"].(map[string]any)["schema"].([]any) {
		columns[column.(map[string]any)["key"].(string)] = column.(map[string]any)["id"].(string)
	}
	paper := one.put("paper.txt", "the paper's words", channel)
	line := func(elements ...map[string]any) []map[string]any {
		return []map[string]any{{"type": "rich_text", "elements": []any{map[string]any{"type": "rich_text_section", "elements": elements}}}}
	}
	first := one.here(sharesAdmin, "slackLists.items.create", map[string]string{"list_id": one.list, "initial_fields": inJSON([]map[string]any{
		{"column_id": columns["what"], "text": "Buy beans"}, {"column_id": columns["who"], "user": []string{member}}, {"column_id": columns["state"], "select": []string{"todo"}},
		{"column_id": columns["paper"], "attachment": []string{paper}}, {"column_id": columns["where"], "channel": []string{channel, other}}, {"column_id": columns["due"], "date": []string{"2027-01-02"}},
		{"column_id": columns["notes"], "rich_text": line(map[string]any{"type": "text", "text": "with "}, map[string]any{"type": "user", "user_id": third},
			map[string]any{"type": "text", "text": " at "}, map[string]any{"type": "link", "url": "https://here.test/messenger/lists/" + team + "/" + one.list, "text": "the list"})}})})["item"].(map[string]any)["id"].(string)
	one.here(sharesAdmin, "slackLists.items.create", map[string]string{"list_id": one.list, "parent_item_id": first, "initial_fields": inJSON([]map[string]any{{"column_id": columns["what"], "text": "Taste them"}})})
	one.here(sharesAdmin, "slackLists.views.edit", map[string]string{"list_id": one.list, "operation": "add", "view": inJSON(map[string]any{"name": "Mo's", "type": "board",
		"group_by": columns["state"], "show_completed_items": true, "filters": []map[string]any{{"column_id": columns["who"], "operator": "is", "values": []string{member}}}})})
	one.here(sharesAdmin, "conversations.tabs.add", map[string]string{"channel": channel, "file_id": one.list})

	// The channel's own canvas: people, the list, a picture kept here and one kept
	// elsewhere, a page's card, an address of this server's that leads nowhere shared.
	picture := one.put("bean.png", "a picture's bytes", channel)
	canvas := one.here(sharesAdmin, "conversations.canvases.create", map[string]string{"channel_id": channel, "title": "How we brew", "document_content": inJSON(map[string]string{"type": "markdown", "markdown": strings.Join([]string{
		"# Brewing", "Ask <@" + member + "> in <#" + channel + ">, not in <#" + other + ">.", "![A bean](" + picture + ")", "![](" + one.list + ")",
		"See [the list](https://here.test/messenger/lists/" + team + "/" + one.list + "), [the other](https://here.test/messenger/archives/" + other + ") and [a page](https://example.test/page).",
		"![Outside](https://outside.test/picture.png)", "![](https://outside.test/article)", "- [ ] Grind\n- [x] Pour", "| A | B |\n| --- | --- |\n| 1 | <@" + third + "> |"}, "\n\n")})})["canvas_id"].(string)
	one.here(sharesMember, "files.comments.add", map[string]string{"file": canvas, "text": "SECRET comment"})

	// A link, and a folder with a link and a file in it.
	one.here(sharesAdmin, "conversations.tabs.add", map[string]string{"channel": channel, "link": "https://example.test/shop", "label": "Shop"})
	one.here(sharesAdmin, "conversations.tabs.add", map[string]string{"channel": channel, "file_id": paper})

	// Workflows: one a join starts, one a form fills the list from, one a web
	// request starts, and one its maker lets nobody copy.
	publish := func(who, title string, does map[string]any) string {
		made := one.here(who, "workflows.create", map[string]string{"title": title, "description": "about it", "definition": inJSON(does)})["workflow_id"].(string)
		trigger := one.here(who, "workflows.publish", map[string]string{"workflow_id": made})["trigger_id"].(string)
		one.here(who, "workflows.bookmarks.add", map[string]string{"channel_id": channel, "trigger_ids": trigger})
		return made
	}
	hello := line(map[string]any{"type": "text", "text": "Welcome "}, map[string]any{"type": "variable", "name": "trigger.user"}, map[string]any{"type": "text", "text": ", ask "}, map[string]any{"type": "user", "user_id": member})
	publish(sharesAdmin, "Welcome", map[string]any{"trigger": map[string]any{"type": "joined", "channels": []string{channel}},
		"steps": []any{map[string]any{"id": "s1", "type": "send_channel", "inputs": map[string]any{"channel": channel, "message": hello}}}})
	publish(sharesAdmin, "Ask for beans", map[string]any{"trigger": map[string]any{"type": "link"}, "steps": []any{
		map[string]any{"id": "s1", "type": "form", "inputs": map[string]any{"title": "Beans", "questions": []any{map[string]any{"id": "q1", "label": "Which?", "type": "short", "required": true}}}},
		map[string]any{"id": "s2", "type": "list_add", "inputs": map[string]any{"list": one.list, "cells": map[string]string{columns["what"]: "{{s1.q1}}", columns["who"]: "{{s1.user}}"}}},
		map[string]any{"id": "s3", "type": "send_user", "inputs": map[string]any{"users": []string{member}, "message": line(map[string]any{"type": "text", "text": "new"}),
			"buttons": []any{map[string]any{"id": "b1", "label": "Yes", "only": []string{member}}}}}}})
	publish(sharesAdmin, "Order came", map[string]any{"trigger": map[string]any{"type": "webhook", "variables": []any{map[string]string{"key": "order", "type": "text"}}},
		"steps": []any{map[string]any{"id": "s1", "type": "send_channel", "inputs": map[string]any{"channel": other, "message": line(map[string]any{"type": "text", "text": "in the other"})}}}})
	kept := publish(sharesMember, "SECRET workflow", map[string]any{"trigger": map[string]any{"type": "link"},
		"steps": []any{map[string]any{"id": "s1", "type": "send_channel", "inputs": map[string]any{"channel": channel, "message": line(map[string]any{"type": "text", "text": "x"})}}}})
	one.here(sharesMember, "workflows.update", map[string]string{"workflow_id": kept, "copyable": "managers"})
	return one
}

func (one shared) thing() bringin.Thing {
	return bringin.Thing{Kind: bringin.KindChannel, ID: one.channel}
}

// pack is the channel's part, its people going as r1, r2 … as they come.
func (one shared) pack(shape bool) ([]byte, bringin.Packed) {
	one.t.Helper()
	part, roles, private := bytes.Buffer{}, map[string]string{}, bringin.NewPrivate()
	for _, who := range []string{sharesAdmin, sharesMember, sharesThird} {
		private.Add(bringin.PrivateAccount, who)
	}
	packed, err := one.from.BringIn().Pack(context.Background(), bringin.Packing{By: account.Identity{UserID: sharesAdmin}, Thing: one.thing(), ShapeOnly: shape, Out: private.Watch(&part, "coffee"),
		Role: func(who string) string {
			if roles[who] == "" {
				roles[who] = "r" + strconv.Itoa(len(roles)+1)
			}
			return roles[who]
		}})
	if err != nil {
		one.t.Fatal(err)
	}
	return part.Bytes(), packed
}

type partBytes struct{ *bytes.Reader }

func (partBytes) Close() error { return nil }

func partOpened(part []byte) func() (bringin.Opened, error) {
	return func() (bringin.Opened, error) { return partBytes{bytes.NewReader(part)}, nil }
}

// bring brings a part in there to its end, between saying what is asked between
// two turns, and has each turn taken twice, as after a server that stopped.
func (one shared) bring(id string, part []byte, people map[string]string, between func()) bringin.Brought {
	one.t.Helper()
	return one.bringAs(sharesAdmin, id, part, people, between)
}

func (one shared) bringAs(who, id string, part []byte, people map[string]string, between func()) bringin.Brought {
	one.t.Helper()
	ctx, side := context.Background(), one.to.BringIn()
	places, err := side.Places(ctx, account.Identity{UserID: who}, bringin.KindChannel, "")
	if err != nil || len(places) != 1 {
		one.t.Fatalf("the places: %v %v", places, err)
	}
	bringing := bringin.Bringing{ID: id, By: who, Part: bringin.Part{N: 1, Kind: bringin.KindChannel, Version: 1}, Open: partOpened(part), Place: places[0].ID, People: people}
	for range 100 {
		turn, err := side.Bring(ctx, bringing)
		if err != nil {
			one.t.Fatal(err)
		}
		again, err := side.Bring(ctx, bringing)
		if err != nil || inJSON(again) != inJSON(turn) {
			one.t.Fatalf("a turn taken again: %s, then %s (%v)", inJSON(turn), inJSON(again), err)
		}
		if turn.End != nil {
			return *turn.End
		}
		if between != nil {
			between()
		}
		bringing.State = turn.State
	}
	one.t.Fatal("it never ends")
	return bringin.Brought{}
}

// A channel's part has what the channel is set up with, and nothing of who is in
// it or what they said: not an ID of the server's, nor its address, nor a name.
// Packed again, it is the same to the byte.
func TestChannelSharedSaysNobody(t *testing.T) {
	one := channelToShare(t)
	part, packed := one.pack(false)
	again, _ := one.pack(false)
	if !bytes.Equal(part, again) {
		t.Fatal("packed again, the part is another")
	}
	counts := map[string]int{}
	for _, count := range packed.Holds.Counts {
		counts[count.Of] = count.N
	}
	if want := map[string]int{"channels": 1, "canvases": 1, "lists": 1, "items": 2, "workflows": 3, "files": 2, "links": 1}; inJSON(counts) != inJSON(want) {
		t.Fatalf("it holds %v, not %v", counts, want)
	}
	if packed.Holds.Shut[bringin.HeldAutomation] != 3 {
		t.Fatalf("what comes in shut: %v", packed.Holds.Shut)
	}
	for _, word := range []string{"SECRET", "secret-other", "here.test", "Ada", "Mo Member", "Tess", sharesAdmin, sharesMember, sharesThird, strings.ToUpper(sharesMember), one.channel, one.list} {
		if bytes.Contains(part, []byte(word)) {
			at := bytes.Index(part, []byte(word))
			t.Errorf("the part has %q: %s", word, part[max(0, at-160):min(len(part), at+80)])
		}
	}
	data := one.from.Data()
	for _, id := range idsWritten(string(part)) {
		if kind, err := data.KindOf(context.Background(), id); err != nil || kind != "" {
			t.Errorf("the part names %s, a %s (%v)", id, kind, err)
		}
	}
	offer, err := one.from.BringIn().Offer(context.Background(), account.Identity{UserID: sharesAdmin}, one.thing(), false, false)
	if err != nil {
		t.Fatal(err)
	}
	roles := []string{}
	for _, role := range offer.Roles {
		roles = append(roles, role.ID+" "+role.Name+" "+role.UserID)
	}
	if !slices.Equal(roles, []string{"r1 Owner " + sharesMember, "r2 Person 1 " + sharesThird}) {
		t.Fatalf("the roles: %v", roles)
	}
	stays := map[string]int{}
	for _, count := range offer.Stays {
		stays[count.Of] = count.N
	}
	if stays["people"] != 3 || stays["comments"] != 1 || stays["workflows"] != 1 || stays["messages"] == 0 {
		t.Fatalf("what stays: %v", stays)
	}
	shape, held := one.pack(true)
	if bytes.Contains(shape, []byte("Buy beans")) || bytes.Contains(shape, []byte("Taste them")) {
		t.Fatal("its shape alone has an item")
	}
	if inJSON(held.Holds.Counts) == inJSON(packed.Holds.Counts) {
		t.Fatalf("its shape alone holds as much: %v", held.Holds.Counts)
	}
	// Only who manages it shares it, and only where links for anyone are let be.
	if _, err := one.from.BringIn().Offer(context.Background(), account.Identity{UserID: sharesMember}, one.thing(), false, false); refusedCode(err) != "not_channel_manager" {
		t.Fatalf("shared by a member: %v", err)
	}
	one.here(sharesAdmin, "admin.rules.set", map[string]string{"rules": `{"public_file_sharing":false}`})
	if _, err := one.from.BringIn().Offer(context.Background(), account.Identity{UserID: sharesAdmin}, one.thing(), false, false); refusedCode(err) != "public_links_off" {
		t.Fatalf("shared where links for anyone are off: %v", err)
	}
}

func refusedCode(err error) string {
	if refusal, is := err.(*bringin.Refusal); is {
		return refusal.Code
	}
	return ""
}

// It stands on the other server as it stood: its canvas, its list, its files,
// its tabs — with whoever was given a role in the roles' places —, no message
// and nobody but who brought it in; its workflows run nothing until they are
// had run, and undone, all of it is put away.
func TestChannelBroughtIn(t *testing.T) {
	one := channelToShare(t)
	part, _ := one.pack(false)
	ctx, side := context.Background(), one.to.BringIn()
	looked, err := side.Look(ctx, bringin.Looking{By: account.Identity{UserID: sharesAdmin}, Part: bringin.Part{N: 1}, Open: partOpened(part)})
	if err != nil || looked.Shut[bringin.HeldAutomation] != 3 {
		t.Fatalf("looked at: %v %v", looked, err)
	}
	// One of its name is there already.
	one.there(sharesAdmin, "conversations.create", map[string]string{"name": "coffee"})
	names := func() []string {
		found := []string{}
		for _, channel := range one.there(sharesAdmin, "conversations.list", nil)["channels"].([]any) {
			found = append(found, channel.(map[string]any)["name"].(string))
		}
		slices.Sort(found)
		return found
	}
	before := names()
	brought := one.bring("bringing-1", part, map[string]string{"r1": sharesMember}, func() {
		if now := names(); !slices.Equal(now, before) {
			t.Fatalf("seen before it is whole: %v", now)
		}
		if files := one.there(sharesAdmin, "files.list", nil)["files"].([]any); len(files) != 0 {
			t.Fatalf("a file seen before it is whole: %v", files)
		}
	})
	if now := names(); !slices.Contains(now, "coffee-2") {
		t.Fatalf("the channels then: %v", now)
	}
	if len(brought.LeftOut) != 1 || brought.LeftOut[0].What != "channel" {
		t.Fatalf("what was left out: %v", brought.LeftOut)
	}
	ref := broughtRef{}
	if err := json.Unmarshal(brought.Ref, &ref); err != nil {
		t.Fatal(err)
	}
	member := one.there(sharesMember, "auth.test", nil)["user_id"].(string)
	channel := one.there(sharesAdmin, "conversations.info", map[string]string{"channel": ref.Channel, "include_num_members": "true"})["channel"].(map[string]any)
	if topic := channel["topic"].(map[string]any)["value"]; topic != "Beans, ask <@"+member+"> or see …" {
		t.Fatalf("its topic: %v", topic)
	}
	if purpose := channel["purpose"].(map[string]any)["value"]; purpose != "All about coffee https://example.test/beans" {
		t.Fatalf("its purpose: %v", purpose)
	}
	if channel["num_members"].(float64) != 1 {
		t.Fatalf("its people: %v", channel["num_members"])
	}
	for _, message := range one.there(sharesAdmin, "conversations.history", map[string]string{"channel": ref.Channel})["messages"].([]any) {
		if subtype := message.(map[string]any)["subtype"]; subtype != "channel_join" {
			t.Fatalf("a message there: %v", message)
		}
	}

	tabs := one.there(sharesAdmin, "conversations.tabs.list", map[string]string{"channel": ref.Channel, "folders": "true", "links": "true"})["tabs"].([]any)
	kinds, at := []string{}, map[string]string{}
	for _, tab := range tabs {
		tab := tab.(map[string]any)
		kinds = append(kinds, tab["type"].(string))
		if data, _ := tab["data"].(map[string]any); data != nil && data["file_id"] != nil {
			at[tab["type"].(string)] = data["file_id"].(string)
		}
	}
	if !slices.Contains(kinds, "canvas") || !slices.Contains(kinds, "list") || !slices.Contains(kinds, "file") || !slices.Contains(kinds, "link") {
		t.Fatalf("its tabs: %v", inJSON(tabs))
	}
	words := one.there(sharesAdmin, "canvases.getContent", map[string]string{"canvas_id": at["canvas"]})["content"].(string)
	for _, line := range []string{"# Brewing", "Ask <@" + member + "> in <#" + ref.Channel + ">, not in ….", "![A bean](F", "![](" + at["list"] + ")",
		"See [the list](https://there.test/messenger/lists/" + ref.Workspace + "/" + at["list"] + "), the other and [a page](https://example.test/page).",
		"[Outside](https://outside.test/picture.png)", "[https://outside.test/article](https://outside.test/article)", "- [x] Pour", "@Person 1"} {
		if !strings.Contains(words, line) {
			t.Errorf("the canvas lacks %q:\n%s", line, words)
		}
	}
	if strings.Contains(words, "![Outside]") || strings.Contains(words, "role:") || strings.Contains(words, "file:") {
		t.Errorf("the canvas reads something outside, or has a name of the part's:\n%s", words)
	}

	list := one.there(sharesAdmin, "slackLists.items.list", map[string]string{"list_id": at["list"], "include_subtasks": "true"})
	said := inJSON(list)
	for _, word := range []string{"Buy beans", "2027-01-02", member, ref.Channel, "@Person 1", "https://there.test/messenger/lists/"} {
		if !strings.Contains(said, word) {
			t.Errorf("the list lacks %q: %s", word, said)
		}
	}
	data := one.to.Data()
	if file, err := data.FileByID(ctx, at["list"]); err != nil {
		t.Fatal(err)
	} else if items, err := data.ListItems(ctx, file.PK, false, 0, 0); err != nil || len(items) != 2 || items[1].Parent != items[0].PK {
		t.Fatalf("its items: %v %v", items, err)
	}
	if status, _, body := raw(t, one.in, http.MethodGet, fileAddress(t, one, at["file"]), ""); status != http.StatusOK || body != "the paper's words" {
		t.Fatalf("the file there: %d %q", status, body)
	}

	// Nothing starts them, and what is said of them is what they do.
	held, err := side.Held(ctx, account.Identity{UserID: sharesAdmin}, "bringing-1", brought)
	if err != nil || len(held) != 3 {
		t.Fatalf("held: %v %v", held, err)
	}
	states := map[string]bringin.HeldState{}
	ids := map[string]string{}
	for _, one := range held {
		states[one.Name], ids[one.Name] = one.State, one.ID
	}
	if states["Welcome"] != bringin.HeldShut || states["Ask for beans"] != bringin.HeldShut || states["Order came"] != bringin.HeldBlank {
		t.Fatalf("how they stand: %v", states)
	}
	for _, line := range held {
		if len(line.To) != 0 {
			t.Fatalf("%s goes outside: %v", line.Name, line.To)
		}
	}
	posted := func() int {
		count := 0
		for _, message := range one.there(sharesAdmin, "conversations.history", map[string]string{"channel": ref.Channel})["messages"].([]any) {
			if strings.HasPrefix(message.(map[string]any)["text"].(string), "Welcome") {
				count++
			}
		}
		return count
	}
	one.there(sharesMember, "conversations.join", map[string]string{"channel": ref.Channel})
	time.Sleep(300 * time.Millisecond)
	if n := posted(); n != 0 {
		t.Fatalf("a workflow ran before it was let: %d", n)
	}
	if err := side.Open(ctx, account.Identity{UserID: sharesAdmin}, "bringing-1", brought, []string{ids["Welcome"], ids["Ask for beans"]}); err != nil {
		t.Fatal(err)
	}
	one.there(sharesThird, "conversations.join", map[string]string{"channel": ref.Channel})
	eventually(t, "let run, it runs", func() bool { return posted() == 1 })
	// Its builder begins to change it: what runs is what came in, till they publish that.
	stands := func(name string) bringin.HeldState {
		t.Helper()
		held, err := side.Held(ctx, account.Identity{UserID: sharesAdmin}, "bringing-1", brought)
		if err != nil {
			t.Fatal(err)
		}
		return held[slices.IndexFunc(held, func(line bringin.Held) bool { return line.ID == ids[name] })].State
	}
	if state := stands("Ask for beans"); state != bringin.HeldOpen {
		t.Fatalf("let run, it stands %q", state)
	}
	workflow, err := data.WorkflowByID(ctx, ids["Ask for beans"])
	if err != nil {
		t.Fatal(err)
	}
	one.there(sharesAdmin, "workflows.update", map[string]string{"workflow_id": workflow.ID, "definition": strings.Replace(workflow.Draft, "Which?", "Which beans?", 1)})
	if state := stands("Ask for beans"); state != bringin.HeldOpen {
		t.Fatalf("what runs as it came is said to be %q as its builder changes it", state)
	}
	// Published as they changed it, it is theirs, and no longer what came in.
	one.there(sharesAdmin, "workflows.publish", map[string]string{"workflow_id": workflow.ID})
	if state := stands("Ask for beans"); state != bringin.HeldGone {
		t.Fatalf("changed here, it is said to be %q", state)
	}
	// Shut again, the one made of it too; what someone here changed goes on.
	copied := one.there(sharesAdmin, "workflows.duplicate", map[string]string{"workflow_id": ids["Welcome"], "title": "Another"})["workflow_id"].(string)
	one.there(sharesAdmin, "workflows.publish", map[string]string{"workflow_id": copied})
	if err := side.Close(ctx, account.Identity{UserID: sharesAdmin}, "bringing-1", brought, []string{ids["Welcome"], ids["Ask for beans"]}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{ids["Welcome"], copied} {
		if workflow, err := data.WorkflowByID(ctx, id); err != nil || workflow.Published != "" {
			t.Fatalf("shut again, %s runs (%v)", id, err)
		}
	}
	if workflow, err := data.WorkflowByID(ctx, ids["Ask for beans"]); err != nil || workflow.Published == "" {
		t.Fatalf("what someone here changed is shut too (%v)", err)
	}

	turn, err := side.Undo(ctx, sharesAdmin, "bringing-1", brought, nil)
	if err != nil || turn.End == nil {
		t.Fatalf("undone: %v %v", turn, err)
	}
	gone := one.there(sharesAdmin, "conversations.info", map[string]string{"channel": ref.Channel})["channel"].(map[string]any)
	if gone["is_archived"] != true {
		t.Fatal("undone, the channel isn't archived")
	}
	for _, id := range ref.Files {
		if file, err := data.FileByID(ctx, id); err != nil && err != store.ErrNotFound || err == nil && !file.Deleted {
			t.Fatalf("undone, %s is there (%v)", id, err)
		}
	}
	for _, id := range ref.Workflows {
		if _, err := data.WorkflowByID(ctx, id); err != store.ErrNotFound {
			t.Fatalf("undone, workflow %s is there (%v)", id, err)
		}
	}
}

// What of the server may not leave is looked for in what the part says, and not in
// the bytes of a file someone put in the channel: a letter in it may name anyone.
func TestFileGoesAsItIs(t *testing.T) {
	one := channelToShare(t)
	one.here(sharesAdmin, "conversations.tabs.add", map[string]string{"channel": one.channel, "file_id": one.put("letter.txt", "to someone@example.test, with love", one.channel)})
	pack := func() (string, error) {
		private, part := bringin.NewPrivate(), bytes.Buffer{}
		private.Add(bringin.PrivateEmail, "someone@example.test")
		_, err := one.from.BringIn().Pack(context.Background(), bringin.Packing{By: account.Identity{UserID: sharesAdmin}, Thing: one.thing(),
			Out: private.Watch(&part, "coffee"), Role: func(string) string { return "r1" }})
		return part.String(), err
	}
	part, err := pack()
	if err != nil || !strings.Contains(part, "to someone@example.test, with love") {
		t.Fatalf("the letter doesn't go: %v", err)
	}
	if _, err := readPart(partOpened([]byte(part))); err != nil {
		t.Fatalf("the part doesn't read: %v", err)
	}
	one.here(sharesAdmin, "conversations.setPurpose", map[string]string{"channel": one.channel, "purpose": "Write to someone@example.test"})
	if _, err := pack(); !errors.Is(err, bringin.ErrLeaves) {
		t.Fatalf("what the channel says isn't looked at: %v", err)
	}
}

// Where a workflow sends something outside is said, whole: an address it writes
// with a value of its run in it, however it is written. One it writes as it is,
// and a channel here, are no such place.
func TestWorkflowGoesOutside(t *testing.T) {
	one := channelToShare(t)
	me, err := one.from.web.standingAs(context.Background(), account.Identity{UserID: sharesAdmin})
	if err != nil {
		t.Fatal(err)
	}
	for said, want := range map[string]string{
		`[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"text","text":"see https://example.test/guide "},{"type":"variable","name":"s1.q1"}]}]}]`:                    "[]",
		`[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"text","text":"x https://out.test/?q="},{"type":"variable","name":"s1.q1"},{"type":"text","text":"&z"}]}]}]`: `["https://out.test/?q={{s1.q1}}\u0026z"]`,
		`"go <https://out.test/{{s1.q1}}|here>"`:                                                                `["https://out.test/{{s1.q1}}"]`,
		`[{"id":"b","label":"open","url":"https://out.test/{{trigger.user}}"}]`:                                 `["https://out.test/{{trigger.user}}"]`,
		`[{"type":"link","url":"https://example.test/a","text":"a"},{"type":"variable","name":"trigger.user"}]`: "[]",
	} {
		does := workflowdoc.Definition{Steps: []workflowdoc.Step{{ID: "s", Type: "send_channel", Inputs: map[string]json.RawMessage{"channel": json.RawMessage(`"` + one.channel + `"`), "message": json.RawMessage(said)}}}}
		to, err := one.from.web.outsideOf(context.Background(), me, does)
		if err != nil || inJSON(to) != want {
			t.Errorf("%s goes to %s, not %s (%v)", said, inJSON(to), want, err)
		}
	}
}

func fileAddress(t *testing.T, one shared, id string) string {
	t.Helper()
	address := one.there(sharesAdmin, "files.info", map[string]string{"file": id})["file"].(map[string]any)["url_private"].(string)
	return strings.TrimPrefix(address, "https://there.test")
}
