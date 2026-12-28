package messenger

import (
	"slices"
	"sync/atomic"
	"testing"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
)

// TestImportManagers has whoever made a channel on Slack manage it here, as
// whoever makes one here does: as it is brought, and as they are said to be
// someone here later. A guest, someone no longer in it and an app manage none,
// a channel that was here before keeps its own managers, and one whose manager
// was taken out stays without as a later export comes.
func TestImportManagers(t *testing.T) {
	routes, service, ids := listServer(t)
	filesFor(service)
	told, before := atomic.Int32{}, service.web.live.Heard
	service.web.live.Heard = func(event realtime.Event) {
		if event["type"] == channelManagerMadeEvent {
			told.Add(1)
		}
		if before != nil {
			before(event)
		}
	}
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	const guest, gone, last = "guest00000000004", "gone000000000005", "last000000000006"
	general := ok(t, call(t, routes, admin, "conversations.list", nil), "list")["channels"].([]any)[0].(map[string]any)["id"].(string)
	ids[guest] = ok(t, call(t, routes, guest, "auth.test", nil), "the guest")["user_id"].(string)
	ok(t, call(t, routes, admin, "admin.users.setGuest", map[string]string{"user_id": ids[guest], "channel_ids": general}), "a guest")
	ids[last] = ok(t, call(t, routes, last, "auth.test", nil), "one said who they are after")["user_id"].(string)
	ids[gone] = ok(t, call(t, routes, gone, "auth.test", nil), "one who left")["user_id"].(string)
	ok(t, call(t, routes, admin, "admin.users.remove", map[string]string{"user_id": ids[gone]}), "remove")
	here := channelOf(t, routes, admin, "talk")

	people := `[{"id":"U01ADA","team_id":"T01OLD","name":"ada","profile":{"real_name":"Ada"}},{"id":"U02MO","team_id":"T01OLD","name":"mo","profile":{"real_name":"Mo"}},
		{"id":"U03PAT","team_id":"T01OLD","name":"pat","profile":{"real_name":"Pat"}},{"id":"U04SAM","team_id":"T01OLD","name":"sam","profile":{"real_name":"Sam"}},
		{"id":"U05BOT","team_id":"T01OLD","name":"bot","is_bot":true,"profile":{"real_name":"Bot","bot_id":"B01BUILD"}},
		{"id":"U06LEE","team_id":"T01OLD","name":"lee","profile":{"real_name":"Lee"}},
		{"id":"U07KIM","team_id":"T01OLD","name":"kim","profile":{"real_name":"Kim"}}]`
	parts := map[string]string{"users.json": people, "channels.json": `[
		{"id":"C02OPSROOM","name":"ops","created":1600000100,"creator":"U02MO","members":["U01ADA","U02MO","U03PAT","U04SAM"]},
		{"id":"C03LEFTONE","name":"left","created":1600000100,"creator":"U02MO","members":["U01ADA"]},
		{"id":"C04GUESTS1","name":"guests","created":1600000100,"creator":"U04SAM","members":["U01ADA","U04SAM"]},
		{"id":"C05ROBOTS1","name":"robots","created":1600000100,"creator":"U05BOT","members":["U01ADA","U05BOT"]},
		{"id":"C06PATROOM","name":"pats","created":1600000100,"creator":"U03PAT","members":["U01ADA","U03PAT"]},
		{"id":"C08LEEROOM","name":"lees","created":1600000100,"creator":"U06LEE","members":["U01ADA","U06LEE"]},
		{"id":"C09KIMROOM","name":"kims","created":1600000100,"creator":"U07KIM","members":["U01ADA","U07KIM"]},
		{"id":"C10KIMGIVE","name":"kims-other","created":1600000100,"creator":"U07KIM","members":["U01ADA","U07KIM"]},
		{"id":"C11KIMLEFT","name":"kims-left","created":1600000100,"creator":"U07KIM","members":["U01ADA"]},
		{"id":"C07TALKING","name":"talk","created":1600000100,"creator":"U02MO","members":["U01ADA","U02MO"]}]`,
		"groups.json": `[{"id":"G01SECROOM","name":"secret","created":1600000200,"creator":"U02MO","members":["U01ADA","U02MO"]},
			{"id":"G02PATROOM","name":"pats-own","created":1600000200,"creator":"U03PAT","members":["U01ADA","U03PAT"]}]`}
	run := func(people map[string]string) {
		t.Helper()
		bringExport(t, routes, admin, parts, people)
	}
	manage := func(why, channel string, want ...string) {
		t.Helper()
		got := []string{}
		for _, one := range ok(t, call(t, routes, admin, "admin.roles.listAssignments", map[string]string{"entity_ids": channel}), "managers")["role_assignments"].([]any) {
			got = append(got, one.(map[string]any)["user_id"].(string))
		}
		wanted := []string{}
		for _, one := range want {
			wanted = append(wanted, ids[one])
		}
		slices.Sort(got)
		slices.Sort(wanted)
		if !slices.Equal(got, wanted) {
			t.Fatalf("%s: %s is managed by %v, not %v", why, channel, got, wanted)
		}
	}

	matched := map[string]string{"U01ADA": ids[admin], "U02MO": ids[member], "U04SAM": ids[guest], "U06LEE": ids[gone]}
	run(matched)
	manage("made on Slack", "C02OPSROOM", member)
	manage("a private one", "G01SECROOM", member)
	manage("no longer in it", "C03LEFTONE")
	manage("a guest", "C04GUESTS1")
	manage("an app", "C05ROBOTS1")
	manage("one who left", "C08LEEROOM")
	manage("nobody here yet", "C06PATROOM")
	manage("nobody here yet, a private one", "G02PATROOM")
	manage("here before", here, admin)
	ok(t, call(t, routes, member, "conversations.rename", map[string]string{"channel": "C02OPSROOM", "name": "ops-now"}), "its maker renames it")
	said := []any{}
	for _, one := range ok(t, call(t, routes, admin, "admin.logs.list", map[string]string{"limit": "500"}), "the log")["entries"].([]any) {
		if one.(map[string]any)["action"] == "role_assigned" {
			said = append(said, one)
		}
	}
	if len(said) != 2 {
		t.Fatalf("what the audit log says: %v", said)
	}

	// Taken from them here, it isn't theirs again as a later export comes.
	ok(t, call(t, routes, admin, "admin.roles.removeAssignments", map[string]string{"role_id": channelManagerRole, "entity_ids": "C02OPSROOM", "user_ids": ids[member]}), "no manager")
	run(matched)
	manage("taken from them", "C02OPSROOM")
	manage("as it was", "G01SECROOM", member)

	// Pat comes, matched in a later import: theirs are theirs to manage.
	matched["U03PAT"] = ids[third]
	run(matched)
	manage("someone here now", "C06PATROOM", third)
	manage("someone here now, a private one", "G02PATROOM", third)
	manage("taken from another", "C02OPSROOM")

	// Kim is said to be someone here, who came into theirs by themselves
	// already and into one they had left; one had a manager taken out.
	for _, channel := range []string{"C09KIMROOM", "C11KIMLEFT"} {
		ok(t, call(t, routes, last, "conversations.join", map[string]string{"channel": channel}), "join")
	}
	given := map[string]string{"role_id": channelManagerRole, "entity_ids": "C10KIMGIVE", "user_ids": ids[admin]}
	ok(t, call(t, routes, admin, "admin.roles.addAssignments", given), "another manager")
	ok(t, call(t, routes, admin, "admin.roles.removeAssignments", given), "none")
	ok(t, call(t, routes, admin, "imports.people.claim", map[string]string{"imported": "U07KIM", "user": ids[last]}), "claim")
	manage("said who they are", "C09KIMROOM", last)
	manage("said who they are, its manager taken out", "C10KIMGIVE")
	manage("said who they are, no longer in it", "C11KIMLEFT")
	if news := told.Load(); news != 0 {
		t.Fatalf("they are told %d times that they were made a manager", news)
	}
}
