package messenger

import (
	"context"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// A workflow an agent set off after it read what came from outside goes where
// the agent's person was asked about, and nowhere else outside: a step that
// would write where others from outside read, or hand what it has to an app,
// stops the run there, saying why. It has the server read no address either:
// a link it writes stays a link (bring_in_addresses.go). Once a person presses
// its button or fills in its form, it goes on as theirs.

// agentBehind is the agent a run is for, by the places its person said yes to.
type agentBehind struct {
	Asked []string `json:"asked,omitempty"`
}

// outsideNotAsked is why a step of such a run went no further.
const outsideNotAsked = "outside_not_asked"

// behind is who a run a caller starts, or goes on with, is held for: nil for
// anyone who writes where people from outside read with nobody asked.
func (w *web) behind(ctx context.Context, me caller, one started) *agentBehind {
	if me.behind != nil {
		return me.behind
	}
	if may, err := w.writesOutside(ctx, me); err == nil && may {
		return nil
	}
	held := &agentBehind{}
	asked := &question{web: w, ctx: ctx, me: me, call: &slackapi.Call{}}
	places, err := asked.workflowGoes(one)
	if err != nil || w.checks.AskedOutside == nil {
		return held
	}
	for _, place := range places {
		if yes, err := w.checks.AskedOutside(ctx, me.account, Name, place.ID); err == nil && yes {
			held.Asked = append(held.Asked, place.ID)
		}
	}
	return held
}

// behindLater is that of a message a call has said later, with nobody left to
// ask by then.
func (w *web) behindLater(ctx context.Context, me caller, call *slackapi.Call) (*agentBehind, error) {
	if may, err := w.writesOutside(ctx, me); err != nil || may {
		return nil, err
	}
	asked := &question{web: w, ctx: ctx, me: me, call: call}
	those, err := asked.workflowsStarted()
	if err != nil {
		return nil, err
	}
	held := &agentBehind{}
	for _, one := range those {
		held.Asked = append(held.Asked, w.behind(ctx, me, one).asked()...)
	}
	return held, nil
}

func (held *agentBehind) asked() []string {
	if held == nil {
		return nil
	}
	return held.Asked
}

// begun are the values something that happened brings, as its run names them.
func (what happening) begun() workflowdoc.Vars {
	vars := workflowdoc.Vars{"trigger.user": {Type: workflowdoc.User, Is: what.person}}
	for name, value := range what.vars {
		vars["trigger."+name] = value
	}
	return vars
}

// quiet says a run has the server read no address: an app installed on the
// server set it going, or an agent whose person wasn't asked about any.
func (state *runState) quiet() bool { return state.ByApp || state.Agent != nil }

// reaches refuses a step that would write for these people, or in these
// conversations or files, where people from outside read and an agent's
// person wasn't asked about it.
func (turn *turn) reaches(ctx context.Context, ids ...string) error {
	if turn.state.Agent == nil {
		return nil
	}
	for _, id := range ids {
		if slices.Contains(turn.state.Agent.Asked, id) {
			continue
		}
		if outside, err := turn.web.readOutside(ctx, turn.me, id); err != nil {
			return err
		} else if outside {
			return slackapi.Refuse(outsideNotAsked)
		}
	}
	return nil
}

// reachesFor is reaches of a person, then of the conversation they are let
// in: a yes to them is one to what is said there.
func (turn *turn) reachesFor(ctx context.Context, conversation string, people ...string) error {
	if err := turn.reaches(ctx, people...); err != nil || turn.state.Agent == nil || conversation == "" {
		return err
	}
	outside := func(id string) bool { return slices.Contains(turn.state.Agent.Asked, id) }
	if slices.ContainsFunc(people, outside) && !outside(conversation) {
		turn.state.Agent.Asked = append(turn.state.Agent.Asked, conversation)
	}
	return nil
}

// callReaches is reaches of all a method's call writes in, and lets in.
func (turn *turn) callReaches(ctx context.Context, method string, args map[string]any) error {
	if turn.state.Agent == nil || wordless[method] || !slackapi.MethodChanges(method) {
		return nil
	}
	asked := &question{web: turn.web, ctx: ctx, me: turn.me, call: &slackapi.Call{Method: method, Args: args}}
	written := conversationsNamed(asked.call)
	if !strings.HasSuffix(method, ".access.set") {
		written = append(written, asked.filesWritten()...)
	}
	if err := turn.reaches(ctx, written...); err != nil {
		return err
	}
	if strings.HasPrefix(method, "usergroups.") {
		return nil // In a group, no one is told anything.
	}
	people := []string{}
	for _, name := range []string{"user", "users", "user_ids"} {
		people = append(people, workflowdoc.Value{Is: arg(asked.call, name)}.IDs()...)
	}
	return turn.reachesFor(ctx, arg(asked.call, "channel"), people...)
}

// readOutside says whether people from outside read a conversation or a file,
// or are the person an ID names; false for an ID of anything else, or of
// nothing.
func (w *web) readOutside(ctx context.Context, me caller, id string) (bool, error) {
	if !store.RemoteIDOK(id) {
		return false, nil
	}
	outside, err := false, error(nil)
	switch id[0] {
	case 'C', 'D', 'G':
		var conversation int64
		if conversation, err = me.data.ConversationPK(ctx, id); err == nil {
			outside, err = me.data.ReadOutside(ctx, conversation)
		}
	case 'F':
		var file store.File
		if keeperOf(ctx, me.data, id) != "" {
			return true, nil
		}
		if file, err = me.data.FileByID(ctx, id); err == nil {
			outside, err = me.data.FileReadOutside(ctx, file.PK)
		}
		if err == nil && !outside {
			_, outside, err = w.fileGiven(ctx, me, file)
		}
	case 'U', 'W':
		_, outside, err = w.readFromOutside(ctx, me, id)
	}
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	return outside, err
}

// appSends says whether what an app put on here is handed leaves the server:
// its maker's server is told, or its code runs here and asks addresses of its
// own; with its name.
func (w *web) appSends(ctx context.Context, me caller, app string) (string, bool) {
	installed, err := w.apps.installed(ctx)
	if err != nil {
		return app, true
	}
	for _, one := range installed {
		if one.app.ID == app && one.installation.Org == me.workspace.Org {
			return cmpOr(one.app.Name, app), !one.manifest.Hosted() || len(one.manifest.Outgoing) > 0
		}
	}
	return app, false // Its step is refused: no such app is here.
}

// sheetOutside says whether people outside the organization can open a
// spreadsheet of the drive's, and its name as the caller may read it.
func (w *web) sheetOutside(ctx context.Context, me caller, file string) (string, bool, error) {
	sheets := w.service.sheetsHere()
	if sheets == nil || sheets.Outside == nil || file == "" {
		return "", false, nil
	}
	name, outside, err := sheets.Outside(ctx, me.account.UserID, file)
	if refusal := SheetRefusal(""); errors.As(err, &refusal) {
		return "", false, nil // The step is refused in its own words.
	}
	return name, outside, err
}
