package messenger

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// questionOf is what someone's agent asks before it calls a method.
func questionOf(t *testing.T, service *Service, who, language, method string, args map[string]string) (account.AppQuestion, error) {
	t.Helper()
	form := url.Values{}
	for name, value := range args {
		form.Set(name, value)
	}
	request := httptest.NewRequest(http.MethodPost, Prefix+"api/"+method, strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return service.AppQuestion(request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: who, SessionID: "s"})), language)
}

// innerName is a name or a value no person is to read: a setting's own, true,
// false, an ID, nothing.
var innerName = regexp.MustCompile(`[a-z]+_[a-z_]+|\btrue\b|\bfalse\b|\b[ACUS][A-Z0-9]{9,}\b|: (?:\(|→|$)|→ *(?:\(|$)|\[|\{|%!`)

// TestEverySettingAskedInWords: every setting of a workspace, each value it may
// have tried, is asked of by an agent in the words of the page it is set on —
// its name, what it would be and what it is — with none left by its inner name.
// A setting added without its words (messenger/setting_words.json)
// fails here.
func TestEverySettingAskedInWords(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	group := ok(t, call(t, routes, admin, "usergroups.create", map[string]string{"name": "Builders", "handle": "builders"}), "a group")["usergroup"].(map[string]any)["id"].(string)
	channel := channelOf(t, routes, admin, "plans")
	helper := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": talkerManifest}), "an agent")["app_id"].(string)
	ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": helper}), "install it")
	for name := range prefsOf(firstRules(), firstSettings()) {
		if _, worded := settingWords[name]; !worded {
			t.Errorf("%s has no words", name)
		}
	}
	for part := range map[string]bool{"people": true, "org": true, "about": true, "other": true, "name_recording": true, "name_pronunciation": true, "email": true, "start_date": true, "celebrations": true, "title": true} {
		if settingTables["parts"][part].ko == "" {
			t.Errorf("the profile's part %s has no words", part)
		}
	}
	for _, theme := range themeNames {
		if settingTables["themes"][theme].ko == "" {
			t.Errorf("the theme %s has no words", theme)
		}
	}
	// What each may be, beside turned over.
	values := map[string][]any{
		"display_email_addresses": {"none", "members", "everyone"}, "custom_username_policy": {"First and last name", ""}, "dnd_start_hour": {"18:30"}, "dnd_end_hour": {"08:00"},
		"signup_domains": {[]string{"example.test"}}, "start_channel": {channel, ""}, "retention": {map[string]any{"public": map[string]any{"days": 90}}, map[string]any{"dms": map[string]any{"days": 0, "edits": true}}},
		"canvas_retention_days": {30, 1, 0}, "retention_override": {"member", "admin", "none"}, "alt_text_reminder": {"always", "user"}, "alt_text_policy_link": {"https://example.test/alt"},
		"locale": {"ko", ""}, "theme": {"plum", ""}, "blocked_previews": {[]string{"example.test"}}, "warn_before_at_channel": {"always", "daily", "once", "never"},
		"change_team_profile": {"owners", "admins"}, "workflow_publish": {"all", "admins", "chosen"}, "workflow_publishers": {[]string{ids[member], group}}, "workflow_messages_edit": {"nobody", "managers"},
		"workflow_messages_delete": {"nobody", "managers"}, "invite_requests_channel": {channel, ""}, "slack_connect_requests_channel": {channel, ""}, "app_managers": {"", "owners", "chosen"},
		"app_managers_chosen": {[]string{ids[member], group}}, "top_agents_pinned": {[]string{helper}, []string{}}, "rich_link_previews": {"limited_details", "all_details"}, "app_requests_channel": {channel, ""}, "slack_connect_dms_who": {"", "admins", "admins_and", "owners"}, "slack_connect_dms_chosen": {[]string{ids[member]}},
		"slack_connect_profile": {"standard", ""}, "slack_connect_mpim_to_private": {"on", "", "off"}, "profile_hidden": {[]string{"people", "email"}},
		"profile_names": {map[string]any{"org": map[string]any{"label": "Company"}, "title": map[string]any{"label": "Role", "hint": "What you do"}}},
		"invites":       {"admins", "all"}, "emoji": {"admins"}, "apps": {"admins"}, "groups": {"admins"}, "deletes": {"admins"}, "everyone": {"admins"}, "edits": {0, 30, 60, 1440, 10080, -1},
		"keep_messages": {90, 0}, "keep_files": {90, 1}, "auto_replies": {"admins"},
		"file_downloads_ips": {[]string{"203.0.113.0/24"}},
	}
	for method, some := range map[string]any{"admin.settings.set": firstSettings(), "admin.rules.set": firstRules()} {
		now := map[string]any{}
		raw, _ := json.Marshal(some)
		if err := json.Unmarshal(raw, &now); err != nil {
			t.Fatal(err)
		}
		fields, kind := []string{}, reflect.TypeOf(some)
		for at := range kind.NumField() {
			fields = append(fields, strings.Split(kind.Field(at).Tag.Get("json"), ",")[0])
		}
		slices.Sort(fields)
		for _, field := range fields {
			if field == "starter_channels" {
				continue
			}
			tried := values[field]
			if on, is := now[field].(bool); is {
				tried = []any{!on, on}
			}
			if len(tried) == 0 {
				t.Errorf("%s is tried by no value", field)
			}
			for _, value := range tried {
				given, _ := json.Marshal(map[string]any{field: value})
				for _, language := range []string{"ko", "en"} {
					got, err := questionOf(t, service, admin, language, method, map[string]string{strings.Split(method, ".")[1]: string(given)})
					if err != nil {
						t.Errorf("%s: %v", given, err)
						continue
					}
					said := strings.Join(append([]string{got.Does}, got.Details...), "\n")
					t.Logf("%s: %s", given, strings.ReplaceAll(said, "\n", " / "))
					if len(got.Sent) != 0 || len(got.Details) == 0 || innerName.MatchString(strings.ReplaceAll(said, "https://example.test/alt", "")) {
						t.Errorf("%s in %s: %q, sent %q", given, language, said, got.Sent)
					}
				}
			}
		}
	}
	// What deletes, or ends for good, says so.
	for given, final := range map[string]bool{`{"retention":{"public":{"days":90}}}`: true, `{"canvas_retention_days":30}`: true, `{"canvas_retention_days":0}`: false, `{"lists_enabled":false}`: false} {
		if got, err := questionOf(t, service, admin, "en", "admin.settings.set", map[string]string{"settings": given}); err != nil || got.Final != final {
			t.Errorf("%s: final %v (%v)", given, got.Final, err)
		}
	}
	// Keeping what is deleted no more lets go of what it kept, and says so; keeping it from now on lets go of nothing.
	keeps := func(on bool) string {
		return strings.ReplaceAll(`{"retention":{"public":{"days":0,"edits":KEEP},"private":{"days":0,"edits":KEEP}},"files_keep_deleted":KEEP,"canvas_keep_deleted":KEEP}`, "KEEP", strconv.FormatBool(on))
	}
	const gone = "kept until now are deleted for good."
	if got, err := questionOf(t, service, admin, "en", "admin.settings.set", map[string]string{"settings": keeps(true)}); err != nil || got.Final || strings.Contains(strings.Join(got.Details, "\n"), gone) {
		t.Errorf("keeping the deleted: %+v (%v)", got, err)
	}
	ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": keeps(true)}), "the deleted kept")
	if got, err := questionOf(t, service, admin, "en", "admin.settings.set", map[string]string{"settings": keeps(false)}); err != nil || !got.Final || strings.Count(strings.Join(got.Details, "\n"), gone) != 3 {
		t.Errorf("keeping the deleted no more: %+v (%v)", got, err)
	}
	ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": keeps(false)}), "the deleted kept no more")
	if got, err := questionOf(t, service, admin, "en", "admin.rules.set", map[string]string{"rules": `{"public_file_sharing":false}`}); err != nil || !got.Final {
		t.Errorf("links for anyone ended for good: %+v (%v)", got, err)
	}
	// A name in another case is taken as the setting it is: its change is said all the same. What it leaves is counted.
	for given, want := range map[string]string{`{"SLACK_connect_file_UPLOAD":false}`: "File uploads with external organizations: On → Off", `{"lists_enabled":false,"dnd_enabled":true,"canvas_printing_enabled":true}`: "Lists: On → Off\nSettings left as they are: 2"} {
		if got, err := questionOf(t, service, admin, "en", "admin.settings.set", map[string]string{"settings": given}); err != nil || !strings.HasPrefix(strings.Join(got.Details, "\n"), want) {
			t.Errorf("%s: %q (%v)", given, got.Details, err)
		}
	}
	if got, err := questionOf(t, service, admin, "en", "admin.settings.set", map[string]string{"settings": `{"lists_enabled":true}`}); err != nil || !strings.HasPrefix(got.Does, "Change Settings & permissions › Settings · ") {
		t.Errorf("a setting left as it is is asked about as %q (%v)", got.Does, err)
	}
	// And one who may change none is asked nothing.
	if got, err := questionOf(t, service, member, "en", "admin.settings.set", map[string]string{"settings": `{"lists_enabled":false}`}); err == nil {
		t.Errorf("a member is asked %q", got.Does)
	}
}

// TestEveryChannelSettingAskedInWords is the same of a channel's own settings,
// and of the rules of what isn't to be let out and an app's previews.
func TestEveryChannelSettingAskedInWords(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	group := ok(t, call(t, routes, admin, "usergroups.create", map[string]string{"name": "Builders", "handle": "builders"}), "a group")["usergroup"].(map[string]any)["id"].(string)
	channel := channelOf(t, routes, admin, "plans")
	kind := reflect.TypeFor[store.ChannelRules]()
	for at := range kind.NumField() {
		name := strings.Split(kind.Field(at).Tag.Get("json"), ",")[0]
		if _, worded := channelWords[name]; !worded || !slices.Contains(channelOrder, name) {
			t.Errorf("%s has no words", name)
			continue
		}
		tried := []any{map[string]any{"enabled": false}, map[string]any{"enabled": true}}
		if name == "who_can_post" || name == "can_thread" {
			tried = []any{"type:admin", "type:ra", "type:admin,user:" + ids[member] + ",subteam:" + group, "user:" + ids[member], nil}
		}
		for _, value := range tried {
			given, _ := json.Marshal(map[string]any{name: value})
			for _, language := range []string{"ko", "en"} {
				got, err := questionOf(t, service, admin, language, "admin.conversations.setConversationPrefs", map[string]string{"channel_id": channel, "prefs": string(given)})
				said := strings.Join(append([]string{got.Does}, got.Details...), "\n")
				if err != nil || len(got.Sent) != 0 || len(got.Details) == 0 || innerName.MatchString(said) {
					t.Errorf("%s in %s: %q, sent %q (%v)", given, language, said, got.Sent, err)
				}
			}
		}
	}
	ask := func(who, method string, args map[string]string) string {
		got, err := questionOf(t, service, who, "en", method, args)
		return strings.Join(append(append([]string{got.Does}, got.Details...), got.Sent...), "\n") + map[bool]string{true: "refused"}[err != nil]
	}
	set := func(prefs string) map[string]string { return map[string]string{"channel_id": channel, "prefs": prefs} }
	const prefs = "admin.conversations.setConversationPrefs"
	for given, want := range map[string]string{
		`{"can_huddle":{"enabled":false}}`:                                           "Call: On → Off",
		`{"who_can_post":"type:admin,user:` + ids[member] + `"}`:                     "Posting permissions: Everyone → Workspace admins and specific people — Mo Member",
		`{"enable_at_here":{"enabled":false},"enable_at_channel":{"enabled":false}}`: "Allow @here and @channel mentions: On → Off",
		`{"enable_at_here":{"enabled":false}}`:                                       "@here mentions: On → Off",
		`{"can_archive":{"enabled":false}}`:                                          "Member permissions › Archive the channel: On → Off",
		`{"guest_access":{"enabled":false}}`:                                         "Guest access: Guests are allowed in this channel. → Guests are not allowed in this channel.\nNo guest can join #plans or be invited to it, and those already there are removed.",
		`{"guest_access":{"enabled":true}}`:                                          "Guest access: Guests are allowed in this channel. (as it is now)",
		`{"can_change_tabs":{"enabled":false}}`:                                      "Who can add, move, and remove tabs: Everyone → Channel Manager",
		`{"enable_at_here":{"enabled":false},"enable_at_channel":{"enabled":true}}`:  "@here mentions: On → Off\nSettings left as they are: 1",
	} {
		if got := ask(admin, prefs, set(given)); !strings.HasSuffix(got, "\n"+want) {
			t.Errorf("%s: %q, not %q", given, got, want)
		}
	}
	// One who manages no channel, or gives what isn't a setting, is refused before anyone is asked.
	if got := ask(member, prefs, set(`{"can_huddle":{"enabled":false}}`)); !strings.HasSuffix(got, "refused") {
		t.Errorf("a member is asked %q", got)
	}
	if got := ask(admin, prefs, set(`{"can_fly":{"enabled":false}}`)); !strings.HasSuffix(got, "refused") {
		t.Errorf("a setting there isn't: %q", got)
	}
	rule := ok(t, call(t, routes, admin, "admin.dlp.rules.set", map[string]string{"name": "Cards", "action": "tombstone", "conditions": `{"kinds":["card","iban"]}`}), "a rule")["rule_id"].(string)
	got := ask(admin, "admin.dlp.rules.set", map[string]string{"rule_id": rule, "name": "Cards", "action": "warn", "conditions": `{"kinds":["card"],"words":["zzsecret"],"direct":true}`})
	for _, want := range []string{settingTables["dlpKinds"]["iban"].en, "None → zzsecret", settingTables["dlpActions"]["warn"].en, "Off → On"} {
		if !strings.Contains(got, want) || strings.Contains(got, "conditions") || innerName.MatchString(got) {
			t.Errorf("a rule changed: %q", got)
		}
	}
	for _, word := range previewTypes {
		if settingTables["previews"][word].ko == "" {
			t.Errorf("the previews %s have no words", word)
		}
	}
	for word := range dlpKinds {
		if settingTables["dlpKinds"][word].ko == "" {
			t.Errorf("what a rule looks for, %s, has no words", word)
		}
	}
}
