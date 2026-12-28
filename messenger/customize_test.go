package messenger

import "testing"

// TestCustomize sets a workspace's one-press reactions and the statuses it
// suggests, which everyone reads; a member sets none.
func TestCustomize(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	read := func() map[string]any {
		t.Helper()
		return ok(t, call(t, routes, member, "team.prefs.get", nil), "team.prefs.get")["prefs"].(map[string]any)
	}
	if quick := read()["quick_reactions"].([]any); len(quick) != 3 || quick[0] != "white_check_mark" {
		t.Fatalf("the first three: %v", quick)
	}
	set := map[string]string{"quick_reactions": `["tada","+1","heart"]`, "custom_status_presets": `[[":coffee:","Out for coffee","","thirty_minutes"],["palm_tree","Vacationing","Vacationing","no_expiration"]]`}
	if got := call(t, routes, member, "admin.customize.set", set); got["error"] != "not_an_admin" {
		t.Fatalf("a member's: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.customize.set", set), "set")
	prefs := read()
	presets := prefs["custom_status_presets"].([]any)
	if prefs["quick_reactions"].([]any)[0] != "tada" || len(presets) != 2 || presets[1].([]any)[0] != ":palm_tree:" || presets[1].([]any)[2] != "Vacationing" {
		t.Fatalf("what everyone reads: %v", prefs)
	}
	// The workspace's own statuses can be put back as they began.
	if prefs["custom_status_presets_own"] != true {
		t.Fatalf("its own statuses aren't said to be: %v", prefs)
	}
	ok(t, call(t, routes, admin, "admin.customize.set", map[string]string{"custom_status_presets": "default"}), "put back")
	if back := read(); back["custom_status_presets_own"] != false || len(back["custom_status_presets"].([]any)) != 5 || back["quick_reactions"].([]any)[0] != "tada" {
		t.Fatalf("put back: %v", back)
	}
	for _, bad := range []map[string]string{
		{}, {"quick_reactions": `["tada"]`}, {"quick_reactions": `["a b","+1","heart"]`},
		{"custom_status_presets": `[[":coffee:","","","one_hour"]]`}, {"custom_status_presets": `[[":coffee:","Out","","a_year"]]`},
	} {
		if got := call(t, routes, admin, "admin.customize.set", bad); got["error"] != "invalid_arguments" {
			t.Fatalf("%v: %v", bad, got)
		}
	}
}

// TestMessageRulesRead: every member's screens read for how long they may
// change what they said and whether they may delete it, so that neither is
// offered where the server refuses it.
func TestMessageRulesRead(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	reads := func(minutes float64, deletes bool) {
		t.Helper()
		prefs := ok(t, call(t, routes, member, "team.prefs.get", nil), "team.prefs.get")["prefs"].(map[string]any)
		if prefs["msg_edit_window_mins"] != minutes || prefs["allow_message_deletion"] != deletes {
			t.Fatalf("read %v and %v, want %v and %v", prefs["msg_edit_window_mins"], prefs["allow_message_deletion"], minutes, deletes)
		}
	}
	reads(-1, true)
	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"edits":0,"deletes":"admins"}`}), "kept from members")
	reads(0, false)
	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"edits":5,"deletes":"all"}`}), "five minutes")
	reads(5, true)
}
