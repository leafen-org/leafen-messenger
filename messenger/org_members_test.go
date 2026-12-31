package messenger

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// company is an organization of two workspaces with somebody of every kind in
// it, each in both but the guest, of the first alone.
type company struct {
	t             *testing.T
	routes        http.Handler
	service       *Service
	ids           map[string]string
	first, second string
	org           string
}

const (
	theBoss, orgOwner, orgAdmin = "admin00000000001", "orgowner00000004", "orgadmin00000005"
	// Who owns the second workspace and nothing else, and who neither does.
	placeOwner, anyone, aGuest = "member0000000002", "third00000000003", "guest00000000006"
)

func companyOf(t *testing.T) *company { return companyWith(t, func(*account.Checks) {}) }

func companyWith(t *testing.T, change func(*account.Checks)) *company {
	t.Helper()
	routes, service := serverChecked(t, func(checks *account.Checks) {
		change(checks)
		checks.TakeReauth = func(request *http.Request, action string) error {
			if request.Header.Get(account.ReauthHeader) != "proof:"+action {
				return account.ErrReauthRequired
			}
			return nil
		}
	})
	one := &company{t: t, routes: routes, service: service, ids: map[string]string{}}
	one.first = one.does(theBoss, "admin.teams.create", "team_name", "First", "team_domain", "first")["team"].(string)
	for _, who := range []string{theBoss, orgOwner, orgAdmin, placeOwner, anyone, aGuest} {
		one.ids[who] = one.does(who, "auth.test")["user_id"].(string)
	}
	one.org = workspaceOf(t, service).Org
	if got := one.error(theBoss, "admin.users.setOwner", "team_id", one.org, "user_id", one.ids[orgOwner]); got != "not_an_enterprise" {
		t.Fatalf("an organization of one workspace: %q", got)
	}
	one.does(theBoss, "admin.users.setGuest", "team_id", one.first, "user_id", one.ids[aGuest], "channel_ids", channelOf(t, routes, theBoss, "plans"))
	one.second = one.does(theBoss, "admin.teams.create", "team_name", "Second", "team_domain", "second")["team"].(string)
	for _, who := range []string{orgOwner, orgAdmin, placeOwner, anyone} {
		one.does(theBoss, "admin.users.assign", "team_id", one.second, "user_id", one.ids[who])
	}
	ok(t, callProven(t, routes, theBoss, "admin.workspace.transferOwnership", "proof:"+transferAction(one.second), map[string]string{"team_id": one.second, "user_id": one.ids[placeOwner]}), "hand the second on")
	one.does(theBoss, "admin.users.setOwner", "team_id", one.org, "user_id", one.ids[orgOwner])
	one.does(theBoss, "admin.users.setAdmin", "team_id", one.org, "user_id", one.ids[orgAdmin])
	return one
}

func (one *company) call(who, method string, args ...string) map[string]any {
	one.t.Helper()
	asked := map[string]string{}
	for at := 0; at < len(args); at += 2 {
		asked[args[at]] = args[at+1]
	}
	return call(one.t, one.routes, who, method, asked)
}

func (one *company) does(who, method string, args ...string) map[string]any {
	one.t.Helper()
	return ok(one.t, one.call(who, method, args...), method)
}

func (one *company) error(who, method string, args ...string) string {
	one.t.Helper()
	why, _ := one.call(who, method, args...)["error"].(string)
	return why
}

// is what someone is in the organization, and is shown as in the first
// workspace and the second.
func (one *company) is(who string) string {
	one.t.Helper()
	data, said := one.service.Data(), []string{}
	user, err := data.UserOfAccount(one.t.Context(), who)
	if err != nil {
		one.t.Fatal(err)
	}
	role, err := data.OrgRole(one.t.Context(), one.org, user.PK)
	if err != nil {
		one.t.Fatal(err)
	}
	said = append(said, role)
	workspaces, err := data.Workspaces(one.t.Context())
	if err != nil {
		one.t.Fatal(err)
	}
	for _, id := range []string{one.first, one.second} {
		at := slices.IndexFunc(workspaces, func(place store.Workspace) bool { return place.ID == id })
		person, err := data.PersonByID(one.t.Context(), workspaces[at], one.ids[who])
		switch {
		case err != nil || person.Deactivated:
			said = append(said, "-")
		default:
			said = append(said, person.Role)
		}
	}
	return strings.Join(said, " ")
}

// logged are how many records of an action about someone the organization's log
// keeps.
func (one *company) logged(action, about string) int {
	one.t.Helper()
	count := 0
	for _, raw := range one.does(theBoss, "admin.logs.list", "action", action, "limit", "1000")["entries"].([]any) {
		if entity, _ := raw.(map[string]any)["entity"].(map[string]any); entity != nil {
			if user, _ := entity["user"].(map[string]any); user["id"] == one.ids[about] {
				count++
			}
		}
	}
	return count
}

// TestOrganizationRolesAreItsOwnersToGive has everybody of an organization try
// to give and take a role in all of it: its primary owner gives and takes both,
// its owners make others both and take back an administrator's, and nobody else
// does either, by whichever way they ask; whoever is refused changes nobody.
func TestOrganizationRolesAreItsOwnersToGive(t *testing.T) {
	one := companyOf(t)
	set := map[string]string{"owner": "admin.users.setOwner", "admin": "admin.users.setAdmin", "member": "admin.users.setRegular"}
	for _, refused := range []struct{ who, to, whom, why string }{
		{orgOwner, "admin", orgOwner, "cannot_be_self"}, {theBoss, "member", theBoss, "cannot_be_self"},
		{orgOwner, "member", theBoss, "cannot_be_primary_owner"}, {orgOwner, "owner", aGuest, "invalid_role_for_user"}, {theBoss, "admin", aGuest, "invalid_role_for_user"},
		{orgAdmin, "owner", anyone, "not_an_org_owner"}, {orgAdmin, "admin", anyone, "not_an_org_owner"}, {orgAdmin, "member", orgOwner, "not_an_org_owner"},
		{placeOwner, "admin", anyone, "not_an_org_owner"}, {placeOwner, "member", orgAdmin, "not_an_org_owner"}, {anyone, "owner", anyone, "not_an_org_owner"},
		{aGuest, "owner", anyone, "user_is_restricted"}, {theBoss, "owner", "nobody", "user_not_found"},
	} {
		if got := one.error(refused.who, set[refused.to], "team_id", one.org, "user_id", one.ids[refused.whom]); got != refused.why {
			t.Errorf("%s makes %s %s of the organization: %q, not %q", refused.who, refused.whom, refused.to, got, refused.why)
		}
	}
	if got := one.is(anyone) + ", " + one.is(orgOwner) + ", " + one.is(orgAdmin) + ", " + one.is(placeOwner); got != "member member member, owner owner owner, admin admin admin, member member primary_owner" {
		t.Fatalf("after what was refused: %s", got)
	}

	// Its owners make another one, whom only its primary owner makes less.
	one.does(orgOwner, set["owner"], "team_id", one.org, "user_id", one.ids[anyone])
	for _, to := range []string{"admin", "member"} {
		if got := one.error(orgOwner, set[to], "team_id", one.org, "user_id", one.ids[anyone]); got != "not_org_primary_owner" {
			t.Errorf("an owner makes another %s: %q", to, got)
		}
	}
	one.does(theBoss, set["admin"], "team_id", one.org, "user_id", one.ids[anyone])
	if got := one.is(anyone); got != "admin admin admin" {
		t.Errorf("an owner made an administrator: %s", got)
	}
	one.does(orgOwner, set["member"], "team_id", one.org, "user_id", one.ids[anyone])
	if got := one.is(anyone); got != "member member member" {
		t.Errorf("an administrator made a member by an owner: %s", got)
	}

	// Taken back, theirs in each workspace goes with it, but one they own; and
	// what they are made already leaves no record.
	one.does(theBoss, "admin.users.setOwner", "team_id", one.first, "user_id", one.ids[placeOwner])
	for range 3 {
		one.does(theBoss, set["admin"], "team_id", one.org, "user_id", one.ids[placeOwner])
	}
	if got := one.logged("role_change_to_admin", placeOwner); got != 1 {
		t.Errorf("made an administrator three times: %d records", got)
	}
	one.does(theBoss, set["member"], "team_id", one.org, "user_id", one.ids[placeOwner])
	if got := one.is(placeOwner); got != "member member primary_owner" {
		t.Errorf("a workspace's primary owner, no more of the organization: %s", got)
	}

	// An app its people use answers no such call, nor does its bot.
	manifest := strings.Replace(overseerManifest, "ROTATES", "false", 1)
	app := one.does(theBoss, "apps.manifest.create", "manifest", manifest)["app_id"].(string)
	token, bot, _ := lets(t, one.routes, theBoss, app, false)
	for _, held := range []string{token, bot} {
		if got := asToken(t, one.routes, held, set["owner"], map[string]any{"team_id": one.org, "user_id": one.ids[anyone]}); got["ok"] == true {
			t.Errorf("an app gives the organization's role: %v", got)
		}
		if got := asToken(t, one.routes, held, "admin.organization.members", nil); got["ok"] == true {
			t.Errorf("an app reads who looks after the organization: %v", got)
		}
	}
}

// TestNoWayAroundAnOrganizationRole has whoever owns one workspace make one of
// the organization's owners or administrators a guest or a member there, or put
// them out of the last one they are in and in anew: each keeps their role.
func TestNoWayAroundAnOrganizationRole(t *testing.T) {
	one := companyOf(t)
	general := one.does(orgOwner, "conversations.create", "team_id", one.second, "name", "of-the-second")["channel"].(map[string]any)["id"].(string)
	for _, whom := range []string{orgOwner, orgAdmin} {
		before := one.is(whom)
		for method, args := range map[string][]string{"admin.users.setGuest": {"channel_ids", general}, "admin.users.setRegular": nil} {
			asked := append([]string{"team_id", one.second, "user_id", one.ids[whom]}, args...)
			if got := one.error(placeOwner, method, asked...); got != "organization_role_higher" {
				t.Errorf("%s of %s: %q", method, whom, got)
			}
			if err := one.asked(placeOwner, method, asked...); refusalOf(err) != "organization_role_higher" {
				t.Errorf("an agent's person asked to %s %s: %v", method, whom, err)
			}
		}
		if got := one.is(whom); got != before {
			t.Fatalf("%s: %s, and before %s", whom, got, before)
		}
		// Of two they are in, one may let them go.
		one.does(theBoss, "admin.users.remove", "team_id", one.first, "user_id", one.ids[whom])
		for _, method := range []string{"admin.users.remove", "admin.users.deactivate"} {
			if got := one.error(placeOwner, method, "team_id", one.second, "user_id", one.ids[whom]); got != "organization_role_held" {
				t.Errorf("%s of %s, in none other: %q", method, whom, got)
			}
			if err := one.asked(placeOwner, method, "team_id", one.second, "user_id", one.ids[whom]); refusalOf(err) != "organization_role_held" {
				t.Errorf("an agent's person asked to %s %s, in none other: %v", method, whom, err)
			}
		}
		if got, held := one.is(whom), strings.Fields(before)[0]; got != held+" - "+held {
			t.Errorf("%s after it: %s", whom, got)
		}
		one.does(theBoss, "admin.users.assign", "team_id", one.first, "user_id", one.ids[whom])
		if got := one.is(whom); got != before {
			t.Errorf("%s back in the first: %s, and before %s", whom, got, before)
		}
	}
	// Whoever may take the role may put them out with it.
	for _, team := range []string{one.first, one.second} {
		one.does(orgOwner, "admin.users.remove", "team_id", team, "user_id", one.ids[orgAdmin])
	}
	if got := one.is(orgAdmin); got != "admin - -" {
		t.Errorf("put out of both: %s", got)
	}
}

// asked is what an agent's person would be asked before a call: nil, or why
// they wouldn't be.
func (one *company) asked(who, method string, args ...string) error {
	one.t.Helper()
	values := map[string]string{}
	for at := 0; at < len(args); at += 2 {
		values[args[at]] = args[at+1]
	}
	request := httptest.NewRequest(http.MethodPost, Prefix+"api/"+method, strings.NewReader(form(values)))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if !AgentAsks(request) {
		one.t.Fatalf("%s asks nobody", method)
	}
	_, err := one.service.AppQuestion(request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: who, Name: who, SessionID: "s"})), "en")
	return err
}

func refusalOf(err error) string {
	refusal := account.AppRefusal{}
	if !errors.As(err, &refusal) {
		return ""
	}
	why, _ := refusal.Body.(map[string]any)["error"].(string)
	return why
}

// TestOrganizationHandedOn has an organization's primary owner alone hand it
// on, proven again to be them, to a full member: there is one always, who was is
// an owner of it, and each workspace stays whose it is.
func TestOrganizationHandedOn(t *testing.T) {
	one := companyOf(t)
	const method = "admin.organization.transferOwnership"
	proof := "proof:" + orgTransferAction(one.org)
	hand := func(who, whom, proof string) string {
		t.Helper()
		why, _ := callProven(t, one.routes, who, method, proof, map[string]string{"user_id": one.ids[whom]})["error"].(string)
		return why
	}
	for _, refused := range []struct{ who, whom, proof, why string }{
		{theBoss, anyone, "", account.ReauthRequired}, {theBoss, anyone, "proof:" + transferAction(one.first), account.ReauthRequired},
		{theBoss, theBoss, proof, "cannot_be_self"}, {theBoss, aGuest, proof, "not_a_full_member"}, {theBoss, "nobody", proof, "user_not_found"},
		{orgOwner, orgOwner, proof, "not_org_primary_owner"}, {orgAdmin, anyone, proof, "not_org_primary_owner"},
		{placeOwner, placeOwner, proof, "not_org_primary_owner"}, {aGuest, anyone, proof, "user_is_restricted"},
	} {
		if got := hand(refused.who, refused.whom, refused.proof); got != refused.why {
			t.Errorf("%s hands it to %s: %q, not %q", refused.who, refused.whom, got, refused.why)
		}
	}
	if err := one.asked(orgOwner, method, "user_id", one.ids[anyone]); refusalOf(err) != "not_org_primary_owner" {
		t.Errorf("an owner's agent asks: %v", err)
	}
	if err := one.asked(theBoss, method, "user_id", one.ids[anyone]); err != nil {
		t.Errorf("its primary owner's agent asks: %v", err)
	}
	app := one.does(theBoss, "apps.manifest.create", "manifest", strings.Replace(overseerManifest, "ROTATES", "false", 1))["app_id"].(string)
	token, _, _ := lets(t, one.routes, theBoss, app, true)
	if got := administersBy(t, one.routes, token); got != "" {
		t.Fatalf("an app its primary owner lets administer: %q", got)
	}
	if got := hand(theBoss, anyone, proof); got != "" {
		t.Fatalf("handed on: %q", got)
	}
	if got := one.is(theBoss) + ", " + one.is(anyone) + ", " + one.is(placeOwner); got != "owner primary_owner owner, primary_owner owner owner, member member primary_owner" {
		t.Errorf("after it: %s", got)
	}
	if one.logged("owner_transferred", anyone) != 1 {
		t.Error("it is not in the log")
	}
	// What an app was let do for all of it was their yes, and ends with it.
	if got := administersBy(t, one.routes, token); got != "missing_scope" {
		t.Errorf("an app they let administer: %q", got)
	}
	// Not theirs any more to give back, nor to take an owner's.
	if got := hand(theBoss, theBoss, proof); got != "not_org_primary_owner" {
		t.Errorf("who was takes it back: %q", got)
	}
	if got := one.error(theBoss, "admin.users.setRegular", "team_id", one.org, "user_id", one.ids[orgOwner]); got != "not_org_primary_owner" {
		t.Errorf("who was makes an owner less: %q", got)
	}
	one.does(anyone, "admin.users.setRegular", "team_id", one.org, "user_id", one.ids[theBoss])
	if got := one.is(theBoss); got != "member primary_owner member" {
		t.Errorf("who was, made a member of it: %s", got)
	}
}

// TestOrganizationMembersAreItsAdministratorsToRead has its owners and
// administrators read who is what in all of it, with what each may make of
// them, and nobody else.
func TestOrganizationMembersAreItsAdministratorsToRead(t *testing.T) {
	one := companyOf(t)
	for _, who := range []string{placeOwner, anyone, aGuest} {
		if got := one.error(who, "admin.organization.members"); got == "" {
			t.Errorf("%s reads who is in the organization", who)
		}
	}
	may := func(who string) map[string]string {
		found := map[string]string{}
		for _, raw := range one.does(who, "admin.organization.members")["members"].([]any) {
			member := raw.(map[string]any)
			words := []string{}
			for _, to := range member["may"].([]any) {
				words = append(words, to.(string))
			}
			for account, id := range one.ids {
				if id == member["id"] {
					found[account] = member["role"].(string) + ": " + strings.Join(words, " ")
				}
			}
		}
		return found
	}
	for who, want := range map[string]map[string]string{
		theBoss:  {theBoss: "primary_owner: ", orgOwner: "owner: admin member", orgAdmin: "admin: owner member", placeOwner: "member: owner admin", anyone: "member: owner admin", aGuest: "member: "},
		orgOwner: {theBoss: "primary_owner: ", orgOwner: "owner: ", orgAdmin: "admin: owner member", placeOwner: "member: owner admin", anyone: "member: owner admin", aGuest: "member: "},
		orgAdmin: {theBoss: "primary_owner: ", orgOwner: "owner: ", orgAdmin: "admin: ", placeOwner: "member: ", anyone: "member: ", aGuest: "member: "},
	} {
		got := may(who)
		for whom, is := range want {
			if got[whom] != is {
				t.Errorf("%s reads %s: %q, not %q", who, whom, got[whom], is)
			}
		}
	}
	page := one.does(theBoss, "admin.organization.members", "limit", "2")
	if next := page["response_metadata"].(map[string]any)["next_cursor"]; len(page["members"].([]any)) != 2 || page["total_count"] != 6.0 || next != "2" {
		t.Errorf("two at a time: %v", page)
	}
	if leads := one.does(theBoss, "admin.organization.members", "leads", "true"); leads["total_count"] != 3.0 {
		t.Errorf("who looks after it: %v", leads["total_count"])
	}
	if !slackapi.MethodChanges("admin.organization.transferOwnership") || slackapi.MethodChanges("admin.organization.members") {
		t.Error("what each method does")
	}
}

// TestRoleGroupsFollowAnOrganizationRole has @admins and @owners of a workspace
// follow what someone is made in the whole organization, and one that couldn't be
// kept, its handle another workspace's, fail nobody's change.
func TestRoleGroupsFollowAnOrganizationRole(t *testing.T) {
	one := companyOf(t)
	const on = `{"subteams_auto_create_admin":true,"subteams_auto_create_owner":true}`
	one.does(theBoss, "admin.settings.set", "team_id", one.first, "settings", on)
	if got := one.error(theBoss, "admin.settings.set", "team_id", one.second, "settings", on); got != "handle_already_exists" {
		t.Fatalf("the same handles in the second: %q", got)
	}
	holds := func(handle string) string {
		found := []string{}
		for _, raw := range one.does(theBoss, "usergroups.list", "team_id", one.first, "include_users", "true")["usergroups"].([]any) {
			if group := raw.(map[string]any); group["handle"] == handle {
				for account, id := range one.ids {
					if slices.Contains(group["users"].([]any), any(id)) {
						found = append(found, account)
					}
				}
			}
		}
		slices.Sort(found)
		return strings.Join(found, " ")
	}
	if admins, owners := holds("admins"), holds("owners"); admins != theBoss+" "+orgAdmin+" "+orgOwner || owners != theBoss+" "+orgOwner {
		t.Fatalf("at first: %q and %q", admins, owners)
	}
	one.does(theBoss, "admin.users.setRegular", "team_id", one.org, "user_id", one.ids[orgOwner])
	one.does(theBoss, "admin.users.setOwner", "team_id", one.org, "user_id", one.ids[anyone])
	if admins, owners := holds("admins"), holds("owners"); admins != theBoss+" "+orgAdmin+" "+anyone || owners != theBoss+" "+anyone {
		t.Errorf("after it: %q and %q", admins, owners)
	}
	one.does(placeOwner, "admin.users.setAdmin", "team_id", one.second, "user_id", one.ids[orgOwner])
}

// TestAnOrganizationKeepsSomebodyToOwnIt has the workspace an organization's
// primary owner alone is in stay while there is another, until they are in that
// one too; and one of its frontline members made no more than that first.
func TestAnOrganizationKeepsSomebodyToOwnIt(t *testing.T) {
	one := companyOf(t)
	gone := func(who, team string) string {
		t.Helper()
		why, _ := callProven(t, one.routes, who, "admin.workspace.delete", "proof:"+deleteAction(team), map[string]string{"team_id": team})["error"].(string)
		return why
	}
	ok(t, callProven(t, one.routes, theBoss, "admin.workspace.transferOwnership", "proof:"+transferAction(one.first), map[string]string{"team_id": one.first, "user_id": one.ids[orgOwner]}), "hand the first on")
	one.does(theBoss, "workspaces.leave", "team_id", one.first)
	for _, why := range []string{gone(placeOwner, one.second), one.error(placeOwner, "admin.workspace.deletion", "team_id", one.second), refusalOf(one.asked(placeOwner, "admin.workspace.delete", "team_id", one.second))} {
		if why != "organization_owner_only_here" {
			t.Errorf("the one workspace its primary owner is in: %q", why)
		}
	}
	for _, who := range []string{placeOwner, orgOwner} {
		if got := one.error(who, "admin.users.remove", "team_id", one.second, "user_id", one.ids[theBoss]); got == "" {
			t.Errorf("%s puts its primary owner out", who)
		}
	}
	one.does(orgOwner, "admin.users.assign", "team_id", one.first, "user_id", one.ids[theBoss])
	if got := one.is(theBoss); got != "primary_owner owner owner" && got != "primary_owner primary_owner primary_owner" {
		t.Errorf("its primary owner in both: %s", got)
	}
	one.does(theBoss, "admin.frontline.set", "enabled", "true")
	one.does(theBoss, "admin.users.setFrontline", "user_id", one.ids[anyone], "frontline", "true")
	if got := one.error(theBoss, "admin.users.setAdmin", "team_id", one.org, "user_id", one.ids[anyone]); got != "frontline_member" {
		t.Errorf("a frontline member made its administrator: %q", got)
	}
	if got := gone(placeOwner, one.second); got != "" {
		t.Errorf("deleted, its primary owner in the other: %q", got)
	}
}

// TestAGroupTakesNobodyOutOfTheirRole has a company group let go of two of the
// organization's administrators: from the only workspace one is in they don't
// go, as they would come back to it as less; the other goes from one of two.
func TestAGroupTakesNobodyOutOfTheirRole(t *testing.T) {
	on, version := []string{orgOwner, orgAdmin}, "1"
	groups := func() ([]account.CompanyGroup, error) {
		return []account.CompanyGroup{{ID: "eng", Name: "Engineers", Members: max(1, len(on))}}, nil
	}
	one := companyWith(t, func(checks *account.Checks) {
		checks.AccountsVersion = func(context.Context) (string, error) { return version, nil }
		checks.CompanyGroups = func(context.Context) ([]account.CompanyGroup, error) { return groups() }
		checks.CompanyGroupsAmong = func(context.Context, []string) ([]account.CompanyGroup, error) { return groups() }
		checks.InCompanyGroups = func(_ context.Context, who string) ([]string, error) {
			if slices.Contains(on, who) {
				return []string{"eng"}, nil
			}
			return nil, nil
		}
		checks.Accounts = func(_ context.Context, wanted account.AccountsWanted) ([]account.Account, error) {
			ids, found := slices.Clone(wanted.IDs), []account.Account{}
			if len(wanted.Groups) > 0 {
				ids = append(ids, on...)
			}
			for _, id := range ids {
				found = append(found, account.Account{UserID: id, Name: id, Email: id + "@example.test", Proven: true})
			}
			return found, nil
		}
	})
	follow := func() {
		t.Helper()
		if err := one.service.web.companyGroups.follow(t.Context(), true); err != nil {
			t.Fatal(err)
		}
	}
	group := one.does(theBoss, "admin.idpGroups.list")["groups"].([]any)[0].(map[string]any)["id"].(string)
	one.does(theBoss, "admin.usergroups.addTeams", "usergroup_id", group, "team_ids", one.second, "auto_provision", "true")
	follow()
	one.does(theBoss, "admin.users.remove", "team_id", one.first, "user_id", one.ids[orgAdmin])
	on, version = nil, "2"
	follow()
	if got := one.is(orgAdmin) + ", " + one.is(orgOwner); got != "admin - admin, owner owner -" {
		t.Errorf("after the group let go of both: %s", got)
	}
}
