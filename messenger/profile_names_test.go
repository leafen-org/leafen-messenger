package messenger

import (
	"context"
	"strings"
	"testing"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// TestProfileNames: an administrator calls a section or the title by a name of
// their own, which every member's screens read; people are found by their title,
// and by how their name is said until that is taken from the search. What a
// workspace took from it before, and called what is given no name now, stays.
func TestProfileNames(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	set := func(who, names string) map[string]any {
		return call(t, routes, who, "admin.settings.set", map[string]string{"settings": `{"profile_names":` + names + `}`})
	}
	// found says whether a search for words finds the member.
	found := func(words string) bool {
		t.Helper()
		for _, one := range ok(t, call(t, routes, admin, "users.list", map[string]string{"brief": "true", "query": words}), "people")["members"].([]any) {
			if one.(map[string]any)["id"] == ids[member] {
				return true
			}
		}
		return false
	}
	ok(t, call(t, routes, member, "users.profile.set", map[string]string{"profile": `{"title":"Baker","name_pronunciation":"mehm-burr"}`}), "fill in")
	if !found("Baker") || !found("mehm-burr") {
		t.Fatalf("searched as it begins: title %v, how it is said %v", found("Baker"), found("mehm-burr"))
	}
	if got := set(member, `{"title":{"label":"Job"}}`); got["error"] != "not_an_admin" {
		t.Fatalf("a member names a field: %v", got)
	}
	for _, bad := range []string{`{"nothing":{"label":"A"}}`, `{"contact":{"label":"A"}}`, `{"people":{"label":"A"}}`, `{"title":{"is_searchable":false}}`, `{"title":{"label":"` + strings.Repeat("a", 51) + `"}}`} {
		if got := set(admin, bad); got["error"] != "invalid_arguments" {
			t.Fatalf("%s: %v", bad, got)
		}
	}
	ok(t, set(admin, `{"title":{"label":"Job","hint":"What you do","is_searchable":true},"name_pronunciation":{"label":"","is_searchable":false},"about":{"label":"Who I am"}}`), "name them")
	if !found("Baker") || found("mehm-burr") {
		t.Fatalf("searched as asked: title %v, how it is said %v", found("Baker"), found("mehm-burr"))
	}
	named := ok(t, call(t, routes, member, "team.prefs.get", nil), "prefs")["prefs"].(map[string]any)["profile_names"].(map[string]any)
	if title := named["title"].(map[string]any); title["label"] != "Job" || title["hint"] != "What you do" {
		t.Fatalf("what a member's screens call them: %v", named)
	}
	sections := map[any]any{}
	for _, one := range ok(t, call(t, routes, member, "team.profile.get", nil), "fields")["profile"].(map[string]any)["sections"].([]any) {
		sections[one.(map[string]any)["id"]] = one.(map[string]any)["label"]
	}
	if sections["XsABOUTME"] != "Who I am" {
		t.Fatalf("the sections' names: %v", sections)
	}

	// As a workspace had them before.
	ctx, data := context.Background(), service.Data()
	place := workspaceOf(t, service).ID
	if err := data.Write(ctx, func(writer *store.Writer) error {
		return writer.SetWorkspaceSetting(place, settingsKey, `{"profile_names":{"title":{"is_searchable":false},"contact":{"label":"Reach me"}}}`)
	}); err != nil {
		t.Fatal(err)
	}
	if found("Baker") {
		t.Fatal("a title taken from the search before is searched")
	}
	ok(t, set(admin, `{"about":{"label":"Me"},"title":{"label":"Job","is_searchable":false}}`), "name others beside")
	named = ok(t, call(t, routes, member, "team.prefs.get", nil), "prefs")["prefs"].(map[string]any)["profile_names"].(map[string]any)
	if contact, _ := named["contact"].(map[string]any); found("Baker") || contact["label"] != "Reach me" {
		t.Fatalf("what was so before: found %v, %v", found("Baker"), named)
	}
	ok(t, set(admin, `{"title":{"label":"Job","is_searchable":true},"contact":{"label":""}}`), "searched again")
	if !found("Baker") {
		t.Fatal("a title given back to the search isn't searched")
	}
}
