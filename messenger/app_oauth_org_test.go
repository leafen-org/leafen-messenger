package messenger

import (
	"net/url"
	"testing"
)

const wholeOrganization = `{"display_information":{"name":"Whole"},"features":{"bot_user":{"display_name":"whole"}},` +
	`"oauth_config":{"redirect_urls":["https://app.test/back"],"scopes":{"bot":["chat:write"],"user":["openid","email","channels:read"]}},` +
	`"settings":{"org_deploy_enabled":true,"token_rotation_enabled":true}}`

// TestAYesForTheOrganizationInstallsThere lets an app in over the whole
// organization and trades the code by each method an app may trade it by: it is
// installed where the yes said, added to the workspace chosen, and its answers,
// a refreshed token's too, say so. What its bot was let do in a workspace before
// stands, as a yes for a person's scopes says nothing of the bot.
func TestAYesForTheOrganizationInstallsThere(t *testing.T) {
	const admin, back = "admin00000000001", "https://app.test/back"
	for method, asks := range map[string]map[string]string{
		"oauth.v2.access":      {"user_scope": "channels:read"},
		"oauth.v2.user.access": {"user_scope": "channels:read"},
		"openid.connect.token": {"scope": "openid,email"},
	} {
		t.Run(method, func(t *testing.T) {
			routes, _ := serverWith(t)
			first := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "first")["team"].(string)
			second := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"}), "second")["team"].(string)
			made := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": wholeOrganization, "team_id": first}), "create")
			credentials := made["credentials"].(map[string]any)
			client := map[string]string{"client_id": credentials["client_id"].(string), "client_secret": credentials["client_secret"].(string), "redirect_uri": back}
			trade := func(method string, yes map[string]string) map[string]any {
				t.Helper()
				asked := map[string]string{"client_id": client["client_id"], "redirect_uri": back, "team_id": first}
				for key, value := range yes {
					asked[key] = value
				}
				to, err := url.Parse(ok(t, call(t, routes, admin, "oauth.v2.allow", asked), "allow")["redirect"].(string))
				if err != nil {
					t.Fatal(err)
				}
				given := map[string]string{"code": to.Query().Get("code")}
				for key, value := range client {
					given[key] = value
				}
				return ok(t, call(t, routes, "", method, given), method)
			}
			bot := trade("oauth.v2.access", map[string]string{"scope": "chat:write"})["access_token"].(string)
			yes := map[string]string{"is_enterprise_install": "true", "team_ids": second}
			for key, value := range asks {
				yes[key] = value
			}
			given := trade(method, yes)

			rows, whole := ok(t, call(t, routes, admin, "admin.apps.installed.list", map[string]string{"team_id": first}), "installed")["installed_apps"].([]any), false
			for _, one := range rows {
				row := one.(map[string]any)
				if row["app"].(map[string]any)["id"] != made["app_id"] || row["is_enterprise_install"] != true {
					continue
				}
				for _, id := range row["team_ids"].([]any) {
					whole = whole || id == second
				}
			}
			if !whole {
				t.Fatalf("installed over the organization, and added to the workspace chosen: %v", rows)
			}
			itself := ok(t, asToken(t, routes, bot, "auth.test", nil), "the bot")["user_id"].(string)
			direct := ok(t, call(t, routes, admin, "conversations.open", map[string]string{"users": itself}), "a message to it")["channel"].(map[string]any)["id"]
			ok(t, asToken(t, routes, bot, "chat.postMessage", map[string]any{"channel": direct, "text": "still here"}), "its bot in the first, which nobody took anything from")

			if method == "openid.connect.token" {
				ok(t, asToken(t, routes, given["access_token"].(string), "openid.connect.userInfo", nil), "who signed in")
				return
			}
			token, refresh := given["access_token"], given["refresh_token"]
			if method == "oauth.v2.access" {
				person := given["authed_user"].(map[string]any)
				token, refresh = person["access_token"], person["refresh_token"]
			}
			ok(t, asToken(t, routes, token.(string), "conversations.list", map[string]any{"team_id": second}), "the workspace chosen")
			again := map[string]string{"grant_type": "refresh_token", "refresh_token": refresh.(string)}
			for key, value := range client {
				again[key] = value
			}
			for when, said := range map[string]map[string]any{"traded": given, "refreshed": ok(t, call(t, routes, "", method, again), "refresh")} {
				if enterprise, _ := said["enterprise"].(map[string]any); said["is_enterprise_install"] != true || said["team"] != nil || enterprise["id"] == nil {
					t.Errorf("%s, an answer says it is the organization's: %v", when, said)
				}
			}
		})
	}
}
