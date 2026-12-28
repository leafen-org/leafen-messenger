package appdoc

import "fmt"

// Unheard is something of an app that it can't be told of: it has no address
// to be told at, and no connection of the app's own takes its place.
type Unheard struct {
	// What names it: a command by its word, the rest by their place.
	What string
	Why  string
}

// Unheard is what of an app has nowhere to be told at, by its place in the
// manifest: a command, what it hears, what is pressed and the functions it
// runs itself. A manifest that has any is refused; an app whose Socket Mode is
// switched off before its addresses are given is told none of it until they
// are.
func (manifest Manifest) Unheard() map[string]Unheard {
	found := map[string]Unheard{}
	if manifest.Settings.Socket {
		return found
	}
	for at, command := range manifest.Features.Commands {
		if command.URL == "" {
			found[fmt.Sprintf("/features/slash_commands/%d/url", at)] = Unheard{What: command.Command, Why: "Must be there unless Socket Mode is on"}
		}
	}
	add := func(place, name string) {
		found[place] = Unheard{What: place, Why: name + " either Request URL or Socket Mode Enabled"}
	}
	events, presses := manifest.Settings.Events, manifest.Settings.Interactivity
	if len(events.Bot)+len(events.User) > 0 && events.URL == "" {
		add("/settings/event_subscriptions", "Event Subscription requires")
	}
	if presses.Enabled && presses.URL == "" {
		add("/settings/interactivity", "Interactivity requires")
	}
	if len(manifest.Functions) > 0 && events.URL == "" && !manifest.Hosted() {
		add("/functions", "Functions require")
	}
	return found
}

// StillUnheard says whether a problem is that something of an app has nowhere
// to be told at that had none before either, as the app was.
func (manifest Manifest) StillUnheard(problem Problem, was Manifest) bool {
	now, unheard := manifest.Unheard()[problem.Pointer]
	if !unheard || problem.Message != now.Why {
		return false
	}
	for _, one := range was.Unheard() {
		if one.What == now.What {
			return true
		}
	}
	return false
}
