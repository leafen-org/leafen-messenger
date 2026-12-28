package messenger

import (
	"maps"
	"net/url"
	"slices"
	"strings"
)

// The changes about apps an agent's person isn't asked about, each with why.
// Every other such change asks (AgentAsks), as administrators' do
// (admin_unasked.go): a way to let an app in, or a program that works as its
// person, made and not put here or in a list of questions asks in plain words.
// What lets one in is asked here too, each time, and what an app that is in
// already is changed to that opens more.
var appUnasked = map[string]string{}

// aboutApps says whether a method is one of apps': making, installing and
// using them, and the tokens they and their programs go by.
func aboutApps(method string) bool {
	return slices.ContainsFunc([]string{"apps.", "oauth.", "openid.", "tooling."}, func(family string) bool { return strings.HasPrefix(method, family) })
}

func init() {
	adminQuestions["oauth.v2.allow"] = asking{ko: "앱에 권한 허용", en: "Let an app in", once: true, about: (*question).letIn}
	adminQuestions[appsConfigTokensCreateMethod] = asking{ko: "앱 구성 토큰 만들기", en: "Make an app configuration token", once: true, about: (*question).configures}
	adminQuestions["apps.hosted.authTicket.allow"] = asking{ko: "Slack CLI 로그인 허용", en: "Let the Slack CLI log in", once: true, about: (*question).cliSignsIn}
	adminQuestions[appsSettingsUpdateMethod] = asking{ko: "앱의 토큰을 쓸 수 있는 주소 바꾸기", en: "Change where an app’s tokens may be used from", about: (*question).tokensFrom}
	adminQuestions[appsManifestUpdateMethod] = asking{ko: "앱이 소식을 받는 주소 바꾸기", en: "Change where an app is told what happens", about: (*question).toldAt}
	for why, methods := range map[string]string{
		"an app’s or the command line’s own token alone calls it, never a connection’s key": `
apps.auth.external.get apps.collaborators.remove apps.connectManager apps.connections.open apps.datastore.bulkDelete apps.datastore.bulkPut
apps.datastore.delete apps.datastore.put apps.datastore.update apps.delete apps.developerInstall apps.developerUninstall apps.disconnectManager
apps.hosted.generatePresignedPost apps.hosted.upload apps.hosted.variables.add apps.hosted.variables.remove apps.managed.permissions.set
apps.managed.teamAccess.revoke apps.managedInstall apps.user.connection.bulkUpdate apps.user.connection.requestAuth apps.user.connection.update
oauth.v2.completeShortTokenRotation`,
		"what it takes is its own proof — an app’s secret, a code or a token to get the next with —, had by a yes that was asked": `
apps.hosted.exchangeAuthTicket apps.uninstall oauth.v2.access oauth.v2.beginShortTokenRotation oauth.v2.exchange oauth.v2.user.access
openid.connect.token tooling.tokens.rotate`,
		"opens nothing until it is let in, which is asked": "apps.hosted.generateAuthTicket",
		"using an app that is in already": `
apps.actions.run apps.auth.external.authMapping.update apps.commands.run apps.dialogs.cancel apps.dialogs.submit apps.home.open
apps.shortcuts.run apps.threads.start apps.userConnection.connect apps.userConnection.press apps.views.close apps.views.submit`,
		"an app of the person’s own: what it may do waits for it to be installed, which is asked": `
apps.events.verify apps.icon.set apps.manifest.create`,
		"asks the administrators for an app, and they decide":              "apps.requests.add",
		"an outside account an app of the person’s own goes by, let go of": "apps.auth.external.delete",
		"an address stops taking messages; another is asked about":         "apps.webhooks.delete",
	} {
		for method := range strings.FieldsSeq(methods) {
			appUnasked[method] = why
		}
	}
}

// letIn is about an app let in by its address: what it may do from then on,
// where, and who is handed what it does it with. A no lets nothing in.
func (asked *question) letIn() error {
	if flag(asked.call, "denied") {
		return errNothingToAsk
	}
	me, asks, granted, err := asked.web.appLetIn(asked.ctx, asked.call)
	if err != nil {
		return err
	}
	asked.to = quoted(asks.app.Name)
	asked.add("앱이 쓰는 권한: %s", "What it may use: %s", short(strings.Join(bothScopes(granted.BotScopes, granted.UserScopes), ", "), 400))
	asked.administersNot(granted.UserScopes)
	switch {
	case len(granted.UserScopes) == 0:
	case within(granted.UserScopes, []string{"openid", "email", "profile"}):
		asked.add("앱이 회원님이 누구인지 알게 됩니다.", "It is then told who you are.")
	default:
		asked.add("앱이 회원님의 이름으로 일할 수 있게 됩니다.", "It can then act in your name.")
	}
	if granted.Org {
		name, err := asked.web.orgName(asked.ctx, me.data, me.workspace.Org, asked.web.callerLanguage(asked.ctx, me))
		if err != nil {
			return err
		}
		asked.add("%s 조직 전체에 설치됩니다.", "It is installed over the whole of %s.", short(name, 80))
	} else {
		asked.add("%s 워크스페이스에 설치됩니다.", "It is installed in %s.", short(me.workspace.Name, 80))
	}
	if back, err := url.Parse(asks.redirect); err == nil && back.Host != "" {
		asked.add("허용을 받는 곳: %s", "Where the yes is sent: %s", short(back.Host, 200))
	}
	return nil
}

// administersNot says of an app that asks to administer the organization that
// no yes to a question lets it: its primary owner's own, by hand, does alone
// (byHand).
func (asked *question) administersNot(scopes []string) {
	if len(adminScopes(scopes)) > 0 {
		asked.add("조직을 관리하는 권한은 이렇게 열리지 않습니다. 조직의 주 소유자가 직접 조직 전체에 설치할 때만 열립니다.",
			"This doesn’t let it administer the organization. Only the organization’s primary owner can, by installing the app for the whole organization themselves.")
	}
}

// programs says what whoever holds a configuration token does with it.
func (asked *question) programs() {
	asked.add("이 토큰을 가진 프로그램은 묻지 않고 회원님의 이름으로 앱을 만들고, 편집하고, 설치하고, 지울 수 있습니다.",
		"A program that has this token makes, changes, installs and deletes apps in your name without asking.")
}

func (asked *question) configures() error {
	_, place, err := asked.web.configPlace(asked.ctx, asked.call)
	asked.to = quoted(place.Name)
	asked.programs()
	return err
}

func (asked *question) cliSignsIn() error {
	me, err := asked.web.ticketAsker(asked.ctx, asked.call)
	if err != nil {
		return err
	}
	asked.to = quoted(me.workspace.Name)
	if len(loginPlaces(me)) > 1 {
		if name, err := asked.web.orgName(asked.ctx, me.data, me.workspace.Org, asked.web.callerLanguage(asked.ctx, me)); err != nil {
			return err
		} else {
			asked.to = quoted(name)
		}
	}
	asked.programs()
	if ticket, waits := asked.web.cliTickets.seen(arg(asked.call, "ticket"), asked.web.now()); waits && ticket.service {
		asked.add("토큰은 철회할 때까지 끝나지 않습니다.", "The token lasts until it is revoked.")
	}
	return nil
}

// tokensFrom is about the addresses an app's tokens may be used from; its
// other settings open nothing.
func (asked *question) tokensFrom() error {
	_, app, _, err := asked.web.app(asked.ctx, asked.call)
	if err != nil {
		return err
	}
	if _, listed := asked.call.Args["ip_ranges"]; !listed {
		return errNothingToAsk
	}
	ranges, err := tokenRanges(arg(asked.call, "ip_ranges"))
	if err != nil {
		return err
	}
	asked.to = quoted(app.Name)
	if len(ranges) == 0 {
		asked.add("어디에서든 쓸 수 있게 됩니다.", "They can then be used from anywhere.")
	} else {
		asked.add("쓸 수 있는 주소: %s", "Where from: %s", short(strings.Join(ranges, ", "), 400))
	}
	return nil
}

// toldAt is about the addresses an app that is in somewhere is told what happens
// there at: what it hears and what is pressed go to a new one at once. Whatever
// else its manifest says opens nothing, as what it may do besides waits for it
// to be installed again; nor does that of an app that is nowhere, or that is
// wrong, which the method answers.
func (asked *question) toldAt() error {
	me, app, was, manifest, problems, err := asked.web.manifestNext(asked.ctx, asked.call)
	if err != nil {
		return err
	}
	before, now := slices.Collect(maps.Values(tells(was))), []string{}
	for _, name := range slices.Sorted(maps.Keys(tells(manifest))) {
		if address := tells(manifest)[name]; !slices.Contains(before, address) && !slices.Contains(now, saidAddress(address)) {
			now = append(now, saidAddress(address))
		}
	}
	if len(problems) > 0 || len(now) == 0 {
		return errNothingToAsk
	}
	installations, err := me.data.Installations(asked.ctx, app.Org, app.ID)
	if err != nil {
		return err
	} else if len(installations) == 0 {
		return errNothingToAsk
	}
	asked.to = quoted(app.Name)
	asked.add("새로 받는 곳: %s", "Where it is told from then on: %s", short(strings.Join(now, ", "), 400))
	return nil
}
