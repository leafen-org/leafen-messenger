package messenger

import (
	"cmp"
	"context"
	"encoding/json"
	"regexp"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/appdoc"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// The agents the top bar has a button for: those the workspace's
// administrators pinned for everyone and, while it adds them by itself, the
// first agents installed in it. Where they let members, each chooses more, or
// puts away what was added (the preference agents_pinned); the screens draw
// the three together.

const (
	// agentsAdded is how many the top bar has by itself.
	agentsAdded = 5
	// mostAgentsPinned is how many administrators pin for everyone.
	mostAgentsPinned = 10
)

var appIDRule = regexp.MustCompile(`^A[A-Z0-9]{2,30}$`)

// settleAgents refuses pins that are no apps, or too many, and drops one pinned
// twice.
func (set *settings) settleAgents(was settings) error {
	if set.AgentsPinned == nil {
		set.AgentsPinned = []string{}
	}
	if slices.Equal(set.AgentsPinned, was.AgentsPinned) {
		return nil
	}
	pinned := []string{}
	for _, app := range set.AgentsPinned {
		if !appIDRule.MatchString(app) {
			return slackapi.Refuse("invalid_arguments")
		}
		if !slices.Contains(pinned, app) {
			pinned = append(pinned, app)
		}
	}
	if len(pinned) > mostAgentsPinned && len(pinned) > len(was.AgentsPinned) {
		return slackapi.Refuse("invalid_arguments")
	}
	set.AgentsPinned = pinned
	return nil
}

// topAgentsDiffer says whether which agents the top bar has changed.
func topAgentsDiffer(was, set settings) bool {
	return set.AgentsAuto != was.AgentsAuto || set.AgentsOwn != was.AgentsOwn || !slices.Equal(set.AgentsPinned, was.AgentsPinned)
}

// mayPin refuses an app newly pinned that is no agent installed here.
func mayPin(ctx context.Context, me caller, was, set settings) error {
	for _, app := range set.AgentsPinned {
		if slices.Contains(was.AgentsPinned, app) {
			continue
		}
		if _, err := pinnable(ctx, me, app); err != nil {
			return err
		}
	}
	return nil
}

// pinnable is an agent installed in the workspace, by its app's ID.
func pinnable(ctx context.Context, me caller, id string) (store.App, error) {
	installation, err := me.data.InstallationIn(ctx, id, me.workspace)
	if err != nil {
		return store.App{}, found(err, "app_not_installed")
	}
	app, err := me.data.AppByID(ctx, id)
	if err != nil {
		return store.App{}, found(err, "app_not_installed")
	}
	manifest := appdoc.Manifest{}
	if err := json.Unmarshal([]byte(app.Manifest), &manifest); err != nil {
		return store.App{}, err
	}
	if installation.BotUser == 0 || manifest.Features.Agent == nil && manifest.Features.Assistant == nil {
		return store.App{}, slackapi.Refuse("app_not_assistant")
	}
	return app, nil
}

// topAgents are the workspace's agents and which of them its top bar has, of its
// apps: one pinned that is no agent any more, or was taken out, is not there,
// and is again once it is back. One the caller may not use is not theirs.
func (w *web) topAgents(ctx context.Context, me caller, apps []appObjectWire, installations []store.Installation) (topAgentsWire, error) {
	top := topAgentsWire{Agents: []string{}, Pinned: []string{}, Added: []string{}}
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return top, err
	}
	top.Own = set.AgentsOwn
	// The installations are in the order they were made.
	since := map[string]int{}
	for at, one := range installations {
		if _, has := since[one.App]; !has && one.Covers(me.workspace.ID) {
			since[one.App] = at
		}
	}
	for _, app := range apps {
		if app.IsInstalled && app.BotUser != "" && (app.Agent != nil || app.Assistant) {
			top.Agents = append(top.Agents, app.ID)
		}
	}
	slices.SortFunc(top.Agents, func(a, b string) int { return cmp.Compare(since[a], since[b]) })
	top.Pinned = append(top.Pinned, set.AgentsPinned...)
	if set.AgentsAuto {
		top.Added = append(top.Added, top.Agents[:min(agentsAdded, len(top.Agents))]...)
	}
	return top.only(func(app string) bool { return w.mayUse(ctx, me, app) && w.adminLetsUse(ctx, me, app) }), nil
}

// only is what is left of them with those alone of its agents that are let.
func (top topAgentsWire) only(let func(app string) bool) topAgentsWire {
	agents := []string{}
	for _, app := range top.Agents {
		if let(app) {
			agents = append(agents, app)
		}
	}
	gone := func(app string) bool { return !slices.Contains(agents, app) }
	top.Agents, top.Pinned, top.Added = agents, slices.DeleteFunc(top.Pinned, gone), slices.DeleteFunc(top.Added, gone)
	return top
}

// among is what is left of them among some apps.
func (top topAgentsWire) among(apps []appObjectWire) topAgentsWire {
	return top.only(func(id string) bool {
		return slices.ContainsFunc(apps, func(app appObjectWire) bool { return app.ID == id })
	})
}
