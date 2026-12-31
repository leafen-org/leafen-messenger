package messenger

import (
	"context"
	"math"
	"time"

	"leafen.org/leafen/internal/keptroom"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Keeping: what the workspaces' rules let go of, swept now and then (the
// settings' data retention, by the kind of conversation; files by their own
// rule).

// keepRules lets go of what is past its rule, conversation by conversation:
// each by a rule of its own, else by those of the workspaces it is in (the
// longest of them), a direct message — in no workspace — by the longest of
// its organization's, so no workspace's rule reaches another's
// conversations. In one shared with another organization a rule reaches what
// its own people sent alone, on every server (taken_away.go). Only what is
// past a rule is read.
func (w *web) keepRules(ctx context.Context) {
	data := w.service.Data()
	if data == nil {
		return
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return
	}
	set, orgs := map[string]keeps{}, map[string][]store.Workspace{}
	for _, workspace := range workspaces {
		one, err := rulesOf(ctx, data, workspace.ID)
		if err != nil {
			// A rule unread lets nothing go by it.
			return
		}
		more, err := settingsOf(ctx, data, workspace.ID)
		if err != nil {
			return
		}
		set[workspace.ID] = keeps{rules: one, settings: more}
		orgs[workspace.Org] = append(orgs[workspace.Org], workspace)
	}
	for org, theirs := range orgs {
		w.keepOrg(ctx, data, org, theirs, set)
	}
	w.keepGone(ctx, data)
	w.dropUnrestored(ctx, data)
	// What released holds kept of deleted messages, comments, files and accounts goes too,
	// once a hold changed (and once as the server starts).
	if !w.holdsSettled.Swap(true) {
		for _, drop := range []func(*store.Writer, int) (int64, error){
			(*store.Writer).DropReleased, (*store.Writer).DropReleasedComments, (*store.Writer).ThinReleased,
			(*store.Writer).ReleaseHeldFiles, (*store.Writer).DropDeparted,
		} {
			for went := int64(1); went > 0; {
				if data.Write(ctx, func(writer *store.Writer) (err error) {
					went, err = drop(writer, forgottenAtOnce)
					return err
				}) != nil {
					w.holdsSettled.Store(false)
					return
				}
			}
		}
	}
}

// keepRulesAlone is keepRules on its own, never twice at once: the
// schedule's other work goes on meanwhile.
func (w *web) keepRulesAlone() {
	if !w.keeping.CompareAndSwap(false, true) {
		return
	}
	defer w.keeping.Store(false)
	keptroom.Sweeping(context.Background(), w.keepRules)
}

// longest is the longer of two rules' days, 0 keeping for good; -1 is no
// rule yet.
func longest(one, other int) int {
	switch {
	case one < 0:
		return other
	case one == 0 || other == 0:
		return 0
	}
	return max(one, other)
}

// forgottenAtOnce is how many messages or files go in one write.
const forgottenAtOnce = 200

// keeps are a workspace's rules and settings as the sweep reads them.
type keeps struct {
	rules    rules
	settings settings
}

// messageDays is for how many days a workspace keeps the messages of a kind
// of conversation (public, private, im, mpim), 0 for good: its retention
// for the kind, else its rules' keep_messages.
func (set keeps) messageDays(kind string) int {
	if one, ok := set.settings.Retention[retentionKind(kind)]; ok {
		return one.Days
	}
	return set.rules.KeepMessages
}

func (w *web) keepOrg(ctx context.Context, data *store.Store, org string, workspaces []store.Workspace, set map[string]keeps) {
	looseMessages, looseFiles := -1, -1
	for _, workspace := range workspaces {
		looseMessages, looseFiles = longest(looseMessages, set[workspace.ID].messageDays("im")), longest(looseFiles, set[workspace.ID].rules.KeepFiles)
	}
	places, err := data.RetentionPlaces(ctx, org)
	if err != nil {
		return
	}
	now := w.now()
	// Before when a conversation's messages and files go; 0 for never.
	messagesBefore, filesBefore := map[int64]int64{}, map[int64]int64{}
	for _, place := range places {
		messages, files := looseMessages, looseFiles
		if len(place.Workspaces) > 0 {
			messages, files = -1, -1
			for _, workspace := range place.Workspaces {
				one, ok := set[workspace]
				if !ok {
					messages, files = 0, 0
					break
				}
				messages, files = longest(messages, one.messageDays(place.Kind)), longest(files, one.rules.KeepFiles)
			}
		}
		if place.Own.Valid {
			messages = int(place.Own.Int64)
		}
		switch {
		case place.Erased:
			messagesBefore[place.PK], filesBefore[place.PK] = math.MaxInt64, now.Unix()+1
		default:
			if messages > 0 {
				messagesBefore[place.PK] = now.Add(-time.Duration(messages) * 24 * time.Hour).UnixMicro()
			}
			if files > 0 {
				filesBefore[place.PK] = now.Add(-time.Duration(files) * 24 * time.Hour).Unix()
			}
		}
	}
	away := map[string]bool{}
	for _, place := range places {
		if before := messagesBefore[place.PK]; before != 0 {
			w.forgetPlace(ctx, data, place, before, away)
		}
	}
	// A file goes once every place it is in would let it go: each conversation,
	// and what is in none — a canvas, a list, a comment — by the longest rule;
	// one in none any more, by the last it was in.
	lets := func(file store.FileDue) bool {
		if (len(file.Places) == 0 || file.Held) && (looseFiles <= 0 || file.CreatedAt >= now.Add(-time.Duration(looseFiles)*24*time.Hour).Unix()) {
			return false
		}
		for _, place := range file.Places {
			if before := filesBefore[place]; before == 0 || file.CreatedAt >= before {
				return false
			}
		}
		return true
	}
	// gone lets go of what the rules let go of, and counts what they keep;
	// -1 when a file couldn't be let go of, which stops the sweep.
	gone := func(files []store.FileDue) (kept int) {
		for _, file := range files {
			if !lets(file) {
				kept++
				continue
			}
			found, err := data.FileByID(ctx, file.ID)
			if err != nil {
				return -1
			}
			// One whose keeper doesn't answer waits for the next sweep.
			if err := w.deleteEverywhere(ctx, caller{data: data, workspace: workspaces[0]}, found, false); refusedAs(err) != "" {
				kept++
			} else if err != nil {
				return -1
			}
		}
		return kept
	}
	for _, place := range places {
		before := filesBefore[place.PK]
		// What another conversation keeps is gone past, so the rest of
		// this one's are let go of in the same sweep.
		for after := (store.FileDue{}); before != 0; {
			files, err := data.OutdatedFilesIn(ctx, place.PK, before, after, forgottenAtOnce, place.Erased)
			if err != nil || len(files) == 0 || gone(files) == -1 {
				break
			}
			after = files[len(files)-1]
		}
	}
	for after := (store.FileDue{}); ; {
		files, err := data.LooseFiles(ctx, org, now.Unix(), after, forgottenAtOnce)
		if err != nil || len(files) == 0 || gone(files) == -1 {
			break
		}
		after = files[len(files)-1]
	}
	w.keepCanvasesAndDeleted(ctx, data, org, workspaces, set, looseFiles, func(before int64) {
		for _, place := range places {
			if place.Host != "" && !place.Erased {
				_ = w.askForgotten(ctx, data, place, away, map[string]any{"canvases": before})
			}
		}
	})
}

// keepCanvasesAndDeleted lets go of the canvases and lists past the
// organization's longest canvas period, and of the deleted files (and
// canvases) its retention kept, once their period is past. there has the
// servers that keep canvases people here made let go of those too.
func (w *web) keepCanvasesAndDeleted(ctx context.Context, data *store.Store, org string, workspaces []store.Workspace, set map[string]keeps, fileDays int, there func(before int64)) {
	canvasDays, filesKept, canvasesKept := -1, false, false
	for _, workspace := range workspaces {
		one := set[workspace.ID].settings
		canvasDays, filesKept, canvasesKept = longest(canvasDays, one.CanvasDays), filesKept || one.FilesKeepDeleted, canvasesKept || one.CanvasKeepDeleted
	}
	now := w.now()
	if canvasDays > 0 {
		before := now.Add(-time.Duration(canvasDays) * 24 * time.Hour).Unix()
		there(before)
		if w.letGoCanvases(ctx, caller{data: data, workspace: workspaces[0]}, func(after store.FileDue) ([]store.FileDue, error) {
			return data.CanvasesDue(ctx, org, before, after, forgottenAtOnce)
		}) != nil {
			return
		}
	}
	for _, kept := range []struct {
		on       bool
		canvases bool
		days     int
	}{{filesKept, false, fileDays}, {canvasesKept, true, canvasDays}} {
		if !kept.on || kept.days <= 0 {
			continue
		}
		before := now.Add(-time.Duration(kept.days) * 24 * time.Hour).Unix()
		for went := int64(1); went > 0; {
			if data.Write(ctx, func(writer *store.Writer) (err error) {
				went, err = writer.ForgetKeptDeleted(org, kept.canvases, before, forgottenAtOnce)
				return err
			}) != nil {
				return
			}
		}
	}
}

// letGoCanvases deletes the canvases and lists due, read some at once after
// the one read last.
func (w *web) letGoCanvases(ctx context.Context, me caller, read func(after store.FileDue) ([]store.FileDue, error)) error {
	for after := (store.FileDue{}); ; {
		due, err := read(after)
		if err != nil || len(due) == 0 {
			return err
		}
		for _, one := range due {
			found, err := me.data.FileByID(ctx, one.ID)
			if err != nil {
				return err
			}
			if err := w.deleteFile(ctx, me, found); err != nil {
				return err
			}
			w.canvases.close(one.ID)
		}
		after = due[len(due)-1]
	}
}

// askForgotten asks the server that keeps a conversation to let go of what
// people here sent there. One that doesn't answer (away, by its ID) is asked
// again with the next sweep.
func (w *web) askForgotten(ctx context.Context, data *store.Store, place store.RetentionPlace, away map[string]bool, which map[string]any) error {
	if away[place.Host] {
		return store.ErrNotFound
	}
	host, err := data.RemoteServerByID(ctx, place.Host)
	if err == nil {
		which["channel"] = place.ID
		_, err = w.forgetThere(ctx, data, host, "channel.forget", which)
	}
	away[place.Host] = err != nil
	return err
}

// forgetPlace lets go of a conversation's messages by its rule, written
// before a time: all of one deleted whole, else those of people here. Those
// said in one another server keeps go there first, and stay here while it
// doesn't answer.
func (w *web) forgetPlace(ctx context.Context, data *store.Store, place store.RetentionPlace, before int64, away map[string]bool) {
	if place.Erased {
		w.forgetIn(ctx, data, place.PK, before, store.Everyone)
		return
	}
	if place.Host != "" && w.askForgotten(ctx, data, place, away, map[string]any{"before": store.TS(before)}) != nil {
		return
	}
	w.forgetIn(ctx, data, place.PK, before, store.PeopleHere)
}

// forgetIn lets go of what some people (whose) said in a conversation before
// a time, a few hundred read at once, the oldest first, and let go of in
// short writes (inTurns), a thread's replies before its first message; the
// servers it is shared with take it off their copies.
func (w *web) forgetIn(ctx context.Context, data *store.Store, conversation, before int64, whose string) {
	forgot := false
	// Its people hear that its history changed at once, as Slack's
	// channel_history_changed (group_ and im_ for the other kinds).
	defer func() {
		if forgot {
			w.tellHistoryChanged(ctx, data, conversation)
		}
	}()
	channel, err := data.ChannelByPK(ctx, 0, conversation)
	if err != nil {
		return
	}
	for after := int64(0); ; {
		times, err := data.OutdatedOf(ctx, conversation, after, before, whose, forgottenAtOnce)
		if err != nil || len(times) == 0 {
			return
		}
		forgot, after = true, times[len(times)-1]
		if inTurns(ctx, data, len(times), func(writer *store.Writer, at int) error {
			ts := times[len(times)-1-at]
			if err := writer.Delete(conversation, ts, 0, w.now()); err != nil {
				return err
			}
			return writer.ForgetTimes(conversation, []int64{ts})
		}, nil) != nil {
			return
		}
		// A conversation deleted whole left its copies as they were.
		if whose != store.Everyone {
			for _, ts := range times {
				w.tellCopies(messageDeleted(channel, store.Stored{TS: ts}, "", nil, store.TS(w.now().UnixMicro())))
			}
		}
		if len(times) < forgottenAtOnce {
			return
		}
	}
}

// tellHistoryChanged tells a conversation's people its history changed at
// once (many messages gone), its newest message now.
func (w *web) tellHistoryChanged(ctx context.Context, data *store.Store, conversation int64) {
	channel, err := data.ChannelByPK(ctx, 0, conversation)
	if err != nil {
		return
	}
	accounts, err := data.MemberAccounts(ctx, conversation)
	if err != nil || len(accounts) == 0 {
		return
	}
	kind := map[string]string{"public": "channel_history_changed", "private": "group_history_changed", "im": "im_history_changed", "mpim": "group_history_changed"}[channel.Kind]
	now := store.TS(w.now().UnixMicro())
	latest := ""
	if last, err := data.LatestMessage(ctx, conversation); err == nil {
		latest = store.TS(last.TS)
	}
	w.live.Send(accounts, realtime.Event{"type": kind, "channel": channel.ID, "latest": latest, "ts": now, "event_ts": now})
}
