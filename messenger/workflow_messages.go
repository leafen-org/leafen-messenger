package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/fillbound"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/richtext"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// send posts a message step's message: in a channel, to people one by one,
// or in a thread. With buttons the run waits for one to be pressed.
func (turn *turn) send(ctx context.Context, step workflowdoc.Step) (*wait, error) {
	blocks, text, err := turn.words(ctx, step)
	if err != nil {
		return nil, err
	}
	buttons := []workflowdoc.Button{}
	step.Input("buttons", &buttons)
	if len(buttons) > 0 {
		elements := []any{}
		for _, button := range buttons {
			// Each its own action, as blocks are read anywhere: a copy of the
			// channel on another server keeps them so.
			element := map[string]any{"type": "button", "text": map[string]any{"type": "plain_text", "text": button.Label},
				"action_id": "workflow_" + button.ID, "value": turn.run.ID + "|" + step.ID + "|" + button.ID}
			if button.Style != "" {
				element["style"] = button.Style
			}
			if off, err := button.Off(turn.state.Vars); err == nil && !off.IsZero() && button.URL == "" {
				element["until"] = off.Unix()
			}
			if button.URL != "" {
				element["url"] = turn.state.Vars.Fill(button.URL)
			}
			elements = append(elements, element)
		}
		blocks = append(blocks, map[string]any{"type": "actions", "elements": elements})
	}
	raw, err := json.Marshal(blocks)
	if err != nil {
		return nil, err
	}
	type place struct {
		channel store.Channel
		thread  int64
	}
	places := []place{}
	switch step.Type {
	case "send_channel":
		channel, err := turn.channelOf(ctx, turn.id(step, "channel"))
		if err != nil {
			return nil, err
		}
		places = append(places, place{channel: channel})
	case "reply":
		channel, message, err := turn.message(ctx, step, "to")
		if err != nil {
			return nil, err
		}
		thread := message.TS
		if message.ThreadTS != 0 {
			thread = message.ThreadTS
		}
		places = append(places, place{channel, thread})
	default:
		for _, id := range turn.people(step, "users") {
			channel, err := turn.direct(ctx, id)
			if err != nil {
				return nil, err
			}
			places = append(places, place{channel: channel})
		}
	}
	if len(places) == 0 {
		return nil, slackapi.Refuse("no_recipient")
	}
	// The files someone put in a form go with the message that names them.
	files := []store.File{}
	for _, name := range workflowdoc.Named(step.Inputs["message"]) {
		value := turn.state.Vars[name]
		if value.Type != workflowdoc.Files && value.Type != workflowdoc.File {
			continue
		}
		for _, id := range value.IDs() {
			// As whoever published the workflow may read it: an app's step
			// may name any file.
			file, err := fileFor(ctx, turn.me, turn.me.user.PK, id)
			if err != nil {
				return nil, err
			}
			files = append(files, file)
		}
	}
	sent, stands := []any{}, []stand{}
	for _, place := range places {
		ts, err := turn.post(ctx, place.channel, place.thread, text, string(raw), files...)
		if err != nil {
			return nil, err
		}
		sent, stands = append(sent, turn.messageValue(place.channel, ts, place.thread, text)), append(stands, stand{place.channel.PK, ts})
	}
	turn.give(step, "message", workflowdoc.Message, sent[0])
	return turn.waitsPress(step, stands), nil
}

// stand is where a message whose buttons a run waits at is.
type stand struct {
	Channel int64 `json:"channel"`
	TS      int64 `json:"ts"`
}

// waitsPress is a step's wait for a press of its message's buttons, nil where it
// has none: until the last of them is off, or none of its messages is left
// (store's Delete).
func (turn *turn) waitsPress(step workflowdoc.Step, stands []stand) *wait {
	if len(step.Buttons()) == 0 {
		return nil
	}
	turn.state.Stands, turn.state.Gone, turn.state.Spent = stands, nil, false
	return &wait{due: offAt(step, turn.state.Vars, nil)}
}

// post puts a message of the workflow's bot in a conversation, as any
// message goes, where it may (workflowMayPost).
func (turn *turn) post(ctx context.Context, channel store.Channel, thread int64, text, blocks string, files ...store.File) (int64, error) {
	if err := turn.reaches(ctx, channel.ID); err != nil {
		return 0, err
	}
	marked, follows := turn.followsLinks(blocks)
	// The server that keeps the channel may be from before it knew a link's mark
	// in words that write its & apart: it follows none where one is marked.
	said := saying{author: turn.bot, bot: turn.workflow.ID, subtype: "bot_message", thread: thread, text: text, blocks: marked, files: files, plain: !follows || marked != blocks}
	if len(files) > 0 {
		said.marks = store.MarkFile
	}
	posted, _, err := turn.web.say(ctx, turn.me, channel, said, func(writer *store.Writer, ts int64) error {
		for _, file := range files {
			if err := placeFile(writer, turn.me, file, channel.PK, ts, file.User, turn.web.now()); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	ts := posted.TS
	for _, file := range files {
		turn.web.tellFileShared(ctx, turn.me, channel, file.ID, turn.bot.ID)
	}
	if follows {
		words := posted.Text
		if turn.workflow.Brought != "" {
			words = "" // its links are marked in its blocks, and stand there all
		}
		turn.web.unfurlLater(ctx, turn.me, channel, ts, words, posted.Blocks, false)
	}
	return ts, nil
}

// direct is the conversation between the workflow's bot and someone, made
// the first time it writes to them: someone whoever published it may write to
// themselves.
func (turn *turn) direct(ctx context.Context, id string) (store.Channel, error) {
	person, err := turn.me.data.PersonByID(ctx, turn.me.workspace, id)
	if err != nil || person.Role == "" || person.Deactivated {
		return store.Channel{}, errors.Join(found(err, "user_not_found"), slackapi.Refuse("user_not_found"))
	}
	if err := turn.web.writesTo(ctx, turn.me, person); err != nil {
		return store.Channel{}, err
	}
	channel, err := turn.web.directBetween(ctx, caller{data: turn.me.data, user: turn.bot, workspace: turn.me.workspace}, person.PK)
	if err != nil {
		return channel, err
	}
	return channel, turn.reachesFor(ctx, channel.ID, id)
}

// whisper shows a message to some people alone, in a channel they are in: kept
// nowhere. Shown to who the run is with alone, it says nothing in the channel and
// goes wherever they are; to others, only where the workflow may post.
func (turn *turn) whisper(ctx context.Context, step workflowdoc.Step) error {
	blocks, text, err := turn.words(ctx, step)
	if err != nil {
		return err
	}
	channel, err := turn.channelOf(ctx, turn.id(step, "channel"))
	if err == nil {
		err = turn.reaches(ctx, append(turn.people(step, "users"), channel.ID)...)
	}
	if err == nil && !turn.state.Definition.ToItsOwn(step) {
		err = turn.web.mayPost(ctx, turn.me, channel, false, false)
	}
	if err != nil {
		return err
	}
	people, err := turn.me.data.PeopleByPK(ctx, turn.me.workspace, []int64{turn.bot.PK})
	if err != nil {
		return err
	}
	to := []string{}
	members, err := turn.me.data.MemberIDs(ctx, channel.PK)
	if err != nil {
		return err
	}
	for _, id := range turn.people(step, "users") {
		if !slices.Contains(members, id) {
			return slackapi.Refuse("user_not_in_channel")
		}
		person, err := turn.me.data.PersonByID(ctx, turn.me.workspace, id)
		if err != nil {
			return found(err, "user_not_found")
		}
		to = append(to, person.AccountID)
	}
	at := store.TS(turn.web.now().UnixMicro())
	turn.web.live.Send(to, realtime.Event{"type": "message", "subtype": "bot_message", "is_ephemeral": true, "channel": channel.ID, "channel_type": channelType(channel.Kind),
		"ts": at, "event_ts": at, "user": turn.bot.ID, "text": text, "blocks": blocks, "bot_profile": botProfile(turn.workflow.ID, people[turn.bot.PK], turn.me.workspace.ID)})
	return nil
}

// say posts words, the parts of a line, and what follows them on another.
func (turn *turn) say(ctx context.Context, channel store.Channel, words, after []any) error {
	if len(words) > 0 {
		after = slices.Concat(words, []any{map[string]any{"type": "text", "text": "\n"}}, after)
	}
	blocks := string(rich(after))
	_, err := turn.post(ctx, channel, 0, slackWords(blocks), blocks)
	return err
}

// sayLines posts a title and a list under it.
func (turn *turn) sayLines(ctx context.Context, channel store.Channel, title string, lines []any) error {
	blocks, err := json.Marshal([]any{map[string]any{"type": "rich_text", "elements": []any{
		map[string]any{"type": "rich_text_section", "elements": []any{map[string]any{"type": "text", "text": title, "style": map[string]any{"bold": true}}}},
		map[string]any{"type": "rich_text_list", "style": "bullet", "elements": lines},
	}}})
	if err != nil {
		return err
	}
	_, err = turn.post(ctx, channel, 0, slackWords(string(blocks)), string(blocks))
	return err
}

// words are a message step's blocks with the run's values in them, each in
// the shape its variable asks for, and their plain words.
func (turn *turn) words(ctx context.Context, step workflowdoc.Step) (blocks []any, text string, err error) {
	raw, err := turn.said(ctx).FillBlocks(step.Inputs["message"], turn.shape(ctx))
	if errors.Is(err, fillbound.ErrTooLong) {
		return nil, "", slackapi.Refuse("values_too_long")
	} else if err != nil {
		return nil, "", slackapi.Refuse("invalid_blocks")
	}
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return nil, "", err
	}
	text = slackWords(string(raw))
	if !richtext.LinksAllowed(blocks) {
		return nil, "", slackapi.Refuse("invalid_blocks")
	}
	if text == "" {
		return nil, "", slackapi.Refuse("no_text")
	}
	if len([]rune(text)) > maxText {
		return nil, "", slackapi.Refuse("msg_too_long")
	}
	return blocks, text, nil
}

// shape is how the values a message names are written: people's names and
// addresses as the workflow's publisher sees them, times in their language and
// zone.
func (turn *turn) shape(ctx context.Context) workflowdoc.Shape {
	zone, err := turn.web.zoneOfCaller(ctx, turn.me)
	if err != nil {
		zone = time.UTC
	}
	return workflowdoc.Shape{Language: turn.web.callerLanguage(ctx, turn.me), Zone: zone, Person: func(id string) (workflowdoc.Person, bool) {
		person, err := turn.me.data.PersonByID(ctx, turn.me.workspace, id)
		if err != nil {
			return workflowdoc.Person{}, false
		}
		return workflowdoc.Person{Display: person.DisplayName, Real: person.RealName, Email: person.Profile.Email}, true
	}}
}

// slackWords are a message's plain words in mrkdwn, as a box writes them: what
// its text and its links say escaped (&amp; &lt; &gt;), so words that look like
// a mention — a person's ID written out in its own shape, a list's item or a
// canvas someone named "<!here>" — never call anyone.
func slackWords(said string) string {
	var blocks any
	if json.Unmarshal([]byte(said), &blocks) != nil {
		return ""
	}
	var escaped func(node any) any
	escaped = func(node any) any {
		switch is := node.(type) {
		case []any:
			list := make([]any, len(is))
			for at, one := range is {
				list[at] = escaped(one)
			}
			return list
		case map[string]any:
			copied := map[string]any{}
			for key, one := range is {
				copied[key] = escaped(one)
			}
			if text, ok := is["text"].(string); ok && (is["type"] == "text" || is["type"] == "link") {
				copied["text"] = slackEscape.Replace(text)
			}
			return copied
		}
		return node
	}
	raw, err := json.Marshal(escaped(blocks))
	if err != nil {
		return ""
	}
	return richtext.Words(string(raw))
}

var slackEscape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
