package messenger

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/account"
)

// inviting is a messenger whose server makes invitations' links: each names
// the invitation it is of, made by whoever asked for it — each who invites
// has a link of their own.
func inviting(t *testing.T) (http.Handler, *Service) {
	t.Helper()
	service := New()
	service.UseSecrets(sealedForTests)
	if err := service.DataFile().Open(context.Background(), filepath.Join(t.TempDir(), "messenger.db")); err != nil {
		t.Fatal(err)
	}
	// Closed as the server closes it: its loops over first, then the file.
	t.Cleanup(func() { _ = service.DataFile().Close(context.Background()) })
	routes := service.Routes(account.Checks{
		MayAct:        func(context.Context, string) (bool, error) { return true, nil },
		Administrator: func(_ context.Context, id string) (bool, error) { return id == "admin00000000001", nil },
		PublicOrigin:  func(*http.Request) (string, error) { return "https://leafen.test", nil },
		KnownOrigin:   func(*http.Request, bool) string { return "https://leafen.test" },
		InviteAddress: func(_ context.Context, invitation account.AddressInvitation) (string, error) {
			if invitation.Service != Name || invitation.By != "admin00000000001" && invitation.By != "newco00000000002" || invitation.To != "Team" || invitation.Lifetime <= 0 {
				t.Errorf("the invitation the server is asked a link for: %+v", invitation)
			}
			return "/signup?invite=" + invitation.ID, nil
		},
	})
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		who := request.Header.Get("X-Test-Account")
		// An app's call, by its token alone.
		if who == "" {
			routes.ServeHTTP(response, request)
			return
		}
		request = request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: who, Name: "Person " + who[:5], Email: who[:5] + "@example.com", SessionID: "s"}))
		routes.ServeHTTP(response, request)
	}), service
}

// TestInviteLink invites by a link: whoever holds it comes in as a member,
// until its maker makes it anew; and a guest comes into their channels
// alone.
func TestInviteLink(t *testing.T) {
	routes, service := inviting(t)
	const admin, newcomer, guest = "admin00000000001", "newco00000000002", "guest00000000003"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "create")
	link := func(args map[string]string) string {
		return ok(t, call(t, routes, admin, "users.invites.link", args), "link")["link"].(string)
	}
	first := link(nil)
	if again := link(nil); again != first {
		t.Fatalf("another link while one works: %s, %s", first, again)
	}
	id := func(link string) string { return strings.TrimPrefix(link, "/signup?invite=") }
	waits := func(id string) bool {
		waiting, err := service.Invitations().Waits(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		return waiting
	}
	if !waits(id(first)) || waits("Inosuch") {
		t.Fatal("which invitations wait")
	}
	if err := service.Invitations().Arrived(t.Context(), account.Arrival{ID: id(first), UserID: newcomer, New: true}); err != nil {
		t.Fatal(err)
	}
	me := ok(t, call(t, routes, newcomer, "auth.test", nil), "auth.test")["user_id"].(string)
	info := ok(t, call(t, routes, admin, "users.info", map[string]string{"user": me}), "users.info")["user"].(map[string]any)
	if info["is_restricted"] != false || len(ok(t, call(t, routes, newcomer, "conversations.list", nil), "list")["channels"].([]any)) == 0 {
		t.Fatalf("who came by the link: %v", info)
	}
	for _, one := range []struct{ method, want string }{{"", "already_in_team"}, {"admin.users.remove", "user_disabled"}, {"admin.users.restore", "already_in_team"}} {
		if one.method != "" {
			ok(t, call(t, routes, admin, one.method, map[string]string{"user_id": me}), one.method)
		}
		if got := call(t, routes, admin, "users.invites.send", map[string]string{"emails": "newco@example.com"}); got["invites"].([]any)[0].(map[string]any)["error"] != one.want {
			t.Fatalf("one who is here, after %q: %v", one.method, got)
		}
	}
	// Many may use it.
	if !waits(id(first)) {
		t.Fatal("a link lets only one in")
	}
	// Each who invites has a link of their own: a member's made anew leaves the
	// admin's working.
	if own := ok(t, call(t, routes, newcomer, "users.invites.link", map[string]string{"renew": "true"}), "a member's link")["link"].(string); own == first || !waits(id(first)) {
		t.Fatalf("a member's own link: %s, the admin's %s", own, first)
	}
	if second := link(map[string]string{"renew": "true"}); second == first || waits(id(first)) || !waits(id(second)) {
		t.Fatalf("the link made anew: %s, %s", first, second)
	}

	// A guest, by an invitation kept as sending one would.
	channel := channelOf(t, routes, admin, "project")
	if got := call(t, routes, newcomer, "users.invites.send", map[string]string{"emails": "g@example.com", "type": "single_channel_guest", "channel_ids": channel}); got["ok"] != true || got["invites"].([]any)[0].(map[string]any)["requested"] != true {
		t.Fatalf("a member invites a guest: %v", got)
	}
	if got := call(t, routes, admin, "users.invites.send", map[string]string{"emails": "g@example.com", "type": "single_channel_guest"}); got["error"] != "channels_required" {
		t.Fatalf("a guest of no channel: %v", got)
	}
	// With no mail outbox running the invitation is kept and said not to go.
	if got := call(t, routes, admin, "users.invites.send", map[string]string{"emails": "g@example.com", "type": "single_channel_guest", "channel_ids": channel}); got["error"] != "service_unavailable" {
		t.Fatalf("sent without mail: %v", got)
	}
	invites := ok(t, call(t, routes, admin, "users.invites.list", nil), "invites.list")["invites"].([]any)
	if len(invites) != 1 || invites[0].(map[string]any)["status"] != "pending" {
		t.Fatalf("the invitations: %v", invites)
	}
	sent := invites[0].(map[string]any)["id"].(string)
	if err := service.Invitations().Arrived(t.Context(), account.Arrival{ID: sent, UserID: guest, New: true}); err != nil {
		t.Fatal(err)
	}
	if waits(sent) {
		t.Fatal("an address's invitation lets in twice")
	}
	them := ok(t, call(t, routes, guest, "auth.test", nil), "auth.test")["user_id"].(string)
	info = ok(t, call(t, routes, admin, "users.info", map[string]string{"user": them}), "users.info")["user"].(map[string]any)
	theirs := ok(t, call(t, routes, guest, "conversations.list", map[string]string{"types": "public_channel,private_channel"}), "list")["channels"].([]any)
	in := 0
	for _, one := range theirs {
		if one.(map[string]any)["is_member"] == true {
			in++
		}
	}
	if info["is_ultra_restricted"] != true || in != 1 {
		t.Fatalf("a guest: %v in %v", info, theirs)
	}
	greeted := false
	for _, one := range ok(t, call(t, routes, admin, "conversations.list", map[string]string{"types": "im"}), "list")["channels"].([]any) {
		for _, message := range ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": one.(map[string]any)["id"].(string)}), "history")["messages"].([]any) {
			greeted = greeted || message.(map[string]any)["subtype"] == "joiner_notification_for_inviter"
		}
	}
	if !greeted {
		t.Fatal("whoever invited them didn't hear")
	}
	if got := call(t, routes, guest, "users.invites.link", nil); got["error"] != "user_is_restricted" {
		t.Fatalf("a guest invites: %v", got)
	}
	if invite, err := service.Data().InviteByID(t.Context(), sent); err != nil || invite.Waits(time.Now()) {
		t.Fatalf("taken: %+v, %v", invite, err)
	}
}

// TestInvitationQuestions names what an agent's person is asked about: an
// invitation by the address it went to, all of them by their workspace. One of
// a workspace its person isn't in is refused, and nobody asked — not asked
// about under the name of their first.
func TestInvitationQuestions(t *testing.T) {
	routes, service := inviting(t)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "create")
	// With no mail outbox running it is kept, though it doesn't go.
	call(t, routes, admin, "users.invites.send", map[string]string{"emails": "late@example.com"})
	late := ok(t, call(t, routes, admin, "users.invites.list", nil), "list")["invites"].([]any)[0].(map[string]any)["id"].(string)
	ask := func(method string, args map[string]string) (string, error) {
		form := url.Values{}
		for name, value := range args {
			form.Set(name, value)
		}
		request := httptest.NewRequest(http.MethodPost, Prefix+"api/"+method, strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		got, err := service.AppQuestion(request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: admin, Name: "Ada Admin", SessionID: "s"})), "en")
		return got.Does, err
	}
	for method, want := range map[string]string{
		"users.invites.send":      "Invite people to the workspace · ‘Team’",
		"users.invites.revoke":    "Take an invitation back · late@example.com",
		"users.invites.resend":    "Send an invitation again · late@example.com",
		"users.invites.extend":    "Extend an invitation · late@example.com",
		"users.invites.revokeAll": "Revoke every pending invitation · ‘Team’",
	} {
		if got, err := ask(method, map[string]string{"invite_id": late, "emails": "new@example.com"}); err != nil || got != want {
			t.Errorf("%s asks %q, not %q: %v", method, got, want, err)
		}
		refusal := account.AppRefusal{}
		got, err := ask(method, map[string]string{"invite_id": late, "emails": "new@example.com", "team_id": "T0NOTTHEIRS"})
		if !errors.As(err, &refusal) || refusal.Body.(map[string]any)["error"] != "team_access_not_granted" {
			t.Errorf("%s of a workspace not theirs asks %q: %v", method, got, err)
		}
	}
}

// TestInvitedJoinSaidOnce puts someone invited in a channel every newcomer
// comes into, before they come: the channel says once that they joined, the
// line theirs once they have. Taken out of it meanwhile, they come in anew.
func TestInvitedJoinSaidOnce(t *testing.T) {
	for name, want := range map[string]int{"put in": 1, "taken out": 2} {
		t.Run(name, func(t *testing.T) {
			routes, service := inviting(t)
			const admin, newcomer = "admin00000000001", "newco00000000002"
			team := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "create")["team"].(string)
			channel := channelOf(t, routes, admin, "project")
			call(t, routes, admin, "users.invites.send", map[string]string{"emails": "n@example.com"})
			invite := ok(t, call(t, routes, admin, "users.invites.list", nil), "invites.list")["invites"].([]any)[0].(map[string]any)["id"].(string)
			var invited string
			for _, one := range ok(t, call(t, routes, admin, "users.list", nil), "users.list")["members"].([]any) {
				if one := one.(map[string]any); one["is_invited_user"] == true {
					invited = one["id"].(string)
				}
			}
			ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": channel, "users": invited}), "put in")
			ok(t, call(t, routes, admin, "admin.settings.addDefaultChannels", map[string]string{"team_id": team, "channel_ids": channel}), "a newcomer's channel")
			if name == "taken out" {
				ok(t, call(t, routes, admin, "conversations.kick", map[string]string{"channel": channel, "user": invited}), "taken out")
			}
			if err := service.Invitations().Arrived(t.Context(), account.Arrival{ID: invite, UserID: newcomer, New: true}); err != nil {
				t.Fatal(err)
			}
			me, said := ok(t, call(t, routes, newcomer, "auth.test", nil), "auth.test")["user_id"], 0
			for _, one := range ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any) {
				if one := one.(map[string]any); one["subtype"] == "channel_join" && one["user"] == me {
					said++
				}
			}
			if said != want {
				t.Fatalf("said to have joined %d times, not %d", said, want)
			}
		})
	}
}
