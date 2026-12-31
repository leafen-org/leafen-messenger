package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"leafen.org/leafen/internal/nothingdone"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/ids"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// An app's incoming webhooks: an address that posts in one conversation as the app,
// made and taken away by whoever looks after it, each in the audit log, and what is
// sent to one.

// webhook makes an address that posts in a conversation as an app, a line there
// saying who put it in (bot_add).
func (w *web) webhook(ctx context.Context, me caller, installation store.Installation, channel store.Channel) (incomingWebhookWire, error) {
	one := store.Webhook{Installation: installation.ID, Conversation: channel.PK, CreatedBy: me.user.PK, CreatedAt: w.now().Unix()}
	var err error
	if one.ID, err = ids.New(ids.Bot); err != nil {
		return incomingWebhookWire{}, err
	}
	app, err := me.data.AppByID(ctx, installation.App)
	if err != nil {
		return incomingWebhookWire{}, err
	}
	secret, settings := newSecret("", 12), Prefix+"client/"+me.workspace.ID+"/platform/apps/"+installation.App
	if _, err := w.saySet(ctx, me, channel, func(writer *store.Writer) error {
		if err := writer.AddWebhook(one, secret); err != nil {
			return err
		}
		return w.auditWebhook(writer, me, app, "app_incoming_webhook_added", one.ID, channel)
	},
		"bot_add", "added an integration to this channel: <"+w.origin()+settings+"|"+escapedText.Replace(app.Name)+">", map[string]string{"name": app.Name}); err != nil {
		return incomingWebhookWire{}, err
	}
	// One over the whole organization posts by the workspace the channel is
	// in, which may be another of the organization's than the caller's.
	team := me.workspace.ID
	if installation.Workspace == "" && len(channel.Workspaces) > 0 && !slices.Contains(channel.Workspaces, team) {
		team = channel.Workspaces[0]
	}
	return incomingWebhookWire{ID: one.ID, URL: Prefix + "services/" + team + "/" + one.ID + "/" + secret, Channel: "#" + channel.Name, ChannelID: channel.ID,
		ConfigurationURL: settings}, nil
}

func (w *web) appsWebhooksCreate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, _, err := w.app(ctx, call)
	if err != nil {
		return nil, err
	}
	installation, err := me.data.InstallationIn(ctx, app.ID, me.workspace)
	if err != nil {
		return nil, found(err, "app_not_installed")
	}
	if !slices.Contains(installation.BotScopes, "incoming-webhook") {
		return nil, slackapi.Refuse("missing_scope")
	}
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, arg(call, "channel"))
	if err != nil || channel.Archived || !channel.IsMember && channel.Kind != "public" || !postsThere(installation, channel) {
		return nil, errors.Join(found(err, "channel_not_found"), slackapi.Refuse("channel_not_found"))
	}
	hook, err := w.webhook(ctx, me, installation, channel)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(webhookCreateAnswer{Webhook: hook}), nil
}

// appsWebhooksHere are the incoming webhooks that post in a conversation,
// whichever app each is of, for whoever sees it: who added each and when, never
// its address, and whether the caller may take it away there.
func (w *web) appsWebhooksHere(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, hooks, err := w.webhooksInto(ctx, call)
	if err != nil {
		return nil, err
	}
	answer := webhooksHereAnswer{Webhooks: []webhookHereWire{}}
	people := []int64{}
	for _, one := range hooks {
		people = append(people, one.CreatedBy, one.of.BotUser)
	}
	named, err := me.data.PeopleByPK(ctx, me.workspace, people)
	if err != nil {
		return nil, err
	}
	for _, one := range hooks {
		may, err := w.mayEndWebhook(ctx, me, channel, one)
		if err != nil {
			return nil, err
		}
		answer.Webhooks = append(answer.Webhooks, webhookHereWire{ID: one.ID, AppID: one.app.ID, AppName: one.app.Name, BotUser: named[one.of.BotUser].ID,
			Created: one.CreatedAt, CreatedBy: named[one.CreatedBy].ID, MayRemove: may})
	}
	return slackapi.Answer(answer), nil
}

// aWebhookInto is an incoming webhook that posts in a conversation, with the
// app it is of and where that is installed.
type aWebhookInto struct {
	store.Webhook
	of  store.Installation
	app store.App
}

// webhooksInto are those that post in the conversation a call names, one the
// caller sees.
func (w *web) webhooksInto(ctx context.Context, call *slackapi.Call) (me caller, channel store.Channel, hooks []aWebhookInto, err error) {
	if me, err = w.people.member(ctx, call); err != nil {
		return me, channel, nil, err
	}
	if channel, err = w.conversation(ctx, me, call); err != nil {
		return me, channel, nil, err
	}
	all, err := me.data.WebhooksInto(ctx, channel.PK)
	for _, one := range all {
		hook := aWebhookInto{Webhook: one}
		if hook.of, err = me.data.InstallationByID(ctx, one.Installation); err == nil {
			hook.app, err = me.data.AppByID(ctx, hook.of.App)
		}
		// Its app went from the workspace meanwhile, or the channel did.
		if errors.Is(err, store.ErrNotFound) || err == nil && !postsThere(hook.of, channel) {
			err = nil
			continue
		}
		if err != nil {
			return me, channel, nil, err
		}
		hooks = append(hooks, hook)
	}
	return me, channel, hooks, err
}

// mayEndWebhook says whether someone may take an incoming webhook away from the
// channel it posts in: whoever takes its apps out of it, who added it, and
// whoever looks after its app.
func (w *web) mayEndWebhook(ctx context.Context, me caller, channel store.Channel, hook aWebhookInto) (bool, error) {
	if may, err := w.mayTakeAway(ctx, me, channel); may || err != nil {
		return may, err
	}
	if hook.CreatedBy == me.user.PK {
		return true, nil
	}
	err := mayTend(me.data.Standings(ctx, hook.app.ID, me.user.PK))
	refusal := &slackapi.Error{}
	if errors.As(err, &refusal) {
		return false, nil
	}
	return err == nil, err
}

// webhookTakenOut takes an incoming webhook away from the channel it posts in.
func (w *web) webhookTakenOut(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, hook, err := w.webhookLeaving(ctx, call)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{}, w.endWebhook(ctx, me, hook.app, hook.ID, channel)
}

// webhookLeaving is the one a call takes away from the channel it names; a
// refusal where it can't.
func (w *web) webhookLeaving(ctx context.Context, call *slackapi.Call) (me caller, channel store.Channel, hook aWebhookInto, err error) {
	me, channel, hooks, err := w.webhooksInto(ctx, call)
	if err != nil {
		return me, channel, hook, err
	}
	at := slices.IndexFunc(hooks, func(one aWebhookInto) bool { return one.ID == arg(call, "webhook_id") })
	if at < 0 {
		return me, channel, hook, slackapi.Refuse("webhook_not_found")
	}
	may, err := w.mayEndWebhook(ctx, me, channel, hooks[at])
	if err == nil && !may {
		err = slackapi.Refuse("restricted_action")
	}
	return me, channel, hooks[at], err
}

// webhookOut is about an incoming webhook, whoever added it, taken away from the
// channel it posts in, its address never working again. One taken away in the
// settings of an app the caller looks after isn't asked about.
func (asked *question) webhookOut() error {
	if !fromChannel(asked.call) {
		return errNothingToAsk
	}
	_, channel, hook, err := asked.web.webhookLeaving(asked.ctx, asked.call)
	if err != nil {
		return err
	}
	asked.to = quoted(hook.app.Name)
	asked.add("채널: %s", "Channel: %s", quoted("#"+channel.Name))
	asked.add("이 주소로 글을 보내던 서비스는 더 이상 보낼 수 없습니다.", "The service that posts to its address can’t any more.")
	return nil
}

// fromChannel says whether a call takes a webhook away from the channel it
// names, not from an app's settings.
func fromChannel(call *slackapi.Call) bool {
	return arg(call, "app_id") == "" && arg(call, "channel") != ""
}

// appsWebhooksDelete takes one away: of an app the caller looks after, or, the
// app not named, from the channel it posts in.
func (w *web) appsWebhooksDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	if fromChannel(call) {
		return w.webhookTakenOut(ctx, call)
	}
	me, app, _, err := w.app(ctx, call)
	if err != nil {
		return nil, err
	}
	installation, err := me.data.InstallationIn(ctx, app.ID, me.workspace)
	if err != nil {
		return nil, found(err, "app_not_installed")
	}
	hooks, err := me.data.Webhooks(ctx, installation.ID)
	if err != nil {
		return nil, err
	}
	id := arg(call, "webhook_id")
	at := slices.IndexFunc(hooks, func(one store.Webhook) bool { return one.ID == id })
	if at < 0 {
		return nil, slackapi.Refuse("webhook_not_found")
	}
	channel, err := me.data.ChannelByPK(ctx, me.user.PK, hooks[at].Conversation)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	return slackapi.Result{}, w.endWebhook(ctx, me, app, id, channel)
}

// endWebhook ends an incoming webhook, said in the audit log. The app's
// settings open elsewhere read it again: they may have its address to copy yet.
func (w *web) endWebhook(ctx context.Context, me caller, app store.App, id string, channel store.Channel) error {
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if ended, err := writer.RevokeWebhook(id, w.now()); err != nil || !ended {
			return err
		}
		return w.auditWebhook(writer, me, app, "app_incoming_webhook_removed", id, channel)
	}); err != nil {
		return err
	}
	return w.appsChanged(ctx, me)
}

// auditWebhook writes that an incoming webhook of an app's was made or taken away,
// and where it posts; its address, whose end is a secret, is never kept.
func (w *web) auditWebhook(writer *store.Writer, me caller, app store.App, action, id string, channel store.Channel) error {
	return w.auditApp(writer, me, app, action, map[string]any{"webhook_id": id, "channel": map[string]any{"id": channel.ID, "name": channel.Name, "privacy": channel.Kind}})
}

// webhookPosts is what a message sent to an incoming webhook's address is
// posted as: an integration's line (bot_message).
const webhookPosts = "incoming-webhook"

// serveWebhook posts what is sent to an incoming webhook's address, answering
// in plain words, as a tool that posts to one expects.
func (w *web) serveWebhook(response http.ResponseWriter, request *http.Request) {
	answer := func(status int, words string) {
		response.Header().Set("Content-Type", "text/html; charset=utf-8")
		response.WriteHeader(status)
		_, _ = io.WriteString(response, words)
	}
	if request.Method != http.MethodPost {
		answer(http.StatusMethodNotAllowed, "invalid_request")
		return
	}
	data := w.service.Data()
	if data == nil {
		answer(http.StatusServiceUnavailable, "service_unavailable")
		return
	}
	ctx := request.Context()
	hook, err := data.WebhookBySecret(ctx, request.PathValue("hook"), request.PathValue("secret"))
	if errors.Is(err, store.ErrNotFound) {
		answer(http.StatusNotFound, "no_service")
		return
	}
	args := map[string]any{}
	if err == nil {
		args, err = webhookBody(response, request)
	}
	if err != nil || !slices.ContainsFunc([]string{"text", "blocks", "attachments"}, func(name string) bool { return args[name] != nil }) {
		answer(http.StatusBadRequest, "invalid_payload")
		return
	}
	me, channel, err := w.hookCaller(ctx, data, hook, request.PathValue("team"))
	if err != nil {
		answer(http.StatusNotFound, "channel_not_found")
		return
	}
	if channel.Archived {
		answer(http.StatusGone, "channel_is_archived")
		return
	}
	// Its name and picture are always its app's, as Slack's app webhooks:
	// none other is taken from what is sent.
	for _, name := range []string{"username", "icon_emoji", "icon_url"} {
		delete(args, name)
	}
	args["channel"] = channel.ID
	_, err = w.postAs(ctx, me, channel, &slackapi.Call{Args: args, As: me, Authed: true, Method: webhookPosts})
	refusal := &slackapi.Error{}
	switch {
	case errors.As(err, &refusal):
		answer(http.StatusBadRequest, refusal.Code)
	case err != nil:
		guard.Failed("app webhook", err)
		answer(nothingdone.Status(response.Header(), err), "internal_error")
	default:
		answer(http.StatusOK, "ok")
	}
}

// webhookBody is what is posted to a webhook: JSON, or a form whose payload
// is JSON.
func webhookBody(response http.ResponseWriter, request *http.Request) (map[string]any, error) {
	body, err := io.ReadAll(http.MaxBytesReader(response, request.Body, mostHook))
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(request.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
		if form, err := url.ParseQuery(string(body)); err == nil && form.Get("payload") != "" {
			body = []byte(form.Get("payload"))
		}
	}
	args := map[string]any{}
	return args, json.Unmarshal(body, &args)
}

// postsThere says whether an app's incoming webhook still posts in a channel:
// one of a workspace it is installed in, not one taken out of it since, as its
// bot and people leave that then. One placed nowhere is in each.
func postsThere(installation store.Installation, channel store.Channel) bool {
	return channel.OrgWide || len(channel.Workspaces) == 0 || slices.ContainsFunc(channel.Workspaces, installation.Covers)
}

// hookCaller is an incoming webhook as someone who posts: its app's bot, in
// the one conversation it is of.
func (w *web) hookCaller(ctx context.Context, data *store.Store, hook store.Webhook, team string) (caller, store.Channel, error) {
	installation, err := data.InstallationByID(ctx, hook.Installation)
	if err != nil {
		return caller{}, store.Channel{}, err
	}
	workspace, err := w.hookPlace(ctx, data, installation, team)
	if err != nil || workspace.ID != team {
		return caller{}, store.Channel{}, errors.Join(err, store.ErrNotFound)
	}
	people, err := data.PeopleByPK(ctx, workspace, []int64{installation.BotUser})
	if err != nil {
		return caller{}, store.Channel{}, err
	}
	channel, err := data.ChannelByPK(ctx, installation.BotUser, hook.Conversation)
	if err == nil && !postsThere(installation, channel) {
		err = store.ErrNotFound
	}
	return caller{data: data.WithinInstallation(installation), user: store.User{PK: installation.BotUser, ID: people[installation.BotUser].ID}, workspace: workspace,
		app: installation.App, bot: installation.Bot, installation: installation}, channel, err
}
