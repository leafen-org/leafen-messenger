package messenger

import "testing"

// TestAltPolicy: the workspace's own words on alt text are a web address, told
// every member's screen while everyone is asked for a picture's words, and
// gone once each chooses for themselves.
func TestAltPolicy(t *testing.T) {
	const admin, member = "admin00000000001", "member0000000002"
	routes, _ := serverWith(t)
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "the workspace")
	set := func(settings string) map[string]any {
		t.Helper()
		return call(t, routes, admin, "admin.settings.set", map[string]string{"settings": settings})
	}
	told := func() any {
		t.Helper()
		return ok(t, call(t, routes, member, "team.prefs.get", nil), "what screens follow")["prefs"].(map[string]any)["alt_text_policy_link"]
	}
	ok(t, set(`{"alt_text_reminder":"always","alt_text_policy_link":" example.com/alt-text "}`), "a link typed without https")
	if got := told(); got != "https://example.com/alt-text" {
		t.Fatalf("the link: %v", got)
	}
	for _, link := range []string{"javascript:alert(1)", "mailto:one@example.com", "not a link", "ftp://example.com/alt"} {
		if answer := set(`{"alt_text_policy_link":"` + link + `"}`); answer["error"] != "invalid_web_address" {
			t.Fatalf("%q: %v", link, answer)
		}
	}
	ok(t, set(`{"show_join_leave":true}`), "another setting")
	if got := told(); got != "https://example.com/alt-text" {
		t.Fatalf("the link after another setting: %v", got)
	}
	ok(t, set(`{"alt_text_reminder":"user"}`), "each chooses")
	if got := told(); got != "" {
		t.Fatalf("the link once each chooses: %v", got)
	}
}
