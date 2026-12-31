package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/appdoc"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Installing by an address: an app that others install is installed through the
// same steps of OAuth (its webhooks are app_webhooks.go's).

// asBot is the caller a thing an app answers is made as.
func (w *web) asBot(data *store.Store, one heardBy) caller {
	return caller{data: data.WithinInstallation(one.installation).Through(throughApp(one.installation, true, one.installation.BotScopes)), user: store.User{PK: one.bot.PK, ID: one.bot.ID},
		workspace: one.workspace, app: one.app.ID, bot: one.installation.Bot, installation: one.installation}
}

// asksFor reads what an installing address asks: the app, its scopes, where
// to go back to and what to say there.
type asksFor struct {
	app      store.App
	manifest appdoc.Manifest
	given    grant
	redirect string
}

// oauthAsks is what someone is asked to allow, as the address an app sends
// them to says it.
func (w *web) oauthAsks(ctx context.Context, me caller, call *slackapi.Call) (asksFor, error) {
	asks := asksFor{}
	app, err := me.data.AppByClient(ctx, arg(call, "client_id"))
	if err != nil {
		return asks, found(err, "invalid_client_id")
	}
	asks.app = app
	if err := json.Unmarshal([]byte(app.Manifest), &asks.manifest); err != nil {
		return asks, err
	}
	split := func(text string) []string {
		return strings.FieldsFunc(text, func(letter rune) bool { return letter == ',' || letter == ' ' })
	}
	asks.given = grant{bot: split(arg(call, "scope")), user: split(arg(call, "user_scope"))}
	// Sign in with Slack asks its scopes (openid, email, profile) as scope: a person's.
	if slices.Contains(asks.given.bot, "openid") {
		asks.given = grant{user: asks.given.bot}
	}
	if len(asks.given.bot)+len(asks.given.user) == 0 {
		asks.given = grant{bot: asks.manifest.OAuth.Scopes.Bot, user: asks.manifest.OAuth.Scopes.User}
	}
	if !within(asks.given.bot, asks.manifest.OAuth.Scopes.Bot) || !within(asks.given.user, asks.manifest.OAuth.Scopes.User) {
		return asks, slackapi.Refuse("invalid_scope")
	}
	redirects := asks.manifest.OAuth.Redirects
	asks.redirect = arg(call, "redirect_uri")
	if asks.redirect == "" && len(redirects) > 0 {
		asks.redirect = redirects[0]
	}
	if asks.redirect == "" || !slices.ContainsFunc(redirects, func(one string) bool {
		return asks.redirect == one || strings.HasPrefix(asks.redirect, strings.TrimSuffix(one, "/")+"/")
	}) {
		return asks, slackapi.Refuse("bad_redirect_uri")
	}
	return asks, pkceSendsBack(asks.manifest, asks.redirect, arg(call, "code_challenge"), asks.given.bot)
}

// oauthAsk is what the screen that asks for a person's yes shows.
func (w *web) oauthAsk(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, _, err := w.appMaker(ctx, call)
	if err != nil {
		return nil, err
	}
	asks, err := w.oauthAsks(ctx, me, call)
	if refusal := (&slackapi.Error{}); errors.As(err, &refusal) && asks.app.Name != "" {
		// The page that says a problem came up names the app.
		return nil, &slackapi.Error{Code: refusal.Code, Detail: asks.app.Name}
	}
	if err != nil {
		return nil, err
	}
	// Its bot's name and the sites it unfurls say what its scopes let it do,
	// in the words the screen shows for each.
	answer := oauthAskAnswer{App: appObject(asks.app, asks.manifest), BotScopes: asks.given.bot, UserScopes: asks.given.user, Team: me.workspace.Name,
		TeamID: me.workspace.ID, AsksChannel: slices.Contains(asks.given.bot, "incoming-webhook"), BotName: asks.manifest.Features.Bot.Name, UnfurlDomains: asks.manifest.Features.Unfurls}
	// One the reader may not install says why, and whether they may ask for it,
	// before they say yes to it.
	refusal := &slackapi.Error{}
	if err := w.mayInstall(ctx, me, asks.app.ID, asks.given.bot, asks.given.user); errors.As(err, &refusal) {
		stands, err := appAsking(ctx, me, asks.app.ID)
		if err != nil {
			return nil, err
		}
		answer.MayNotInstall, answer.IsRequested, answer.MayRequest, answer.NeedsReason = refusal.Code, &stands.requested, &stands.may, &stands.reason
	} else if err != nil {
		return nil, err
	}
	// One that may be installed over the whole organization says so to its
	// administrators, with the organization's name (app_oauth_org.go).
	answer.CanInstallOrg, answer.OrgName = w.orgInstallInfo(ctx, me, asks.manifest)
	if answer.Administers, err = w.administersOf(ctx, call, me, asks.manifest, asks.given.user); err != nil {
		return nil, err
	}
	return slackapi.Answer(answer), nil
}

// appLetIn is what a person's yes to an app lets in, as its code will keep it;
// their no is nothing.
func (w *web) appLetIn(ctx context.Context, call *slackapi.Call) (caller, asksFor, store.Grant, error) {
	me, _, err := w.appMaker(ctx, call)
	if err != nil {
		return me, asksFor{}, store.Grant{}, err
	}
	asks, err := w.oauthAsks(ctx, me, call)
	if err != nil || flag(call, "denied") {
		return me, asks, store.Grant{}, err
	}
	org, teams := flag(call, "is_enterprise_install"), []string(nil)
	if org {
		teams, err = w.orgYes(ctx, call, me, asks.manifest)
	} else {
		err = w.mayInstall(ctx, me, asks.app.ID, asks.given.bot, asks.given.user)
	}
	if err != nil {
		return me, asks, store.Grant{}, err
	}
	granted := store.Grant{App: asks.app.ID, User: me.user.PK, Workspace: me.workspace.ID, BotScopes: asks.given.bot, UserScopes: asks.given.user, Redirect: arg(call, "redirect_uri"),
		CreatedAt: w.now().Unix(), Org: org, Teams: teams, Nonce: arg(call, "nonce")}
	if granted.Admin, err = w.adminYes(ctx, call, me, org, asks.given.user); err != nil {
		return me, asks, granted, err
	}
	// PKCE: an S256 challenge its trade answers with the verifier.
	if challenge := arg(call, "code_challenge"); challenge != "" {
		if method := arg(call, "code_challenge_method"); method != "" && method != "S256" {
			return me, asks, granted, slackapi.Refuse("invalid_code_challenge_method")
		}
		granted.Challenge = challenge
	}
	if slices.Contains(asks.given.bot, "incoming-webhook") {
		channel, place, err := w.hookChannel(ctx, me, arg(call, "channel"), org)
		if err != nil {
			return me, asks, granted, err
		}
		granted.Channel = channel.PK
		// Over the whole organization, its webhook posts where it was chosen:
		// the app is added to that workspace too.
		if org && !slices.Contains(granted.Teams, place) {
			granted.Teams = append(granted.Teams, place)
		}
	}
	return me, asks, granted, nil
}

// oauthAllow is a person's yes: where to go back to, with the code the app
// trades for its tokens.
func (w *web) oauthAllow(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, asks, granted, err := w.appLetIn(ctx, call)
	if err != nil {
		return nil, err
	}
	back, err := url.Parse(asks.redirect)
	if err != nil {
		return nil, slackapi.Refuse("bad_redirect_uri")
	}
	query := back.Query()
	if state := arg(call, "state"); state != "" {
		query.Set("state", state)
	}
	if flag(call, "denied") {
		query.Set("error", "access_denied")
		back.RawQuery = query.Encode()
		return slackapi.Answer(oauthAllowAnswer{Redirect: back.String()}), nil
	}
	code := newSecret("", 24)
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.KeepGrant(code, granted) }); err != nil {
		return nil, err
	}
	query.Set("code", code)
	back.RawQuery = query.Encode()
	return slackapi.Answer(oauthAllowAnswer{Redirect: back.String()}), nil
}

// grantLife is how long a code waits to be traded.
const grantLife = 10 * 60

// oauthAccess is Slack's oauth.v2.access: an app trades a code for its
// tokens, proving itself by its client secret — or, one that opted in to
// PKCE (oauth_config.pkce_enabled), by the verifier of the code's challenge
// alone. A verifier given is always checked.
func (w *web) oauthAccess(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	data := w.service.Data()
	if data == nil {
		return nil, slackapi.Refuse("service_unavailable")
	}
	client, secret := arg(call, "client_id"), arg(call, "client_secret")
	if call.Request != nil {
		if name, word, ok := call.Request.BasicAuth(); ok {
			client, secret = name, word
		}
	}
	app, err := data.AppByClient(ctx, client)
	if err != nil {
		return nil, found(err, "invalid_client_id")
	}
	manifest := appdoc.Manifest{}
	if err := json.Unmarshal([]byte(app.Manifest), &manifest); err != nil {
		return nil, err
	}
	// A rotating app's refresh token for the next pair (oauth_rotation.go).
	if arg(call, "grant_type") == "refresh_token" {
		return w.refreshAccess(ctx, call, app, secret, "bad_client_secret")
	}
	if secret == "" && !manifest.OAuth.PKCE || secret != "" && !app.ProvedBy(secret) {
		return nil, slackapi.Refuse("bad_client_secret")
	}
	granted := store.Grant{}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		granted, err = writer.TakeGrant(arg(call, "code"), w.now())
		return err
	}); err != nil {
		return nil, found(err, "invalid_code")
	}
	if granted.App != app.ID || granted.CreatedAt+grantLife < w.now().Unix() {
		return nil, slackapi.Refuse("invalid_code")
	}
	if granted.Redirect != arg(call, "redirect_uri") {
		return nil, slackapi.Refuse("bad_redirect_uri")
	}
	if err := codeProved(granted, arg(call, "code_verifier"), secret); err != nil {
		return nil, err
	}
	me, err := w.callerOf(ctx, data, granted.Workspace, granted.User)
	if err != nil {
		return nil, err
	}
	me.itself = false
	installation, tokens, err := w.install(ctx, me, app, manifest, grant{bot: granted.BotScopes, user: granted.UserScopes, admin: granted.Admin, org: granted.Org})
	if err != nil {
		return nil, err
	}
	answer := oauthAccessAnswer{AppID: app.ID, Team: tokenTeam(me.workspace, granted.Org), Enterprise: w.tokenEnterprise(ctx, me), IsEnterpriseInstall: granted.Org,
		AuthedUser: oauthAuthedUserWire{ID: me.user.ID}}
	if err := w.addToChosen(ctx, me, installation, granted); err != nil {
		return nil, err
	}
	if token := tokens["bot"]; token != "" {
		people, err := data.PeopleByPK(ctx, me.workspace, []int64{installation.BotUser})
		if err != nil {
			return nil, err
		}
		scopes := strings.Join(installation.BotScopes, ",")
		answer.AccessToken, answer.TokenType, answer.Scope, answer.BotUserID = token, "bot", &scopes, people[installation.BotUser].ID
		if refresh := tokens["bot_refresh"]; refresh != "" {
			answer.RefreshToken, answer.ExpiresIn = refresh, int(rotationLife.Seconds())
		}
	}
	if token := tokens["user"]; token != "" {
		scopes, err := scopesOf(ctx, data, token, granted.UserScopes)
		if err != nil {
			return nil, err
		}
		authed := &answer.AuthedUser
		authed.Scope, authed.AccessToken, authed.TokenType = &scopes, token, "user"
		if refresh := tokens["user_refresh"]; refresh != "" {
			authed.RefreshToken, authed.ExpiresIn = refresh, int(rotationLife.Seconds())
		}
	}
	if granted.Channel != 0 {
		channel, err := data.ChannelByPK(ctx, me.user.PK, granted.Channel)
		if err != nil {
			return nil, err
		}
		hook, err := w.webhook(ctx, me, installation, channel)
		if err != nil {
			return nil, err
		}
		// The app's own server posts to it, elsewhere: its addresses are whole.
		if origin, unknown := w.api.Origin(call); unknown == nil {
			hook.URL, hook.ConfigurationURL = origin+hook.URL, origin+hook.ConfigurationURL
		}
		answer.IncomingWebhook = &hook
	}
	return slackapi.Answer(answer), nil
}

// authRevoke ends the token a call came with. With test set (1 or true) it only
// tries it, the Web API's testing mode: the token stays and the answer says it
// wasn't revoked.
func (w *web) authRevoke(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, ok := call.As.(caller)
	if !ok || call.Given == "" {
		return nil, slackapi.Refuse("not_allowed_token_type")
	}
	if flag(call, "test") {
		return slackapi.Result{"revoked": false}, nil
	}
	revoked := false
	err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		revoked, err = writer.GiveUpToken(call.Given, w.now())
		return err
	})
	// A person's configuration token, as the Slack CLI logs out, is no app's.
	if err == nil && revoked && me.installation.ID != "" {
		w.tellRevoked(ctx, me, me.installation, me.bot != "", []string{me.user.ID})
	}
	return slackapi.Result{"revoked": revoked}, err
}

// tellRevoked tells an app its tokens were revoked (revokedEvent).
func (w *web) tellRevoked(ctx context.Context, me caller, installation store.Installation, bot bool, users []string) {
	if event := w.revokedEvent(ctx, me, installation, bot, users); event != nil {
		w.tellApp(ctx, installation, event)
	}
}

// revokedEvent is what an app hears of its tokens revoked, as Slack's
// tokens_revoked: the people whose user tokens went (users, or all of them
// as it is uninstalled) and its bot's, by their user IDs; nil when they can't
// be read.
func (w *web) revokedEvent(ctx context.Context, me caller, installation store.Installation, bot bool, users []string) realtime.Event {
	oauth, bots := []string{}, []string{}
	if users == nil {
		people, err := me.data.TokenPeople(ctx, installation.ID)
		if err != nil {
			return nil
		}
		for _, person := range people {
			oauth = append(oauth, person.ID)
		}
	} else if !bot {
		oauth = users
	}
	if bot && installation.BotUser != 0 {
		people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{installation.BotUser})
		if err != nil {
			return nil
		}
		bots = append(bots, people[installation.BotUser].ID)
	}
	return realtime.Event{"type": "tokens_revoked", "tokens": map[string]any{"oauth": oauth, "bot": bots}}
}

// hookLines are an installation's incoming webhooks as its settings list
// them: the channel each posts in and who added it.
func (w *web) hookLines(ctx context.Context, me caller, installation string) ([]appWebhookLineWire, error) {
	webhooks, err := me.data.Webhooks(ctx, installation)
	if err != nil {
		return nil, err
	}
	makers := []int64{}
	for _, one := range webhooks {
		makers = append(makers, one.CreatedBy)
	}
	added, err := me.data.PeopleByPK(ctx, me.workspace, makers)
	if err != nil {
		return nil, err
	}
	hooks := []appWebhookLineWire{}
	for _, one := range webhooks {
		hook := appWebhookLineWire{ID: one.ID, Created: one.CreatedAt}
		if channel, err := me.data.ChannelByPK(ctx, me.user.PK, one.Conversation); err == nil {
			hook.Channel, hook.ChannelName = channel.ID, channel.Name
		}
		if person, ok := added[one.CreatedBy]; ok {
			hook.CreatedBy = person.ID
		}
		hooks = append(hooks, hook)
	}
	return hooks, nil
}
