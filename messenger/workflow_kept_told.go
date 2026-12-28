package messenger

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"strings"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/store"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// A channel's rules may come to keep a workflow from posting where it did: who
// manages the channel took it out, or kept the channel to some since. The run that
// stops there first says so to whoever published the workflow, and to the
// workspace's administrators where it had written there before; the runs after it
// say so in the workflow's log alone, until it is published again.

// keptFromPosting are the ways mayPost refuses a message by a channel's rules.
var keptFromPosting = map[string]bool{"restricted_action_read_only_channel": true, "restricted_action_thread_only_channel": true, "restricted_action_non_threadable_channel": true}

// keptWords are what they are told, in the two languages the server writes.
var keptWords = map[string]string{
	delivery.Korean:  "{title} 워크플로가 멈췄습니다. {channel}에 글을 올릴 수 있는 목록에 이 워크플로가 없습니다. 채널을 관리하는 사람이 채널의 포스트 권한에 넣거나 워크플로를 다시 게시하면 다시 올라갑니다.",
	delivery.English: "{title} stopped. It isn’t on the list of who can post in the channel it writes in ({channel}). To get it posting again, someone who manages the channel can add it to the channel’s posting permissions or publish it again.",
}

// tellKept tells of a run that stopped as its workflow may not post where its
// step writes.
func (engine *workflowEngine) tellKept(ctx context.Context, data *store.Store, workflow store.Workflow, run *store.Run, state *runState) {
	turn, err := engine.turn(ctx, data, workflow, run, state)
	if err != nil {
		return
	}
	channel, err := turn.writesIn(ctx, run.ErrorStep)
	if err != nil {
		return
	}
	wrote, err := data.WroteIn(ctx, workflow.Bot, channel.PK)
	members, unread := data.Members(ctx, turn.me.workspace)
	if err = errors.Join(err, unread); err != nil {
		guard.Failed("a workflow kept from posting told", err)
		return
	}
	for _, one := range members {
		if one.Deactivated || one.AccountID == "" || one.Role == "" || one.PK != turn.me.user.PK && (!wrote || !isAdmin(one.Role)) {
			continue
		}
		reader := caller{data: data, user: store.User{PK: one.PK, ID: one.ID}, workspace: turn.me.workspace}
		blocks := keptBlocks(ctx, reader, engine.web.writtenFor(ctx, one.AccountID), workflow, channel)
		raw, _ := json.Marshal(blocks)
		engine.web.tellSlackbot(ctx, reader, slackWords(string(raw)), blocks)
	}
}

// writesIn is the channel a step writes in, by its ID.
func (turn *turn) writesIn(ctx context.Context, id string) (store.Channel, error) {
	at := workflowdoc.Step{}
	turn.state.Definition.Walk(func(step workflowdoc.Step, _ []workflowdoc.Step) {
		if step.ID == id {
			at = step
		}
	})
	if at.Type == "reply" || at.Type == "canvas_reply" {
		channel, _, err := turn.message(ctx, at, "to")
		return channel, err
	}
	return turn.channelOf(ctx, turn.id(at, "channel"))
}

// keptBlocks are those words for one reader: a channel they don't see is called
// no name.
func keptBlocks(ctx context.Context, reader caller, language string, workflow store.Workflow, channel store.Channel) []any {
	words := cmp.Or(keptWords[language], keptWords[delivery.English])
	before, rest, _ := strings.Cut(words, "{title}")
	between, after, _ := strings.Cut(rest, "{channel}")
	elements := []any{}
	for _, one := range []map[string]any{
		textElement(before), {"type": "text", "text": cmp.Or(workflow.Title, workflow.ID), "style": map[string]any{"bold": true}},
		textElement(between), channelSeen(ctx, reader, language, channel.ID), textElement(after),
	} {
		if one["text"] != "" {
			elements = append(elements, one)
		}
	}
	return []any{map[string]any{"type": "rich_text", "elements": []any{map[string]any{"type": "rich_text_section", "elements": elements}}}}
}
