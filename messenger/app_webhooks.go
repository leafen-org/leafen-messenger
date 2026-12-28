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
	if err != nil || channel.Archived || !channel.IsMember && channel.Kind != "public" {
		return nil, errors.Join(found(err, "channel_not_found"), slackapi.Refuse("channel_not_found"))
	}
	hook, err := w.webhook(ctx, me, installation, channel)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(webhookCreateAnswer{Webhook: hook}), nil
}

func (w *web) appsWebhooksDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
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
	return slackapi.Result{}, me.data.Write(ctx, func(writer *store.Writer) error {
		if ended, err := writer.RevokeWebhook(id, w.now()); err != nil || !ended {
			return err
		}
		return w.auditWebhook(writer, me, app, "app_incoming_webhook_removed", id, channel)
	})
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
		answer(http.StatusInternalServerError, "internal_error")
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
	return caller{data: data.WithinInstallation(installation), user: store.User{PK: installation.BotUser, ID: people[installation.BotUser].ID}, workspace: workspace,
		app: installation.App, bot: installation.Bot, installation: installation}, channel, err
}
