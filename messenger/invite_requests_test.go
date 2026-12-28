package messenger

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/delivery"
)

// TestAskedForIsLetIn has an administrator say yes to what was asked for:
// whoever asked to join themselves is in, with nothing to take up; someone who
// came in meanwhile is invited nowhere; and someone deactivated meanwhile stays
// so, which the yes says, until they are activated. An agent's person is asked
// the same.
func TestAskedForIsLetIn(t *testing.T) {
	const admin, member, late, early, asker = "admin00000000001", "member0000000002", "late000000000003", "early00000000004", "asker00000000005"
	called := map[string]string{admin: "Ada Admin", member: "Mo Member", late: "Lena Late", early: "Eli Early", asker: "Asa Asker"}
	mails := map[string]string{early: "eli@example.test", asker: "asa@example.test"}
	routes, service := serverChecked(t, func(checks *account.Checks) {
		onlyAsked(checks)
		checks.InviteAddress = func(_ context.Context, one account.AddressInvitation) (string, error) {
			return "/signup?invite=" + one.ID, nil
		}
		checks.Accounts = func(_ context.Context, wanted account.AccountsWanted) ([]account.Account, error) {
			found := []account.Account{}
			for _, id := range wanted.IDs {
				found = append(found, account.Account{UserID: id, Name: called[id], Email: mails[id]})
			}
			return found, nil
		}
	})
	service.UseDelivery(delivery.New(delivery.Config{Push: &http.Client{}}))
	service.notices.subscribed = func(context.Context, string) (bool, error) { return false, nil }
	service.web.people.joinsByItself = service.web.checks.Administrator
	service.UseServerPeople(func(_ context.Context, _, text string, _ int) ([]ServerPerson, error) {
		found := []ServerPerson{}
		for id, name := range called {
			if strings.HasPrefix(strings.ToLower(name), text) {
				found = append(found, ServerPerson{ID: id, Name: name, Email: mails[id]})
			}
		}
		return found, nil
	})
	as := func(who, method string, args map[string]string) map[string]any {
		t.Helper()
		return callWith(t, routes, who, mails[who], method, args)
	}
	team := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team", "team_discoverability": "open"}), "create")["team"].(string)
	come := func(who string) string {
		t.Helper()
		ok(t, as(who, "workspaces.join", map[string]string{"team_id": team}), "join")
		return ok(t, as(who, "auth.test", nil), "auth.test")["user_id"].(string)
	}
	come(member)
	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"invites":"admins"}`}), "administrators invite")
	ok(t, call(t, routes, member, "users.invites.send", map[string]string{"accounts": late}), "asks for one with no address")
	ok(t, call(t, routes, member, "users.invites.send", map[string]string{"emails": mails[early]}), "asks for an address")
	gone := come(late)
	come(early)
	ok(t, call(t, routes, admin, "admin.users.deactivate", map[string]string{"user_id": gone}), "deactivate")
	ok(t, call(t, routes, admin, "admin.teams.settings.setDiscoverability", map[string]string{"team_id": team, "discoverability": "invite_only"}), "by request")

	// What they find of the workspace says whether they wait.
	place := func() map[string]any {
		t.Helper()
		return ok(t, as(asker, "workspaces.list", nil), "workspaces.list")["teams"].([]any)[0].(map[string]any)
	}
	waits := func() map[string]string {
		t.Helper()
		found := map[string]string{}
		for _, raw := range ok(t, call(t, routes, admin, "admin.inviteRequests.list", nil), "requests")["invite_requests"].([]any) {
			one := raw.(map[string]any)
			account, _ := one["account"].(string)
			found[cmpOr(account, one["email"].(string))] = one["id"].(string)
		}
		return found
	}
	if place()["requested"] != false {
		t.Fatalf("nothing is asked yet: %v", place())
	}
	ok(t, as(asker, "workspaces.request", map[string]string{"team_id": team}), "asks to join")
	if place()["requested"] != true {
		t.Fatalf("a request that waits: %v", place())
	}
	ok(t, call(t, routes, admin, "admin.inviteRequests.deny", map[string]string{"invite_request_id": waits()[mails[asker]]}), "deny")
	if now := place(); now["requested"] != false || now["is_member"] != false {
		t.Fatalf("a request denied: %v", now)
	}
	ok(t, as(asker, "workspaces.request", map[string]string{"team_id": team}), "asks again")

	asked := waits()
	yes := func(whom string) map[string]string { return map[string]string{"invite_request_id": asked[whom]} }
	for whom, want := range map[string]string{mails[asker]: "They are in at once", mails[early]: "came in since"} {
		if got := theQuestion(t, service, admin, "admin.inviteRequests.approve", yes(whom)).Details; !strings.Contains(strings.Join(got, "\n"), want) {
			t.Errorf("the yes to %s asks: %q", whom, got)
		}
	}
	for _, whom := range []string{mails[asker], mails[early]} {
		if got := ok(t, call(t, routes, admin, "admin.inviteRequests.approve", yes(whom)), "approve"); got["added"] != true || got["link"] != nil {
			t.Errorf("the yes to %s: %v", whom, got)
		}
	}
	if now := place(); now["is_member"] != true || now["requested"] != false {
		t.Errorf("who asked to join isn't in: %v", now)
	}
	if left := ok(t, call(t, routes, admin, "users.invites.list", nil), "invitations")["invites"].([]any); len(left) != 0 {
		t.Errorf("invitations nobody needs: %v", left)
	}

	if got := call(t, routes, admin, "admin.inviteRequests.approve", yes(late)); got["error"] != "user_disabled" {
		t.Errorf("the yes to one deactivated: %v", got)
	}
	if info := ok(t, call(t, routes, admin, "users.info", map[string]string{"user": gone}), "users.info")["user"].(map[string]any); info["deleted"] != true || waits()[late] == "" {
		t.Errorf("one deactivated comes back by a request: %v", info["deleted"])
	}
	ok(t, call(t, routes, admin, "admin.users.restore", map[string]string{"user_id": gone}), "activate")
	ok(t, call(t, routes, admin, "admin.inviteRequests.approve", yes(late)), "approve one activated")
	if left := waits(); len(left) != 0 {
		t.Errorf("requests answered that wait: %v", left)
	}
}
