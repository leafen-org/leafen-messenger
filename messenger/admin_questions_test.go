package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/delivery"
)

// onlyAsked has the server do for the messenger what it does, each an error:
// a person's agent being asked about comes to none of it.
func onlyAsked(checks *account.Checks) {
	checks.TakeReauth = func(*http.Request, string) error { return errors.New("a proof of who someone is used up") }
	checks.InviteAddress = func(context.Context, account.AddressInvitation) (string, error) {
		return "", errors.New("someone written to")
	}
	checks.EndSessions = func(context.Context, account.Identity, string, []string, account.SessionKind) error {
		return errors.New("a sign-in ended")
	}
	used := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	checks.Sessions = func(context.Context, account.Identity, string) ([]account.Session, error) {
		used = used.Add(time.Hour) // it is in use all along
		return []account.Session{{ID: "s1", Client: account.ClientAndroid, Device: "Pixel 9", Created: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC), LastUsed: used}}, nil
	}
	checks.SessionLimits = func(context.Context, string) (account.SessionLimits, error) { return account.SessionLimits{}, nil }
	checks.SignIns = func(context.Context, account.Identity, []string, time.Time, int) ([]account.SignIn, error) {
		return nil, nil
	}
}

// TestAgentQuestions words what an agent's person is asked before each
// change that can't be taken back, lets people in or opens something to
// them, and answers a request that can't be made without asking anyone.
func TestAgentQuestions(t *testing.T) {
	routes, service, ids := listServerChecked(t, onlyAsked)
	filesFor(service)
	service.notices.subscribed = func(context.Context, string) (bool, error) { return false, nil }
	service.UseDelivery(delivery.New(delivery.Config{Push: &http.Client{}}))
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	plans, other := channelOf(t, routes, admin, "plans"), channelOf(t, routes, admin, "other")
	for _, channel := range []string{plans, other} {
		ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": channel}), "join")
	}
	id := func(answer map[string]any, path ...string) string {
		t.Helper()
		var at any = answer
		for _, name := range path {
			at = at.(map[string]any)[name]
		}
		return at.(string)
	}
	post := func(text string) string {
		return id(ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": text}), "post"), "ts")
	}
	group := id(ok(t, call(t, routes, admin, "usergroups.create", map[string]string{"name": "Planners", "handle": "planners", "users": ids[member], "channels": plans}), "group"), "usergroup", "id")
	others := id(ok(t, call(t, routes, admin, "usergroups.create", map[string]string{"name": "Others", "handle": "others", "users": ids[third]}), "group"), "usergroup", "id")
	docs := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Docs"},"oauth_config":{"redirect_urls":["https://docs.example.com/back"],"scopes":{"user":["channels:read"]}}}`}), "app")
	app, client := id(docs, "app_id"), id(docs, "credentials", "client_id")
	ticket := id(ok(t, call(t, routes, admin, "apps.hosted.generateAuthTicket", nil), "ticket"), "ticket")
	workflow, _ := workflowOf(t, routes, admin, "Requests", map[string]any{"type": "link"}, step("say", "send_channel", map[string]any{"channel": plans, "message": words("News")}))
	canvas := id(ok(t, call(t, routes, admin, "canvases.create", map[string]string{"title": "Plan"}), "canvas"), "canvas_id")
	barrier := id(ok(t, call(t, routes, admin, "admin.barriers.create", map[string]string{"primary_usergroup_id": group, "barriered_from_usergroup_ids": others, "restricted_subjects": "im,mpim,call"}), "barrier"), "barrier", "id")
	rule := id(ok(t, call(t, routes, admin, "admin.dlp.rules.set", map[string]string{"name": "Secrets", "action": "tombstone", "conditions": `{"words":["zzsecret"]}`}), "rule"), "rule_id")
	quiet := id(ok(t, call(t, routes, admin, "admin.dlp.rules.set", map[string]string{"name": "Quiet", "action": "alert", "conditions": `{"words":["zzquiet"]}`}), "rule"), "rule_id")
	ok(t, call(t, routes, admin, "admin.legalHolds.create", map[string]string{"name": "A case", "users": ids[member]}), "hold")
	hold := id(ok(t, call(t, routes, admin, "admin.legalHolds.list", nil), "holds")["holds"].([]any)[0].(map[string]any), "id")
	ok(t, call(t, routes, admin, "emoji.add", map[string]string{"name": "party", "mode": "alias", "alias_for": "tada"}), "emoji")
	post("zzsecret")
	alert := id(ok(t, call(t, routes, admin, "admin.dlp.alerts.list", nil), "alerts")["alerts"].([]any)[0].(map[string]any), "id")
	steps := id(ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Steps"},
		"settings":{"socket_mode_enabled":true,"event_subscriptions":{"bot_events":["function_executed"]}},"functions":{"file_ticket":{"title":"File a ticket","input_parameters":{},"output_parameters":{}}}}`}), "steps"), "app_id")
	blocked := id(ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Blocked"}}`}), "blocked"), "app_id")
	ok(t, call(t, routes, admin, "admin.apps.restrict", map[string]string{"app_id": blocked}), "restrict")
	left := id(ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Left"}}`}), "left"), "app_id")
	ok(t, call(t, routes, admin, "admin.apps.collaborators.remove", map[string]string{"app_id": left, "user_id": ids[admin]}), "nobody looks after it")
	ok(t, call(t, routes, admin, "admin.apps.permissions.set", map[string]string{"app_id": app, "permission_type": "named_entities", "user_ids": ids[admin] + "," + ids[member]}), "acl")

	made := func(name, private string) string {
		return id(ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": name, "is_private": private}), name), "channel", "id")
	}
	closed, kept, old := made("closed", "true"), made("kept", "true"), made("old", "false")
	ok(t, call(t, routes, admin, "admin.conversations.restrictAccess.addGroup", map[string]string{"channel_id": kept, "group_id": group}), "keep to a group")
	ok(t, call(t, routes, admin, "conversations.archive", map[string]string{"channel": old}), "archive")
	const marked, guest, chief, out = "front00000000004", "guest00000000005", "chief00000000006", "gone000000000007"
	for _, who := range []string{marked, guest, chief, out} {
		ok(t, call(t, routes, who, "team.info", nil), "team.info")
		ids[who] = id(ok(t, call(t, routes, who, "auth.test", nil), "auth.test"), "user_id")
	}
	ok(t, call(t, routes, admin, "admin.users.setGuest", map[string]string{"user_id": ids[guest], "channel_ids": plans}), "a guest")
	ok(t, call(t, routes, admin, "admin.users.setAdmin", map[string]string{"user_id": ids[chief]}), "an administrator")
	ok(t, call(t, routes, admin, "admin.users.remove", map[string]string{"user_id": ids[out]}), "one put out")
	ok(t, call(t, routes, admin, "admin.frontline.set", map[string]string{"enabled": "true"}), "frontline")
	ok(t, call(t, routes, admin, "admin.users.setFrontline", map[string]string{"user_id": ids[marked], "frontline": "true"}), "a frontline member")
	in := id(ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"In"},"features":{"bot_user":{"display_name":"in"}},"oauth_config":{"scopes":{"bot":["chat:write","incoming-webhook"]}},
		"settings":{"org_deploy_enabled":true},"external_auth_providers":{"oauth2":{"docs":{"provider_type":"CUSTOM","options":{"provider_name":"Docs","client_id":"docs-client","authorization_url":"https://docs.example.com/authorize",
		"token_url":"https://docs.example.com/token","scope":["read"],"identity_config":{"url":"https://docs.example.com/me","account_identifier":"$.user.email"}}}}}}`}), "in"), "app_id")
	ok(t, call(t, routes, admin, "apps.auth.external.clientSecret.add", map[string]string{"app_id": in, "provider_key": "docs", "client_secret": "x"}), "a secret")
	ok(t, call(t, routes, admin, "apps.tokens.create", map[string]string{"app_id": in}), "its own token")
	token := id(ok(t, call(t, routes, admin, "apps.info", map[string]string{"app_id": in}), "its tokens")["app"].(map[string]any)["app_level_tokens"].([]any)[0].(map[string]any), "id")
	bringExport(t, routes, admin, nil, map[string]string{"U01ADA": ids[admin]})
	brought := id(ok(t, call(t, routes, admin, "imports.list", nil), "imports")["imports"].([]any)[0].(map[string]any), "id")
	first := id(ok(t, call(t, routes, admin, "team.info", nil), "team"), "team", "id")
	second := id(ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"}), "second"), "team")
	ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": in, "team_id": first, "is_enterprise_install": "true", "team_ids": first}), "install")

	ask := func(who, method string, args map[string]string) (account.AppQuestion, error) {
		form := url.Values{}
		for name, value := range args {
			form.Set(name, value)
		}
		request := httptest.NewRequest(http.MethodPost, Prefix+"api/"+method, strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if !AgentAsks(request) {
			t.Errorf("%s isn't asked about", method)
		}
		return service.AppQuestion(request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: who, Name: "Ada Admin", SessionID: "s"})), "en")
	}
	user, channel := map[string]string{"user_id": ids[third]}, map[string]string{"channel_id": plans}
	team := id(ok(t, call(t, routes, admin, "team.info", nil), "team"), "team", "id")
	with := func(args map[string]string, more ...string) map[string]string {
		all := map[string]string{}
		for name, value := range args {
			all[name] = value
		}
		for at := 0; at < len(more); at += 2 {
			all[more[at]] = more[at+1]
		}
		return all
	}
	hook := ok(t, call(t, routes, admin, "apps.webhooks.create", map[string]string{"app_id": in, "channel": plans}), "a webhook")["webhook"].(map[string]any)["id"].(string)
	asked := map[string]map[string]string{
		"chat.delete": {"channel": plans, "ts": post("Gone soon")}, "conversations.archive": {"channel": plans}, "conversations.rename": {"channel": plans, "name": "new-plans"},
		"conversations.invite": {"channel": plans, "users": ids[third]}, "conversations.kick": {"channel": plans, "user": ids[member]},
		"canvases.delete": {"canvas_id": canvas}, "canvases.access.set": {"canvas_id": canvas, "access_level": "write", "user_ids": ids[member]},
		"usergroups.users.update": {"usergroup": group, "users": ids[third]}, "users.invites.send": {"emails": "new@example.com"}, "workflows.delete": {"workflow_id": workflow}, "workflows.publish": {"workflow_id": workflow},
		"emoji.remove": {"name": "party"}, "usergroups.disable": {"usergroup": group},

		"admin.workspace.delete": {}, "admin.workspace.transferOwnership": {"user_id": ids[member]},
		"admin.users.access.pause": {"user_ids": ids[marked]}, "admin.users.access.resume": {"user_ids": ids[marked]}, "admin.users.setFrontline": with(user, "frontline", "true"), "admin.frontline.set": {"enabled": "false"},
		"admin.organization.transferOwnership": user, "admin.users.setOwner": user, "admin.users.setAdmin": user, "admin.users.setRegular": {"user_id": ids[chief]}, "admin.users.setGuest": with(user, "channel_ids", plans), "admin.users.setExpiration": {"user_id": ids[guest], "expiration_ts": "4000000000"},
		"admin.users.remove": user, "admin.users.deactivate": user, "admin.users.restore": {"user_id": ids[out]}, "admin.users.invite": {"team_id": team, "email": "guest@example.com", "channel_ids": plans, "is_restricted": "true"},
		"admin.roles.addAssignments": {"entity_ids": plans, "user_ids": ids[member], "role_id": channelManagerRole}, "admin.roles.removeAssignments": {"entity_ids": plans, "user_ids": ids[member], "role_id": channelManagerRole},
		"admin.usergroups.create": {"name": "More", "handle": "more"}, "admin.usergroups.update": {"id": group, "name": "The planners"},
		"admin.usergroups.addUsers": {"id": group, "users": ids[third]}, "admin.usergroups.removeUsers": {"id": group, "users": ids[member]},
		"admin.usergroups.addChannels": {"usergroup_id": group, "channel_ids": other}, "admin.usergroups.removeChannels": {"usergroup_id": group, "channel_ids": plans},
		"admin.conversations.archive": channel, "admin.conversations.unarchive": {"channel_id": old}, "admin.conversations.rename": with(channel, "name", "new-plans"), "admin.conversations.delete": channel,
		"admin.conversations.bulkArchive": {"channel_ids": plans + "," + other}, "admin.conversations.bulkDelete": {"channel_ids": plans + "," + other},
		"admin.conversations.invite": with(channel, "user_ids", ids[third]), "admin.conversations.kick": with(channel, "user_ids", ids[member]),
		"admin.conversations.convertToPublic": {"channel_id": closed}, "admin.conversations.convertToPrivate": channel,
		"admin.conversations.setTeams": with(channel, "target_team_ids", team), "admin.conversations.bulkMove": {"channel_ids": plans, "target_team_id": team},
		"admin.users.assign": with(user, "team_id", second), "admin.usergroups.addTeams": {"usergroup_id": group, "team_ids": team},
		"admin.usergroups.removeTeams":                   {"usergroup_id": group, "team_ids": team},
		"admin.usergroups.uploadUsers":                   {"id": group, "file": ids[third] + ","},
		"admin.conversations.restrictAccess.addGroup":    {"channel_id": closed, "group_id": group},
		"admin.conversations.restrictAccess.removeGroup": {"channel_id": kept, "group_id": group},
		"admin.users.session.reset":                      with(user, "mobile_only", "true"), "admin.users.session.resetBulk": {"user_ids": ids[member] + "," + ids[third]},
		"admin.users.session.invalidate":           {"session_id": ids[member] + ".s1"},
		"admin.teams.settings.setDiscoverability":  {"team_id": team, "discoverability": "open"},
		"admin.conversations.setConversationPrefs": with(channel, "prefs", `{"can_huddle":{"enabled":false}}`), "admin.conversations.setCustomRetention": with(channel, "duration_days", "30"),
		"admin.rules.set": {"rules": `{"keep_messages":90,"invites":"admins"}`}, "admin.emoji.remove": {"name": "party"},
		"admin.settings.set": {"settings": `{"display_real_names":true}`}, "admin.settings.setDomain": {"domain": "planners"},
		"admin.apps.approve": {"app_id": app}, "admin.apps.uninstall": {"app_id": in},
		"admin.apps.collaborators.remove": {"app_id": app, "user_id": ids[admin]}, "admin.apps.takeOver": {"app_id": left},
		"admin.workflows.unpublish": {"workflow_ids": workflow}, "admin.workflows.collaborators.add": {"workflow_ids": workflow, "collaborator_ids": ids[member]}, "admin.workflows.collaborators.remove": {"workflow_ids": workflow, "collaborator_ids": ids[member]},
		"admin.legalHolds.release": {"hold_id": hold}, "admin.discovery.create": {"users": ids[member], "channels": plans}, "admin.export.link": {}, "admin.export.start": {}, "admin.export.schedule.set": {"frequency": "weekly"},
		"admin.dlp.alerts.resolve": {"alert_id": alert, "action": "delete"}, "admin.dlp.rules.remove": {"rule_id": quiet}, "admin.barriers.delete": {"barrier_id": barrier},
		"apps.install": {"app_id": app}, "apps.remove": {"app_id": in}, "apps.manifest.delete": {"app_id": app}, "apps.secrets.renew": {"app_id": app, "kind": "client_secret"}, "apps.tokens.create": {"app_id": app},
		"apps.tokens.revoke": {"app_id": in, "token_id": token}, "apps.tokens.revokeAll": {"app_id": in},
		"apps.auth.external.clientSecret.add": {"app_id": in, "provider_key": "docs", "client_secret": "x"}, "apps.auth.external.start": {"app_id": in, "provider_key": "docs"},
		"apps.webhooks.create": {"app_id": in, "channel": plans}, "apps.webhooks.delete": {"channel": plans, "webhook_id": hook}, "apps.collaborators.set": {"app_id": app, "users": ids[member]},
		"bridges.connect": {"bot_token": "xoxb-synthetic", "app_token": "xapp-synthetic"}, "imports.people.claim": {"imported": "U03PAT", "user": ids[third]}, "imports.remove": {"import_id": brought},
		"team.profile.set": {"fields": `[{"label":"Desk","type":"text"}]`},

		"admin.logs.downloads.set": {"enabled": "true"}, "admin.audit.anomaly.allow.updateItem": {"trusted_cidr": "10.0.0.0/8", "trusted_asns": "64512"},
		"admin.functions.permissions.set": {"function_id": functionID(steps, "file_ticket"), "visibility": "no_one"},
		"admin.apps.permissions.set":      {"app_id": app, "permission_type": "everyone"}, "admin.apps.permissions.add": {"app_id": app, "user_ids": ids[third]},
		"admin.apps.permissions.remove": {"app_id": app, "user_ids": ids[admin]}, "admin.apps.config.set": {"app_id": app, "workflow_auth_strategy": "builder_choice"},
		"admin.apps.clearResolution": {"app_id": blocked}, "admin.conversations.removeCustomRetention": channel,
		"admin.barriers.update":   {"barrier_id": barrier, "primary_usergroup_id": group, "barriered_from_usergroup_ids": others, "restricted_subjects": "im"},
		"admin.legalHolds.update": {"hold_id": hold, "name": "A case", "users": ids[third]}, "admin.emoji.add": {"name": "wave2", "url": "https://example.com/wave.png"},
		"admin.dlp.rules.set":    {"rule_id": rule, "name": "Secrets", "action": "tombstone", "conditions": `{"words":["zzsecret"]}`, "is_enabled": "false"},
		"admin.accountTypes.set": {"permission": "archive_channel", "kinds": "admin"},
		"oauth.v2.allow":         {"client_id": client, "user_scope": "channels:read"}, "apps.configTokens.create": {}, "apps.hosted.authTicket.allow": {"ticket": ticket}, "apps.settings.update": {"app_id": app, "ip_ranges": "10.0.0.0/8"},
		"admin.apps.teams.add": {"app_id": in, "team_ids": second}, "admin.apps.teams.remove": {"app_id": in, "team_ids": first},
	}
	for method, args := range asked {
		got, err := ask(admin, method, args)
		if refusal := (account.AppRefusal{}); errors.As(err, &refusal) {
			t.Errorf("%s is refused: %v", method, refusal.Body)
		} else if err != nil || got.Does == "" {
			t.Errorf("%s: %+v %v", method, got, err)
		}
	}
	// One collaborator at a time is an app's method: a person's own sign-in
	// or their agent's key is refused it before anything is asked.
	refusedFirst := map[string]map[string]string{"apps.collaborators.add": {"app_id": app, "user_id": ids[member]}}
	for method, args := range refusedFirst {
		refused := account.AppRefusal{}
		got, err := ask(admin, method, args)
		if !errors.As(err, &refused) || got.Does != "" {
			t.Errorf("%s of a person's own: %+v %v", method, got, err)
			continue
		}
		if body, _ := refused.Body.(map[string]any); body["error"] != "not_allowed_token_type" {
			t.Errorf("%s of a person's own answers %v", method, refused.Body)
		}
	}
	// These are asked of what isn't here: another server, a request that waits,
	// an app that is in and told elsewhere (TestAnAgentAsksBeforeAnAppIsToldElsewhere).
	elsewhere := []string{"apps.manifest.update", "bridges.add", "bridges.resume", "admin.inviteRequests.approve", "admin.conversations.disconnectShared",
		conversationsRequestSharedInviteApproveMethod, conversationsApproveSharedInviteMethod,
		conversationsExternalInvitePermissionsSetMethod, teamExternalTeamsDisconnectMethod}
	for method := range adminQuestions {
		if asked[method] == nil && refusedFirst[method] == nil && !slices.Contains(elsewhere, method) {
			t.Errorf("%s isn't tried", method)
		}
	}
	for method, want := range map[string]string{
		"admin.conversations.delete": "Delete a channel for good · #plans", "admin.users.setGuest": "Make someone a guest · ‘Tess Third’", "admin.legalHolds.release": "Release a legal hold · ‘A case’",
		"admin.barriers.delete": "Take an information barrier away · @planners", "admin.dlp.rules.remove": "Delete a DLP rule · ‘Quiet’", "admin.workflows.unpublish": "Unpublish workflows · ‘Requests’",
		"admin.users.session.resetBulk":   "Log several people out · ‘Mo Member’, ‘Tess Third’",
		"admin.apps.collaborators.remove": "Take a collaborator off an app · ‘Docs’", "admin.apps.takeOver": "Take an app over · ‘Left’",
		"apps.webhooks.delete": "Remove a webhook from a channel · ‘In’",
	} {
		if got, _ := ask(admin, method, asked[method]); got.Does != want {
			t.Errorf("%s: %q, not %q", method, got.Does, want)
		}
	}
	// What a call names by an ID alone, its question tells from the others.
	which := map[string][]string{
		"admin.apps.teams.add": {"Second"}, "admin.apps.teams.remove": {"Team"}, "admin.apps.uninstall": {"out of Team"}, "apps.remove": {"the whole of"},
		"admin.conversations.bulkMove": {"#plans", "Team"}, "admin.conversations.setTeams": {"#plans", "Team"}, "admin.users.assign": {"Tess Third", "Second"},
		"admin.users.session.invalidate": {"Mo Member", "Pixel 9", "2026-12-01"}, "admin.users.setExpiration": {"2096-10-02"}, "admin.frontline.set": {"off"},
		"admin.dlp.alerts.resolve": {"Ada Admin", "#plans", "‘Secrets’", "••"}, "admin.export.schedule.set": {"Weekly"}, "admin.teams.settings.setDiscoverability": {"Open"},
		"admin.accountTypes.set": {"Archive channels: Member, ", "→ Workspace admin, Workspace primary owner"}, "apps.tokens.revoke": {"no name", "connections:write", "Made by Ada Admin"}, "apps.tokens.revokeAll": {"Installed in: ", "grant its permissions again"}, "admin.users.access.pause": {"keep their login"}, "admin.users.access.resume": {"again"}, "apps.secrets.renew": {"Client Secret"}, "apps.webhooks.create": {"#plans"},
		"apps.install": {"installed in Team"}, "apps.auth.external.start": {"‘Docs’"}, "apps.auth.external.clientSecret.add": {"‘Docs’"},
		"imports.remove": {"UTC", "Ada Admin", "#ops", "for good"}, "imports.people.claim": {"Pat Left", "Tess Third"},
	}
	for method, wants := range which {
		got, _ := ask(admin, method, asked[method])
		saysAll(t, method, got, wants...)
	}
	// A yes is to what was asked (account.AppQuestion.Key), which nothing but what is asked about changes.
	for method := range which {
		first, _ := ask(admin, method, asked[method])
		if again, _ := ask(admin, method, asked[method]); first.Key() != again.Key() {
			t.Errorf("%s asks something else a moment later: %q, then %q", method, first.Details, again.Details)
		}
	}
	// Whoever may not is refused, and told none of it.
	for method, wants := range which {
		got, err := ask(member, method, asked[method])
		if refusal := (account.AppRefusal{}); !errors.As(err, &refusal) || got.Does != "" || len(got.Details) > 0 {
			t.Errorf("%s asks a member who may not: %+v %v", method, got, err)
		} else if told, _ := json.Marshal(refusal.Body); slices.ContainsFunc(wants, func(want string) bool { return strings.Contains(string(told), want) }) {
			t.Errorf("%s tells a member who may not: %s", method, told)
		}
	}
	if got, _ := ask(admin, "admin.dlp.alerts.resolve", asked["admin.dlp.alerts.resolve"]); strings.Contains(strings.Join(got.Details, " "), "zzsecret") {
		t.Errorf("an alert's question writes out what it guards: %q", got.Details)
	}
	// What only narrows, or keeps more, asks nothing: an approved app's
	// decision cleared, a barrier kept as it was, a hold kept on everyone, a
	// DLP rule made. Nor does having someone be what they are.
	for method, args := range map[string]map[string]string{"admin.users.setRegular": user, "admin.users.setAdmin": {"user_id": ids[chief]}, "admin.users.restore": user, "admin.users.remove": {"user_id": ids[out]},
		"admin.apps.clearResolution": {"app_id": app}, "admin.dlp.rules.set": {"name": "More", "action": "alert", "conditions": `{"words":["zzmore"]}`},
		"admin.barriers.update":   {"barrier_id": barrier, "primary_usergroup_id": group, "barriered_from_usergroup_ids": others},
		"admin.legalHolds.update": {"hold_id": hold, "name": "A case", "users": ids[member] + "," + ids[third]}, "apps.settings.update": {"app_id": app, "delayed_events": "true"},
		"apps.webhooks.delete": {"app_id": in, "webhook_id": hook}} {
		if got, err := ask(admin, method, args); !errors.Is(err, account.ErrAppUnasked) {
			t.Errorf("%s, which narrows: %+v %v", method, got, err)
		}
	}
	if got, _ := ask(admin, "admin.legalHolds.update", asked["admin.legalHolds.update"]); !got.Final || got.Does != "Change a legal hold · ‘A case’" {
		t.Errorf("a hold that lets someone go: %+v", got)
	}
	// A setting that deletes what is past it can't be undone, and no yes for
	// an hour is offered; one said often is.
	if got, _ := ask(admin, "admin.rules.set", asked["admin.rules.set"]); !got.Final || got.Kind != "" || len(got.Sent) != 0 {
		t.Errorf("the settings: %+v", got)
	}
	if got, _ := ask(admin, "chat.delete", asked["chat.delete"]); got.Kind != "chat.delete" {
		t.Errorf("a message's: %+v", got)
	}
	refusal := account.AppRefusal{}
	for who, method := range map[string]string{member: "admin.conversations.delete", admin: "admin.legalHolds.release"} {
		if got, err := ask(who, method, map[string]string{"channel_id": plans, "hold_id": "none"}); !errors.As(err, &refusal) {
			t.Errorf("%s, which can't be made: %+v %v", method, got, err)
		}
	}
	// Every tool that does one of them leaves the asking to the route.
	for _, group := range ToolGroups() {
		for _, tool := range group.Tools {
			if tool.Asks != "" || tool.RouteAsks && tool.Reads {
				t.Errorf("%s asks by itself", tool.Name)
			}
		}
	}
}
