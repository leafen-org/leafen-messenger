package messenger

import (
	"context"
	"slices"
	"testing"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/leafen-messenger/messenger/canvasdoc"
	"leafen.org/leafen/leafen-messenger/messenger/listdoc"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// How a channel stands changes with everything that would have it packed
// otherwise, and with nothing else: a link of it that follows gives what is there
// now, and isn't made again for what was said in the channel.
func TestChannelStands(t *testing.T) {
	one := channelToShare(t)
	ctx, data := context.Background(), one.from.Data()
	stands := func() bringin.Standing {
		t.Helper()
		standing, err := one.from.BringIn().Stands(ctx, account.Identity{UserID: sharesAdmin}, one.thing())
		if err != nil || standing.Reach == "" || standing.Mark == "" || standing.Public {
			t.Fatalf("it stands %+v, %v", standing, err)
		}
		return standing
	}
	list, err := data.ListOf(ctx, fileOf(t, data, one.list).PK)
	if err != nil {
		t.Fatal(err)
	}
	// A file that an item of the list alone names.
	column := list.Columns[slices.IndexFunc(list.Columns, func(column listdoc.Column) bool { return column.Holds() == "attachment" })].ID
	one.here(sharesAdmin, "slackLists.items.create", map[string]string{"list_id": one.list, "initial_fields": inJSON([]map[string]any{{"column_id": column, "attachment": []string{one.put("alone.txt", "named once", one.channel)}}})})
	first := stands()
	if again := stands(); again != first {
		t.Fatal("asked twice, it stands two ways")
	}
	before, _ := one.pack(false)
	if after := stands(); after != first {
		t.Fatal("packed, it is said to have changed")
	}
	// Another link of it, of its shape alone, names less of it, and changes nothing.
	one.pack(true)
	if after := stands(); after != first {
		t.Fatal("its shape packed, it is said to have changed")
	}
	other := one.here(sharesAdmin, "slackLists.create", map[string]string{"name": "Elsewhere"})["list_id"].(string)
	canvas, _, err := data.ChannelCanvas(ctx, numberOfChannel(t, data, one.channel))
	if err != nil {
		t.Fatal(err)
	}
	items, err := data.ListItems(ctx, list.File, false, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	const nothing, more, less = "nothing", "what it would give", "less to be had"
	last := first
	for _, step := range []struct {
		what   string
		change string
		do     func()
	}{
		{"a message", nothing, func() {
			one.here(sharesMember, "chat.postMessage", map[string]string{"channel": one.channel, "text": "said"})
		}},
		{"a comment", nothing, func() { one.here(sharesMember, "files.comments.add", map[string]string{"file": canvas, "text": "hm"}) }},
		{"another channel's list", nothing, func() {
			one.here(sharesAdmin, "slackLists.items.create", map[string]string{"list_id": other, "initial_fields": "[]"})
		}},
		{"its topic", more, func() {
			one.here(sharesAdmin, "conversations.setTopic", map[string]string{"channel": one.channel, "topic": "Tea"})
		}},
		{"its canvas", more, func() {
			one.here(sharesAdmin, "canvases.edit", map[string]string{"canvas_id": canvas, "changes": inJSON([]any{map[string]any{"operation": "insert_at_end", "document_content": map[string]string{"type": "markdown", "markdown": "More"}}})})
		}},
		{"its canvas again, at once", more, func() {
			one.here(sharesAdmin, "canvases.edit", map[string]string{"canvas_id": canvas, "changes": inJSON([]any{map[string]any{"operation": "insert_at_end", "document_content": map[string]string{"type": "markdown", "markdown": "Mora"}}})})
		}},
		{"what someone types in its canvas", more, func() {
			state, err := canvasdoc.New(canvasdoc.Canvas{Blocks: []canvasdoc.Node{{Type: canvasdoc.Paragraph}}})
			if err == nil {
				err = data.Write(ctx, func(writer *store.Writer) error {
					return writer.AddCanvasUpdates(fileOf(t, data, canvas).PK, [][]byte{state}, 0, time.Now())
				})
			}
			if err != nil {
				t.Fatal(err)
			}
		}},
		{"an item more", more, func() {
			one.here(sharesAdmin, "slackLists.items.create", map[string]string{"list_id": one.list, "initial_fields": inJSON([]map[string]any{{"column_id": list.Columns[0].ID, "text": "Milk"}})})
		}},
		{"a cell", more, func() {
			one.here(sharesAdmin, "slackLists.items.update", map[string]string{"list_id": one.list, "cells": inJSON([]map[string]any{{"row_id": items[0].ID, "column_id": list.Columns[0].ID, "text": "Buy tea"}})})
		}},
		{"an item gone", less, func() {
			one.here(sharesAdmin, "slackLists.items.delete", map[string]string{"list_id": one.list, "id": items[1].ID})
		}},
		{"the list's name", more, func() {
			one.here(sharesAdmin, "slackLists.update", map[string]string{"id": one.list, "name": "Chores"})
		}},
	} {
		step.do()
		now := stands()
		change := nothing
		if now.Reach != last.Reach {
			change = less
		} else if now.Mark != last.Mark {
			change = more
		}
		if change != step.change {
			t.Errorf("%s changes %s, not %s", step.what, change, step.change)
		}
		last = now
	}
	after, _ := one.pack(false)
	if string(after) == string(before) {
		t.Fatal("packed again it is as it was")
	}
	// A canvas deleted, whose tab goes with it, is no more to be had at once.
	one.here(sharesAdmin, "canvases.delete", map[string]string{"canvas_id": canvas})
	if now := stands(); now.Reach == last.Reach {
		t.Fatal("a canvas deleted, as much of it is said to be had")
	}
	// No one on the web sees a channel.
	if _, err := one.from.BringIn().Pack(ctx, bringin.Packing{By: account.Identity{UserID: sharesAdmin}, Thing: one.thing(), Public: true}); refusedCode(err) != "not_public" {
		t.Fatalf("a channel no one on the web sees was packed for them (%v)", err)
	}
	// One who may share it no more has it give nothing.
	one.here(sharesAdmin, "admin.rules.set", map[string]string{"rules": `{"public_file_sharing":false}`})
	if _, err := one.from.BringIn().Stands(ctx, account.Identity{UserID: sharesAdmin}, one.thing()); refusedCode(err) == "" {
		t.Fatalf("links to its files shut, it stands (%v)", err)
	}
}

func fileOf(t *testing.T, data *store.Store, id string) store.File {
	t.Helper()
	file, err := data.FileByID(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

// Closed to others, or to whoever shares it, a channel has less to give, though
// the same would be packed of it.
func TestChannelStandsAsClosed(t *testing.T) {
	one := channelToShare(t)
	stands := func() bringin.Standing {
		t.Helper()
		standing, err := one.from.BringIn().Stands(context.Background(), account.Identity{UserID: sharesAdmin}, one.thing())
		if err != nil {
			t.Fatal(err)
		}
		return standing
	}
	last := stands()
	for _, step := range []struct {
		name, method string
		asks         map[string]string
	}{
		{"left by whoever shares it", "conversations.leave", map[string]string{"channel": one.channel}},
		{"come back to", "conversations.join", map[string]string{"channel": one.channel}},
		{"made private", "admin.conversations.convertToPrivate", map[string]string{"channel_id": one.channel}},
		{"archived", "conversations.archive", map[string]string{"channel": one.channel}},
	} {
		one.here(sharesAdmin, step.method, step.asks)
		after := stands()
		if after.Reach == last.Reach || after.Mark == last.Mark {
			t.Errorf("%s: reach another %v, mark another %v", step.name, after.Reach != last.Reach, after.Mark != last.Mark)
		}
		last = after
	}
}
