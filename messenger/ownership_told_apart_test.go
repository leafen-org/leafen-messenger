package messenger

import (
	"context"
	"slices"
	"testing"

	"leafen.org/leafen/internal/account"
)

// TestHeirsToldApart: two a workspace may go to who are alike in all it shows
// of them — name, name in full, the day they came — are told apart by their
// account's address, or their ID where it has none; whoever anything else
// tells apart has neither said of them.
func TestHeirsToldApart(t *testing.T) {
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	routes, service := serverChecked(t, func(checks *account.Checks) {
		checks.Accounts = func(_ context.Context, wanted account.AccountsWanted) ([]account.Account, error) {
			accounts := []account.Account{}
			for id, email := range map[string]string{admin: "ada@example.com", member: "mo@example.com", third: ""} {
				if len(wanted.IDs) == 0 || slices.Contains(wanted.IDs, id) {
					accounts = append(accounts, account.Account{UserID: id, Email: email})
				}
			}
			return accounts, nil
		}
	})
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "the workspace")
	ids := map[string]string{}
	for _, who := range []string{admin, member, third} {
		ids[who] = ok(t, call(t, routes, who, "auth.test", nil), "who they are")["user_id"].(string)
	}
	apart := func() map[string]string {
		t.Helper()
		heirs, err := service.WorkspaceOwners().Heirs(t.Context(), account.HeirsAsked{Workspace: workspaceOf(t, service).ID, By: admin})
		if err != nil || len(heirs.People) != 2 {
			t.Fatalf("who it may go to: %v %v", heirs, err)
		}
		said := map[string]string{}
		for _, one := range heirs.People {
			said[one.ID] = one.Apart
		}
		return said
	}
	called := func(who, profile string) {
		t.Helper()
		ok(t, call(t, routes, who, "users.profile.set", map[string]string{"profile": profile}), "a name")
	}
	if got := apart(); got[ids[member]] != "" || got[ids[third]] != "" {
		t.Fatalf("two of two names: %v", got)
	}
	called(member, `{"real_name":"Kim Min","display_name":"kim"}`)
	called(third, `{"real_name":"Kim Minseo","display_name":"kim"}`)
	if got := apart(); got[ids[member]] != "" || got[ids[third]] != "" {
		t.Fatalf("two whose names in full differ: %v", got)
	}
	called(third, `{"real_name":"Kim Min","display_name":"kim"}`)
	if got := apart(); got[ids[member]] != "mo@example.com" || got[ids[third]] != ids[third] {
		t.Fatalf("two alike in all: %v", got)
	}
}
