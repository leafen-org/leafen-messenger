package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/richtext"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

func (w *web) registerShare(api *slackapi.API) {
	api.Handle(chatShareMessageMethod, slackapi.Method{Authed: true, Effect: slackapi.Changing, Run: w.chatShareMessage})
}

// chatShareMessage forwards a message (the messenger's own name — the Web API
// has none): a new message in the conversation it goes to (share_channel), its
// words the sharer's note (text or blocks, none at all too), carrying the
// original as the Web API's share attachment — who wrote it, where and when,
// its words and blocks — as it was when forwarded, so everyone where it goes
// reads it even when the original is in a private channel or a direct message.
// Its files are shared where it goes, the same files with one share more, so
// they are read there too; a forward without words of its own forwards the
// original it carries. The sharer reads the original (channel, timestamp) and
// is in the conversation it goes to.
func (w *web) chatShareMessage(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	source, original, err := w.original(ctx, me, arg(call, "channel"), arg(call, "timestamp"))
	if err != nil {
		return nil, err
	}
	if !call.MayIn(source.Kind) {
		return nil, slackapi.Refuse("missing_scope")
	}
	target, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, arg(call, "share_channel"))
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("channel_not_found")
	} else if err != nil {
		return nil, err
	}
	if target.Archived {
		return nil, slackapi.Refuse("is_archived")
	}
	if !target.IsMember {
		return nil, slackapi.Refuse("not_in_channel")
	}
	blocks, _, err := blocksArg(call)
	if err != nil {
		return nil, err
	}
	text := textArg(call)
	if strings.TrimSpace(text) == "" && blocks != "" {
		text = richtext.Words(blocks)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{original.User, me.user.PK})
	if err != nil {
		return nil, err
	}
	attachment := shareAttachment(original, source, people[original.User], me.workspace.ID)
	attachments, err := json.Marshal([]map[string]any{attachment})
	if err != nil {
		return nil, err
	}
	if arg(call, "post_at") != "" {
		return w.scheduleShare(ctx, me, call, target, text, blocks, string(attachments), store.MessageAt{Conversation: source.PK, ChannelID: source.ID, TS: original.TS})
	}
	said := saying{text: text, blocks: blocks, attachments: string(attachments)}
	posted, object, err := w.say(ctx, me, target, said, func(writer *store.Writer, ts int64) error {
		if err := writer.NoteShare(source.PK, original.TS, me.user.PK, w.now()); err != nil {
			return err
		}
		return writer.ReadOwn(target.PK, me.user.PK, 0, ts)
	})
	if err != nil {
		return nil, err
	}
	w.followSaid(ctx, me, target, posted, keepsLinks(call))
	// It is answered as a message posted is.
	return slackapi.Answer(chatPostMessageAnswer{Channel: target.ID, TS: store.TS(posted.TS), Message: object}), nil
}

// shareAttachment is a forwarded original as the Web API's share attachment:
// its author — an app's under the name and the picture it gave the message —,
// the conversation it was in (a channel's name; none for a direct message) and
// whether in a thread of it, its time, words, blocks and what else an app or
// its writer put in it (ownCards).
func shareAttachment(original store.Stored, source store.Channel, writer store.Person, team string) map[string]any {
	as := map[string]string{}
	_ = json.Unmarshal([]byte(original.Metadata), &as)
	author, name := writtenBy(original, writer)
	attachment := map[string]any{
		"is_share":      true,
		"is_msg_unfurl": true,
		"channel_id":    source.ID,
		"ts":            store.TS(original.TS),
		"author_id":     author,
		"author_name":   name,
		"text":          original.Text,
		"fallback":      name + ": " + original.Text,
		"mrkdwn_in":     []string{"text"},
	}
	if as["icon_emoji"] != "" {
		attachment["author_icon_emoji"] = as["icon_emoji"]
	} else if as["icon_url"] != "" {
		attachment["author_icon"] = as["icon_url"]
	}
	if original.ThreadTS != 0 && original.ThreadTS != original.TS {
		attachment["is_reply_unfurl"] = true
	}
	if source.Kind == "public" || source.Kind == "private" {
		attachment["channel_name"] = source.Name
	}
	if source.Kind != "public" {
		attachment["is_private"] = true
	}
	if original.Blocks != "" {
		attachment["message_blocks"] = []map[string]any{{
			"team": team, "channel": source.ID, "ts": store.TS(original.TS),
			"message": map[string]any{"blocks": json.RawMessage(original.Blocks)},
		}}
	}
	if len(original.Files) > 0 {
		files := []map[string]any{}
		for _, file := range original.Files {
			if !file.Deleted {
				files = append(files, map[string]any{"id": file.ID, "name": file.Name, "title": file.Title, "mimetype": file.Mimetype})
			}
		}
		attachment["files"] = files
	}
	carried, own := carriedCards(original.Attachments)
	// Of several, none stands for the message alone.
	if strings.TrimSpace(original.Text) == "" && len(original.Files) == 0 && len(own) == 0 && len(carried) == 1 {
		return carried[0]
	}
	if all := append(carried, own...); len(all) > 0 {
		attachment["attachments"] = all
	}
	return attachment
}

// carriedCards are what a message's attachments hold that is its own to carry
// on: the originals it forwards, and beside them an app's cards and someone's
// contact. Not a link's preview, which is the link's page's; nor a section
// shared or a code channel's card, which hold where they were put alone.
func carriedCards(attachments string) (shares, own []map[string]any) {
	var list []map[string]any
	if attachments == "" || json.Unmarshal([]byte(attachments), &list) != nil {
		return nil, nil
	}
	for _, one := range list {
		delete(one, "id")
		switch {
		case one["is_share"] == true:
			shares = append(shares, one)
		case one["is_msg_unfurl"] == true || one["shared_section"] != nil || one["agent_channel_unfurl"] != nil || one["from_url"] != nil:
		default:
			own = append(own, one)
		}
	}
	return shares, own
}

// scheduleShare forwards a message later (post_at, the messenger's own): a
// scheduled message where it goes carrying the original as it is now, sent when
// its time comes as any scheduled message is, listed and changed with them.
func (w *web) scheduleShare(ctx context.Context, me caller, call *slackapi.Call, target store.Channel, text, blocks, attachments string, original store.MessageAt) (slackapi.Result, error) {
	said := saying{text: text, blocks: blocks, attachments: attachments}
	if err := w.mayWait(ctx, me, target, &said); err != nil {
		return nil, err
	}
	postAt, err := postAtArg(call, w.now())
	if err != nil {
		return nil, err
	}
	kept, err := w.keptOfCall(ctx, me, call)
	if err != nil {
		return nil, err
	}
	id, err := scheduledID()
	if err != nil {
		return nil, err
	}
	item := store.Scheduled{ID: id, Conversation: target.PK, User: me.user.PK, PostAt: postAt, Text: said.text, Blocks: said.blocks, Attachments: said.attachments,
		Metadata: kept, Forwards: []store.MessageAt{original}}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.Schedule(item, w.now()) }); err != nil {
		return nil, err
	}
	return w.scheduledAnswer(ctx, me, target, item)
}
