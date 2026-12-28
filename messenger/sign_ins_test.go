package messenger

import (
	"context"
	"slices"
	"testing"
	"time"

	"leafen.org/leafen/internal/account"
)

// A workspace's administrators read its people's sign-ins as the Web API's
// access logs and sessions, end them by the server's rule — whose own refusal
// they say —, and are sent to the server's page for how long they last.
func TestSignInsOfWorkspace(t *testing.T) {
	const admin, member = "admin00000000001", "member0000000002"
	at := time.Date(2026, 12, 14, 9, 48, 0, 0, time.UTC)
	ended := []string{}
	refuse := false
	routes, _ := serverChecked(t, func(checks *account.Checks) {
		checks.SignIns = func(_ context.Context, by account.Identity, users []string, before time.Time, limit int) ([]account.SignIn, error) {
			all := []account.SignIn{
				{UserID: member, First: at.Add(-time.Hour), Last: at, Count: 3, Client: account.ClientBrowser, Device: "macOS · Chrome", IP: "192.0.2.7", Country: "KR"},
				{UserID: admin, First: at.Add(-2 * time.Hour), Last: at.Add(-time.Minute), Count: 1, Client: account.ClientIOS, Device: "iPhone"},
			}
			found := []account.SignIn{}
			for _, one := range all {
				if slices.Contains(users, one.UserID) && (before.IsZero() || one.Last.Before(before)) && len(found) < limit {
					found = append(found, one)
				}
			}
			return found, nil
		}
		// By the day: on the 14th the member signed in, on the 16th in Seoul
		// they last used it.
		checks.SignInDays = func(_ context.Context, _ account.Identity, users []string, zone *time.Location, before time.Time, limit int) ([]account.SignIn, error) {
			used := at.Add(30 * time.Hour)
			all := []account.SignIn{
				{UserID: member, Used: used, Client: account.ClientBrowser, Device: zone.String()},
				{UserID: member, First: at.Add(-time.Hour), Last: at, Count: 2, Client: account.ClientBrowser, Device: zone.String()},
			}
			if !before.IsZero() {
				all = slices.DeleteFunc(all, func(one account.SignIn) bool { return !one.Latest().Before(before) })
			}
			return all[:min(len(all), limit)], nil
		}
		checks.Sessions = func(_ context.Context, _ account.Identity, user string) ([]account.Session, error) {
			return []account.Session{{ID: "s1", Client: account.ClientAndroid, Device: "Android", Created: at, LastUsed: at}}, nil
		}
		checks.EndSessions = func(_ context.Context, _ account.Identity, user string, sessions []string, kind account.SessionKind) error {
			if refuse {
				return account.ErrSignInsNotAllowed
			}
			ended = append(ended, user+" "+string(kind)+" "+slices.Concat(sessions, []string{""})[0])
			return nil
		}
		checks.SessionLimits = func(context.Context, string) (account.SessionLimits, error) {
			return account.SessionLimits{Browser: 14 * 24 * time.Hour}, nil
		}
	})
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Synthetic Team", "team_domain": "synthetic"}), "admin.teams.create")
	memberID := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)

	if got := call(t, routes, member, "team.accessLogs", nil); got["error"] != "not_an_admin" {
		t.Fatalf("a member read the access logs: %v", got)
	}
	page := ok(t, call(t, routes, admin, "team.accessLogs", map[string]string{"count": "1"}), "team.accessLogs")
	logins := page["logins"].([]any)
	first := logins[0].(map[string]any)
	if len(logins) != 1 || first["user_id"] != memberID || first["device"] != "macOS · Chrome" || first["count"] != float64(3) || first["country"] != "KR" {
		t.Fatalf("first page: %v", page)
	}
	cursor := page["response_metadata"].(map[string]any)["next_cursor"].(string)
	rest := ok(t, call(t, routes, admin, "team.accessLogs", map[string]string{"count": "1", "cursor": cursor}), "team.accessLogs again")
	if logins := rest["logins"].([]any); len(logins) != 1 || logins[0].(map[string]any)["client"] != "ios" || rest["response_metadata"].(map[string]any)["next_cursor"] != "" {
		t.Fatalf("next page: %v", rest)
	}

	byDay := ok(t, call(t, routes, admin, "team.accessLogs", map[string]string{"count": "1", "time_zone": "Asia/Seoul"}), "by the day")
	last := byDay["logins"].([]any)[0].(map[string]any)
	if used := float64(at.Add(30 * time.Hour).Unix()); last["count"] != float64(0) || last["date_used"] != used || last["date_last"] != used || last["device"] != "Asia/Seoul" {
		t.Fatalf("the day it was last used: %v", byDay)
	}
	cursor = byDay["response_metadata"].(map[string]any)["next_cursor"].(string)
	byDay = ok(t, call(t, routes, admin, "team.accessLogs", map[string]string{"count": "1", "time_zone": "Asia/Seoul", "cursor": cursor}), "the day before")
	made := byDay["logins"].([]any)[0].(map[string]any)
	if _, said := made["date_used"]; said || made["count"] != float64(2) || made["date_last"] != float64(at.Unix()) || byDay["response_metadata"].(map[string]any)["next_cursor"] != "" {
		t.Fatalf("the day it signed in: %v", byDay)
	}
	if got := call(t, routes, admin, "team.accessLogs", map[string]string{"time_zone": "Nowhere/Here"}); got["error"] != "invalid_arguments" {
		t.Fatalf("a zone there isn't: %v", got)
	}

	listed := ok(t, call(t, routes, admin, "admin.users.session.list", map[string]string{"user_id": memberID}), "admin.users.session.list")["active_sessions"].([]any)
	session := listed[0].(map[string]any)
	if len(listed) != 1 || session["session_id"] != memberID+".s1" || session["client"] != "android" {
		t.Fatalf("sessions: %v", listed)
	}
	ok(t, call(t, routes, admin, "admin.users.session.invalidate", map[string]string{"session_id": memberID + ".s1"}), "invalidate")
	ok(t, call(t, routes, admin, "admin.users.session.reset", map[string]string{"user_id": memberID, "mobile_only": "true"}), "reset")
	if want := []string{member + "  s1", member + " mobile "}; !slices.Equal(ended, want) {
		t.Fatalf("ended %q, want %q", ended, want)
	}
	refuse = true
	if got := call(t, routes, admin, "admin.users.session.reset", map[string]string{"user_id": memberID}); got["error"] != "not_allowed" {
		t.Fatalf("the server's refusal: %v", got)
	}
	settings := ok(t, call(t, routes, admin, "admin.users.session.getSettings", map[string]string{"user_ids": memberID}), "getSettings")["session_settings"].([]any)
	if settings[0].(map[string]any)["duration"] != float64(14*24*3600) {
		t.Fatalf("settings: %v", settings)
	}
	if got := call(t, routes, admin, "admin.users.session.setSettings", map[string]string{"user_ids": memberID, "duration": "3600"}); got["error"] != "feature_not_enabled" {
		t.Fatalf("set here: %v", got)
	}
}
