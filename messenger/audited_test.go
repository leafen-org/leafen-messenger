package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/account"
)

// TestAuditLogSaysWhatWasDone does one thing of each kind and reads the record
// it left, as the owner's page and the Audit Logs API both have it: by the
// API's name, of whom it was done to and by, a setting with what it was and is;
// doing nothing leaves none, and no record holds what someone wrote.
func TestAuditLogSaysWhatWasDone(t *testing.T) {
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	named := map[string]account.Account{}
	routes, service := serverChecked(t, func(checks *account.Checks) {
		checks.Accounts = func(_ context.Context, asked account.AccountsWanted) ([]account.Account, error) {
			found := []account.Account{}
			for _, id := range asked.IDs {
				if one, known := named[id]; known {
					found = append(found, one)
				}
			}
			return found, nil
		}
	})
	team := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "a workspace")["team"].(string)
	ids := map[string]string{}
	for _, who := range []string{admin, member, third} {
		ids[who] = ok(t, call(t, routes, who, "auth.test", nil), "auth.test")["user_id"].(string)
	}
	seen := map[string]bool{}
	// left are the records new since it was asked last: "action|who did it|to what|details", the oldest first.
	left := func() []string {
		t.Helper()
		said := []string{}
		for _, one := range ok(t, call(t, routes, admin, "admin.logs.list", map[string]string{"limit": "500"}), "the log")["entries"].([]any) {
			entry := one.(map[string]any)
			if seen[entry["id"].(string)] {
				continue
			}
			seen[entry["id"].(string)] = true
			entity := entry["entity"].(map[string]any)
			about, _ := entity[entity["type"].(string)].(map[string]any)
			actor, _ := entry["actor"].(map[string]any)["user"].(map[string]any)
			details, _ := json.Marshal(entry["details"])
			by, _ := actor["id"].(string)
			said = append(said, strings.Join([]string{entry["action"].(string), by, about["id"].(string), string(details)}, "|"))
		}
		slices.Reverse(said)
		return said
	}
	left()
	do := func(who, method string, args map[string]string) map[string]any {
		t.Helper()
		return ok(t, call(t, routes, who, method, args), method)
	}
	// leaves wants the records of what was just done to begin so, each with the words after "~" in it.
	leaves := func(what string, want ...string) {
		t.Helper()
		got := left()
		if len(got) != len(want) {
			t.Fatalf("%s left %q, not %q", what, got, want)
		}
		for at, one := range want {
			start, within, _ := strings.Cut(one, "~")
			if !strings.HasPrefix(got[at], start) || !strings.Contains(got[at], within) {
				t.Fatalf("%s left %q, not %q", what, got[at], one)
			}
		}
	}
	a, m := ids[admin], ids[member]
	open := do(admin, "conversations.create", map[string]string{"name": "plans"})["channel"].(map[string]any)["id"].(string)
	leaves("a channel", "channel_created|"+a+"|"+open)
	do(member, "conversations.join", map[string]string{"channel": open})
	leaves("joining", "user_channel_join|"+m+"|"+open)
	do(member, "conversations.leave", map[string]string{"channel": open})
	leaves("leaving", "user_channel_leave|"+m+"|"+open)
	do(admin, "admin.conversations.convertToPrivate", map[string]string{"channel_id": open})
	leaves("made private", "public_channel_converted_to_private|"+a+"|"+open)

	do(member, "canvases.create", map[string]string{"title": "Plan", "document_content": `{"type":"markdown","markdown":"SYNTHETIC WORDS"}`})
	leaves("a canvas", "canvas_created|"+m)
	list := do(member, "slackLists.create", map[string]string{"name": "Tasks"})["list_id"].(string)
	leaves("a list", "list_created|"+m+"|"+list)
	do(member, "slackLists.access.set", map[string]string{"list_id": list, "access_level": "write", "user_ids": ids[third]})
	leaves("a list given", "list_access_added|"+m+"|"+list+`|~"new_value":"write"`)
	workflow := do(member, "workflows.create", map[string]string{"title": "Requests"})["workflow_id"].(string)
	leaves("a workflow", "workflow_created|"+m+"|"+workflow)
	do(member, "workflows.delete", map[string]string{"workflow_id": workflow})
	leaves("a workflow deleted", "workflow_deleted|"+m+"|"+workflow)

	group := do(admin, "usergroups.create", map[string]string{"name": "Design", "handle": "design"})["usergroup"].(map[string]any)["id"].(string)
	leaves("a user group", "usergroup_created|"+a+"|"+group)
	do(admin, "usergroups.users.update", map[string]string{"usergroup": group, "users": m})
	leaves("put in a user group", "user_added_to_usergroup|"+a+"|"+group+"|~"+m)

	// Settings, each by its name; the same given again changes nothing.
	for _, apps := range []string{"admins", "admins"} {
		do(admin, "admin.rules.set", map[string]string{"rules": `{"apps":"` + apps + `"}`})
	}
	leaves("who may put in apps, twice", "pref.app_whitelist_enabled|"+a+"|"+team+`|{"new_value":true,"previous_value":false}`)
	do(admin, "admin.settings.set", map[string]string{"settings": `{"dnd_start_hour":"20:00","custom_username_policy":"First and last name"}`})
	got := left()
	if len(got) != 2 || !slices.ContainsFunc(got, func(one string) bool {
		return strings.HasPrefix(one, "pref.dnd_start_hour|") && strings.Contains(one, `"20:00"`)
	}) {
		t.Fatalf("two settings: %q", got)
	}
	first := do(admin, "conversations.create", map[string]string{"name": "start"})["channel"].(map[string]any)["id"].(string)
	left()
	do(admin, "admin.teams.settings.setDefaultChannels", map[string]string{"team_id": team, "channel_ids": first})
	leaves("where people begin", "pref.enterprise_default_channels|"+a+"|"+team+`|~"new_value":[{"id":"`+first+`","name":"start"}`)

	// Logins, as the server tells of them, and an address it changed.
	for news, want := range map[account.SignInNews]string{account.SignedIn: "user_login", account.SignInRefused: "user_login_failed", account.SignedOut: "user_logout"} {
		service.SignInNews(t.Context(), member, news, time.Now())
		leaves(string(news), want+"|"+m+"|"+m+"|{}")
	}
	service.SignInNews(t.Context(), "stranger00000009", account.SignInRefused, time.Now())
	leaves("a stranger's login")
	for _, address := range []string{"one@example.test", "other@example.test"} {
		named[member] = account.Account{UserID: member, Name: "Member", Email: address}
		service.AccountChanged(t.Context(), member)
	}
	leaves("an address changed", "user_email_updated||"+m+`|~"new_value":"other@example.test","previous_value":"one@example.test"`)

	// Only an owner reads the log.
	for _, who := range []string{member, third} {
		if answer := call(t, routes, who, "admin.logs.list", nil); answer["ok"] == true {
			t.Fatalf("the log read by %s: %v", who, answer)
		}
	}
	entries, _ := json.Marshal(do(admin, "admin.logs.list", map[string]string{"limit": "500"})["entries"])
	if strings.Contains(string(entries), "SYNTHETIC WORDS") {
		t.Fatal("a record holds what someone wrote")
	}
}

// TestAuditLogHasAWorkflowsWebAddress has an address that starts a workflow
// from outside in the log as it is first given out and each time it is made
// anew, never the address, nor what of it is secret.
func TestAuditLogHasAWorkflowsWebAddress(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	channel := channelOf(t, routes, member, "alerts")
	hook, published := workflowOf(t, routes, member, "Alerts", map[string]any{"type": "webhook"}, step("say", "send_channel", map[string]any{"channel": channel, "message": words("Hi")}))
	addresses := []string{published["webhook"].(string)}
	again := ok(t, call(t, routes, member, "workflows.update", map[string]string{"workflow_id": hook, "new_webhook": "true"}), "another address")
	addresses = append(addresses, again["webhook"].(string))
	ok(t, call(t, routes, member, "workflows.publish", map[string]string{"workflow_id": hook}), "published again")
	workflowOf(t, routes, member, "By a link", map[string]any{"type": "link"}, step("say", "send_channel", map[string]any{"channel": channel, "message": words("Hi")}))

	entries := ok(t, call(t, routes, admin, "admin.logs.list", map[string]string{"kinds": "workflow", "limit": "100"}), "the log")["entries"].([]any)
	said, replaced := []string{}, []any{}
	for _, one := range slices.Backward(entries) {
		entry := one.(map[string]any)
		if entry["action"] != "workflow_webhook_added" {
			continue
		}
		if by := entry["actor"].(map[string]any)["user"].(map[string]any)["id"]; by != ids[member] {
			t.Fatalf("the address made by %v", by)
		}
		said = append(said, entry["entity"].(map[string]any)["workflow"].(map[string]any)["id"].(string))
		replaced = append(replaced, entry["details"].(map[string]any)["replaced"])
	}
	if !slices.Equal(said, []string{hook, hook}) || replaced[0] != false || replaced[1] != true {
		t.Fatalf("the addresses in the log: %v %v", said, replaced)
	}
	whole, _ := json.Marshal(entries)
	for _, address := range addresses {
		for _, part := range strings.Split(strings.TrimPrefix(address, Prefix+"triggers/"), "/") {
			if strings.Contains(string(whole), part) {
				t.Fatalf("the log holds a part of an address")
			}
		}
	}
}

// TestAuditLogSaysWhoMayStartAWorkflow has a change of who may start a workflow
// say whom it was for and whom it is for now, by name, whether an app's token
// or the workflow's manager made it, and one that changed nothing left out.
func TestAuditLogSaysWhoMayStartAWorkflow(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	manifest := `{"_metadata":{"major_version":2},"display_information":{"name":"Starter"},"features":{"bot_user":{"display_name":"starter"}},"oauth_config":{"scopes":{"bot":["triggers:write"]}},
		"workflows":{"go":{"title":"Go","description":"x","input_parameters":{"properties":{},"required":[]},"steps":[{"id":"0","function_id":"#/functions/take","inputs":{}}]}},
		"functions":{"take":{"title":"Take","description":"x","input_parameters":{"properties":{},"required":[]},"output_parameters":{"properties":{},"required":[]}}},
		"settings":{"socket_mode_enabled":true,"event_subscriptions":{"bot_events":["function_executed"]}}}`
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": manifest}), "create")["app_id"].(string)
	bot := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	made := ok(t, asToken(t, routes, bot, "workflows.triggers.create", map[string]any{"type": "shortcut", "name": "By an app", "workflow": "#/workflows/go"}), "trigger")["trigger"].(map[string]any)["id"]
	change := func(how string, args map[string]any) {
		args["trigger_id"] = made
		ok(t, asToken(t, routes, bot, "workflows.triggers.permissions."+how, args), how)
	}
	change("set", map[string]any{"permission_type": "everyone"})
	change("set", map[string]any{"permission_type": "named_entities", "user_ids": ids[member]})
	change("add", map[string]any{"user_ids": ids[admin]})
	change("add", map[string]any{"user_ids": ids[admin]})
	change("remove", map[string]any{"user_ids": ids[member]})
	channel := channelOf(t, routes, member, "starts")
	own, _ := workflowOf(t, routes, member, "Own", map[string]any{"type": "link"}, step("say", "send_channel", map[string]any{"channel": channel, "message": words("Hi")}))
	ok(t, call(t, routes, member, "workflows.update", map[string]string{"workflow_id": own, "usable": "managers"}), "for its managers")

	said := []string{}
	reach := func(value any) string {
		kept := value.(map[string]any)
		names := []string{}
		people, _ := kept["users"].([]any)
		for _, one := range people {
			names = append(names, one.(map[string]any)["name"].(string))
		}
		slices.Sort(names)
		return strings.TrimSpace(kept["permission_type"].(string) + " " + strings.Join(names, "+"))
	}
	for _, one := range slices.Backward(ok(t, call(t, routes, admin, "admin.logs.list", map[string]string{"kinds": "workflow", "limit": "100"}), "the log")["entries"].([]any)) {
		entry := one.(map[string]any)
		if how, is := strings.CutPrefix(entry["action"].(string), "workflow_trigger_permission_"); is {
			details := entry["details"].(map[string]any)
			said = append(said, how+": "+reach(details["previous_value"])+" > "+reach(details["new_value"]))
		}
	}
	want := []string{"set: everyone > named_entities Mo Member", "added: named_entities Mo Member > named_entities Ada Admin+Mo Member",
		"removed: named_entities Ada Admin+Mo Member > named_entities Ada Admin", "set: everyone > app_collaborators"}
	if !slices.Equal(said, want) {
		t.Fatalf("who may start a workflow, in the log: %q", said)
	}
}
