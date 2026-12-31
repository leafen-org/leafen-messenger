package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/leafen-messenger/messenger/appdoc"
	"leafen.org/leafen/leafen-messenger/messenger/richtext"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// codeChannelAsked is what a code channel is made of: its agent (the app and
// its bot), the session it is for, its name or the message it was asked in
// (whose privacy it takes unless it is given), and who asked for it — the
// message's writer when none is said.
type codeChannelAsked struct {
	app, session, name, from, at string
	bot, asker                   int64
	private, privateGiven        bool
	// The workspace it is made in, where the caller chose one ("" for theirs).
	place string
	// with are those in it from the first, beside whoever makes it.
	with []store.Person
}

// codeChannelMade is a code channel being made, in two halves (said_set.go): with its
// title, the message it was asked in and its conversation (none for one made by
// name), and who asked. The channel is there once told.
type codeChannelMade struct {
	codeChannelAsked
	me              caller
	one             making
	bringing        joining
	channel, origin store.Channel
	message         store.Stored
	title           string
}

// errNotBrought says one of those a code channel begins with may not be in it.
var errNotBrought = errors.New("messenger: someone a code channel is made with can't be in it")

// codeChannelOf is the code channel a call asks to make as the caller — the agent
// itself, or a person from a message's menu.
func (w *web) codeChannelOf(ctx context.Context, call *slackapi.Call, me caller, asked codeChannelAsked) (*codeChannelMade, error) {
	made := &codeChannelMade{codeChannelAsked: asked, title: asked.name}
	var err error
	// Its name is its session's title: the one given, else what it was
	// asked (agent_channel_name.go).
	if (made.from == "") != (made.at == "") {
		return nil, slackapi.Refuse("invalid_origin_link")
	}
	if made.from != "" {
		if made.origin, err = me.data.ConversationByID(ctx, me.user.PK, me.workspace, made.from); err != nil || !readable(me, made.origin) {
			return nil, slackapi.Refuse("invalid_origin_link")
		}
		ts, ok := store.ParseTS(made.at)
		if !ok {
			return nil, slackapi.Refuse("invalid_origin_link")
		}
		if made.message, err = me.data.Message(ctx, made.origin.PK, ts); err != nil {
			return nil, slackapi.Refuse("invalid_origin_link")
		}
		if made.title == "" {
			made.title = askedTitle(made.message)
		}
		if !made.privateGiven {
			made.private = made.origin.Kind != "public"
		}
		if made.asker == 0 {
			made.asker = made.message.User
		}
	}
	if made.title == "" {
		return nil, slackapi.Refuse("name_or_origin_required")
	}
	if utf8.RuneCountInString(made.title) > codeTitleMost {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if made.me, made.one, err = w.madeAs(ctx, with(call, map[string]any{"name": codeChannelName(made.title), "is_private": made.private, "team_id": made.place}), true, true); err != nil {
		return nil, unmade(err)
	}
	return made, nil
}

// keepCodeChannel makes it, with its session open at once — it is never a code
// channel without — and those it begins with in it: errNotBrought where one of them
// may not be.
func (w *web) keepCodeChannel(writer *store.Writer, made *codeChannelMade) error {
	if err := w.keepMade(writer, made.me, &made.one); err != nil {
		return err
	}
	channel := made.one.made.PK
	if err := writer.AddAgentChannel(store.AgentChannel{Conversation: channel, App: made.app, Bot: made.bot, SessionID: made.session, Origin: made.origin.PK, OriginTS: made.message.TS}); err != nil {
		return err
	}
	if _, err := writer.OpenAgentSession(channel, 0, made.title, made.asker, w.now().Unix()); err != nil {
		return err
	}
	if err := writer.SetAgentState(channel, 0, store.AgentState{App: made.app, Bot: made.bot, Status: "active", Looks: "{}"}); err != nil {
		return err
	}
	made.bringing = joining{people: made.with, channel: store.Channel{PK: channel}}
	if err := w.keepJoined(writer, made.me, &made.bringing); isRefusal(err) {
		return errors.Join(errNotBrought, err)
	} else if err != nil {
		return err
	}
	return nil
}

// tellCodeChannel tells of it once it is kept, and marks the message it was made from:
// that is told to its conversation's people as each reads the channel then, so whoever
// asked is in it before.
func (w *web) tellCodeChannel(ctx context.Context, made *codeChannelMade) (err error) {
	if made.channel, err = w.tellMade(ctx, made.me, made.one); err == nil && len(made.bringing.joined) > 0 {
		made.channel, err = w.tellJoined(ctx, made.me, made.bringing)
	}
	if err != nil || made.origin.PK == 0 {
		return err
	}
	people, err := made.me.data.PeopleByPK(ctx, made.me.workspace, []int64{made.bot, made.asker})
	if bot, ok := people[made.bot]; err == nil && ok {
		err = w.markOrigin(ctx, made.me, made.origin, made.message, made.channel, bot, people[made.asker], made.title, made.private)
	}
	return err
}

// makeCodeChannel makes one nothing is said in yet.
func (w *web) makeCodeChannel(ctx context.Context, made *codeChannelMade) error {
	if err := made.me.data.Write(ctx, func(writer *store.Writer) error { return w.keepCodeChannel(writer, made) }); err != nil {
		return unmade(err)
	}
	return w.tellCodeChannel(ctx, made)
}

// beginCodeChannel makes one with the first message in it, both or neither: what may
// not be said makes no channel. also is what else is kept with the message.
func (w *web) beginCodeChannel(ctx context.Context, made *codeChannelMade, said saying, also func(*store.Writer, int64) error) (store.Stored, error) {
	there := made.me
	there.workspace = made.one.place
	var untold error
	said.begins = func(writer *store.Writer) (store.Channel, error) {
		if err := w.keepCodeChannel(writer, made); err != nil {
			return store.Channel{}, unmade(err)
		}
		return store.Channel{PK: made.one.made.PK, ID: made.one.made.ID, Kind: made.one.kind, Name: made.one.name, Org: there.workspace.Org, Workspaces: []string{there.workspace.ID}, IsMember: true}, nil
	}
	said.written = func() { untold = w.tellCodeChannel(ctx, made) }
	yet := store.Channel{Kind: made.one.kind, Name: made.one.name, Org: there.workspace.Org, Workspaces: []string{there.workspace.ID}, IsMember: true}
	posted, _, err := w.say(ctx, there, yet, said, also)
	return posted, errors.Join(err, untold)
}

// unmade is why a code channel wasn't made: a refusal as it is, anything else
// said to be so.
func unmade(err error) error {
	var refusal *slackapi.Error
	if errors.As(err, &refusal) {
		return err
	}
	return errors.Join(err, slackapi.Refuse("channel_creation_failed"))
}

// agentChannelStart is a person's code channel, of an agent they choose that
// works in code channels: made from a message's menu, linked to that message
// and as private as its conversation, or by itself — public or private, in the
// workspace they choose, named as they say. It is named after the message or
// what they ask of the agent, else for its agent. The agent is in it, and its
// first message is the person's own calling on the agent with what they ask of
// it (none where it has neither a message nor an asking) — so the agent hears
// it as it hears a code channel it didn't make (app_mention). The messenger's
// own, for its screens.
func (w *web) agentChannelStart(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	if me.app != "" || me.bot != "" {
		return nil, slackapi.Refuse("not_allowed_token_type")
	}
	one, err := w.used(ctx, me, arg(call, "app_id"))
	if err != nil {
		return nil, err
	}
	if !codeChannelsOn(one.manifest) || !one.bot.Here() {
		return nil, slackapi.Refuse("feature_disabled")
	}
	wanted := codeChannelAsked{app: one.app.ID, bot: one.bot.PK, asker: me.user.PK, from: arg(call, "origin_channel_id"), at: arg(call, "origin_message_ts"),
		place: arg(call, "team_id"), with: []store.Person{one.bot}}
	// One made from a message goes by its words: its name stands on that
	// message, before everyone there.
	if wanted.from == "" {
		wanted.name = strings.TrimSpace(arg(call, "name"))
	}
	asking := strings.TrimSpace(arg(call, "text")) != "" || arg(call, "files") != ""
	if _, given := call.Args["is_private"]; given && wanted.from == "" {
		wanted.private, wanted.privateGiven = flag(call, "is_private"), true
	}
	if wanted.name == "" && wanted.from == "" {
		if wanted.name = askedTitle(store.Stored{Text: arg(call, "text"), Blocks: arg(call, "blocks")}); wanted.name == "" {
			wanted.name = fmt.Sprintf(originWords[w.writtenFor(ctx, me.account.UserID)].fresh, cmpOr(one.bot.DisplayName, one.bot.RealName))
		}
	}
	made, err := w.codeChannelOf(ctx, call, me, wanted)
	if err != nil {
		return nil, err
	}
	if wanted.from == "" && !asking {
		err = w.makeCodeChannel(ctx, made)
	} else {
		err = w.askFirst(ctx, call, made, one.bot.ID)
	}
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(codeChannelMadeAnswer{ChannelID: made.channel.ID}), nil
}

// askFirst makes a person's code channel with what they ask of its agent said in it,
// and the files put in that.
func (w *web) askFirst(ctx context.Context, call *slackapi.Call, made *codeChannelMade, agent string) error {
	text, blocks := w.firstSaid(ctx, made.me, made.from, made.message, agent, arg(call, "text"), arg(call, "blocks"))
	asks := with(call, map[string]any{"text": text, "blocks": blocks})
	said := saying{}
	var err error
	if said.text, said.blocks, _, err = saidArg(asks); err != nil {
		return err
	}
	if said.metadata, err = saidByApp(ctx, made.me, asks); err != nil {
		return err
	}
	wanted, err := uploadsWanted(call)
	if err != nil {
		return err
	}
	picked, err := w.pickedFiles(ctx, made.me, wanted)
	if err != nil {
		return err
	}
	if len(wanted) > 0 {
		said.marks = store.MarkFile
	}
	var files []store.File
	posted, err := w.beginCodeChannel(ctx, made, said, func(writer *store.Writer, ts int64) (err error) {
		channel, now := made.one.made.PK, w.now()
		if files, err = completeUploads(ctx, writer, made.me, wanted, picked, now); err != nil {
			return err
		}
		if err := putFiles(writer, made.me, files, channel, ts, now); err != nil {
			return err
		}
		return writer.ReadOwn(channel, made.me.user.PK, 0, ts)
	})
	if err != nil {
		return err
	}
	w.tellAlong(ctx, made.me, made.channel, along{files: files, picked: picked})
	w.followSaid(ctx, made.me, made.channel, posted, keepsLinks(asks))
	return nil
}

// codeChannelsOn is whether an app works in code channels: an agent a person
// may make one of.
func codeChannelsOn(manifest appdoc.Manifest) bool {
	return manifest.Features.CodeChannels != nil && manifest.Features.CodeChannels.Enabled
}

// firstSaid is what a person begins a code channel with, as text and blocks:
// the message it was made from, if any — its link and conversation, its words
// quoted —, the agent called on, and under it what they ask of it.
func (w *web) firstSaid(ctx context.Context, me caller, origin string, asked store.Stored, agent, text, blocks string) (string, string) {
	said := "<@" + agent + ">"
	if strings.TrimSpace(text) != "" {
		said += " " + text
	}
	whole := []any{}
	if origin != "" {
		head := w.originHead(ctx, me.account.UserID, origin, asked.TS)
		said += "\n\n" + head + "\n"
		said += quotedText(asked.Text, maxText-utf8.RuneCountInString(said))
		whole = append(whole, map[string]any{"type": "context", "block_id": "agent_channel_origin_context",
			"elements": []any{map[string]any{"type": "mrkdwn", "text": head, "verbatim": false}}})
		if quote := quotedBlock(asked); len(quote) > 0 {
			whole = append(whole, map[string]any{"type": "rich_text", "block_id": "agent_channel_origin_quote", "elements": quote})
		}
	}
	whole = append(whole, map[string]any{"type": "rich_text", "block_id": "agent_channel_agent_mention", "elements": []any{
		map[string]any{"type": "rich_text_section", "elements": []any{map[string]any{"type": "user", "user_id": agent}, map[string]any{"type": "text", "text": " "}}}}})
	var given []any
	if json.Unmarshal([]byte(blocks), &given) != nil || len(given) == 0 {
		given = nil
		if strings.TrimSpace(text) != "" {
			given = []any{map[string]any{"type": "rich_text", "elements": richtext.FromText(text)}}
		}
	}
	written, _ := json.Marshal(append(whole, given...))
	return said, string(written)
}

// quotedBlock is a message's rich text as a quote: its lines quoted, a list or
// a block of code of its as it is.
func quotedBlock(asked store.Stored) []any {
	var blocks []map[string]any
	if json.Unmarshal([]byte(asked.Blocks), &blocks) != nil || len(blocks) == 0 {
		blocks = nil
		_ = json.Unmarshal([]byte(richtext.FromTextBlocks(asked.Text)), &blocks)
	}
	quoted := []any{}
	for _, block := range blocks {
		if block["type"] != "rich_text" {
			continue
		}
		elements, _ := block["elements"].([]any)
		for _, element := range elements {
			if one, ok := element.(map[string]any); ok && one["type"] == "rich_text_section" {
				element = map[string]any{"type": "rich_text_quote", "elements": one["elements"]}
			}
			quoted = append(quoted, element)
		}
	}
	return quoted
}
