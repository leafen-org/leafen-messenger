package messenger

import (
	"encoding/json"
	"testing"
)

// TestBotKinds has each bot told as what it is by users.info and users.list
// alike: an app's an app's, its app here or taken out since; a workflow's
// a workflow's, deleted or not.
func TestBotKinds(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin = "admin00000000001"
	kinds := func() map[string]bool {
		t.Helper()
		found := map[string]bool{}
		for _, one := range ok(t, call(t, routes, admin, "users.list", nil), "users.list")["members"].([]any) {
			person := one.(map[string]any)
			if person["is_bot"] != true || person["id"] == "USLACKBOT" {
				continue
			}
			told := ok(t, call(t, routes, admin, "users.info", map[string]string{"user": person["id"].(string)}), "users.info")["user"].(map[string]any)
			if told["is_workflow_bot"] != person["is_workflow_bot"] {
				t.Fatalf("told two ways: %v and %v", person, told)
			}
			found[person["real_name"].(string)] = person["is_workflow_bot"].(bool)
		}
		return found
	}
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{
		"manifest": `{"display_information":{"name":"Poller"},"features":{"bot_user":{"display_name":"Poller"}},"oauth_config":{"scopes":{"bot":["chat:write"]}}}`}), "an app")["app_id"].(string)
	ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "installed")
	steps, _ := json.Marshal(map[string]any{"trigger": map[string]any{"type": "link"}, "steps": []any{}})
	workflow := ok(t, call(t, routes, admin, "workflows.create", map[string]string{"title": "Requests", "definition": string(steps)}), "a workflow")["workflow_id"].(string)
	want := func(when string) {
		t.Helper()
		got := kinds()
		if flow, there := got["Poller"]; !there || flow {
			t.Fatalf("%s, the app's bot: %v", when, got)
		}
		if !got["Requests"] {
			t.Fatalf("%s, the workflow's bot: %v", when, got)
		}
	}
	want("both here")
	ok(t, call(t, routes, admin, "apps.manifest.delete", map[string]string{"app_id": app}), "the app deleted")
	ok(t, call(t, routes, admin, "workflows.delete", map[string]string{"workflow_id": workflow}), "the workflow deleted")
	want("both gone")
}
