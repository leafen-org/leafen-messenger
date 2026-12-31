package messenger

import (
	"context"

	"leafen.org/leafen/leafen-messenger/messenger/blockkit"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// pressedIn finds what was pressed, or whose menu asks what to offer, wherever an app
// drew it: a message its reader alone sees (ephemeral), an agent's tab of a code
// channel (channel and view_id), else a message, a window or a home (drawnBy).
func (w *web) pressedIn(ctx context.Context, me caller, call *slackapi.Call) (drawn, error) {
	if alone := arg(call, "ephemeral"); alone != "" {
		return w.drawnForOne(ctx, me, alone)
	}
	if arg(call, "channel") != "" && arg(call, "view_id") != "" {
		return w.drawnInTab(ctx, call)
	}
	return w.drawnBy(ctx, me, call)
}

// drawnInTab is a code channel's tab of blocks. The agent whose tab it is hears of it,
// nobody else, as it hears of a message's: its container names the tab, and what it
// posts to the response_url is said in the channel.
func (w *web) drawnInTab(ctx context.Context, call *slackapi.Call) (drawn, error) {
	what := drawn{}
	me, channel, err := w.viewsPlace(ctx, call)
	if err != nil {
		return what, err
	}
	view, err := agentViewNamed(ctx, me, channel, arg(call, "view_id"))
	if err != nil {
		return what, err
	}
	if what.one, err = w.used(ctx, me, view.Owner); err != nil {
		return what, err
	}
	if what.blocks, err = blockkit.Read([]byte(keptBody(view).Blocks)); err != nil {
		return what, slackapi.Refuse("action_not_found")
	}
	what.container = map[string]any{"type": "view", "view_id": view.ID, "channel_id": channel.ID}
	what.more = map[string]any{"channel": map[string]any{"id": channel.ID, "name": channel.Name}}
	what.response = responding{installation: what.one.installation.ID, user: me.user.PK, account: me.account.UserID, channel: channel.PK}
	return what, nil
}

// agentViewNamed is a code channel's tab by its ID.
func agentViewNamed(ctx context.Context, me caller, channel store.Channel, id string) (store.AgentView, error) {
	views, err := me.data.AgentViews(ctx, channel.PK)
	if err != nil {
		return store.AgentView{}, err
	}
	for _, one := range views {
		if one.ID == id {
			return one, nil
		}
	}
	return store.AgentView{}, slackapi.Refuse("view_not_found")
}
