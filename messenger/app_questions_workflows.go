package messenger

import (
	"encoding/json"
	"slices"

	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/store"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// What a person is asked before a workflow of theirs is published, or changed
// or deleted (questions): which it is, and the channels it is let post in.

func (asked *question) workflow() error {
	workflow, _, err := asked.web.workflowByID(asked.ctx, asked.me, arg(asked.call, "workflow_id"))
	asked.on(titled(workflow.Title))
	if err == nil && (asked.call.Method == "workflows.publish" || asked.call.Method == "workflows.update") {
		asked.tell(meant.MessengerRunsAsYou)
		err = asked.admitting(workflow)
	}
	return err
}

// admitting tells the channels whose posting permissions take the workflow in
// as it is published (admits), every one by name.
func (asked *question) admitting(workflow store.Workflow) error {
	definition := workflowdoc.Definition{}
	if asked.call.Method == "workflows.publish" {
		if err := json.Unmarshal([]byte(workflow.Draft), &definition); err != nil {
			return err
		}
	} else {
		var err error
		if definition, err = startedAs(workflow, asked.call); err != nil {
			return err
		}
	}
	into, err := asked.web.admits(asked.ctx, asked.me, workflow, definition)
	for some := range slices.Chunk(into, namedALine) {
		places := make([]meant.Value, 0, len(some))
		for _, one := range some {
			places = append(places, meant.Text("#"+one.channel.Name, 81))
		}
		asked.tell(meant.Field(meant.MessengerLabelPostsIn, meant.List(places)))
	}
	return err
}

// start is what a changed workflow asks: nothing while its draft alone is, and
// what publishing it does where what starts it goes out with the change.
func (asked *question) start() error {
	if !flag(asked.call, "publish_trigger") {
		return errNothingToAsk
	}
	return asked.workflow()
}
