package messenger

import (
	"slices"
	"strings"
	"testing"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// TestAppRequestTold has whoever looks after a workspace's apps told of what a
// member asks for, and no one else; answered by any of them the lines keep who
// said what, and the member is told. Owners choose who looks after the apps,
// and whether members may ask, and only with why.
func TestAppRequestTold(t *testing.T) {
	routes, _, ids := listServer(t)
	const owner, member, third = "admin00000000001", "member0000000002", "third00000000003"
	// told is what the messenger wrote someone, the newest first: its words,
	// and those of the buttons still under them.
	told := func(who string) []string {
		t.Helper()
		own := ok(t, call(t, routes, who, "conversations.open", map[string]string{"users": ids[who]}), "open")["channel"].(map[string]any)["id"].(string)
		lines := []string{}
		for _, one := range ok(t, call(t, routes, who, "conversations.history", map[string]string{"channel": own}), "history")["messages"].([]any) {
			said := asJSON(t, one)
			line := one.(map[string]any)["text"].(string)
			for _, what := range []string{"|approve", "|restrict"} {
				if strings.Contains(said, what) {
					line += what
				}
			}
			lines = append(lines, line)
		}
		return lines
	}
	keep := func(who, set string) map[string]any {
		return call(t, routes, who, "admin.settings.set", map[string]string{"settings": set})
	}
	made := func(name string) map[string]string {
		t.Helper()
		return map[string]string{"app_id": ok(t, call(t, routes, member, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"` + name +
			`"},"features":{"bot_user":{"display_name":"bot"}},"oauth_config":{"scopes":{"bot":["chat:write"]}}}`}), "make the app")["app_id"].(string)}
	}
	asks := func(app map[string]string, why string) map[string]any {
		return call(t, routes, member, "apps.requests.add", map[string]string{"app_id": app["app_id"], "message": why})
	}
	ok(t, call(t, routes, owner, "admin.users.setAdmin", map[string]string{"user_id": ids[third]}), "an administrator")
	ok(t, keep(owner, `{"app_managers":""}`), "its administrators look after them too")
	ok(t, call(t, routes, owner, "admin.rules.set", map[string]string{"rules": `{"apps":"admins"}`}), "rules")

	first := made("First")
	ok(t, asks(first, "For deploys"), "ask")
	for _, who := range []string{owner, third} {
		if got := told(who); len(got) != 1 || !strings.Contains(got[0], "First in Team") || !strings.HasSuffix(got[0], "|approve|restrict") {
			t.Fatalf("what %s is told: %v", who, got)
		}
	}
	if got := told(member); len(got) != 0 {
		t.Fatalf("who asked is told already: %v", got)
	}
	ok(t, call(t, routes, third, "admin.apps.approve", first), "approve")
	for _, who := range []string{owner, third} {
		if got := told(who); len(got) != 1 || strings.Contains(got[0], "|") {
			t.Fatalf("what %s sees once it is answered: %v", who, got)
		}
	}
	if got := told(member); len(got) != 1 || !strings.Contains(got[0], "First") {
		t.Fatalf("who asked is told: %v", got)
	}

	// The owners give it to a member: an administrator has no say of it then.
	if got := keep(third, `{"app_managers":"chosen"}`); got["error"] != "not_an_owner" {
		t.Fatalf("an administrator chooses who looks after the apps: %v", got)
	}
	ok(t, keep(owner, `{"app_managers":"chosen","app_managers_chosen":["`+ids[member]+`"]}`), "choose")
	if prefs := ok(t, call(t, routes, member, "team.prefs.get", nil), "prefs")["prefs"].(map[string]any); prefs["approves_apps"] != true {
		t.Fatalf("the one chosen isn't told so: %v", prefs["approves_apps"])
	}
	for method, args := range map[string]map[string]string{"admin.apps.requests.list": nil, "admin.apps.restrict": first, "admin.rules.set": {"rules": `{"apps":"all"}`}} {
		if got := call(t, routes, third, method, args); got["error"] != "restricted_action" {
			t.Fatalf("%s by an administrator who doesn't look after them: %v", method, got)
		}
	}
	ok(t, call(t, routes, member, "admin.apps.restrict", first), "restrict by the one chosen")
	ok(t, call(t, routes, member, "admin.apps.clearResolution", first), "clear by the one chosen")
	ok(t, keep(owner, `{"app_managers":"chosen","app_managers_chosen":[]}`), "choose nobody")

	second := made("Second")
	ok(t, keep(owner, `{"app_requests_comment":true}`), "ask why")
	if got := asks(second, " "); got["error"] != "message_required" {
		t.Fatalf("asked without why: %v", got)
	}
	ok(t, asks(second, "For tests"), "ask with why")
	if got := told(owner); len(got) != 2 || !strings.HasSuffix(got[0], "|approve|restrict") {
		t.Fatalf("what the owner is told: %v", got)
	}
	if got := told(third); len(got) != 1 {
		t.Fatalf("an administrator who doesn't look after them is told: %v", got)
	}
	// Its maker takes the app away: nothing is left to answer.
	ok(t, call(t, routes, member, "apps.manifest.delete", second), "delete")
	if got := told(owner); strings.Contains(got[0], "|") {
		t.Fatalf("a deleted app's request can be answered: %v", got)
	}
	ok(t, keep(owner, `{"app_requests_allowed":false}`), "no asking")
	if got := asks(made("Third"), "why"); got["error"] != "app_requests_off" {
		t.Fatalf("asked where they may not: %v", got)
	}
}

// TestGuestsAppCommands offers a guest of many channels the apps' commands and
// shortcuts until the workspace keeps its guests to the messenger's own, and
// one of one channel no shortcut.
func TestGuestsAppCommands(t *testing.T) {
	routes, _, ids := listServer(t)
	const owner, guest = "admin00000000001", "third00000000003"
	app := ok(t, call(t, routes, owner, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Deployer"},"features":{"bot_user":{"display_name":"deployer"},
		"slash_commands":[{"command":"/deploy","description":"Deploy","url":"https://app.example.test/run"}],"shortcuts":[{"name":"Deploy","type":"global","callback_id":"go","description":"Deploy"}]},
		"oauth_config":{"scopes":{"bot":["commands"]}},"settings":{"interactivity":{"is_enabled":true,"request_url":"https://app.example.test/act"}}}`}), "make the app")["app_id"].(string)
	ok(t, call(t, routes, owner, "apps.install", map[string]string{"app_id": app}), "install")
	channel := ok(t, call(t, routes, owner, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	of := func(one string) {
		t.Helper()
		ok(t, call(t, routes, owner, "admin.users.setGuest", map[string]string{"user_id": ids[guest], "channel_ids": channel, "is_ultra_restricted": one}), "setGuest")
	}
	offered := func(who string) []int {
		answer := ok(t, call(t, routes, who, "apps.list", nil), "apps.list")
		return []int{len(answer["commands"].([]any)), len(answer["shortcuts"].([]any))}
	}
	picks := func() any {
		return call(t, routes, guest, "apps.shortcuts.run", map[string]string{"app_id": app, "callback_id": "go"})["error"]
	}
	of("true")
	if got := offered(guest); !slices.Equal(got, []int{1, 0}) || picks() != "user_is_restricted" {
		t.Fatalf("a guest of one channel: %v %v", got, picks())
	}
	of("false")
	if got := offered(guest); !slices.Equal(got, []int{1, 1}) || picks() == "user_is_restricted" {
		t.Fatalf("a guest of many channels: %v %v", got, picks())
	}
	ok(t, call(t, routes, owner, "admin.settings.set", map[string]string{"settings": `{"guests_builtin_commands_only":true}`}), "keep them to its own")
	if got := offered(guest); !slices.Equal(got, []int{0, 0}) || picks() != "shortcut_not_found" {
		t.Fatalf("a guest kept to the messenger's own: %v %v", got, picks())
	}
	if got := call(t, routes, guest, "apps.commands.run", map[string]string{"channel": channel, "command": "/deploy"}); got["error"] != "unknown_command" {
		t.Fatalf("a command of a guest kept to its own: %v", got)
	}
	if got := offered(owner); !slices.Equal(got, []int{1, 1}) {
		t.Fatalf("a member's: %v", got)
	}
}

// TestAppsOfNewWorkspaceAreItsOwners: a workspace made now begins with its
// owners alone looking after its apps, until they have its administrators do so
// too; one made before, which says nothing of it, goes on with both.
func TestAppsOfNewWorkspaceAreItsOwners(t *testing.T) {
	routes, service, ids := listServer(t)
	const owner, member, admin = "admin00000000001", "member0000000002", "third00000000003"
	ok(t, call(t, routes, owner, "admin.users.setAdmin", map[string]string{"user_id": ids[admin]}), "an administrator")
	ok(t, call(t, routes, owner, "admin.rules.set", map[string]string{"rules": `{"apps":"admins"}`}), "rules")
	app := map[string]string{"app_id": ok(t, call(t, routes, member, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Deployer"},"features":{"bot_user":{"display_name":"bot"}},"oauth_config":{"scopes":{"bot":["chat:write"]}}}`}),
		"make the app")["app_id"].(string)}
	ok(t, call(t, routes, member, "apps.requests.add", app), "ask")
	looks := func(who string) (told int, may bool) {
		t.Helper()
		own := ok(t, call(t, routes, who, "conversations.open", map[string]string{"users": ids[who]}), "open")["channel"].(map[string]any)["id"].(string)
		lines := ok(t, call(t, routes, who, "conversations.history", map[string]string{"channel": own}), "history")["messages"].([]any)
		return len(lines), call(t, routes, who, "admin.apps.requests.list", nil)["ok"] == true
	}
	if told, may := looks(owner); told != 1 || !may {
		t.Fatalf("its owner: told %d, may answer %v", told, may)
	}
	if told, may := looks(admin); told != 0 || may {
		t.Fatalf("its administrator: told %d, may answer %v", told, may)
	}
	for method, args := range map[string]map[string]string{"admin.apps.approve": app, "admin.settings.set": {"settings": `{"app_managers":""}`}, "admin.rules.set": {"rules": `{"apps":"all"}`}} {
		if got := call(t, routes, admin, method, args); got["ok"] == true {
			t.Fatalf("%s by its administrator: %v", method, got)
		}
	}
	ok(t, call(t, routes, owner, "admin.settings.set", map[string]string{"settings": `{"app_managers":""}`}), "its administrators too")
	if _, may := looks(admin); !may {
		t.Fatal("its administrator, once the owner has them do so")
	}
	ok(t, call(t, routes, owner, "admin.settings.set", map[string]string{"settings": `{"app_managers":"owners"}`}), "its owners alone")
	if _, may := looks(admin); may {
		t.Fatal("its administrator, once the owner has them do so no more")
	}
	// As one made before: with settings of others alone, and with none.
	for _, kept := range []string{`{"stats_only_admins":true}`, ""} {
		if err := service.Data().Write(t.Context(), func(writer *store.Writer) error {
			return writer.SetWorkspaceSetting(workspaceOf(t, service).ID, settingsKey, kept)
		}); err != nil {
			t.Fatal(err)
		}
		if _, may := looks(admin); !may {
			t.Fatalf("its administrator, of one made before with %q", kept)
		}
	}
	ok(t, call(t, routes, admin, "admin.apps.approve", app), "approve")
}
