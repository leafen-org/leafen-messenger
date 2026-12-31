package messenger

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// What a workflow that came in from another Leafen writes has the server, and
// whoever reads it, go only where the window that turns it on says it sends
// something (outsideOf). An address its values make — of parts put together
// step by step, or by whoever set it going — is said nowhere before. Nor is one
// written whole, with no value in it: which of many is read is chosen by what a
// run was told, and a repeat that matches it a letter at a time has it read out
// whole by the addresses it picks. Either stays a link nobody follows until it
// is pressed: no page is read for its card, and no picture is drawn from it. It
// holds for a copy of such a workflow, and for one changed here
// (store.Workflow's Brought): what they say now is what counts.

var (
	addressWritten = regexp.MustCompile(`https?://[^\s<>"|]+`)
	// siteWritten is the start of an address with its whole site in it: up to
	// where the site ends, for one a value goes on is another.
	siteWritten = regexp.MustCompile(`^https?://[^\s/?#\\]+[/?#]`)
)

// addressesSaid are the addresses outside a workflow is told to send to: the
// starts of those that a value of its run goes on, up to the value.
type addressesSaid []string

func saidIn(does workflowdoc.Definition) addressesSaid {
	said := addressesSaid{}
	does.Walk(func(step workflowdoc.Step, _ []workflowdoc.Step) {
		for _, input := range step.Inputs {
			for _, address := range addressWritten.FindAllString(asRead(input), -1) {
				if start, _, valued := strings.Cut(unescaped.Replace(address), "{{"); valued && siteWritten.MatchString(start) {
					said = append(said, start)
				}
			}
		}
	})
	return said
}

func (said addressesSaid) has(address string) bool {
	address = unescaped.Replace(address)
	return slices.ContainsFunc(said, func(start string) bool { return strings.HasPrefix(address, start) })
}

// followsLinks is a message's blocks with each link the workflow doesn't say
// marked as one without a card (withoutCards), and whether any is followed at
// all: none of a run an installed app set going (installed_app_outside.go) or an
// agent did after it read what came from outside (workflows_held_outside.go), nor
// of words alone, whose links can't be marked.
func (turn *turn) followsLinks(blocks string) (string, bool) {
	if turn.state.quiet() {
		return blocks, false
	}
	if turn.workflow.Brought == "" {
		return blocks, true
	}
	var parsed any
	if json.Unmarshal([]byte(blocks), &parsed) != nil {
		return blocks, false
	}
	said, marked := saidIn(turn.state.Definition), false
	var walk func(node any)
	walk = func(node any) {
		switch value := node.(type) {
		case []any:
			for _, child := range value {
				walk(child)
			}
		case map[string]any:
			if link, ok := value["url"].(string); ok && value["type"] == "link" && !said.has(link) {
				value["card"], marked = false, true
			}
			walk(value["elements"])
		}
	}
	walk(parsed)
	if !marked {
		return blocks, true
	}
	kept, err := json.Marshal(parsed)
	return string(kept), err == nil
}

// writesValues says whether a workflow writes a value of its run where it may
// lead outside: in a message, in a canvas, or as where a button opens, which
// carries what it was told off with whoever presses it.
func writesValues(does workflowdoc.Definition) bool {
	writes := false
	does.Walk(func(step workflowdoc.Step, _ []workflowdoc.Step) {
		for _, name := range []string{"message", "content"} {
			writes = writes || strings.Contains(asRead(step.Inputs[name]), "{{")
		}
		buttons := []workflowdoc.Button{}
		step.Input("buttons", &buttons)
		writes = writes || slices.ContainsFunc(buttons, func(button workflowdoc.Button) bool { return strings.Contains(button.URL, "{{") })
	})
	return writes
}
