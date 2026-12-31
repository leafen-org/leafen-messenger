package messenger

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
)

// An agent's person is asked before it opens anything to another organization,
// in words that say which channel, whom, of which organization and that they
// read what was said before. What the server refuses, or what lets nobody in,
// asks nobody; and no other server hears of it before the yes.
func TestAnAgentAsksBeforeItOpensToAnotherOrganization(t *testing.T) {
	serviceA, serviceB, atA, atB := twoServers(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	mail := func(who string) string { return who + "@x.test" }
	at := map[*Service]string{serviceA: atA, serviceB: atB}
	does := func(on *Service, who, method string, args map[string]string) map[string]any {
		t.Helper()
		return ok(t, callAt(t, at[on], who, mail(who), method, args), method)
	}
	for on, name := range map[*Service]string{serviceA: "Alder", serviceB: "Birch"} {
		does(on, admin, "admin.teams.create", map[string]string{"team_name": name, "team_domain": strings.ToLower(name)})
		for _, who := range []string{admin, member, third} {
			does(on, who, "team.info", nil)
		}
	}
	made := func(on *Service, who, name, private string) string {
		t.Helper()
		return does(on, who, "conversations.create", map[string]string{"name": name, "is_private": private})["channel"].(map[string]any)["id"].(string)
	}
	ask := func(on *Service, who, method string, args map[string]string) (string, error) {
		t.Helper()
		form := url.Values{}
		for name, value := range args {
			form.Set(name, value)
		}
		request := httptest.NewRequest(http.MethodPost, Prefix+"api/"+method, strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if !AgentAsks(request) {
			t.Fatalf("%s isn't asked about", method)
		}
		got, err := on.AppQuestion(request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: who, Name: "Ada", Email: mail(who), SessionID: "s"})), "en")
		if err == nil && got.Kind != "" && method != teamExternalTeamsDisconnectMethod {
			t.Errorf("%s offers a yes for an hour", method)
		}
		return got.Does + "\n" + strings.Join(got.Details, "\n"), err
	}
	asks := func(on *Service, who, method string, args map[string]string, says ...string) {
		t.Helper()
		got, err := ask(on, who, method, args)
		if err != nil {
			t.Errorf("%s: %v", method, err)
		}
		for _, words := range says {
			if !strings.Contains(got, words) {
				t.Errorf("%s doesn't say %q: %q", method, words, got)
			}
		}
	}
	refuses := func(on *Service, who, method string, args map[string]string, code string) {
		t.Helper()
		got, err := ask(on, who, method, args)
		refusal := account.AppRefusal{}
		if !errors.As(err, &refusal) {
			t.Errorf("%s is asked about: %q %v", method, got, err)
		} else if body, _ := refusal.Body.(map[string]any); body["error"] != code {
			t.Errorf("%s is refused %v, not %s", method, refusal.Body, code)
		}
	}

	const reads = "earlier messages"
	plans, open := made(serviceA, admin, "plans", "true"), made(serviceA, admin, "open", "false")
	does(serviceA, member, "conversations.join", map[string]string{"channel": open})
	theirs := made(serviceB, admin, "theirs", "false")
	byMail := map[string]string{"channel": plans, "emails": "Someone kind <" + mail(member) + ">", "message": "Synthetic note"}
	asks(serviceA, admin, "conversations.inviteShared", byMail, "#plans", mail(member), "private channel", reads, "Synthetic note", "Only post")
	asks(serviceA, admin, "conversations.inviteShared", map[string]string{"channel": plans, "emails": mail(member), "external_limited": "false"}, "Post and invite")
	asks(serviceA, admin, "conversations.inviteSharedLink", map[string]string{"channel": plans}, "#plans", "14 days", "anyone", reads)
	asks(serviceA, member, "conversations.inviteSharedDM", map[string]string{"email": mail(member)}, mail(member))
	if waiting := does(serviceA, admin, "conversations.listConnectInvites", nil)["invites"].([]any); len(waiting) != 0 {
		t.Fatalf("made before the yes: %v", waiting)
	}

	// What the server refuses anyway is answered so: a channel they aren't in,
	// two at once, one its managers alone open, and a guest's.
	refuses(serviceA, third, "conversations.inviteShared", map[string]string{"channel": open, "emails": mail(member)}, "not_in_channel")
	refuses(serviceA, admin, "conversations.inviteShared", map[string]string{"channel": plans, "emails": "a@b.test,c@d.test"}, "too_many_emails")
	does(serviceA, admin, "admin.conversations.setConversationPrefs", map[string]string{"channel_id": open, "prefs": `{"can_invite_external":{"enabled":false}}`})
	refuses(serviceA, member, "conversations.inviteShared", map[string]string{"channel": open, "emails": mail(member)}, "restricted_action")
	refuses(serviceA, member, "conversations.inviteSharedLink", map[string]string{"channel": open}, "restricted_action")
	guest := does(serviceA, third, "auth.test", nil)["user_id"].(string)
	does(serviceA, admin, "admin.users.setGuest", map[string]string{"user_id": guest, "channel_ids": open + "," + plans})
	refuses(serviceA, third, "conversations.inviteShared", map[string]string{"channel": open, "emails": mail(member)}, "restricted_action")
	refuses(serviceA, third, "conversations.inviteSharedDM", map[string]string{"email": mail(member)}, "user_is_restricted")

	// A link says which server it is of; nothing is asked of it yet.
	heard := 0
	stranger := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { heard++ }))
	t.Cleanup(stranger.Close)
	asks(serviceA, member, "conversations.acceptSharedInvite", map[string]string{"link": stranger.URL + "/connect/Iabc?s=x&fp=ABCD"}, strings.TrimPrefix(stranger.URL, "http://"), "your name and email")
	if heard != 0 {
		t.Errorf("another server heard of it %d times before the yes", heard)
	}
	link := does(serviceB, admin, "conversations.inviteShared", map[string]string{"channel": theirs, "emails": mail(member), "external_limited": "true"})["url"].(string)
	asks(serviceA, member, "conversations.acceptSharedInvite", map[string]string{"link": link}, strings.TrimPrefix(atB, "http://"))
	does(serviceA, member, "conversations.acceptSharedInvite", map[string]string{"link": link})

	// Met now, one of theirs is invited by name, and theirs says what it is to.
	outside := func(on *Service) string {
		t.Helper()
		for _, one := range does(on, admin, "users.list", map[string]string{"include_external": "true"})["members"].([]any) {
			if person := one.(map[string]any); person["is_external"] == true {
				return person["id"].(string)
			}
		}
		t.Fatal("nobody of another organization")
		return ""
	}
	asks(serviceA, admin, "conversations.inviteShared", map[string]string{"channel": plans, "user_ids": outside(serviceA)}, "#plans", "(Birch)", reads)
	asks(serviceA, admin, "conversations.inviteShared", map[string]string{"channel": plans, "user_ids": `["` + outside(serviceA) + `"]`}, "#plans", "(Birch)", reads)
	second := made(serviceB, admin, "second", "true")
	does(serviceB, admin, "conversations.inviteShared", map[string]string{"channel": second, "user_ids": outside(serviceB)})
	invite := ""
	eventually(t, "the invitation by name", func() bool {
		for _, one := range does(serviceA, member, "conversations.listConnectInvites", nil)["invites"].([]any) {
			if got := one.(map[string]any); got["direction"] == "incoming" && got["status"] == "sent" {
				invite = got["invite"].(map[string]any)["id"].(string)
			}
		}
		return invite != ""
	})
	asks(serviceA, member, "conversations.acceptSharedInvite", map[string]string{"invite_id": invite}, "#second", "(Birch)")
	refuses(serviceA, admin, "conversations.acceptSharedInvite", map[string]string{"invite_id": invite}, "invite_not_found")

	// Their people let invite others: asked. Held to posting again: not.
	team := does(serviceB, admin, "team.externalTeams.list", nil)["organizations"].([]any)[0].(map[string]any)["team_id"].(string)
	set := func(action string) map[string]string {
		return map[string]string{"channel": theirs, "target_team": team, "action": action}
	}
	asks(serviceB, admin, "conversations.externalInvitePermissions.set", set("upgrade"), "#theirs", "Alder", reads)
	if got, err := ask(serviceB, admin, "conversations.externalInvitePermissions.set", set("downgrade")); !errors.Is(err, account.ErrAppUnasked) {
		t.Errorf("held to posting: %q %v", got, err)
	}
	refuses(serviceB, member, "conversations.externalInvitePermissions.set", set("upgrade"), "restricted_action")
	asks(serviceB, admin, "team.externalTeams.disconnect", map[string]string{"target_team": team}, "Alder")

	// Where the administrators look first, the question says so; where nothing
	// is shared outside, nobody is asked and no server is.
	does(serviceA, admin, "admin.conversations.setConversationPrefs", map[string]string{"channel_id": open, "prefs": `{"can_invite_external":{"enabled":true}}`})
	does(serviceA, admin, "admin.settings.set", map[string]string{"settings": `{"slack_connect_invite_requests":true}`})
	asks(serviceA, member, "conversations.inviteShared", map[string]string{"channel": open, "emails": mail(admin)}, "#open", "administrator")
	refuses(serviceA, member, "conversations.inviteSharedLink", map[string]string{"channel": open}, "restricted_action")

	// An administrator's agent that approves what waits is told where it goes:
	// the address a member asked to invite, the organization of someone met
	// before, and once one is taken, the server it was taken on too.
	waits := func(more map[string]string) string {
		t.Helper()
		more["channel"] = open
		return does(serviceA, member, "conversations.inviteShared", more)["invite_id"].(string)
	}
	asks(serviceA, admin, "conversations.requestSharedInvite.approve", map[string]string{"invite_id": waits(map[string]string{"emails": "someone@far.test"})}, "#open", "someone@far.test", reads)
	asks(serviceA, admin, "conversations.requestSharedInvite.approve", map[string]string{"invite_id": waits(map[string]string{"user_ids": outside(serviceA)})}, "#open", "Mo", "(Birch)", reads)
	does(serviceA, admin, "admin.settings.set", map[string]string{"settings": `{"slack_connect_approval_required":true}`})
	taken := does(serviceA, admin, "conversations.inviteShared", map[string]string{"channel": open, "emails": mail(third)})
	does(serviceB, third, "conversations.acceptSharedInvite", map[string]string{"link": taken["url"].(string)})
	asks(serviceA, admin, "conversations.approveSharedInvite", map[string]string{"invite_id": taken["invite_id"].(string)}, "#open", "Birch", mail(third), strings.TrimPrefix(atB, "http://"), reads)
	does(serviceA, admin, "admin.settings.set", map[string]string{"settings": `{"slack_connect_enabled":false}`})
	refuses(serviceA, admin, "conversations.inviteShared", byMail, "restricted_action")
	refuses(serviceA, member, "conversations.acceptSharedInvite", map[string]string{"link": stranger.URL + "/connect/Iabc?s=x&fp=ABCD"}, "restricted_action")
	if heard != 0 {
		t.Errorf("a server was asked where nothing is shared")
	}
}

// Someone met in a channel another organization keeps is asked about as of
// their own, which their profile names, not of the one that introduced them.
func TestAQuestionNamesTheOrganizationSomeoneIsOf(t *testing.T) {
	const admin, member = "admin00000000001", "member0000000002"
	services, at := []*Service{}, []string{}
	for _, name := range []string{"Alder", "Birch", "Cedar"} {
		routes, service := serverWith(t)
		listen := httptest.NewServer(routes)
		t.Cleanup(listen.Close)
		service.web.appClient = newAppClient(func(netip.Addr) bool { return true })
		service.web.tailnetClient = service.web.appClient
		filesFor(service)
		response, err := http.Get(listen.URL + "/messenger/.well-known/leafen-messenger")
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		services, at = append(services, service), append(at, listen.URL+"/messenger")
		ok(t, callAt(t, listen.URL+"/messenger", admin, admin+"@x.test", "admin.teams.create", map[string]string{"team_name": name, "team_domain": strings.ToLower(name)}), name)
		ok(t, callAt(t, listen.URL+"/messenger", member, member+"@x.test", "team.info", nil), name)
	}
	does := func(on int, who, method string, args map[string]string) map[string]any {
		t.Helper()
		return ok(t, callAt(t, at[on], who, who+"@x.test", method, args), method)
	}
	created := func(on int, who, name string) string {
		t.Helper()
		return does(on, who, "conversations.create", map[string]string{"name": name, "is_private": "true"})["channel"].(map[string]any)["id"].(string)
	}
	// Birch's and Cedar's members meet in a channel of Alder's.
	partners := created(0, admin, "partners")
	for _, on := range []int{1, 2} {
		link := does(0, admin, "conversations.inviteShared", map[string]string{"channel": partners, "emails": member + "@x.test"})["url"].(string)
		does(on, member, "conversations.acceptSharedInvite", map[string]string{"link": link})
	}
	does(2, member, "chat.postMessage", map[string]string{"channel": partners, "text": "Synthetic hello from Cedar"})
	met := ""
	eventually(t, "Cedar's member at Birch", func() bool {
		for _, one := range does(1, member, "conversations.history", map[string]string{"channel": partners})["messages"].([]any) {
			if message := one.(map[string]any); message["text"] == "Synthetic hello from Cedar" {
				met, _ = message["user"].(string)
			}
		}
		return met != ""
	})
	// A direct message has Alder introduce the two servers.
	does(1, member, "conversations.open", map[string]string{"users": met})
	form := url.Values{"channel": {created(1, member, "plans")}, "user_ids": {met}}
	request := httptest.NewRequest(http.MethodPost, Prefix+"api/conversations.inviteShared", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	got, err := services[1].AppQuestion(request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: member, Name: "Mo", Email: member + "@x.test", SessionID: "s"})), "en")
	if said := strings.Join(got.Details, "\n"); err != nil || !strings.Contains(said, "(Cedar)") || strings.Contains(said, "Alder") {
		t.Errorf("whom, and of which organization: %q %v", said, err)
	}
}

// Every change of what is shared with other organizations asks an agent's
// person, or says here why it doesn't.
func TestSharingOutsideAsksUnlessItSaysWhy(t *testing.T) {
	_, service := serverWith(t)
	seen := []string{}
	for _, method := range service.web.api.Names() {
		if !slackapi.MethodChanges(method) || !connects(method) {
			continue
		}
		seen = append(seen, method)
		if _, worded := questions[method]; !worded {
			_, worded = adminQuestions[method]
			if worded == (connectUnasked[method] != "") {
				t.Errorf("%s: a question %v, and why not %q", method, worded, connectUnasked[method])
			}
		} else if connectUnasked[method] != "" {
			t.Errorf("%s has a question and why it asks none", method)
		}
	}
	for method := range connectUnasked {
		if !slices.Contains(seen, method) {
			t.Errorf("%s isn't a method that changes it", method)
		}
	}
	if len(seen) < 11 {
		t.Errorf("only %v", seen)
	}
}
