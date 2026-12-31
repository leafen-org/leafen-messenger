package messenger

import (
	"testing"
)

// Someone in two workspaces goes by the rules of the one a thing stands in, not
// by their first one's, whichever of the two keeps more from them: what they said
// in a channel, a file, a canvas and a list there. What stands in none, a direct
// message, goes by all of theirs: what any of them keeps from them is kept.
func TestRulesHoldWhereThingsStand(t *testing.T) {
	const strictRules, strictSettings = `{"edits":0,"deletes":"admins","public_file_sharing":false}`,
		`{"canvas_history_enabled":false,"canvas_printing_enabled":false,"canvas_restricted_sharing":true,"lists_enabled":false,"list_restricted_sharing":true}`
	for name, strict := range map[string]int{"the first keeps more": 0, "the second keeps more": 1} {
		t.Run(name, func(t *testing.T) {
			routes, service := serverWith(t)
			filesFor(service)
			const admin, member = "admin00000000001", "member0000000002"
			teams := []string{}
			for _, team := range []string{"team", "second"} {
				teams = append(teams, ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": team, "team_domain": team}), team)["team"].(string))
			}
			who := ok(t, call(t, routes, member, "auth.test", nil), "who")
			theirs := who["user_id"].(string)
			ok(t, call(t, routes, admin, "admin.users.assign", map[string]string{"team_id": teams[1], "user_id": theirs}), "in the second")
			if who["team_id"] != teams[0] {
				t.Fatalf("the member's first workspace: %v", who)
			}
			ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"team_id": teams[strict], "rules": strictRules}), "rules")
			ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"team_id": teams[strict], "settings": strictSettings}), "settings")

			for at, team := range teams {
				kept := at == strict
				is := func(what, method string, args map[string]string, refusal string) {
					t.Helper()
					got := call(t, routes, member, method, args)
					if kept && got["error"] != refusal || !kept && got["ok"] != true {
						t.Errorf("%s where it is kept from them (%v): %v", what, kept, got)
					}
				}
				channel := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans", "team_id": team}), "a channel")["channel"].(map[string]any)["id"].(string)
				ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": channel}), "join")

				said := ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": channel, "text": "one"}), "said")["ts"].(string)
				is("changing what they said", "chat.update", map[string]string{"channel": channel, "ts": said, "text": "two"}, "edit_window_closed")
				is("deleting it", "chat.delete", map[string]string{"channel": channel, "ts": said}, "restricted_action")

				file := uploadFor(t, routes, "notes.txt", func(method string, args map[string]string) map[string]any {
					return call(t, routes, member, method, args)
				})
				ok(t, call(t, routes, member, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + file + `"}]`, "channel_id": channel}), "sent")
				is("a link to a file for anyone", "files.sharedPublicURL", map[string]string{"file": file}, "not_allowed")

				canvas := ok(t, call(t, routes, admin, "canvases.create", map[string]string{"title": "Plan", "document_content": `{"type":"markdown","markdown":"# One"}`}), "canvas")["canvas_id"].(string)
				ok(t, call(t, routes, admin, "canvases.access.set", map[string]string{"canvas_id": canvas, "access_level": "write", "channel_ids": channel}), "given")
				is("a canvas's versions", "canvases.versions.list", map[string]string{"canvas_id": canvas}, "restricted_action")
				is("sharing another's canvas", "canvases.access.set", map[string]string{"canvas_id": canvas, "access_level": "read", "channel_ids": channel}, "restricted_action")
				info := ok(t, call(t, routes, member, "canvases.info", map[string]string{"canvas_id": canvas}), "info")["canvas"].(map[string]any)
				if info["can_print"] != !kept || info["can_see_versions"] != !kept || info["kept_to_owner"] != kept {
					t.Errorf("what the canvas says is theirs to do (kept %v): %v", kept, info)
				}

				list := ok(t, call(t, routes, admin, "slackLists.create", map[string]string{"name": "Tasks", "team_id": teams[1-strict]}), "list")["list_id"].(string)
				ok(t, call(t, routes, admin, "slackLists.access.set", map[string]string{"list_id": list, "access_level": "write", "channel_ids": channel, "team_id": teams[1-strict]}), "given")
				is("an item in a list", "slackLists.items.create", map[string]string{"list_id": list}, "restricted_action")
				for method, args := range map[string]map[string]string{"slackLists.create": {"name": "Mine"}, "slackLists.import": {"name": "Mine", "csv": "Task\nOne"}} {
					args["team_id"] = team
					is("a list of their own by "+method, method, args, "restricted_action")
				}
				is("a list made for the channel", "slackLists.create", map[string]string{"name": "Ours", "channel_id": channel}, "restricted_action")
				about := ok(t, call(t, routes, member, "slackLists.info", map[string]string{"list_id": list}), "info")
				if about["kept_to_owner"] != kept {
					t.Errorf("whether the list's owner alone shares it (kept %v): %v", kept, about)
				}
			}

			// A list made for no workspace said is in none.
			if got := call(t, routes, member, "slackLists.create", map[string]string{"name": "Mine"}); got["error"] != "restricted_action" {
				t.Errorf("a list of no workspace's: %v", got)
			}

			// A direct message is no workspace's.
			talk := ok(t, call(t, routes, member, "conversations.open", map[string]string{"users": theirs}), "to oneself")["channel"].(map[string]any)["id"].(string)
			said := ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": talk, "text": "one"}), "said")["ts"].(string)
			for method, refusal := range map[string]string{"chat.update": "edit_window_closed", "chat.delete": "restricted_action"} {
				if got := call(t, routes, member, method, map[string]string{"channel": talk, "ts": said, "text": "two"}); got["error"] != refusal {
					t.Errorf("%s in a direct message: %v", method, got)
				}
			}
		})
	}
}
