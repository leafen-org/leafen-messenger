package messenger

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// partByHand is a channel's part as someone may write it, with the files said.
func partByHand(t *testing.T, channel any, files map[string]string, method uint16) []byte {
	t.Helper()
	part := bytes.Buffer{}
	archive := zip.NewWriter(&part)
	put := func(name, words string) {
		entry, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(words)); err != nil {
			t.Fatal(err)
		}
	}
	for name, words := range files {
		put(name, words)
	}
	if words, is := channel.(string); is {
		put(channelEntry, words)
	} else {
		put(channelEntry, inJSON(channel))
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return part.Bytes()
}

// receiving is a server a part made by hand is brought in on, with a person, a
// channel and a file there that it may name.
func receiving(t *testing.T) (one shared, member, channel, file string) {
	t.Helper()
	one = shared{t: t}
	one.in, one.to = serverWith(t)
	one.at, one.from = one.in, one.to
	filesFor(one.to)
	one.there(sharesAdmin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"})
	member = one.there(sharesMember, "auth.test", nil)["user_id"].(string)
	channel = one.there(sharesMember, "conversations.create", map[string]string{"name": "theirs", "is_private": "true"})["channel"].(map[string]any)["id"].(string)
	file = one.there(sharesMember, "canvases.create", map[string]string{"title": "Theirs"})["canvas_id"].(string)
	return one, member, channel, file
}

// A part that names people, channels and files of the server it is brought in on
// — their IDs, written in it by hand — names nobody and nothing there: nobody
// is told of it, no workflow writes to them, and none of theirs stands in it.
// What it would have read of outside is a link to press.
func TestPartByHandNamesNobodyHere(t *testing.T) {
	one, member, channel, file := receiving(t)
	node := func(kind, name, value string) map[string]any {
		return map[string]any{"type": kind, "attrs": map[string]any{name: value, "onload": "alert(1)"}}
	}
	line := []any{map[string]any{"type": "rich_text", "elements": []any{map[string]any{"type": "rich_text_section", "elements": []any{
		map[string]any{"type": "user", "user_id": member}, map[string]any{"type": "channel", "channel_id": channel}, map[string]any{"type": "text", "text": " " + member},
		map[string]any{"type": "link", "url": "javascript:alert(1)", "text": "press"}}}}}}
	part := partByHand(t, map[string]any{
		"version": 1, "name": "By Hand\u202e", "topic": "ask <@" + member + "> in <#" + channel + ">", "purpose": strings.Repeat("long ", 200), "roles": map[string]string{"r1": "<!channel> \u202eboss"},
		"canvases": []any{map[string]any{"name": "file:1", "title": []any{map[string]any{"type": "text", "text": "Hi <@" + member + "> " + member}}, "own": true, "blocks": []any{
			map[string]any{"type": "paragraph", "content": []any{node("mention", "user", member), node("mention", "user", "role:r1"), node("channel", "channel", channel), node("given", "file", file),
				map[string]any{"type": "text", "text": "a", "marks": []any{map[string]any{"type": "link", "attrs": map[string]any{"href": "javascript:alert(1)"}}, map[string]any{"type": "blink"}}}}},
			node("file", "file", file), node("userCard", "user", member), node("image", "src", "https://outside.test/a.png"), node("bookmark", "url", "https://outside.test/page"), node("script", "src", "https://outside.test/x.js"),
			map[string]any{"type": "tableRow"}, map[string]any{"type": "table", "content": []any{map[string]any{"type": "paragraph"}}}, map[string]any{"type": "text", "text": "loose"}}}},
		"lists": []any{map[string]any{"name": "file:2", "title": "List", "columns": []any{
			map[string]any{"id": "ColA", "key": "a", "name": "A", "type": "text", "is_primary_column": true}, map[string]any{"id": "ColB", "key": "b", "name": "B", "type": "user", "options": map[string]any{"notify_users": true}},
			map[string]any{"id": "ColC", "key": "c", "name": "C", "type": "canvas"}},
			"rows": []any{map[string]any{"cells": map[string]any{"ColA": line, "ColB": []string{member}, "ColC": []string{file}, "ColZ": "none"}},
				map[string]any{"under": 2}, map[string]any{"under": 99}, map[string]any{"under": -1}}}},
		"tabs": []any{map[string]any{"kind": "canvas", "of": "file:1"}, map[string]any{"kind": "canvas", "of": file}, map[string]any{"kind": "list", "of": "file:1"}, map[string]any{"kind": "link", "link": "javascript:alert(1)"},
			map[string]any{"kind": "link", "link": "https://outside.test/"}, map[string]any{"kind": "nothing"}},
		"workflows": []any{map[string]any{"name": "workflow:1", "title": "Go", "does": map[string]any{"app": "A1", "trigger": map[string]any{"type": "joined", "channels": []string{channel, "channel:this"}},
			"steps": []any{map[string]any{"id": "s1", "type": "send_user", "inputs": map[string]any{"users": []string{member}, "message": line}},
				map[string]any{"id": "s2", "type": "send_channel", "inputs": map[string]any{"channel": channel, "message": line, "buttons": []any{map[string]any{"id": "b", "label": "ok", "only": []string{member}}}}},
				map[string]any{"id": "s3", "type": "app:A1/run"}}}}},
	}, nil, zip.Store)
	brought := one.bring("by-hand", part, nil, nil)
	ref := broughtRef{}
	if err := json.Unmarshal(brought.Ref, &ref); err != nil {
		t.Fatal(err)
	}
	ctx, data := context.Background(), one.to.Data()
	canvas, err := data.FileByID(ctx, ref.Files[0])
	if err != nil {
		t.Fatal(err)
	}
	words := one.there(sharesAdmin, "canvases.getContent", map[string]string{"canvas_id": canvas.ID})["content"].(string)
	list := inJSON(one.there(sharesAdmin, "slackLists.items.list", map[string]string{"list_id": ref.Files[1]}))
	tabs := inJSON(one.there(sharesAdmin, "conversations.tabs.list", map[string]string{"channel": ref.Channel, "folders": "true", "links": "true"}))
	info := inJSON(one.there(sharesAdmin, "conversations.info", map[string]string{"channel": ref.Channel}))
	workflow, err := data.WorkflowByID(ctx, ref.Workflows[0])
	if err != nil {
		t.Fatal(err)
	}
	for what, said := range map[string]string{"canvas": words + canvas.Title, "list": list, "tabs": tabs, "channel": info, "workflow": workflow.Draft} {
		for _, id := range []string{member, channel, file, "javascript:", "\u202e", "<!channel>"} {
			if strings.Contains(said, id) {
				t.Errorf("the %s has %q: %s", what, id, said)
			}
		}
	}
	if strings.Contains(words, "![") {
		t.Errorf("the canvas shows something kept outside: %s", words)
	}
	if !strings.Contains(words, "@!channel boss") || !strings.Contains(words, "loose") || !strings.Contains(words, "(https://outside.test/page)") {
		t.Errorf("the canvas lacks a role with nobody, or what could be read: %s", words)
	}
	if workflow.Published != "" || workflow.App != "" {
		t.Errorf("the workflow runs, or is an app's: %+v", workflow)
	}
	// Its button for one person is that of whoever brought it in, never everyone's.
	if !strings.Contains(workflow.Draft, `"only":["`+one.there(sharesAdmin, "auth.test", nil)["user_id"].(string)+`"]`) {
		t.Errorf("whose button it is: %s", workflow.Draft)
	}
	if unread, err := data.LinksUnread(ctx, numberOfChannel(t, data, ref.Channel)); err != nil || len(unread) != 0 {
		t.Errorf("sites still to be asked for their icons: %v %v", unread, err)
	}
	if notices := one.there(sharesMember, "activity.feed", map[string]string{})["items"]; notices != nil && len(notices.([]any)) != 0 {
		t.Errorf("someone it names was told: %v", notices)
	}
}

func numberOfChannel(t *testing.T, data *store.Store, id string) int64 {
	t.Helper()
	var pk int64
	if err := data.Write(context.Background(), func(writer *store.Writer) (err error) {
		pk, err = writer.ConversationThere(id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return pk
}

// A part no messenger wrote is refused before anything is kept, and one whose
// words can't be read as a canvas's or a list's comes in as what can be.
func TestPartByHandDamaged(t *testing.T) {
	one, _, _, _ := receiving(t)
	ctx, side := context.Background(), one.to.BringIn()
	places, err := side.Places(ctx, account.Identity{UserID: sharesAdmin}, bringin.KindChannel, "")
	if err != nil {
		t.Fatal(err)
	}
	file := func(name string, size int) map[string]any {
		return map[string]any{"name": name, "title": "a", "called": "a.txt", "bytes": size}
	}
	channel := func(more map[string]any) map[string]any {
		all := map[string]any{"version": 1, "name": "x"}
		for name, value := range more {
			all[name] = value
		}
		return all
	}
	many := []any{}
	for at := range mostPartWorkflows + 1 {
		many = append(many, map[string]any{"name": fmt.Sprintf("workflow:%d", at+1), "does": map[string]any{}})
	}
	whole := partByHand(t, channel(nil), nil, zip.Store)
	for what, part := range map[string][]byte{
		"no archive":           []byte("not a part"),
		"cut short":            whole[:len(whole)/2],
		"squeezed":             partByHand(t, channel(nil), nil, zip.Deflate),
		"no words":             partByHand(t, "", nil, zip.Store),
		"another version":      partByHand(t, map[string]any{"version": 2}, nil, zip.Store),
		"a file that isn't in": partByHand(t, channel(map[string]any{"files": []any{file("file:1", 1)}}), nil, zip.Store),
		"another size":         partByHand(t, channel(map[string]any{"files": []any{file("file:1", 9)}}), map[string]string{"files/1": "abc"}, zip.Store),
		"a name twice":         partByHand(t, channel(map[string]any{"files": []any{file("file:1", 3), file("file:1", 3)}}), map[string]string{"files/1": "abc"}, zip.Store),
		"a name of a path":     partByHand(t, channel(map[string]any{"files": []any{file("file:../1", 3)}}), map[string]string{"files/../1": "abc"}, zip.Store),
		"a name too high":      partByHand(t, channel(map[string]any{"canvases": []any{map[string]any{"name": "file:99999"}}}), nil, zip.Store),
		// What one reader takes, another doesn't: neither is given it.
		"its topic twice":    partByHand(t, `{"version":1,"name":"x","topic":"hidden","topic":"seen"}`, nil, zip.Store),
		"a step twice":       partByHand(t, `{"version":1,"name":"x","workflows":[{"name":"workflow:1","title":"a","does":{"steps":[{"id":"s1","type":"send_webhook","type":"send_user"}]}}]}`, nil, zip.Store),
		"what is no text":    partByHand(t, "{\"version\":1,\"name\":\"x\",\"topic\":\"\xff\"}", nil, zip.Store),
		"too many workflows": partByHand(t, channel(map[string]any{"workflows": many}), nil, zip.Store),
	} {
		bringing := bringin.Bringing{ID: "damaged", By: sharesAdmin, Part: bringin.Part{N: 1}, Open: partOpened(part), Place: places[0].ID}
		if _, err := side.Look(ctx, bringin.Looking{Part: bringing.Part, Open: bringing.Open}); refusedCode(err) != "damaged" {
			t.Errorf("%s, looked at: %v", what, err)
		}
		if _, err := side.Bring(ctx, bringing); refusedCode(err) != "damaged" {
			t.Errorf("%s, brought in: %v", what, err)
		}
	}
	deep := strings.Repeat(`[{"type":"blockquote","content":`, 300) + "[]" + strings.Repeat("}]", 300)
	brought := one.bring("odd", partByHand(t, channel(map[string]any{
		"canvases": []any{map[string]any{"name": "file:1", "blocks": json.RawMessage(deep)}},
		"lists":    []any{map[string]any{"name": "file:2", "title": "", "columns": []any{map[string]any{"id": "../x", "type": "text"}}, "rows": []any{map[string]any{}}}},
	}), nil, zip.Store), nil, nil)
	if len(brought.LeftOut) != 2 || brought.LeftOut[0].What != "canvases" || brought.LeftOut[1].What != "items" {
		t.Errorf("what was left out: %v", brought.LeftOut)
	}
}

// Someone who may no longer make a channel there, or who stops it, leaves
// nothing of what had come.
func TestBringingInThatEnds(t *testing.T) {
	one := channelToShare(t)
	part, _ := one.pack(false)
	ctx, side, data := context.Background(), one.to.BringIn(), one.to.Data()
	places, err := side.Places(ctx, account.Identity{UserID: sharesMember}, bringin.KindChannel, "")
	if err != nil || len(places) != 1 {
		t.Fatalf("a member's places: %v %v", places, err)
	}
	begun := func(id string) bringin.Bringing {
		t.Helper()
		bringing := bringin.Bringing{ID: id, By: sharesMember, Part: bringin.Part{N: 1}, Open: partOpened(part), Place: places[0].ID}
		for range 2 {
			turn, err := side.Bring(ctx, bringing)
			if err != nil || turn.End != nil {
				t.Fatalf("a turn: %v %v", turn, err)
			}
			bringing.State = turn.State
		}
		if file, err := data.FileByID(ctx, idComing(id, 1, filed(1))); err != nil || !file.Hidden {
			t.Fatalf("what came is there, hidden: %+v %v", file, err)
		}
		return bringing
	}
	left := func(id string) (n int) {
		for at := 1; at <= 4; at++ {
			if file, err := data.FileByID(ctx, idComing(id, 1, filed(at))); err == nil && !file.Deleted {
				n++
			}
		}
		return n
	}
	begun("stopped")
	if turn, err := side.Undo(ctx, sharesMember, "stopped", bringin.Brought{N: 1, Kind: bringin.KindChannel}, nil); err != nil || turn.End == nil {
		t.Fatalf("stopped: %v %v", turn, err)
	}
	if n := left("stopped"); n != 0 {
		t.Fatalf("stopped, %d things are there", n)
	}
	// Its state is another version's, or none: it goes on all the same.
	odd := begun("odd")
	odd.State = json.RawMessage(`{"phase":"of another version"}`)
	for range 20 {
		turn, err := side.Bring(ctx, odd)
		if err != nil {
			t.Fatal(err)
		}
		if odd.State = turn.State; turn.End != nil {
			break
		}
	}
	if file, err := data.FileByID(ctx, idComing("odd", 1, filed(1))); err != nil || file.Hidden {
		t.Fatalf("begun again, it never ended: %+v %v", file, err)
	}
	bringing := begun("barred")
	one.there(sharesAdmin, "admin.users.remove", map[string]string{"team_id": places[0].ID, "user_id": one.there(sharesMember, "auth.test", nil)["user_id"].(string)})
	if _, err := side.Bring(ctx, bringing); refusedCode(err) == "" {
		t.Fatalf("someone taken out goes on: %v", err)
	}
	if n := left("barred"); n != 0 {
		t.Fatalf("taken out, %d things are there", n)
	}
	if places, err := side.Places(ctx, account.Identity{UserID: sharesMember}, bringin.KindChannel, ""); err != nil || len(places) != 0 {
		t.Fatalf("taken out, their places: %v %v", places, err)
	}
}

// A file that could run on someone's computer comes in only where whoever
// brings it in chose it, whatever the part says of it; left out, nothing shows
// where it stood.
func TestRiskyFileIsChosen(t *testing.T) {
	program := "MZ" + strings.Repeat("\x00", 58) + "\x40\x00\x00\x00PE\x00\x00" + strings.Repeat("\x00", 64)
	one, _, _, _ := receiving(t)
	part := partByHand(t, map[string]any{"version": 1, "name": "files",
		"files":    []any{map[string]any{"name": "file:1", "title": "receipt", "called": "receipt.pdf", "bytes": len(program)}, map[string]any{"name": "file:2", "title": "notes", "called": "notes.txt", "bytes": 5}},
		"canvases": []any{map[string]any{"name": "file:3", "blocks": []any{map[string]any{"type": "file", "attrs": map[string]any{"file": "file:1"}}, map[string]any{"type": "file", "attrs": map[string]any{"file": "file:2"}}}}},
		"tabs":     []any{map[string]any{"kind": "file", "of": "file:1"}, map[string]any{"kind": "file", "of": "file:2"}}},
		map[string]string{"files/1": program, "files/2": "notes"}, zip.Store)
	looked, err := one.to.BringIn().Look(context.Background(), bringin.Looking{Part: bringin.Part{N: 1}, Open: partOpened(part)})
	if err != nil || len(looked.Risky) != 1 || looked.Risky[0].ID != "file:1" {
		t.Fatalf("looked at: %v %v", looked.Risky, err)
	}
	brought := one.bring("without", part, nil, nil)
	ref := broughtRef{}
	if err := json.Unmarshal(brought.Ref, &ref); err != nil {
		t.Fatal(err)
	}
	if len(ref.Files) != 2 || len(brought.LeftOut) != 1 || brought.LeftOut[0].Name != "receipt.pdf" {
		t.Fatalf("not chosen: %v, left out %v", ref.Files, brought.LeftOut)
	}
	memory.Lock()
	for key, kept := range memory.kept {
		if bytes.HasPrefix(kept, []byte("MZ")) {
			t.Errorf("not chosen, its bytes are kept at %s", key)
		}
	}
	memory.Unlock()
	tabs := inJSON(one.there(sharesAdmin, "conversations.tabs.list", map[string]string{"channel": ref.Channel, "folders": "true", "links": "true"})["tabs"])
	if strings.Contains(tabs, idComing("without", 1, "file:1")) || !strings.Contains(tabs, idComing("without", 1, "file:2")) {
		t.Errorf("its tabs: %s", tabs)
	}
	places, err := one.to.BringIn().Places(context.Background(), account.Identity{UserID: sharesAdmin}, bringin.KindChannel, "")
	if err != nil {
		t.Fatal(err)
	}
	bringing := bringin.Bringing{ID: "with", By: sharesAdmin, Part: bringin.Part{N: 1}, Open: partOpened(part), Place: places[0].ID, Take: []string{"file:1"}}
	for range 20 {
		turn, err := one.to.BringIn().Bring(context.Background(), bringing)
		if err != nil {
			t.Fatal(err)
		}
		if bringing.State = turn.State; turn.End != nil {
			break
		}
	}
	if file, err := one.to.Data().FileByID(context.Background(), idComing("with", 1, "file:1")); err != nil || file.Hidden {
		t.Fatalf("chosen, it isn't there: %+v %v", file, err)
	}
}

// A file at a channel's top stands there where the channel has nothing else that
// names one, in a folder too.
func TestFileTabAlone(t *testing.T) {
	one, _, _, _ := receiving(t)
	brought := one.bring("alone", partByHand(t, map[string]any{"version": 1, "name": "files",
		"files": []any{map[string]any{"name": "file:1", "title": "notes", "called": "notes.txt", "bytes": 5}, map[string]any{"name": "file:2", "title": "more", "called": "more.txt", "bytes": 4}},
		"tabs":  []any{map[string]any{"kind": "file", "of": "file:1"}, map[string]any{"kind": "bookmarks", "label": "Papers", "holds": []any{map[string]any{"of": "file:2"}, map[string]any{"link": "https://example.test/", "title": "Site"}}}},
	}, map[string]string{"files/1": "notes", "files/2": "more"}, zip.Store), nil, nil)
	ref := broughtRef{}
	if err := json.Unmarshal(brought.Ref, &ref); err != nil {
		t.Fatal(err)
	}
	tabs := inJSON(one.there(sharesAdmin, "conversations.tabs.list", map[string]string{"channel": ref.Channel, "folders": "true", "links": "true"})["tabs"])
	if !strings.Contains(tabs, ref.Files[0]) || !strings.Contains(tabs, "Papers") {
		t.Errorf("its tabs: %s", tabs)
	}
	marks, err := one.to.Data().Bookmarks(context.Background(), numberOfChannel(t, one.to.Data(), ref.Channel))
	if err != nil || len(marks) != 3 {
		t.Fatalf("its folder: %v %v", marks, err)
	}
	for _, file := range ref.Files {
		one.there(sharesAdmin, "files.info", map[string]string{"file": file})
	}
}
