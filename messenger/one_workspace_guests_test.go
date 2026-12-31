package messenger

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
)

// TestAGuestOfOneWorkspaceKeepsTheOthers makes someone in two workspaces a guest
// of the first: they leave its channels alone. What is the second's, what the two
// share and what is the whole organization's is theirs by the second too, so they
// stay, and are what they were there. What is asked, what the window lists and
// what happens say the same.
func TestAGuestOfOneWorkspaceKeepsTheOthers(t *testing.T) {
	one := companyOf(t)
	file := theFile(t)
	// The channels someone is in, by their names.
	in := func(who string) string {
		t.Helper()
		rows, err := file.Query(`SELECT c.name FROM conversation_members AS cm JOIN conversations AS c ON c.pk = cm.conversation JOIN users AS u ON u.pk = cm.user
			WHERE u.id = ? AND c.kind IN ('public', 'private') AND c.name LIKE 'x-%' ORDER BY c.name`, one.ids[who])
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		names := []string{}
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				t.Fatal(err)
			}
			names = append(names, strings.TrimPrefix(name, "x-"))
		}
		return strings.Join(names, " ")
	}
	made := map[string]string{}
	make := func(who, team, name string, private bool, people ...string) {
		t.Helper()
		channel := one.does(who, "conversations.create", "team_id", team, "name", "x-"+name, "is_private", map[bool]string{true: "true", false: "false"}[private])["channel"].(map[string]any)["id"].(string)
		for _, person := range people {
			one.does(who, "conversations.invite", "channel", channel, "users", one.ids[person])
		}
		made[name] = channel
	}
	make(theBoss, one.first, "first", false, anyone)
	make(theBoss, one.first, "first-private", true, anyone)
	make(orgOwner, one.first, "first-unseen", true, anyone)
	make(theBoss, one.first, "goes", false)
	make(theBoss, one.first, "shared", true, anyone)
	make(theBoss, one.first, "everyones", false)
	one.does(theBoss, "admin.conversations.setTeams", "channel_id", made["shared"], "target_team_ids", one.first+","+one.second)
	one.does(theBoss, "admin.conversations.setTeams", "channel_id", made["everyones"], "org_channel", "true")
	one.does(theBoss, "conversations.invite", "channel", made["everyones"], "users", one.ids[anyone])
	make(placeOwner, one.second, "second", false, anyone)
	make(placeOwner, one.second, "second-private", true, anyone)
	const all = "everyones first first-private first-unseen second second-private shared"
	if got := in(anyone); got != all {
		t.Fatalf("before: %s", got)
	}

	// What the window lists of them: the first's alone.
	listed := one.does(theBoss, "admin.users.channels", "team_id", one.first, "user_id", one.ids[anyone])
	names := []string{}
	for _, raw := range listed["channels"].([]any) {
		if name := raw.(map[string]any)["name"].(string); strings.HasPrefix(name, "x-") {
			names = append(names, strings.TrimPrefix(name, "x-"))
		}
	}
	slices.Sort(names)
	if got := strings.Join(names, " "); got != "first first-private" || listed["hidden"] != 1.0 {
		t.Errorf("the window lists %s, and %v unseen", got, listed["hidden"])
	}
	// What an app is asked about before it does it.
	form := url.Values{"team_id": {one.first}, "user_id": {one.ids[anyone]}, "channel_ids": {made["goes"]}}
	request := httptest.NewRequest(http.MethodPost, Prefix+"api/admin.users.setGuest", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	asked, err := one.service.AppQuestion(request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: theBoss, Name: "Ada", SessionID: "s"})), "en")
	if err != nil {
		t.Fatal(err)
	}
	says := strings.Join(asked.Details, "\n")
	for words, said := range map[string]bool{"#x-first": true, "#x-first-private": true, "1 private channels you aren’t in": true, "#x-second": false, "#x-shared": false, "#x-everyones": false} {
		if strings.Contains(says, words) != said {
			t.Errorf("asked, %q said is %v: %s", words, !said, says)
		}
	}

	one.does(theBoss, "admin.users.setGuest", "team_id", one.first, "user_id", one.ids[anyone], "channel_ids", made["goes"], "is_ultra_restricted", "true")
	if got := in(anyone); got != "everyones goes second second-private shared" {
		t.Errorf("a guest of the first: %s", got)
	}
	if got := one.is(anyone); got != "member single_channel_guest member" {
		t.Errorf("what they are: %s", got)
	}
	// They read on in the second and in what the two share, and nothing they left.
	for name, reads := range map[string]bool{"goes": true, "second": true, "second-private": true, "shared": true, "everyones": true, "first": false, "first-private": false, "first-unseen": false} {
		if got := one.call(anyone, "conversations.history", "channel", made[name]); (got["ok"] == true) != reads {
			t.Errorf("%s read: %v", name, got["error"])
		}
	}
	// A guest of one channel of the first goes in no other of it, whatever they are in of the second.
	if got := one.error(theBoss, "conversations.invite", "channel", made["first"], "users", one.ids[anyone]); got != "ura_max_channels" {
		t.Errorf("another of the first's channels: %q", got)
	}
	one.does(theBoss, "conversations.kick", "channel", made["goes"], "user", one.ids[anyone])
	one.does(theBoss, "conversations.invite", "channel", made["first"], "users", one.ids[anyone])

	// Taken out of the second they are a guest alone, of what was said; had back, they are where they were.
	one.does(placeOwner, "admin.users.remove", "team_id", one.second, "user_id", one.ids[anyone])
	if got := in(anyone); got != "first" {
		t.Errorf("a guest of the first, taken out of the second: %s", got)
	}
	one.does(placeOwner, "admin.users.restore", "team_id", one.second, "user_id", one.ids[anyone])
	if got := in(anyone); got != "everyones first second second-private shared" {
		t.Errorf("a guest of the first, had back in the second: %s", got)
	}

	// A guest of the second too is a member nowhere, so what the two share and what
	// is the organization's is no more theirs by the other: the window lists them,
	// and they leave what isn't said. What is the first's alone stays.
	window := func(who, team string) string {
		names := []string{}
		for _, raw := range one.does(who, "admin.users.channels", "team_id", team, "user_id", one.ids[anyone])["channels"].([]any) {
			if name := raw.(map[string]any)["name"].(string); strings.HasPrefix(name, "x-") {
				names = append(names, strings.TrimPrefix(name, "x-"))
			}
		}
		slices.Sort(names)
		return strings.Join(names, " ")
	}
	one.does(theBoss, "conversations.invite", "channel", made["shared"], "users", one.ids[placeOwner])
	if got := window(placeOwner, one.second); got != "everyones second second-private shared" {
		t.Errorf("the second's window of a guest of the first: %s", got)
	}
	one.does(placeOwner, "admin.users.setGuest", "team_id", one.second, "user_id", one.ids[anyone], "channel_ids", made["second"])
	if got := in(anyone); got != "first second" {
		t.Errorf("a guest of both: %s", got)
	}
	if got := one.error(anyone, "conversations.history", "channel", made["everyones"]); got == "" {
		t.Error("a guest of both reads the organization's channel nobody gave them")
	}
	// Given it by one, it is that one's to say of.
	one.does(placeOwner, "admin.users.setGuest", "team_id", one.second, "user_id", one.ids[anyone], "channel_ids", made["second"]+","+made["everyones"])
	if got := in(anyone); got != "everyones first second" {
		t.Errorf("a guest of both, given the organization's: %s", got)
	}
	if got := window(theBoss, one.first); got != "first" {
		t.Errorf("the first's window of a guest of both: %s", got)
	}
	// Out of one of the two, what that one gave them goes, and what the other did stays.
	one.does(placeOwner, "admin.users.remove", "team_id", one.second, "user_id", one.ids[anyone])
	if got := in(anyone); got != "first" {
		t.Errorf("a guest of both, taken out of the second: %s", got)
	}
	// One of the first alone leaves whatever isn't said, the organization's too.
	one.does(theBoss, "admin.users.setRegular", "team_id", one.first, "user_id", one.ids[aGuest])
	one.does(theBoss, "conversations.invite", "channel", made["shared"], "users", one.ids[aGuest])
	one.does(theBoss, "conversations.invite", "channel", made["everyones"], "users", one.ids[aGuest])
	one.does(theBoss, "admin.users.setGuest", "team_id", one.first, "user_id", one.ids[aGuest], "channel_ids", made["goes"])
	if got := in(aGuest); got != "goes" {
		t.Errorf("a guest in one workspace alone: %s", got)
	}
}
