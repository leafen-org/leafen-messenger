package messenger

import (
	"net/http"
	"strconv"
	"testing"
)

// A bot an import brings is what it was where it came from: a workflow's where
// its user says so, or what it wrote does — by its bot's profile, or signed
// with the workflow's own ID, as this messenger's exports have it —, and an
// app's else. One that came as an app's before that was told is a workflow's
// as the same comes again.
func TestImportedWorkflows(t *testing.T) {
	routes, service, _ := listServer(t)
	filesFor(service)
	const admin = "admin00000000001"
	bring := func(users, said string) map[string]bool {
		t.Helper()
		body := packedExport(t, map[string]string{"users.json": users, "general/2023-11-14.json": "[]", "ops/2023-11-14.json": said, "ops/2023-11-15.json": "[]"})
		got := ok(t, call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": "export.zip", "length": strconv.Itoa(len(body))}), "upload url")
		if status, _, words := raw(t, routes, http.MethodPost, got["upload_url"].(string), body); status != http.StatusOK {
			t.Fatalf("the bytes: %d %s", status, words)
		}
		id := ok(t, call(t, routes, admin, "imports.open", map[string]string{"upload_id": got["file_id"].(string)}), "imports.open")["import"].(map[string]any)["id"].(string)
		ok(t, call(t, routes, admin, "imports.start", map[string]string{"import_id": id, "files": "false", "people": "{}"}), "imports.start")
		until(t, "the import", func() bool {
			return ok(t, call(t, routes, admin, "imports.info", map[string]string{"import_id": id}), "imports.info")["import"].(map[string]any)["status"] == "completed"
		})
		found := map[string]bool{}
		for _, one := range ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": "C02OPS"}), "history")["messages"].([]any) {
			message := one.(map[string]any)
			profile, isBot := message["bot_profile"].(map[string]any)
			if !isBot {
				continue
			}
			user := ok(t, call(t, routes, admin, "users.info", map[string]string{"user": message["user"].(string)}), "the bot")["user"].(map[string]any)
			if user["is_workflow_bot"] != profile["is_workflow_bot"] {
				t.Fatalf("told two ways: %v, and by its message %v", user, profile)
			}
			found[message["text"].(string)] = user["is_workflow_bot"].(bool)
		}
		return found
	}
	const (
		person = `{"id":"U03PAT","team_id":"T01OLD","name":"pat","profile":{"real_name":"Pat Left"}}`
		app    = `{"id":"U04BOT","team_id":"T01OLD","name":"buildbot","is_bot":true,"is_workflow_bot":false,"profile":{"real_name":"Build Bot","bot_id":"B01BUILD"}}`
		asked  = `{"id":"U05FLOW","team_id":"T01OLD","name":"requests","is_bot":true,"is_workflow_bot":true,"profile":{"real_name":"Requests","bot_id":"B02FLOW"}}`
		untold = `{"id":"U05FLOW","team_id":"T01OLD","name":"requests","is_bot":true,"profile":{"real_name":"Requests","bot_id":"B02FLOW"}}`
		wrote  = `{"type":"message","subtype":"bot_message","bot_id":"B01BUILD","username":"Build","text":"an app","ts":"1700000100.000100"},
			{"type":"message","subtype":"bot_message","bot_id":"B02FLOW","username":"Requests","text":"a user of its own","ts":"1700000100.000200"},
			{"type":"message","subtype":"bot_message","bot_id":"B04HOOK","username":"Hook","text":"an address","ts":"1700000100.000500"}`
		first  = `{"type":"message","subtype":"bot_message","bot_id":"B03TOLD","username":"Weekly","text":"its profile","ts":"1700000100.000300"}`
		second = `{"type":"message","subtype":"bot_message","bot_id":"B03TOLD","bot_profile":{"name":"Weekly","is_workflow_bot":true},"text":"its profile","ts":"1700000100.000300"},
			{"type":"message","subtype":"bot_message","bot_id":"Wf0OURS","username":"Ours","text":"its own ID","ts":"1700000100.000400"}`
	)
	if got := bring("["+person+","+app+","+untold+"]", "["+wrote+","+first+"]"); len(got) != 4 || got["an app"] || got["a user of its own"] || got["an address"] || got["its profile"] {
		t.Fatalf("where nothing says it: %v", got)
	}
	got := bring("["+person+","+app+","+asked+"]", "["+wrote+","+second+"]")
	if len(got) != 5 || got["an app"] || got["an address"] || !got["a user of its own"] || !got["its profile"] || !got["its own ID"] {
		t.Fatalf("where it is said: %v", got)
	}
}
