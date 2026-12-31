package messenger

import (
	"context"
	"encoding/json"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
)

// scheduledBy is what a scheduled message keeps of the call that wrote it, for
// as it goes, long after the call: which app wrote it for its person, said of
// it then as of one posted at once (saidByApp), and that its links stay links
// (keepsLinks) — an app that may send nothing out would have the server read
// an address of its own by saying it later.
type scheduledBy struct {
	Via    string `json:"via,omitempty"`
	ViaApp string `json:"via_app,omitempty"`
	Plain  bool   `json:"plain,omitempty"`
	// Agent is the agent that wrote it after it read what came from outside,
	// which the workflows it sets off are held for (workflows_held_outside.go).
	Agent *agentBehind `json:"agent,omitempty"`
}

// keptOfCall is what a message scheduled by a call keeps of it, "" for nothing.
func (w *web) keptOfCall(ctx context.Context, me caller, call *slackapi.Call) (string, error) {
	held, err := w.behindLater(ctx, me, call)
	if err != nil {
		return "", err
	}
	by := scheduledBy{Plain: keepsLinks(call), Agent: held}
	by.Via, by.ViaApp = viaOf(ctx, me, call)
	if by == (scheduledBy{}) {
		return "", nil
	}
	raw, err := json.Marshal(by)
	return string(raw), err
}

// putBy has a scheduled message said as the call that wrote it had it, for the
// agent it answers.
func (said *saying) putBy(kept string) (*agentBehind, error) {
	if kept == "" {
		return nil, nil
	}
	by := scheduledBy{}
	if err := json.Unmarshal([]byte(kept), &by); err != nil {
		return nil, err
	}
	held := by.Agent
	if said.plain, by.Plain, by.Agent = by.Plain, false, nil; by.Via == "" {
		return held, nil
	}
	raw, err := json.Marshal(by)
	said.metadata = string(raw)
	return held, err
}

// viaOf is the app that writes a message for a person whose own it is, by its
// name and, for one of the messenger's, its ID; "" for what they write themself
// and for a bot's.
func viaOf(ctx context.Context, me caller, call *slackapi.Call) (name, id string) {
	if me.app == "" {
		// An app installed on the server writes as the person who let it.
		return call.Person.App.Name, ""
	}
	if me.bot == "" {
		// A person's token of an app (an MCP server's too).
		if app, err := me.data.AppByID(ctx, me.app); err == nil && app.Name != "" {
			return app.Name, app.ID
		}
	}
	return "", ""
}
