package messenger

import (
	"context"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Which app, token, place or service it is that a question about apps asks of
// (question_which.go): an app has several of each, and its name alone says
// none of them.

// appToken is one of an app's app-level tokens, as its settings list it: its
// name, what it opens and when it was made.
func (asked *question) appToken() error {
	me, app, _, err := asked.web.appOverseen(asked.ctx, asked.call)
	if err != nil {
		return err
	}
	tokens, err := me.data.AppLevelTokens(asked.ctx, app.ID, asked.web.now())
	if err != nil {
		return err
	}
	at := slices.IndexFunc(tokens, func(one store.AppLevelToken) bool { return one.ID == arg(asked.call, "token_id") })
	if at < 0 {
		return slackapi.Refuse("token_not_found")
	}
	token := tokens[at]
	asked.to = quoted(app.Name)
	if token.Name != "" {
		asked.add("토큰: %s", "Token: %s", quoted(token.Name))
	} else {
		asked.add("이름 없는 토큰입니다.", "The token has no name.")
	}
	if len(token.Scopes) > 0 {
		asked.add("토큰의 권한: %s", "What it opens: %s", short(strings.Join(token.Scopes, ", "), 400))
	}
	if err := asked.madeBy(token.MadeBy, token.CreatedAt); err != nil {
		return err
	}
	asked.add("이 토큰을 쓰는 프로그램은 더 이상 연결할 수 없습니다.", "Programs that use it can’t connect any more.")
	return nil
}

// appTokens is every OAuth token of an app ended: in which places, and what
// it takes to use the app again. Whoever doesn't run the organization is told of
// those they may know of alone (seenInstallations), and that these are not all
// there may be.
func (asked *question) appTokens() error {
	if err := asked.ownApp(); err != nil {
		return err
	}
	in, ko, en := asked.me.data.Installations, "설치된 곳: %s", "Installed in: %s"
	if role, err := asked.me.data.OrgRole(asked.ctx, asked.me.workspace.Org, asked.me.user.PK); err != nil {
		return err
	} else if !isAdmin(role) {
		in = func(ctx context.Context, _, app string) ([]store.Installation, error) {
			return seenInstallations(ctx, asked.me, app)
		}
		ko, en = "내가 볼 수 있는 곳 가운데 설치된 곳: %s", "Installed, of the places you can see, in: %s"
	}
	installations, err := in(asked.ctx, asked.me.workspace.Org, arg(asked.call, "app_id"))
	if err != nil {
		return err
	}
	named := []string{}
	for _, one := range installations {
		if one.Workspace == "" {
			name, err := asked.web.orgName(asked.ctx, asked.me.data, one.Org, asked.web.callerLanguage(asked.ctx, asked.me))
			if err != nil {
				return err
			}
			named = append(named, short(name, 80))
			continue
		}
		place, err := asked.web.orgWorkspace(asked.ctx, asked.me, one.Workspace)
		if err != nil {
			return err
		}
		named = append(named, short(place.Name, 80))
	}
	if len(named) > 0 {
		asked.add(ko, en, asked.few(named))
	}
	asked.add("지금 토큰은 하나도 작동하지 않게 됩니다. 앱을 다시 쓰려면 사용자가 권한을 다시 허용해야 합니다.", "None of its tokens will work any more. People have to grant its permissions again to use it.")
	return nil
}

// installsIn says where an app is installed: in the caller's workspace, or over
// the whole organization.
func (asked *question) installsIn(me caller, org bool) error {
	if !org {
		asked.add("%s 워크스페이스에 설치됩니다.", "It is installed in %s.", short(me.workspace.Name, 80))
		return nil
	}
	name, err := asked.web.orgName(asked.ctx, me.data, me.workspace.Org, asked.web.callerLanguage(asked.ctx, me))
	if err == nil {
		asked.add("%s 조직 전체에 설치됩니다.", "It is installed over the whole of %s.", short(name, 80))
	}
	return err
}

// appInstalled is an app installed: where, and the channel its webhook posts in.
func (asked *question) appInstalled() error {
	if err := asked.ownApp(); err != nil {
		return err
	}
	org := flag(asked.call, "is_enterprise_install")
	if err := asked.installsIn(asked.me, org); err != nil {
		return err
	}
	if org {
		if err := asked.inPlaces(listed(asked.call, "team_ids")); err != nil {
			return err
		}
	}
	id := arg(asked.call, "channel")
	_, _, manifest, err := asked.web.app(asked.ctx, asked.call)
	if err != nil || id == "" || !slices.Contains(manifest.OAuth.Scopes.Bot, "incoming-webhook") {
		return err
	}
	channel, _, err := asked.web.hookChannel(asked.ctx, asked.me, id, org)
	if err == nil {
		asked.add("웹훅이 글을 올리는 채널: %s", "The channel its webhook posts in: %s", "#"+short(channel.Name, 80))
	}
	return err
}

// appLeaves is an app taken out: of the workspace the call is made in, or of
// the whole organization it was installed over.
func (asked *question) appLeaves() error {
	about, one := asked.ownApp, asked.call.Method == appsRemoveMethod
	if !one {
		about = asked.appPolicy
	}
	if err := about(); err != nil {
		return err
	}
	installation, err := installationOf(asked.ctx, asked.me, arg(asked.call, "app_id"))
	if err != nil {
		return found(err, "app_not_installed")
	}
	if installation.Workspace != "" || !one && arg(asked.call, "enterprise_id") != asked.me.workspace.Org {
		asked.add("%s 워크스페이스에서 제거됩니다.", "It is taken out of %s.", short(asked.me.workspace.Name, 80))
		return nil
	}
	name, err := asked.web.orgName(asked.ctx, asked.me.data, asked.me.workspace.Org, asked.web.callerLanguage(asked.ctx, asked.me))
	if err == nil {
		asked.add("%s 조직 전체에서 제거됩니다.", "It is taken out of the whole of %s.", short(name, 80))
	}
	return err
}

// appTeams is an app added to workspaces or taken out of them, and to those
// made later.
func (asked *question) appTeams() error {
	if err := asked.appPolicy(); err != nil {
		return err
	}
	if err := asked.inPlaces(listed(asked.call, "team_ids")); err != nil {
		return err
	}
	if _, said := asked.call.Args["default_for_future_teams"]; !said || asked.call.Method != adminAppsTeamsAddMethod {
		return nil
	}
	if flag(asked.call, "default_for_future_teams") {
		asked.add("앞으로 만드는 워크스페이스에도 자동으로 추가됩니다.", "Each workspace made from now on gets it too.")
	} else {
		asked.add("앞으로 만드는 워크스페이스에는 자동으로 추가되지 않습니다.", "Workspaces made from now on don’t get it by themselves.")
	}
	return nil
}

// appSecret is an app's secret made anew: which, and what stops with the one
// before.
func (asked *question) appSecret() error {
	if err := asked.ownApp(); err != nil {
		return err
	}
	switch arg(asked.call, "kind") {
	case "bot":
		asked.add("바뀌는 것: 봇 토큰", "What is replaced: the bot token")
	case "client_secret":
		asked.add("바뀌는 것: Client Secret", "What is replaced: the Client Secret")
	case "signing_secret":
		asked.add("바뀌는 것: Signing Secret", "What is replaced: the Signing Secret")
	}
	asked.add("전의 것을 쓰는 프로그램은 새것으로 바꿀 때까지 멈춥니다.", "Programs that use the one before stop until they have the new one.")
	return nil
}

// appService is a service outside an app logs in to.
func (asked *question) appService() error {
	_, _, provider, err := asked.web.authProvider(asked.ctx, asked.call)
	if err != nil {
		return err
	}
	if err := asked.ownApp(); err != nil {
		return err
	}
	name := provider.Options.Name
	if name == "" {
		name = arg(asked.call, "provider_key")
	}
	asked.add("외부 서비스: %s", "The external service: %s", quoted(name))
	return nil
}

// webhookMade is a webhook made for a channel.
func (asked *question) webhookMade() error {
	if err := asked.ownApp(); err != nil {
		return err
	}
	channel, err := asked.me.data.ConversationByID(asked.ctx, asked.me.user.PK, asked.me.workspace, arg(asked.call, "channel"))
	if err != nil {
		return found(err, "channel_not_found")
	}
	asked.add("채널: %s", "Channel: %s", "#"+short(channel.Name, 80))
	asked.add("주소를 가진 프로그램은 누구나 이 채널에 글을 올릴 수 있습니다.", "Any program that has its address can post in the channel.")
	return nil
}
