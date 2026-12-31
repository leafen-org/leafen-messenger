package messenger

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// grown is a company whose server has more accounts, for its owners to pick.
func grown(t *testing.T) *company {
	one := companyWith(t, func(checks *account.Checks) {
		checks.InviteAddress = func(_ context.Context, one account.AddressInvitation) (string, error) {
			return "/signup?invite=" + one.ID, nil
		}
		checks.Accounts = func(_ context.Context, wanted account.AccountsWanted) ([]account.Account, error) {
			found := []account.Account{}
			for _, id := range wanted.IDs {
				found = append(found, account.Account{UserID: id, Name: id})
			}
			return found, nil
		}
	})
	one.service.UseServerPeople(func(_ context.Context, _, text string, _ int) ([]ServerPerson, error) {
		return []ServerPerson{{ID: text, Name: text}}, nil
	})
	return one
}

// lead is someone new, in the second workspace alone, with a role in the whole
// organization.
func (one *company) lead(role string) string {
	one.t.Helper()
	who := fmt.Sprintf("newcomer%07d", len(one.ids))
	one.does(theBoss, "users.invites.send", "team_id", one.second, "accounts", who)
	one.ids[who] = one.does(who, "auth.test")["user_id"].(string)
	if role != "member" {
		one.does(theBoss, map[string]string{"owner": "admin.users.setOwner", "admin": "admin.users.setAdmin"}[role], "team_id", one.org, "user_id", one.ids[who])
	}
	if got := one.is(who); got != role+"  "+role {
		one.t.Fatalf("in the second alone: %s", got)
	}
	return who
}

// arrives has someone take up an invitation to their address in a workspace.
func (one *company) arrives(who, workspace string, as ...string) {
	one.t.Helper()
	address := who + "@example.com"
	// With no mail to go by it is kept, and said not to go.
	if got := one.call(theBoss, "users.invites.send", append([]string{"team_id", workspace, "emails", address}, as...)...); got["error"] != "service_unavailable" {
		one.t.Fatalf("an invitation: %v", got)
	}
	for _, raw := range one.does(theBoss, "users.invites.list", "team_id", workspace)["invites"].([]any) {
		if invite := raw.(map[string]any); invite["email"] == address {
			if err := one.service.Invitations().Arrived(one.t.Context(), account.Arrival{ID: invite["id"].(string), UserID: who}); err != nil {
				one.t.Fatal(err)
			}
			return
		}
	}
	one.t.Fatalf("no invitation to %s: %v", address, one.does(theBoss, "users.invites.list", "team_id", workspace))
}

// TestNobodyWhoLooksAfterAnOrganizationIsAGuestOfIt has those who own one of an
// organization's workspaces let its owners and administrators into it as guests,
// by each way there is: none leaves them less than they are, nor keeps them from
// what they do for all of it.
func TestNobodyWhoLooksAfterAnOrganizationIsAGuestOfIt(t *testing.T) {
	one := grown(t)
	plans := channelOf(t, one.routes, theBoss, "for-guests")
	one.does(theBoss, "admin.users.setOwner", "team_id", one.first, "user_id", one.ids[placeOwner])
	full := func(way, who, role string) {
		t.Helper()
		if got := one.is(who); got != role+" "+role+" "+role {
			t.Errorf("%s: %s", way, got)
		}
		if why := one.error(who, "admin.organization.members"); why != "" {
			t.Errorf("%s: who is in the organization isn't theirs to read: %q", way, why)
		}
	}
	for _, role := range []string{"owner", "admin"} {
		for _, as := range []string{"is_restricted", "is_ultra_restricted"} {
			who := one.lead(role)
			asked := []string{"team_id", one.first, "user_id", one.ids[who], as, "true", "channel_ids", plans}
			if why := one.error(placeOwner, "admin.users.assign", asked...); why != "organization_role_higher" {
				t.Errorf("put in with %s: %q", as, why)
			}
			if err := one.asked(placeOwner, "admin.users.assign", asked...); refusalOf(err) != "organization_role_higher" {
				t.Errorf("an agent's person asked to put them in with %s: %v", as, err)
			}
			if got := one.is(who); got != role+"  "+role {
				t.Errorf("refused: %s", got)
			}
			one.does(placeOwner, "admin.users.assign", asked[:4]...)
			full("put in after that", who, role)
		}
		// An invitation says a guest, to an account picked or to an address.
		for _, as := range []string{"multi_channel_guest", "single_channel_guest"} {
			who := one.lead(role)
			one.does(placeOwner, "users.invites.send", "team_id", one.first, "accounts", who, "type", as, "channel_ids", plans)
			full("picked as a "+as, who, role)
			who = one.lead(role)
			one.arrives(who, one.first, "type", as, "channel_ids", plans)
			full("invited as a "+as, who, role)
		}
	}

	// Anyone else is a guest as they were let in, and may be put in as one.
	picked, put, invited := one.lead("member"), one.lead("member"), one.lead("member")
	one.does(placeOwner, "users.invites.send", "team_id", one.first, "accounts", picked, "type", "multi_channel_guest", "channel_ids", plans)
	one.does(placeOwner, "admin.users.assign", "team_id", one.first, "user_id", one.ids[put], "is_restricted", "true", "channel_ids", plans)
	one.arrives(invited, one.first, "type", "multi_channel_guest", "channel_ids", plans)
	for _, who := range []string{picked, put, invited} {
		if got := one.is(who); got != "member multi_channel_guest member" {
			t.Errorf("a member of the organization let in as a guest: %s", got)
		}
	}

	// A guest who left, made more in the organization since, comes back as that;
	// one who wasn't, as the guest they were.
	for _, who := range []string{picked, put} {
		one.does(theBoss, "admin.users.remove", "team_id", one.first, "user_id", one.ids[who])
	}
	one.does(theBoss, "admin.users.setAdmin", "team_id", one.org, "user_id", one.ids[picked])
	for _, who := range []string{picked, put} {
		one.does(placeOwner, "admin.users.restore", "team_id", one.first, "user_id", one.ids[who])
	}
	full("back", picked, "admin")
	if got := one.is(put); got != "member multi_channel_guest member" {
		t.Errorf("a guest back: %s", got)
	}
	one.does(theBoss, "admin.users.setRegular", "team_id", one.org, "user_id", one.ids[picked])
	if got := one.is(picked); got != "member member member" {
		t.Errorf("made a member of it like any other after that: %s", got)
	}
}

// TestAGuestLooksAfterTheOrganizationTheyAdminister has one who is a guest of a
// workspace and looks after the organization all the same, as some did before:
// they do what they do for all of it, and in that workspace what a guest does.
func TestAGuestLooksAfterTheOrganizationTheyAdminister(t *testing.T) {
	one := companyOf(t)
	one.does(theBoss, "admin.users.assign", "team_id", one.second, "user_id", one.ids[aGuest])
	for role, why := range map[string]string{"admin": "not_an_org_owner", "owner": ""} {
		if err := one.service.Data().Write(t.Context(), func(writer *store.Writer) error {
			user, err := writer.Person(aGuest, one.service.web.now())
			if err != nil {
				return err
			}
			if _, err := writer.SetOrganizationRole(one.org, user.PK, strings.Fields(one.is(aGuest))[0], role); err != nil {
				return err
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if got := strings.Fields(one.is(aGuest)); got[0] != role || !isGuest(got[1]) || got[2] != role {
			t.Fatalf("a guest of the first: %v", got)
		}
		if got := len(one.does(aGuest, "admin.organization.members")["members"].([]any)); got != 6 {
			t.Errorf("%s reads %d of the organization's people", role, got)
		}
		if got := one.does(aGuest, "admin.organization.standing"); got["is_admin"] != true || got["role"] != role {
			t.Errorf("%s stands: %v", role, got)
		}
		for _, method := range []string{"admin.users.setAdmin", "admin.users.setRegular"} {
			if got := one.error(aGuest, method, "team_id", one.org, "user_id", one.ids[anyone]); got != why {
				t.Errorf("%s calls %s: %q, not %q", role, method, got, why)
			}
			if err := one.asked(aGuest, method, "team_id", one.org, "user_id", one.ids[orgAdmin]); why != "" && refusalOf(err) != why {
				t.Errorf("%s's agent calls %s: %v", role, method, err)
			}
		}
		if got := one.error(aGuest, "admin.organization.transferOwnership", "user_id", one.ids[anyone]); got != "not_org_primary_owner" {
			t.Errorf("%s hands it on: %q", role, got)
		}
		for method, args := range map[string][]string{
			"admin.users.list": {"team_id", one.first}, "admin.users.setAdmin": {"team_id", one.first, "user_id", one.ids[anyone]},
			"admin.settings.get": {"team_id", one.first}, "admin.logs.list": nil, "admin.teams.settings.info": {"team_id", one.org},
		} {
			if got := one.error(aGuest, method, args...); got != "user_is_restricted" {
				t.Errorf("%s calls %s in the first: %q", role, method, got)
			}
		}
	}
}

// TestRoleGroupsFollowWhoComesIn has @admins of a workspace hold whoever looks
// after the organization as they come into it, by each way they do.
func TestRoleGroupsFollowWhoComesIn(t *testing.T) {
	one := grown(t)
	one.does(theBoss, "admin.settings.set", "team_id", one.first, "settings", `{"subteams_auto_create_admin":true}`)
	held := func(who string) bool {
		t.Helper()
		for _, raw := range one.does(theBoss, "usergroups.list", "team_id", one.first, "include_users", "true")["usergroups"].([]any) {
			if group := raw.(map[string]any); group["handle"] == "admins" {
				return slices.Contains(group["users"].([]any), any(one.ids[who]))
			}
		}
		t.Fatal("no @admins")
		return false
	}
	for way, comes := range map[string]func(string){
		"put in": func(who string) {
			one.does(theBoss, "admin.users.assign", "team_id", one.first, "user_id", one.ids[who])
		},
		"picked":  func(who string) { one.does(theBoss, "users.invites.send", "team_id", one.first, "accounts", who) },
		"invited": func(who string) { one.arrives(who, one.first) },
	} {
		who, member := one.lead("admin"), one.lead("member")
		if held(who) {
			t.Fatalf("%s: in it before they came", way)
		}
		comes(who)
		comes(member)
		if !held(who) || held(member) {
			t.Errorf("%s: an administrator of the organization in it %t, a member %t", way, held(who), held(member))
		}
		one.does(theBoss, "admin.users.remove", "team_id", one.first, "user_id", one.ids[who])
		out := held(who)
		one.does(theBoss, "admin.users.restore", "team_id", one.first, "user_id", one.ids[who])
		if out || !held(who) {
			t.Errorf("%s, put out and back: %t and %t", way, out, held(who))
		}
	}
}
