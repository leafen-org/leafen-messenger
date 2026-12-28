package messenger

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"testing"

	"leafen.org/leafen/internal/account"
)

// serverAccounts are a server's accounts as the messenger reads them: whether
// each is off, and how often who are off was asked.
type serverAccounts struct {
	off          map[string]bool
	version, all int
}

func (s *serverAccounts) turn(id string, off bool) {
	s.off[id] = off
	s.version++
}

func (s *serverAccounts) on(service *Service) *accountsOff {
	service.web.checks.AccountsVersion = func(context.Context) (string, error) { return strconv.Itoa(s.version), nil }
	service.web.checks.Accounts = func(_ context.Context, wanted account.AccountsWanted) ([]account.Account, error) {
		found := []account.Account{}
		if wanted.Off {
			s.all++
		}
		for _, id := range slices.Sorted(maps.Keys(s.off)) {
			if (!wanted.Off || s.off[id]) && (len(wanted.IDs) == 0 || slices.Contains(wanted.IDs, id)) {
				found = append(found, account.Account{UserID: id, Email: id + "@b.test", Suspended: s.off[id]})
			}
		}
		return found, nil
	}
	return &accountsOff{web: service.web}
}

// Someone whose account is off on the server is deactivated in the messenger, and in
// none of the channels, on the servers they are shared with either; it on again, they
// are back in all they had. Whom an administrator took out before stays out, a
// workspace keeps its primary owner, and nobody there has one back whose account is off.
func TestWhoseAccountIsOffIsDeactivated(t *testing.T) {
	s, ctx := newSharing(t, "open"), context.Background()
	const lineFourth = "fourth0000000004"
	fourth := ok(t, callAt(t, s.atB, lineFourth, "fay@b.test", "auth.test", nil), "auth.test")["user_id"].(string)
	tess := ok(t, callAt(t, s.atB, lineThird, "tess@b.test", "auth.test", nil), "auth.test")["user_id"].(string)
	ada := ok(t, callAt(t, s.atB, lineAdmin, "ada@a.test", "auth.test", nil), "auth.test")["user_id"].(string)
	mo := s.onB("auth.test", nil)["user_id"].(string)
	asAda := func(method string, args map[string]string) map[string]any {
		t.Helper()
		return callAt(t, s.atB, lineAdmin, "ada@a.test", method, args)
	}
	s.share()
	own := s.onB("conversations.create", map[string]string{"name": "own", "is_private": "true"})["channel"].(map[string]any)["id"].(string)
	for _, channel := range []string{s.channel, own} {
		s.onB("conversations.invite", map[string]string{"channel": channel, "users": tess + "," + ada + "," + fourth})
	}
	ok(t, asAda("admin.users.remove", map[string]string{"user_id": fourth}), "taken out by an administrator")
	in := func(service *Service, channel string) int {
		pk, err := service.Data().ConversationPK(ctx, channel)
		if err != nil {
			t.Fatal(err)
		}
		members, err := service.Data().MemberIDs(ctx, pk)
		if err != nil {
			t.Fatal(err)
		}
		return len(members)
	}
	are := func(what string, shared, private int) {
		t.Helper()
		eventually(t, what, func() bool {
			return in(s.a, s.channel) == shared+1 && in(s.b, s.channel) == shared+1 && in(s.b, own) == private
		})
	}
	deleted := func(id string) bool {
		return s.onB("users.info", map[string]string{"user": id})["user"].(map[string]any)["deleted"] == true
	}
	are("all of them are in both", 3, 3)

	server := &serverAccounts{off: map[string]bool{lineAdmin: false, lineMember: false, lineThird: false, lineFourth: false}}
	accounts := server.on(s.b)
	follow := func() {
		t.Helper()
		if err := accounts.follow(ctx); err != nil {
			t.Fatal(err)
		}
	}
	follow()
	if follow(); server.all != 1 {
		t.Fatalf("asked %d times who are off, though nothing changed", server.all)
	}
	for _, id := range []string{lineAdmin, lineThird, lineFourth} {
		server.turn(id, true)
	}
	follow()
	are("whose account is off is in no channel", 1, 1)
	if !deleted(tess) || !deleted(ada) || !deleted(fourth) || deleted(mo) {
		t.Fatal("whose account is off doesn't read as deactivated, or someone else does")
	}
	owner := s.onB("users.info", map[string]string{"user": ada})["user"].(map[string]any)
	if owner["is_primary_owner"] != true {
		t.Fatalf("the workspace has no primary owner any more: %v", owner)
	}
	if keeping, err := s.b.Data().Keeping(ctx, lineAdmin, s.b.web.now()); err != nil || keeping.PrimaryOwnerOf == "" {
		t.Fatalf("their account could go with the workspace left to nobody: %v %v", keeping, err)
	}
	standing, err := s.b.Standings().Of(ctx, []string{lineThird, lineFourth})
	if err != nil || standing[lineThird] != account.StandsAsMember || standing[lineFourth] != "" {
		t.Fatalf("the server is told otherwise of them than before: %v %v", standing, err)
	}

	// The account is the server's: an administrator here has nobody back.
	server.turn(lineAdmin, false)
	follow()
	if got := asAda("admin.users.restore", map[string]string{"user_id": tess}); got["error"] != "restricted_action" || got["detail"] != "account_off_on_server" {
		t.Fatalf("had back with their account off: %v", got)
	}
	// One the server is deleting isn't back, whatever else changes.
	delete(server.off, lineThird)
	server.version++
	if follow(); !deleted(tess) {
		t.Fatal("back with no account")
	}
	server.turn(lineThird, false)
	server.turn(lineFourth, false)
	follow()
	are("they are back in all they had", 3, 3)
	if deleted(tess) || deleted(ada) || !deleted(fourth) {
		t.Fatal("one is deactivated still, or whom an administrator took out is back")
	}
	said := map[string]int{}
	for _, one := range ok(t, asAda("admin.logs.list", map[string]string{"limit": "100"}), "logs")["entries"].([]any) {
		if entry := one.(map[string]any); entry["details"].(map[string]any)["by_server"] == true {
			said[entry["action"].(string)]++
		}
	}
	if said["user_deactivated"] != 2 || said["user_reactivated"] != 2 {
		t.Fatalf("the log says %v", said)
	}

	// Who comes in before the messenger looked again finds what they had.
	server.turn(lineThird, true)
	follow()
	server.turn(lineThird, false)
	if got := callAt(t, s.atB, lineThird, "tess@b.test", "conversations.info", map[string]string{"channel": own}); got["ok"] != true {
		t.Fatalf("come back, they are met with %v", got)
	}
}
