package messenger

import (
	"context"
	"encoding/json"
	"strings"
	"sync"

	"leafen.org/leafen/leafen-messenger/messenger/listdoc"
	"leafen.org/leafen/leafen-messenger/messenger/richtext"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// Where a step's words go decides how the people and channels among them are
// written. A message, a canvas's content, a channel's topic and a list's cell
// draw whom they call on (turn.drawn, Vars.Line); a title, a name and a sheet's
// cell are plain words, which would show the codes: there they read by name
// (turn.read). A call on everyone or on a user group among the words a value
// brings — a message's, a cell's, an answer's — is words wherever a step writes it (turn.said).

// called is what a caller knows a person, a channel or a group by, as words
// name them; "" for one they don't see.
func (me caller) called(ctx context.Context, kind, id string) string {
	switch kind {
	case "user":
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if err != nil {
			return ""
		}
		if seen, err := seesPerson(ctx, me, person.PK); err == nil && seen {
			return person.Name()
		}
	case "channel":
		if channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id); err == nil && (channel.IsMember || channel.Kind == "public") {
			return channel.Name
		}
	case "usergroup":
		if group, err := me.data.Usergroup(ctx, me.workspace.Org, id); err == nil {
			return group.Handle
		}
	case "broadcast":
		return id
	}
	return ""
}

// marked is what called says as words of a message say it: @name, #name.
func (me caller) marked(ctx context.Context) func(kind, id string) string {
	return func(kind, id string) string { return listdoc.Called(kind, me.called(ctx, kind, id)) }
}

// openly is marked for words kept where others read them — a title, a name, a
// sheet's cell, an item in a message —: a channel only some see is called what
// the screens call one its reader doesn't see, whoever wrote it seeing it or
// not, and so is a person the caller doesn't see.
func (w *web) openly(ctx context.Context, me caller) func(kind, id string) string {
	named, language := me.marked(ctx), sync.OnceValue(func() string { return w.callerLanguage(ctx, me) })
	return func(kind, id string) string {
		switch kind {
		case "channel":
			if channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id); err != nil || channel.Kind != "public" {
				return unseenChannel[language()]
			}
		case "user":
			if name := named(kind, id); name != "" {
				return name
			}
			return "@" + unseenPerson[language()]
		}
		return named(kind, id)
	}
}

// asWords is what marked or openly says as a title or a sheet's cell has it: a
// person by name alone.
func asWords(said func(kind, id string) string) func(kind, id string) string {
	return func(kind, id string) string {
		if kind == "user" {
			return strings.TrimPrefix(said(kind, id), "@")
		}
		return said(kind, id)
	}
}

// said are the run's values as a step writes them out: the calls on everyone
// and on user groups in the words they hold — of the message that started it,
// of a list's cell, of someone's answer — as those words (@here, @handle), for
// what a workflow says again calls on none of them: whoever wrote it may not
// be one who may call them where it is said.
func (turn *turn) said(ctx context.Context) workflowdoc.Vars {
	return turn.state.Vars.Worded(func(text string) string { return turn.web.callsSaid(ctx, turn.me, text) })
}

// drawn is a step's input as what draws the people and channels in it takes
// it: a canvas's content, which knows no other call, and a channel's topic,
// whose line in the channel would make the others.
func (turn *turn) drawn(ctx context.Context, step workflowdoc.Step, name string) string {
	return turn.web.callsSaid(ctx, turn.me, turn.word(step, name))
}

// read is words with the run's values in their places, to be read as they
// stand where others read them: a person by name, a channel everyone may see
// by #name, the rest as words.
func (turn *turn) read(ctx context.Context, written string) string {
	return strings.TrimSpace(turn.said(ctx).Read(written, asWords(turn.web.openly(ctx, turn.me))))
}

// title is a step's input that names something — a list, a canvas, a group —,
// as read has it.
func (turn *turn) title(ctx context.Context, step workflowdoc.Step, name string) string {
	return turn.read(ctx, step.Word(name))
}

// handle is title for what is called by one word without spaces or marks: a
// channel's name, a group's handle.
func (turn *turn) handle(ctx context.Context, step workflowdoc.Step, name string) string {
	return strings.ToLower(strings.Join(strings.Fields(unmarked.Replace(turn.title(ctx, step, name))), "-"))
}

var unmarked = strings.NewReplacer("#", "", "@", "")

// asks keeps what a form's title reads as when its turn comes: who is asked is
// shown the run as it was kept, with nobody's names at hand.
func (turn *turn) asks(ctx context.Context, step workflowdoc.Step) {
	if written := step.Word("title"); strings.Contains(written, "{{") {
		if turn.state.Titles == nil {
			turn.state.Titles = map[string]string{}
		}
		turn.state.Titles[step.ID] = turn.read(ctx, written)
	}
}

// formTitle is a form's title as the run asks it.
func (state runState) formTitle(step workflowdoc.Step) string {
	if title, ok := state.Titles[step.ID]; ok {
		return title
	}
	return state.Vars.Fill(step.Word("title"))
}

// rich is a line's parts as rich text blocks, none as none.
func rich(line []any) json.RawMessage {
	if len(line) == 0 {
		return json.RawMessage("[]")
	}
	blocks, err := json.Marshal([]any{map[string]any{"type": "rich_text", "elements": []any{map[string]any{"type": "rich_text_section", "elements": line}}}})
	if err != nil {
		return json.RawMessage("[]")
	}
	return blocks
}

// cellRead is a list's cell as words, the people, channels and groups they call
// on as said says them.
func cellRead(column listdoc.Column, cell json.RawMessage, said func(kind, id string) string) string {
	if column.Holds() != "rich_text" {
		return column.Text(cell, listdoc.Names{})
	}
	return richtext.Read(string(cell), said)
}

// itemTitle is what a list's item goes by: its name, read as cellRead does.
func itemTitle(columns []listdoc.Column, cells map[string]json.RawMessage, said func(kind, id string) string) string {
	name := listdoc.Primary(columns)
	return cellRead(name, cells[name.ID], said)
}
