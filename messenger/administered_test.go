package messenger

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
)

// TestAnAdministratorLooksAfterTheirWorkspacesChannels has the administrator of
// one workspace of two look for, rename, close, move and enter a private channel
// of the other: it isn't there for them. Those of their own workspace, and those
// the whole organization shares, are; an administrator of the organization has
// every one.
func TestAnAdministratorLooksAfterTheirWorkspacesChannels(t *testing.T) {
	routes, _, ids := listServer(t)
	const boss, admin = "admin00000000001", "member0000000002"
	first := ok(t, call(t, routes, boss, "team.info", nil), "the first")["team"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, boss, "admin.users.setAdmin", map[string]string{"team_id": first, "user_id": ids[admin]}), "an administrator of the first")
	second := ok(t, call(t, routes, boss, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"}), "the second")["team"].(string)
	make := func(name, team string, more map[string]string) string {
		args := map[string]string{"name": name, "is_private": "true", "team_id": team}
		for key, value := range more {
			args[key] = value
		}
		return ok(t, call(t, routes, boss, "conversations.create", args), name)["channel"].(map[string]any)["id"].(string)
	}
	theirs, ours := make("plan-second", second, nil), make("plan-first", first, nil)
	everyone := ok(t, call(t, routes, boss, "admin.conversations.create", map[string]string{"name": "plan-all", "is_private": "false", "org_wide": "true", "team_id": first}), "one of all")["channel_id"].(string)

	seen := func(who string, args map[string]string) map[string]bool {
		t.Helper()
		found := map[string]bool{}
		args["query"], args["team_id"] = "plan-", first
		for _, one := range ok(t, call(t, routes, who, "admin.conversations.search", args), "search")["conversations"].([]any) {
			found[one.(map[string]any)["id"].(string)] = true
		}
		return found
	}
	if got := seen(admin, map[string]string{}); len(got) != 2 || !got[ours] || !got[everyone] {
		t.Errorf("the first's administrator finds %v", got)
	}
	if got := seen(admin, map[string]string{"team_ids": second}); got[theirs] || got[ours] {
		t.Errorf("the first's administrator, asking for the second's, finds %v", got)
	}
	if got := seen(boss, map[string]string{}); len(got) != 3 {
		t.Errorf("the organization's finds %v", got)
	}
	for method, args := range map[string]map[string]string{
		"admin.conversations.rename": {"name": "taken"}, "admin.conversations.archive": {}, "admin.conversations.delete": {}, "admin.conversations.convertToPublic": {},
		"admin.conversations.invite": {"user_ids": ids[admin]}, "admin.conversations.getTeams": {}, "admin.conversations.setTeams": {"target_team_ids": first + "," + second},
		"admin.conversations.getConversationPrefs": {}, "admin.conversations.getCustomRetention": {}, "admin.conversations.removeCustomRetention": {},
	} {
		args["channel_id"] = theirs
		if got := call(t, routes, admin, method, args); got["error"] != "channel_not_found" {
			t.Errorf("%s of the other workspace's: %v", method, got)
		}
	}
	if got := ok(t, call(t, routes, admin, "admin.conversations.bulkMove", map[string]string{"channel_ids": theirs, "target_team_id": first}), "move"); len(got["not_moved_ids"].([]any)) != 1 {
		t.Errorf("the other workspace's is moved: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.conversations.rename", map[string]string{"channel_id": ours, "name": "plan-ours"}), "their own")
	ok(t, call(t, routes, boss, "admin.conversations.rename", map[string]string{"channel_id": theirs, "name": "plan-theirs", "team_id": first}), "the organization's, from the first")

	// A group that starts its people in channels of both keeps the other's while
	// the first's administrator, who isn't shown it, changes their own.
	group := ok(t, call(t, routes, boss, "usergroups.create", map[string]string{"name": "Planners", "handle": "planners"}), "a group")["usergroup"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, boss, "admin.usergroups.addChannels", map[string]string{"usergroup_id": group, "channel_ids": theirs}), "the second's")
	ok(t, call(t, routes, admin, "admin.usergroups.addChannels", map[string]string{"usergroup_id": group, "channel_ids": ours}), "the first's")
	for who, many := range map[string]int{admin: 1, boss: 2} {
		if got := ok(t, call(t, routes, who, "admin.usergroups.listChannels", map[string]string{"usergroup_id": group}), "its channels")["channels"].([]any); len(got) != many {
			t.Errorf("%s is shown %d of the group's channels", who, len(got))
		}
	}
}

// TestAChannelsManagerLooksAfterItsRules has a channel's manager, no
// administrator, read and set its rules and have an agent make it private.
func TestAChannelsManagerLooksAfterItsRules(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, manager, member = "admin00000000001", "member0000000002", "third00000000003"
	channel := ok(t, call(t, routes, manager, "conversations.create", map[string]string{"name": "ours"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, manager, "conversations.invite", map[string]string{"channel": channel, "users": ids[member]}), "invite")
	rules := map[string]string{"channel_id": channel, "prefs": `{"can_archive":{"enabled":false}}`}
	ok(t, call(t, routes, manager, "admin.conversations.setConversationPrefs", rules), "its manager sets them")
	ok(t, call(t, routes, manager, "admin.conversations.getConversationPrefs", rules), "its manager reads them")
	if got := call(t, routes, member, "admin.conversations.setConversationPrefs", rules); got["error"] != "restricted_action" {
		t.Errorf("a member sets them: %v", got)
	}
	if got := asksOf(t, service, manager, "admin.conversations.convertToPrivate", map[string]string{"channel_id": channel}); got != "Make a public channel private · #ours" {
		t.Errorf("their agent makes it private: %q", got)
	}
}

// asksOf is what someone is asked as their agent makes a call.
func asksOf(t *testing.T, service *Service, who, method string, args map[string]string) string {
	t.Helper()
	return theQuestion(t, service, who, method, args).Does
}

// theQuestion is the whole of that question.
func theQuestion(t *testing.T, service *Service, who, method string, args map[string]string) account.AppQuestion {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, Prefix+"api/"+method, strings.NewReader(form(args)))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	asked, err := service.AppQuestion(request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: who, Name: who, SessionID: "s"})), "en")
	if err != nil {
		t.Fatalf("%s: %+v", method, err)
	}
	return asked
}
