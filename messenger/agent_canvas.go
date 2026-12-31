package messenger

import (
	"context"
	"encoding/json"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/canvasdoc"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A code channel's canvas as its agent works it: read with its comments
// (getCanvas), written back whole (setCanvasContent) — the sections that stayed
// the same keep their place, and with it the comments on them.

const mostCanvasThreads, mostCanvasReplies, mostCanvasSections = 100, 100, 1000

// agentCanvas is the canvas a call names, one of its code channel's tabs,
// where the caller may do as much with it as least says: "read" or "write".
func (w *web) agentCanvas(ctx context.Context, call *slackapi.Call, least string) (caller, store.File, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, store.File{}, err
	}
	channel, _, err := w.agentChannel(ctx, me, arg(call, "channel"))
	if err != nil {
		return me, store.File{}, err
	}
	if !channel.IsMember {
		return me, store.File{}, slackapi.Refuse("not_authorized")
	}
	views, err := me.data.AgentViews(ctx, channel.PK)
	if err != nil {
		return me, store.File{}, err
	}
	if !slices.ContainsFunc(views, func(one store.AgentView) bool {
		body := viewBody{}
		_ = json.Unmarshal([]byte(one.Body), &body)
		return one.Type == "canvas" && body.Canvas == arg(call, "canvas_id")
	}) {
		return me, store.File{}, slackapi.Refuse("canvas_not_found")
	}
	file, access, err := w.canvasByID(ctx, me, arg(call, "canvas_id"))
	if err != nil {
		return me, file, slackapi.Refuse("canvas_not_found")
	}
	if least == "write" && access == "read" {
		return me, file, slackapi.Refuse("restricted_action")
	}
	return me, file, nil
}

// unreadCanvas is why a canvas's content couldn't be read: that it is gone,
// or only that it failed.
func unreadCanvas(err error) error {
	var refusal *slackapi.Error
	if asRefusal(err, &refusal) {
		return refusal
	}
	return slackapi.Refuse("canvas_content_fetch_failed")
}

func (w *web) agentGetCanvas(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	if format := arg(call, "content_format"); format != "" && format != "markdown" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	me, file, err := w.agentCanvas(ctx, call, "read")
	if err != nil {
		return nil, err
	}
	state, err := w.canvasState(ctx, me, file)
	if err != nil {
		return nil, unreadCanvas(err)
	}
	canvas, err := canvasdoc.Read(state)
	if err != nil {
		return nil, slackapi.Refuse("canvas_content_fetch_failed")
	}
	comments, err := me.data.Comments(ctx, file.PK, "", 10_000)
	if err != nil {
		return nil, slackapi.Refuse("comments_fetch_failed")
	}
	pks, ids := []int64{}, []string{}
	for _, one := range comments {
		pks, ids = append(pks, one.User), append(ids, one.ID)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, pks)
	if err != nil {
		return nil, err
	}
	files, err := me.data.CommentFiles(ctx, ids)
	if err != nil {
		return nil, err
	}
	said := func(one store.Comment) canvasReplyWire {
		object := canvasReplyWire{ID: one.ID, TS: store.TS(one.CreatedAt * 1000), UserID: people[one.User].ID, Text: one.Text}
		// The files in it, by the IDs that read them.
		for _, file := range files[one.ID] {
			object.Files = append(object.Files, canvasCommentFileWire{ID: file.ID, Name: file.Name, Mimetype: file.Mimetype})
		}
		return object
	}
	threads, replies := []canvasThreadWire{}, map[string][]canvasReplyWire{}
	for _, one := range comments {
		if one.Thread != "" {
			replies[one.Thread] = append(replies[one.Thread], said(one))
		}
	}
	more := false
	for _, one := range comments {
		if one.Thread != "" || (one.ResolvedAt != 0 && !flag(call, "include_resolved")) {
			continue
		}
		if len(threads) == mostCanvasThreads {
			more = true
			break
		}
		first, answers := said(one), filled(replies[one.ID])
		threads = append(threads, canvasThreadWire{ID: first.ID, TS: first.TS, UserID: first.UserID, Text: first.Text, Files: first.Files, QuotedText: one.Quote,
			IsResolved: one.ResolvedAt != 0, HasMoreReplies: len(answers) > mostCanvasReplies, Replies: answers[:min(len(answers), mostCanvasReplies)]})
	}
	return slackapi.Answer(agentCanvasAnswer{CanvasID: file.ID, Title: canvasdoc.TitleText(canvas.Title), Content: canvasdoc.Markdown(canvas.Blocks),
		Comments: threads, HasMoreComments: more}), nil
}

// agentSetCanvasContent writes a canvas's whole Markdown back: each section
// that stayed as it was stays, the rest are taken out or put in where they
// now stand; the same content changes nothing.
func (w *web) agentSetCanvasContent(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	content := arg(call, "content")
	if len(content) > mostViewContent {
		return nil, slackapi.Refuse("content_too_large")
	}
	me, file, err := w.agentCanvas(ctx, call, "write")
	if err != nil {
		return nil, err
	}
	state, err := w.canvasState(ctx, me, file)
	if err != nil {
		return nil, unreadCanvas(err)
	}
	canvas, err := canvasdoc.Read(state)
	if err != nil {
		return nil, slackapi.Refuse("canvas_content_fetch_failed")
	}
	written, err := canvasdoc.FromMarkdown(content, placesOf(w.origin()))
	if err != nil {
		return nil, badContent("canvas_content_update_failed", err)
	}
	if len(written) > mostCanvasSections {
		return nil, slackapi.Refuse("too_many_sections")
	}
	change, changed := canvasdoc.Rewriting(canvas.Blocks, written)
	if len(change.Stretches) > 0 {
		if err := w.canvases.change(ctx, me, file, []canvasdoc.Change{change}); err != nil {
			return nil, badContent("canvas_content_update_failed", err)
		}
	}
	return slackapi.Answer(agentCanvasSetAnswer{CanvasID: file.ID, SectionsChangedCount: changed}), nil
}
