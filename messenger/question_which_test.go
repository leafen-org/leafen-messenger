package messenger

import (
	"context"
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
)

// saysAll fails where a question leaves out what tells its thing from others of
// its kind.
func saysAll(t *testing.T, what string, asked account.AppQuestion, wanted ...string) {
	t.Helper()
	said := append([]string{asked.Does}, asked.Details...)
	for _, want := range wanted {
		if !slices.ContainsFunc(said, func(line string) bool { return strings.Contains(line, want) }) {
			t.Errorf("%s doesn't say %q: %q", what, want, said)
		}
	}
}

// refusedFirst is what comes of a request its maker may not make: a refusal,
// with nothing told of what it names.
func refusedFirst(t *testing.T, service *Service, who, method string, args map[string]string) {
	t.Helper()
	request := httptest.NewRequest("POST", Prefix+"api/"+method, strings.NewReader(form(args)))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	asked, err := service.AppQuestion(request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: who, Name: who, SessionID: "s"})), "en")
	if refusal := (account.AppRefusal{}); !errors.As(err, &refusal) || asked.Does != "" || len(asked.Details) > 0 {
		t.Errorf("%s by one who may not: %+v %v", method, asked, err)
	}
}

// TestAQuestionSaysWhichInvitation: an invitation by its address, a link by who
// made it — each member who invites has one —, and all of them by how many.
func TestAQuestionSaysWhichInvitation(t *testing.T) {
	routes, service, _ := listServerChecked(t, func(checks *account.Checks) {
		checks.InviteAddress = func(_ context.Context, to account.AddressInvitation) (string, error) {
			return "/signup?invite=" + to.ID, nil
		}
	})
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	link := ok(t, call(t, routes, member, "users.invites.link", nil), "a link")["link"].(string)
	_, id, _ := strings.Cut(link, "invite=")
	named := map[string]string{"invite_id": id}
	saysAll(t, "a link taken back", theQuestion(t, service, admin, "users.invites.revoke", named), "invitation link", "Made by Mo Member", "UTC")
	refusedFirst(t, service, third, "users.invites.revoke", named)

	addresses := []string{"ana@example.com", "bo@example.com"}
	for _, address := range addresses {
		call(t, routes, admin, "users.invites.send", map[string]string{"emails": address})
	}
	saysAll(t, "every invitation taken back", theQuestion(t, service, admin, "users.invites.revokeAll", nil), "2 invitations", addresses[0], addresses[1])
}

// TestAQuestionSaysWhichItem: a list's items by their names, those that share
// one, or have none, by who added them and when, and of many the first few.
func TestAQuestionSaysWhichItem(t *testing.T) {
	routes, service, _ := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	list := ok(t, call(t, routes, admin, "slackLists.create", map[string]string{"name": "Bugs", "schema": `[{"key":"name","name":"Name","type":"text","is_primary_column":true}]`}), "a list")["list_id"].(string)
	name := listColumn(t, ok(t, call(t, routes, admin, "slackLists.info", map[string]string{"list_id": list}), "the list"), "name")
	add := func(title string) string {
		fields := `[{"column_id":"` + name + `","rich_text":[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"text","text":"` + title + `"}]}]}]}]`
		if title == "" {
			fields = `[]`
		}
		return ok(t, call(t, routes, admin, "slackLists.items.create", map[string]string{"list_id": list, "initial_fields": fields}), "an item")["item"].(map[string]any)["id"].(string)
	}
	crash, one, other, unnamed := add("The crash"), add("Twice"), add("Twice"), add("")
	asks := func(method string, args map[string]string) account.AppQuestion {
		args["list_id"] = list
		return theQuestion(t, service, admin, method, args)
	}
	alone := asks("slackLists.items.delete", map[string]string{"id": crash})
	saysAll(t, "an item deleted", alone, "‘Bugs’", "‘The crash’")
	if len(alone.Details) != 1 || !alone.Final {
		t.Errorf("an item of a name of its own: %+v", alone)
	}
	saysAll(t, "one of two of a name", asks("slackLists.items.delete", map[string]string{"id": one}), "‘Twice’", "Made by admin00000000001")
	saysAll(t, "one with no name", asks("slackLists.items.delete", map[string]string{"id": unnamed}), "Made by admin00000000001")
	saysAll(t, "several deleted", asks("slackLists.items.deleteMultiple", map[string]string{"ids": strings.Join([]string{crash, other, unnamed}, ",")}), "3 items", "‘The crash’", "‘Twice’")
	many := []string{}
	for range 205 {
		many = append(many, add("Many"))
	}
	saysAll(t, "many deleted", asks("slackLists.items.deleteMultiple", map[string]string{"ids": strings.Join(append(many, crash), ",")}), "206 items", "6 more")
	for _, who := range []string{member, third} {
		refusedFirst(t, service, who, "slackLists.items.delete", map[string]string{"list_id": list, "id": crash})
	}
}

// A permission of the account types' table that can be edited is one its
// question has the table's words for.
func TestAnAccountTypesQuestionHasWords(t *testing.T) {
	for key := range accountDoings {
		if words := settingTables["accountMay"][key]; words.ko == "" || words.en == "" {
			t.Errorf("setting_words.json has no words of %q", key)
		}
	}
	for _, kind := range accountKinds {
		if words := settingTables["accountKinds"][kind]; words.ko == "" || words.en == "" {
			t.Errorf("setting_words.json has no words of %q", kind)
		}
	}
}

// TestAQuestionNamesNoPlaceUnseen: an app's makers aren't told of the workspaces
// they aren't in that it is installed in too, as nowhere else; who runs the
// organization is told of each.
func TestAQuestionNamesNoPlaceUnseen(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	second := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Merger", "team_domain": "merger"}), "the second")["team"].(string)
	home := ok(t, call(t, routes, admin, "auth.test", nil), "who")["team_id"].(string)
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Helper"},"features":{"bot_user":{"display_name":"helper"}},"oauth_config":{"scopes":{"bot":["chat:write"]}}}`}), "an app")["app_id"].(string)
	for _, place := range []string{home, second} {
		ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app, "team_id": place}), "installed")
	}
	ok(t, call(t, routes, admin, "apps.collaborators.set", map[string]string{"app_id": app, "users": ids[admin] + "," + ids[member]}), "looks after it")
	named := map[string]string{"app_id": app}
	saysAll(t, "every token, to who runs the organization", theQuestion(t, service, admin, "apps.tokens.revokeAll", named), "Team", "Merger")
	asked := theQuestion(t, service, member, "apps.tokens.revokeAll", named)
	saysAll(t, "every token, to a maker", asked, "Team")
	if strings.Contains(asked.Does+strings.Join(asked.Details, " "), "Merger") {
		t.Errorf("a maker is told of a workspace they aren't in: %q", asked.Details)
	}
}
