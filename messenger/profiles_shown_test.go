package messenger

import (
	"context"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"leafen.org/leafen/internal/account"
)

// TestProfilesAreToldAsShown has a person of two workspaces read someone of
// both, the second of which shows no email address, phone number or start date:
// by every method that answers people, named there and in no workspace, they
// aren't told; named in the first, they are. The live line carries none of
// them. One's own profile, an administrator's list of the members and an app
// let read addresses are told them.
func TestProfilesAreToldAsShown(t *testing.T) {
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	const address = "mo@example.test"
	routes, _, ids := listServerChecked(t, func(checks *account.Checks) {
		checks.Accounts = func(_ context.Context, wanted account.AccountsWanted) ([]account.Account, error) {
			found := []account.Account{}
			for _, id := range wanted.IDs {
				found = append(found, account.Account{UserID: id, Name: map[string]string{member: "Mo"}[id], Email: map[string]string{member: address}[id]})
			}
			return found, nil
		}
	})
	first := ok(t, call(t, routes, admin, "team.info", nil), "the first")["team"].(map[string]any)["id"].(string)
	second := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"}), "the second")["team"].(string)
	for _, who := range []string{member, third} {
		ok(t, call(t, routes, admin, "admin.users.assign", map[string]string{"team_id": second, "user_id": ids[who]}), "into the second")
	}
	by := func(who, method string, args map[string]string) map[string]any {
		t.Helper()
		return ok(t, callWith(t, routes, who, map[string]string{member: address}[who], method, args), method)
	}
	set := func(team, value string) {
		t.Helper()
		ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"team_id": team, "settings": value}), "settings")
	}
	by(member, "users.profile.set", map[string]string{"profile": `{"phone":"+82 10 0000 0000","start_date":"2026-01-02"}`})
	set(first, `{"display_phone_numbers":true}`)
	set(second, `{"display_email_addresses":"none","display_phone_numbers":false,"profile_hidden":["start_date"]}`)

	profileOf := func(person any) map[string]any { return person.(map[string]any)["profile"].(map[string]any) }
	among := func(people any) map[string]any {
		t.Helper()
		for _, one := range people.([]any) {
			if one.(map[string]any)["id"] == ids[member] {
				return one.(map[string]any)
			}
		}
		t.Fatalf("not among %v", people)
		return nil
	}
	reads := map[string]func(who, team string) map[string]any{
		"users.info": func(who, team string) map[string]any {
			return profileOf(by(who, "users.info", map[string]string{"user": ids[member], "team_id": team})["user"])
		},
		"users.infos": func(who, team string) map[string]any {
			return profileOf(among(by(who, "users.infos", map[string]string{"users": ids[member], "team_id": team})["users"]))
		},
		"users.list": func(who, team string) map[string]any {
			return profileOf(among(by(who, "users.list", map[string]string{"team_id": team})["members"]))
		},
		"users.profile.get": func(who, team string) map[string]any {
			return profileOf(by(who, "users.profile.get", map[string]string{"user": ids[member], "team_id": team}))
		},
		"users.lookupByEmail": func(who, team string) map[string]any {
			return profileOf(by(who, "users.lookupByEmail", map[string]string{"email": address, "team_id": team})["user"])
		},
	}
	for method, read := range reads {
		for team, shown := range map[string]bool{first: true, second: false, "": false} {
			for _, who := range []string{third, admin} {
				said := read(who, team)
				if got := said["email"] == address && said["phone"] != "" && said["start_date"] != ""; got != shown {
					t.Errorf("%s in %q by %s: %v", method, team, who, said)
				}
				if !shown && (said["email"] != "" || said["phone"] != "" || said["start_date"] != "") {
					t.Errorf("%s in %q by %s tells what isn't shown: %v", method, team, who, said)
				}
			}
			if said := read(member, team); said["email"] != address || said["phone"] == "" {
				t.Errorf("%s in %q of oneself: %v", method, team, said)
			}
		}
	}
	// An agent finds someone by an address that isn't shown by the whole of it
	// alone, as a person does, and isn't told it.
	brief := func(team, query string) []any {
		return ok(t, call(t, routes, third, "users.list", map[string]string{"brief": "true", "query": query, "team_id": team}), "brief")["members"].([]any)
	}
	if got := brief("", address[:len(address)-1]); len(got) != 0 {
		t.Errorf("found by a part of an address not shown: %v", got)
	}
	if got := brief("", address); len(got) != 1 || got[0].(map[string]any)["id"] != ids[member] || got[0].(map[string]any)["email"] != nil {
		t.Errorf("found by the whole of an address not shown: %v", got)
	}
	if got := brief(first, address[:len(address)-1]); len(got) != 1 || got[0].(map[string]any)["email"] != address {
		t.Errorf("found by an address the first shows: %v", got)
	}
	// Someone of the second alone is found by theirs with no workspace named, too.
	ok(t, call(t, routes, admin, "admin.users.remove", map[string]string{"team_id": first, "user_id": ids[member]}), "out of the first")
	if got := by(third, "users.lookupByEmail", map[string]string{"email": address})["user"].(map[string]any); got["id"] != ids[member] || profileOf(got)["email"] != "" {
		t.Errorf("of the second alone, found by the address: %v", got)
	}
	// Picked by name to be invited into another workspace, they come into it,
	// and their address isn't told the inviter by the answer or their invitations.
	other := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Other", "team_domain": "other"}), "another")["team"].(string)
	ok(t, call(t, routes, admin, "admin.users.assign", map[string]string{"team_id": other, "user_id": ids[third]}), "into another")
	sent := by(third, "users.invites.send", map[string]string{"team_id": other, "accounts": member, "type": "member"})["invites"].([]any)[0].(map[string]any)
	if sent["ok"] != true || sent["added"] != true || sent["account"] != member || sent["email"] != "" {
		t.Errorf("picked by name: %v", sent)
	}
	if got := by(third, "users.invites.list", map[string]string{"team_id": other})["invites"].([]any); len(got) != 0 {
		t.Errorf("the invitations of who picked them: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.users.assign", map[string]string{"team_id": first, "user_id": ids[member]}), "back in the first")
	// Those who look after the members are told their addresses.
	users := ok(t, call(t, routes, admin, "admin.users.list", map[string]string{"team_id": second}), "the members")["users"]
	if got := among(users); got["email"] != address {
		t.Errorf("an administrator's list: %v", got)
	}
	// And an app let read them, whichever workspace it is in.
	manifest := `{"display_information":{"name":"Reader"},"features":{"bot_user":{"display_name":"reader"}},"oauth_config":{"scopes":{"bot":["users:read","users:read.email"]}}}`
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": manifest}), "an app")["app_id"].(string)
	bot := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app, "team_id": second}), "installed")["bot_token"].(string)
	if got := profileOf(ok(t, asToken(t, routes, bot, "users.info", map[string]any{"user": ids[member]}), "an app's")["user"]); got["email"] != address {
		t.Errorf("an app let read addresses: %v", got)
	}

	// The live line: someone of both hears of the change without them, the
	// person themself with them.
	listening := httptest.NewServer(routes)
	defer listening.Close()
	hears := func(who string) func() map[string]any {
		where, _ := url.Parse(by(who, "rtm.connect", nil)["url"].(string))
		socket, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(listening.URL, "http")+where.Path+"?"+where.RawQuery, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { socket.Close() })
		// The line is told of changes from its hello on.
		_ = socket.SetReadDeadline(time.Now().Add(5 * time.Second))
		if hello := map[string]any{}; socket.ReadJSON(&hello) != nil || hello["type"] != "hello" {
			t.Fatalf("%s is greeted by %v", who, hello)
		}
		return func() map[string]any {
			_ = socket.SetReadDeadline(time.Now().Add(5 * time.Second))
			for {
				event := map[string]any{}
				if err := socket.ReadJSON(&event); err != nil {
					t.Fatalf("%s hears no change: %v", who, err)
				}
				if event["type"] == "user_change" {
					return profileOf(event["user"])
				}
			}
		}
	}
	theirs, own := hears(third), hears(member)
	by(member, "users.profile.set", map[string]string{"name": "title", "value": "Design"})
	if got := theirs(); got["title"] != "Design" || got["email"] != "" || got["phone"] != "" || got["start_date"] != "" {
		t.Errorf("another hears %v", got)
	}
	if got := own(); got["email"] != address || got["phone"] == "" {
		t.Errorf("the person themself hears %v", got)
	}
}
