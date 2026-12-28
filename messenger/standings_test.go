package messenger

import (
	"testing"

	"leafen.org/leafen/internal/account"
)

// TestStandings says who is one of the messenger's people, who its guest
// and who neither, and that its version changes as they do and not else.
func TestStandings(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	plans := channelOf(t, routes, admin, "plans")
	standings := service.Standings()
	version := func() string {
		t.Helper()
		now, err := standings.Version(t.Context())
		if err != nil || now == "" {
			t.Fatalf("the version: %q %v", now, err)
		}
		return now
	}
	stands := func(want map[string]account.Standing) {
		t.Helper()
		got, err := standings.Of(t.Context(), []string{admin, member, third, "nobody0000000004"})
		if err != nil || len(got) != len(want) {
			t.Fatalf("how they stand: %v %v, not %v", got, err, want)
		}
		for id, standing := range want {
			if got[id] != standing {
				t.Fatalf("%s: %q, not %q", id, got[id], standing)
			}
		}
	}
	stands(map[string]account.Standing{admin: account.StandsAsMember, member: account.StandsAsMember, third: account.StandsAsMember})
	first := version()
	ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": channelOf(t, routes, member, "other"), "text": "Hi"}), "post")
	if version() != first {
		t.Fatal("a message changed the version")
	}
	ok(t, call(t, routes, admin, "admin.users.setGuest", map[string]string{"user_id": ids[third], "channel_ids": plans}), "a guest")
	stands(map[string]account.Standing{admin: account.StandsAsMember, member: account.StandsAsMember, third: account.StandsAsGuest})
	second := version()
	ok(t, call(t, routes, admin, "admin.users.remove", map[string]string{"user_id": ids[member]}), "one leaves")
	stands(map[string]account.Standing{admin: account.StandsAsMember, third: account.StandsAsGuest})
	if third := version(); first == second || second == third {
		t.Fatalf("the versions: %s %s %s", first, second, third)
	}
}

// TestCameAlone says who is a member only by having come by themselves into an
// open workspace: not someone put in or invited, nor someone whose role an
// administrator gave since, nor one whose address the workspace lets in.
func TestCameAlone(t *testing.T) {
	routes, service := serverWith(t)
	service.web.people.joinsByItself = service.web.checks.Administrator
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	team := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team", "team_discoverability": "open"}), "create")["team"].(string)
	ok(t, call(t, routes, admin, "conversations.list", nil), "the administrator in")
	alone := func(what string, want ...string) {
		t.Helper()
		got, err := service.Standings().Alone(t.Context(), []string{admin, member, third, "nobody0000000004"})
		if err != nil || len(got) != len(want) {
			t.Fatalf("%s: %v %v, not %v", what, got, err, want)
		}
		for _, id := range want {
			if !got[id] {
				t.Fatalf("%s: %v, not %v", what, got, want)
			}
		}
	}
	alone("before anyone comes")
	ok(t, call(t, routes, member, "workspaces.join", map[string]string{"team_id": team}), "one comes")
	ok(t, callWith(t, routes, third, "tess@partner.test", "workspaces.join", map[string]string{"team_id": team}), "another")
	alone("both by themselves", member, third)
	ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"signup_by_domain":true,"signup_domains":["partner.test"]}`}), "domains")
	alone("one whose address is on the list", member)
	who := ok(t, call(t, routes, member, "auth.test", nil), "who")["user_id"].(string)
	// The server turning their account off, or on again, lets no one in.
	data := service.Data()
	users, err := data.AccountsOn(t.Context(), []string{member})
	if err != nil {
		t.Fatal(err)
	}
	for _, on := range []bool{false, true} {
		if err := service.web.accountTurned(t.Context(), data, users[member], on); err != nil {
			t.Fatal(err)
		}
		alone(map[bool]string{false: "one whose account is off", true: "one whose account is on again"}[on], member)
	}
	ok(t, call(t, routes, admin, "admin.users.remove", map[string]string{"team_id": team, "user_id": who}), "taken out")
	alone("one taken out")
	ok(t, call(t, routes, admin, "admin.users.assign", map[string]string{"team_id": team, "user_id": who}), "had back")
	alone("one an administrator had back")
}
