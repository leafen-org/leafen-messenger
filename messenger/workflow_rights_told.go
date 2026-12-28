package messenger

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/store"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// A workflow's steps were done once as the messenger itself, past what who
// published it may do. Those that did more stop as the server is updated, and
// aren't let go on: nobody who minds a channel or a workspace would see that
// they do. Whoever published such a workflow is told which of its steps, once,
// and so are the workspace's administrators, who may do most of it themselves.

// rightsWords are what they are told, in the two languages the server writes.
var rightsWords = map[string]map[string]string{
	delivery.Korean: {
		"intro": "이제 워크플로의 단계는 워크플로를 게시한 사람이 할 수 있는 일만 합니다. 그래서 다음 워크플로는 예전처럼 동작하지 않습니다.",
		"stops": "‘{step}’ 단계에서 멈춥니다", "calls": "메시지는 올라가지만 @channel, @here, @everyone으로 알림을 보내지 않습니다",
		"by": "게시한 사람", "app": "앱:",
		"after": "계속 쓰려면 그 일을 할 수 있는 사람을 워크플로 관리자로 추가하고 다시 게시해 달라고 하세요. 채널이나 워크스페이스의 권한을 바꿔도 됩니다.",
	},
	delivery.English: {
		"intro": "A workflow’s steps now do only what the person who published it is allowed to do, so these workflows no longer work the way they did.",
		"stops": "Stops at “{step}”", "calls": "Its message is posted, but @channel, @here and @everyone notify no one",
		"by": "Published by", "app": "App:",
		"after": "To keep using them, add someone who’s allowed to do those things as a workflow manager and have them publish the workflow again. Changing the channel’s or workspace’s permissions works too.",
	},
}

// stepWords are what the steps a rule may keep from someone are called, as the
// builder calls them.
var stepWords = map[string][2]string{
	"channel_create": {"채널 생성", "Create a channel"}, "channel_archive": {"채널 보관", "Archive a channel"},
	"channel_restore": {"채널 보관 취소", "Unarchive a channel"}, "channel_topic": {"채널 주제 업데이트", "Update a channel topic"},
	"channel_add": {"채널에 사용자 추가", "Add people to a channel"}, "group_create": {"사용자 그룹 만들기", "Create a user group"},
	"group_add": {"그룹에 사용자 추가", "Add people to a group"}, "group_remove": {"그룹에서 사용자 제거", "Remove people from a group"},
	"canvas_create": {"캔버스 생성", "Create a canvas"}, "canvas_copy": {"캔버스 복사", "Copy a canvas"},
	"canvas_tab": {"채널에 캔버스 탭 추가", "Add a canvas tab to a channel"}, "list_copy": {"리스트 복사", "Copy a list"},
	"send_user": {"사람에게 메시지 보내기", "Send a message to a person"}, "list_notify": {"항목에 대한 알림 보내기", "Send a notification about an item"},
	slackStep + "archive_channel": {"채널 보관", "Archive a channel"}, slackStep + "update_channel_topic": {"채널 주제 업데이트", "Update a channel topic"},
	slackStep + "invite_user_to_channel": {"채널에 사용자 추가", "Add people to a channel"}, slackStep + "add_bookmark": {"책갈피 추가", "Add a bookmark"},
}

// lessened is a workflow whose steps do less than they did.
type lessened struct {
	store.Workflow
	// app is the name of the app that brought it, "" for one someone published.
	app  string
	held []workflowHeldBackWire
}

// mostLessened is how many workflows one message lists; more go in another.
const mostLessened = 40

// tellRights tells of the workflows that do less since the update that has them
// go by who published them, and says whether that is done with: told already, or
// nothing to tell. It is asked for once as the messenger starts, and what it
// couldn't finish the next start does.
func (w *web) tellRights(ctx context.Context) bool {
	data := w.service.Data()
	if data == nil || w.workflows == nil {
		return false
	}
	if untold, err := data.WorkflowRightsUntold(ctx); err != nil || !untold {
		return true
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		guard.Failed("workflows' rights told", err)
		return true
	}
	for _, workspace := range workspaces {
		found, err := w.lessenedIn(ctx, data, workspace)
		if err != nil {
			guard.Failed("workflows' rights told", err)
			return true
		}
		if len(found) > 0 {
			w.tellLessened(ctx, data, workspace, found)
		}
	}
	if err := data.Write(ctx, func(writer *store.Writer) error { return writer.WorkflowRightsTold() }); err != nil {
		guard.Failed("workflows' rights told", err)
	}
	return true
}

// lessenedIn are a workspace's published workflows held back at a step. One
// whose publisher left, or whose app isn't there, had stopped before.
func (w *web) lessenedIn(ctx context.Context, data *store.Store, workspace store.Workspace) ([]lessened, error) {
	var found []lessened
	err := data.EachWorkflow(ctx, workspace.ID, func(workflow store.Workflow) (bool, error) {
		definition := workflowdoc.Definition{}
		if workflow.Published == "" || json.Unmarshal([]byte(workflow.Published), &definition) != nil {
			return true, nil
		}
		turn, err := w.workflows.turn(ctx, data, workflow, nil, nil)
		if err != nil {
			return true, ctx.Err()
		}
		held, err := w.heldBack(ctx, turn.me, definition)
		if err != nil || len(held) == 0 {
			return true, err
		}
		one := lessened{Workflow: workflow, held: held}
		if workflow.App != "" {
			by, err := w.installedIn(ctx, workspace, workflow.App)
			if err != nil {
				return true, err
			}
			one.app = by.app.Name
		}
		found = append(found, one)
		return true, nil
	})
	slices.SortFunc(found, func(a, b lessened) int { return cmp.Or(cmp.Compare(a.Title, b.Title), cmp.Compare(a.ID, b.ID)) })
	return found, err
}

// tellLessened tells each administrator of a workspace of them all, and anyone
// else of those they published.
func (w *web) tellLessened(ctx context.Context, data *store.Store, workspace store.Workspace, all []lessened) {
	members, err := data.Members(ctx, workspace)
	if err != nil {
		guard.Failed("workflows' rights told", err)
		return
	}
	ids := map[int64]string{}
	for _, one := range members {
		ids[one.PK] = one.ID
	}
	for _, one := range members {
		if one.Deactivated || one.AccountID == "" || one.Role == "" {
			continue
		}
		theirs := all
		if !isAdmin(one.Role) {
			theirs = slices.DeleteFunc(slices.Clone(all), func(workflow lessened) bool { return workflow.App != "" || workflow.PublishedBy != one.PK })
		}
		reader := caller{data: data, user: store.User{PK: one.PK, ID: one.ID}, workspace: workspace}
		language := w.writtenFor(ctx, one.AccountID)
		for some := range slices.Chunk(theirs, mostLessened) {
			blocks := lessenedBlocks(ctx, reader, language, some, ids)
			raw, _ := json.Marshal(blocks)
			w.tellSlackbot(ctx, reader, slackWords(string(raw)), blocks)
		}
	}
}

// lessenedBlocks are the workflows in a list, each with what its steps do no
// more: a channel its reader doesn't see is called no name.
func lessenedBlocks(ctx context.Context, reader caller, language string, some []lessened, ids map[int64]string) []any {
	words, at := rightsWords[language], 1
	if words == nil {
		words = rightsWords[delivery.English]
	}
	if language == delivery.Korean {
		at = 0
	}
	section := func(elements ...any) any { return map[string]any{"type": "rich_text_section", "elements": elements} }
	list := func(indent int, lines []any) any {
		return map[string]any{"type": "rich_text_list", "style": "bullet", "indent": indent, "elements": lines}
	}
	elements := []any{section(textElement(words["intro"]))}
	for _, one := range some {
		title := []any{map[string]any{"type": "text", "text": cmp.Or(one.Title, one.ID), "style": map[string]any{"bold": true}}}
		if one.app != "" {
			title = append(title, textElement(" ("+words["app"]+" "+one.app+")"))
		} else if by := ids[one.PublishedBy]; one.App == "" && by != "" && by != reader.user.ID {
			title = append(title, textElement(" ("+words["by"]+" "), userElement(by), textElement(")"))
		}
		lines := []any{}
		for _, held := range one.held {
			said := words["calls"]
			if held.Why != heldCalls {
				said = strings.Replace(words["stops"], "{step}", stepWords[held.Step][at], 1)
			}
			line := []any{textElement(said)}
			if held.Channel != "" {
				line = append(line, textElement(" ("), channelSeen(ctx, reader, language, held.Channel), textElement(")"))
			}
			lines = append(lines, section(line...))
		}
		elements = append(elements, list(0, []any{section(title...)}), list(1, lines))
	}
	return []any{map[string]any{"type": "rich_text", "elements": append(elements, section(textElement(words["after"])))}}
}

// channelSeen is a channel in a line for one reader: a way to it where they see
// it, else that it is a private one.
func channelSeen(ctx context.Context, reader caller, language, id string) map[string]any {
	if reader.called(ctx, "channel", id) == "" {
		return textElement(cmp.Or(unseenChannel[language], unseenChannel[delivery.English]))
	}
	return map[string]any{"type": "channel", "channel_id": id}
}
