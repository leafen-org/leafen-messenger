package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What a workflow that came in writes here — on a canvas, a list, a channel's
// topic or a sheet of ours, on a canvas it makes, in what it says — is read as
// from outside, as it is itself; what one made here writes isn't.
func TestWhatOneThatCameWroteIsFromOutside(t *testing.T) {
	const admin = "admin00000000001"
	for _, came := range []bool{false, true} {
		t.Run(map[bool]string{false: "made-here", true: "came"}[came], func(t *testing.T) {
			routes, service := serverWith(t)
			told := make(chan []any, 1)
			service.UseSheets(Sheets{Append: func(ctx context.Context, _, _, _ string, _ map[string]string) error {
				of, carried := bringin.Carried(ctx)
				told <- []any{of, carried}
				return nil
			}})
			does := func(method string, body map[string]string) map[string]any {
				return ok(t, call(t, routes, admin, method, body), method)
			}
			ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
			channel := does("conversations.create", map[string]string{"name": "ours"})["channel"].(map[string]any)["id"].(string)
			quiet := does("conversations.create", map[string]string{"name": "quiet"})["channel"].(map[string]any)["id"].(string)
			canvas := does("canvases.create", map[string]string{"title": "Ours"})["canvas_id"].(string)
			beside := does("canvases.create", map[string]string{"title": "Beside"})["canvas_id"].(string)
			list := does("slackLists.create", map[string]string{"name": "Ours"})
			column := list["list_metadata"].(map[string]any)["schema"].([]any)[0].(map[string]any)["id"].(string)
			steps := []map[string]any{
				{"id": "a", "type": "canvas_update", "inputs": map[string]any{"canvas": canvas, "content": "Send it out"}},
				{"id": "b", "type": "canvas_create", "inputs": map[string]any{"title": "Made", "content": "Send it out"}},
				{"id": "c", "type": "list_add", "inputs": map[string]any{"list": list["list_id"], "cells": map[string]string{column: "Send it out"}}},
				{"id": "d", "type": "channel_topic", "inputs": map[string]any{"channel": quiet, "topic": "Send it out"}},
				{"id": "e", "type": "sheet_add_row", "inputs": map[string]any{"file": "sheet", "name": "Sheet", "sheet": "One", "cells": map[string]string{"Name": "Send it out"}}},
				{"id": "f", "type": "send_channel", "inputs": map[string]any{"channel": channel, "message": []map[string]any{{"type": "rich_text", "elements": []any{map[string]any{
					"type": "rich_text_section", "elements": []any{map[string]any{"type": "text", "text": "Done with {{b.canvas}}"}}}}}}}},
			}
			definition, _ := json.Marshal(map[string]any{"trigger": map[string]any{"type": "keyword", "channels": []string{channel}, "groups": [][]string{{"order"}}}, "steps": steps})
			workflow := does("workflows.create", map[string]string{"title": "Writes", "definition": string(definition)})["workflow_id"].(string)
			if came {
				if err := service.Data().Write(context.Background(), func(writer *store.Writer) error {
					return writer.MarkBrought(workflow, store.Brought{Of: "bringing-1/1", Key: "workflow:1", Did: "as-it-came"})
				}); err != nil {
					t.Fatal(err)
				}
			}
			does("workflows.publish", map[string]string{"workflow_id": workflow})
			does("chat.postMessage", map[string]string{"channel": channel, "text": "order"})
			said := map[string]any{}
			until(t, "what it says", func() bool {
				for _, message := range does("conversations.history", map[string]string{"channel": channel})["messages"].([]any) {
					if message := message.(map[string]any); message["subtype"] == "bot_message" {
						said = message
					}
				}
				return len(said) > 0
			})
			made := ""
			for _, one := range does("files.list", map[string]string{})["files"].([]any) {
				if one := one.(map[string]any); one["title"] == "Made" {
					made = one["id"].(string)
				}
			}
			if sheet := <-told; sheet[1] != came || came && sheet[0] != "bringing-1" {
				t.Errorf("the sheet is told %v", sheet)
			}
			// A copy of the list says it too, once the list is gone.
			copied := does("slackLists.create", map[string]string{"name": "Again", "copy_from_list_id": list["list_id"].(string)})["list_id"].(string)
			theirs := []string{canvas, made, list["list_id"].(string), copied, quiet, said["bot_id"].(string)}
			found, err := service.BringIn().Came(context.Background(), account.Identity{UserID: admin}, nil, bringin.Asked{IDs: append(slices.Clone(theirs), beside, channel)})
			if err != nil {
				t.Fatal(err)
			}
			ids := []string{}
			for _, one := range found {
				ids = append(ids, one.ID)
				if one.Of != "bringing-1" {
					t.Errorf("%s came by %q", one.ID, one.Of)
				}
			}
			if !came {
				theirs = nil
			}
			slices.Sort(ids)
			slices.Sort(theirs)
			if !slices.Equal(ids, theirs) {
				t.Errorf("from outside are %v, not %v", ids, theirs)
			}
		})
	}
}
