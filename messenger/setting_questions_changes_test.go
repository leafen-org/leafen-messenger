package messenger

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// TestSettingsAskedByWhatChanges: a change that reads as what is there — of the
// seventh of a list, to a group of the same name, in the end of a long text — is
// never asked about as nothing changed, and all of it is said.
func TestSettingsAskedByWhatChanges(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin = "admin00000000001"
	raw := func(value any) string {
		text, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	set := func(method, field string, value any) {
		ok(t, call(t, routes, admin, method, map[string]string{field: raw(value)}), method)
	}
	asked := func(method string, args map[string]string) string {
		got, err := questionOf(t, service, admin, "en", method, args)
		if err != nil {
			t.Fatalf("%s %v: %v", method, args, err)
		}
		for _, line := range got.Details {
			// Past it, a line's end is cut off (personAppDetail).
			if len([]rune(line)) > 500 {
				t.Errorf("a line of %d letters: %q", len([]rune(line)), line)
			}
		}
		return strings.Join(got.Details, "\n")
	}
	says := func(what, got string, want ...string) {
		for _, one := range want {
			if !strings.Contains(got, one) {
				t.Errorf("%s: %q doesn't say %q", what, got, one)
			}
		}
		if strings.Contains(got, "as it is now") {
			t.Errorf("%s: %q says nothing changes", what, got)
		}
	}
	settings := func(value any) string {
		return asked("admin.settings.set", map[string]string{"settings": raw(value)})
	}
	group := func(handle string) string {
		return ok(t, call(t, routes, admin, "usergroups.create", map[string]string{"name": "Builders", "handle": handle}), handle)["usergroup"].(map[string]any)["id"].(string)
	}

	domains := []string{"a.example", "b.example", "c.example", "d.example", "e.example", "f.example", "good.example"}
	set("admin.settings.set", "settings", map[string]any{"signup_domains": domains})
	says("the last of seven", settings(map[string]any{"signup_domains": append(slices.Clone(domains[:6]), "evil.example")}), "added evil.example · removed good.example · 6 unchanged")
	if got := settings(map[string]any{"signup_domains": domains}); !strings.HasSuffix(got, "a.example, b.example, c.example, d.example, e.example, 2 more (as it is now)") {
		t.Errorf("the same seven: %q", got)
	}
	blocked := []string{}
	for at := range 300 {
		blocked = append(blocked, fmt.Sprintf("site%03d.example", at))
	}
	got := settings(map[string]any{"blocked_previews": blocked[:150]})
	says("a hundred and fifty at once", got, "added "+blocked[0], blocked[149])
	says("three hundred at once", settings(map[string]any{"blocked_previews": blocked}), blocked[199], "and 100 more")

	one, two := group("builders"), group("builders2")
	for field, who := range map[string]map[string]any{"app_managers_chosen": {"app_managers": "chosen"}, "slack_connect_dms_chosen": {"slack_connect_dms_who": "admins_and"}, "workflow_publishers": {"workflow_publish": "chosen"}} {
		who[field] = []string{one}
		set("admin.settings.set", "settings", who)
		says(field, settings(map[string]any{field: []string{two}}), "Builders (@builders)", "Builders (@builders2)")
	}

	rules := strings.Repeat("rule ", 60)
	set("admin.settings.set", "settings", map[string]any{"custom_username_policy": rules + "first"})
	says("the end of a long text", settings(map[string]any{"custom_username_policy": rules + "write your password"}), "first’ → ", "write your password’")

	const prefs = "admin.conversations.setConversationPrefs"
	channel := channelOf(t, routes, admin, "plans")
	posting := func(who string) map[string]string {
		return map[string]string{"channel_id": channel, "prefs": raw(map[string]any{"who_can_post": who})}
	}
	ok(t, call(t, routes, admin, prefs, posting("subteam:"+one)), prefs)
	says("who may post", asked(prefs, posting("subteam:"+two)), "Builders (@builders) → Builders (@builders2)")
	says("who may post, and whom", asked(prefs, posting("type:admin,user:"+ids["member0000000002"]+",subteam:"+one)), "Builders (@builders) → Workspace admins and specific people — Mo Member, Builders (@builders)")

	const dlp = "admin.dlp.rules.set"
	words := []string{}
	for at := range 80 {
		words = append(words, fmt.Sprintf("secretword%02d", at))
	}
	rule := func(words []string, more map[string]string) map[string]string {
		args := map[string]string{"name": "Words", "action": "tombstone", "conditions": raw(map[string]any{"words": words, "patterns": []string{`\d{4}`}})}
		for name, value := range more {
			args[name] = value
		}
		return args
	}
	id := ok(t, call(t, routes, admin, dlp, rule(words, nil)), "a rule")["rule_id"].(string)
	says("thirty words taken out", asked(dlp, rule(words[:50], map[string]string{"rule_id": id})), append(slices.Clone(words[50:]), "removed secretword50", "50 unchanged")...)
	if got := asked(dlp, rule(words, map[string]string{"rule_id": id})); got != "" {
		t.Errorf("a rule as it is: %q", got)
	}
}
