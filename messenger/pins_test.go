package messenger

import "testing"

// A channel given alone to stars.add is the conversation starred (its
// sidebar's starred section), read back as is_starred for the one who starred
// it only; stars.remove takes it out; twice either way is refused.
func TestStarredConversations(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	starred := func(who string) any {
		return ok(t, call(t, routes, who, "conversations.info", map[string]string{"channel": plans}), "info")["channel"].(map[string]any)["is_starred"]
	}
	if starred(admin) != false {
		t.Fatalf("a channel starred before anyone starred it")
	}
	ok(t, call(t, routes, admin, "stars.add", map[string]string{"channel": plans}), "stars.add")
	if starred(admin) != true || starred(member) != false {
		t.Fatalf("starred for the one who starred it: %v, for another: %v", starred(admin), starred(member))
	}
	if got := call(t, routes, admin, "stars.add", map[string]string{"channel": plans}); got["error"] != "already_starred" {
		t.Fatalf("starred twice: %v", got)
	}
	listed := ok(t, call(t, routes, admin, "conversations.list", map[string]string{"types": "public_channel"}), "list")["channels"].([]any)
	for _, raw := range listed {
		if channel := raw.(map[string]any); channel["id"] == plans && channel["is_starred"] != true {
			t.Fatalf("the list leaves the star out: %v", channel)
		}
	}
	ok(t, call(t, routes, admin, "stars.remove", map[string]string{"channel": plans}), "stars.remove")
	if starred(admin) != false {
		t.Fatalf("still starred after stars.remove")
	}
	if got := call(t, routes, admin, "stars.remove", map[string]string{"channel": plans}); got["error"] != "not_starred" {
		t.Fatalf("unstarred twice: %v", got)
	}
}

// A pinned message and a saved one are listed as their conversation has them,
// with their files and reactions, and as pinned there.
func TestMarkedMessagesWithWhatTheyCarry(t *testing.T) {
	routes, service, _ := listServer(t)
	filesFor(service)
	const admin = "admin00000000001"
	by := func(method string, args map[string]string) map[string]any {
		return ok(t, call(t, routes, admin, method, args), method)
	}
	plans := by("conversations.create", map[string]string{"name": "plans"})["channel"].(map[string]any)["id"].(string)
	file := uploadFor(t, routes, "sketch.txt", by)
	by("files.completeUploadExternal", map[string]string{"files": `[{"id":"` + file + `"}]`, "channel_id": plans, "initial_comment": "the sketch"})
	ts := by("conversations.history", map[string]string{"channel": plans})["messages"].([]any)[0].(map[string]any)["ts"].(string)
	by("reactions.add", map[string]string{"channel": plans, "timestamp": ts, "name": "tada"})
	by("pins.add", map[string]string{"channel": plans, "timestamp": ts})
	by("stars.add", map[string]string{"channel": plans, "timestamp": ts})
	for method, args := range map[string]map[string]string{"pins.list": {"channel": plans}, "stars.list": nil} {
		message := by(method, args)["items"].([]any)[0].(map[string]any)["message"].(map[string]any)
		files, _ := message["files"].([]any)
		reactions, _ := message["reactions"].([]any)
		about, _ := message["pinned_info"].(map[string]any)
		if len(files) != 1 || files[0].(map[string]any)["id"] != file || len(reactions) != 1 || about["channel"] != plans {
			t.Fatalf("%s leaves out what the message carries: %v", method, message)
		}
	}
}

// A message saved in a private channel is listed while the person may read it
// there: not once they are taken out, and again when they are back.
func TestSavedMessageOfAChannelOneIsTakenOutOf(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	as := func(who, method string, args map[string]string) map[string]any {
		return ok(t, call(t, routes, who, method, args), method)
	}
	as(admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"})
	them := as(member, "auth.test", nil)["user_id"].(string)
	listed := func() (int, any) {
		saved := as(member, "stars.list", nil)
		return len(saved["items"].([]any)), saved["paging"].(map[string]any)["total"]
	}
	for name, private := range map[string]string{"plans": "true", "open": "false"} {
		channel := as(admin, "conversations.create", map[string]string{"name": name, "is_private": private})["channel"].(map[string]any)["id"].(string)
		as(admin, "conversations.invite", map[string]string{"channel": channel, "users": them})
		ts := as(admin, "chat.postMessage", map[string]string{"channel": channel, "text": "the budget"})["ts"].(string)
		as(member, "stars.add", map[string]string{"channel": channel, "timestamp": ts})
		as(admin, "conversations.kick", map[string]string{"channel": channel, "user": them})
		want := 0
		if private == "false" {
			want = 1
		}
		if items, total := listed(); items != want || total != float64(want) {
			t.Fatalf("taken out of %s, %d listed of %v, want %d", name, items, total, want)
		}
		as(admin, "conversations.invite", map[string]string{"channel": channel, "users": them})
		if items, _ := listed(); items != 1 {
			t.Fatalf("back in %s, %d listed", name, items)
		}
		as(member, "stars.remove", map[string]string{"channel": channel, "timestamp": ts})
	}
}
