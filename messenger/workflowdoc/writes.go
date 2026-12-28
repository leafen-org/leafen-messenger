package workflowdoc

import (
	"slices"
	"strings"
)

// Writes are the channels a workflow is known to write in before it runs, by
// their IDs, each once: those it posts in, and those it answers a message of,
// in its thread. They are the ones its steps name and, where a step goes back
// to what started it, the ones it is started in. One that comes of a form or a
// web request is known only as it runs. What it shows to who it is with alone
// (ToItsOwn) is written in none.
func (definition Definition) Writes() (posts, answers []string) {
	add := func(into, more []string) []string {
		for _, one := range more {
			if !slices.Contains(into, one) {
				into = append(into, one)
			}
		}
		return into
	}
	definition.Placed(func(step Step, places func(input string) []string) {
		switch step.Type {
		case "send_ephemeral":
			if !definition.ToItsOwn(step) {
				posts = add(posts, places("channel"))
			}
		case "send_channel":
			posts = add(posts, places("channel"))
		case "reply", "canvas_reply":
			answers = add(answers, places("to"))
		}
	})
	return posts, answers
}

// ToItsOwn says whether a step shows its words to nobody but who a run of it is
// with: whoever started it, sent in a form of it or pressed a button of it. The
// person a web request names started nothing.
func (definition Definition) ToItsOwn(step Step) bool {
	own := []string{}
	if definition.Trigger.Type != Webhook {
		own = append(own, "{{trigger.user}}")
	}
	definition.Walk(func(one Step, _ []Step) {
		if one.Type == "form" || len(one.Buttons()) > 0 {
			own = append(own, "{{"+one.ID+".user}}")
		}
	})
	users := []string{}
	if !step.Input("users", &users) {
		users = append(users, step.Word("users"))
	}
	return !slices.ContainsFunc(users, func(user string) bool { return !slices.Contains(own, strings.TrimSpace(user)) })
}

// Placed goes over every step, as Walk does, each with the channels an input of
// it is known to name before the workflow runs, by their IDs: the one it says,
// and where it names what started it or a message sent before, where that is.
func (definition Definition) Placed(look func(step Step, places func(input string) []string)) {
	started := definition.Trigger.Channels
	at := map[string][]string{"trigger.channel": started, "trigger.message": started}
	definition.Walk(func(step Step, _ []Step) {
		places := func(input string) []string {
			word := strings.TrimSpace(step.Word(input))
			if value := named.FindStringSubmatch(word); value != nil {
				if value[0] != word {
					return nil
				}
				return at[value[1]]
			}
			if word == "" {
				return nil
			}
			return []string{word}
		}
		switch step.Type {
		case "send_channel", "send_ephemeral":
			at[step.ID+".message"] = places("channel")
		case "reply", "canvas_reply":
			at[step.ID+".message"] = places("to")
		}
		look(step, places)
	})
}
