package messenger

import (
	"cmp"

	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// What a channel's part has by its names, beside what is counted of it
// (partChannel.counted): its lists, with their columns and views, and its
// workflows, with what starts each and what it does.

// insideNameMost is how much of a name is told: each is on a line.
const insideNameMost = 80

func (channel partChannel) inside() bringin.Inside {
	name := func(name string) string { return meant.OneLine(name, insideNameMost) }
	inside := bringin.Inside{}
	for _, list := range channel.Lists {
		table := bringin.Table{Name: name(list.Title)}
		for _, column := range list.Columns {
			table.Columns = append(table.Columns, bringin.Column{Name: name(column.Name), Type: cmp.Or(columnTypes[cmp.Or(column.Holds(), column.Type)], "Other")})
		}
		for _, view := range list.Views {
			table.Views = append(table.Views, bringin.View{Name: name(view.Name), Type: cmp.Or(listViewTypes[view.Type], "Other")})
		}
		inside.Tables = append(inside.Tables, table)
	}
	for _, workflow := range channel.Workflows {
		run := bringin.Run{Name: name(workflow.Title), Starts: bringin.Told{Words: cmp.Or(startsSaid[workflow.Does.Trigger.Type], "with nothing that starts it yet")}}
		workflow.Does.Walk(func(step workflowdoc.Step, _ []workflowdoc.Step) {
			run.Does = append(run.Does, bringin.Told{Words: cmp.Or(stepsSaid[step.Type], "does something this Leafen doesn’t know")})
		})
		inside.Runs = append(inside.Runs, run)
	}
	return inside
}

// columnTypes are what the screens call a field, by what its cells hold, or its type where the list fills it.
var columnTypes = map[string]string{
	"rich_text": "Text", "number": "Number", "select": "Select", "date": "Date", "user": "Person", "attachment": "File", "checkbox": "Checkbox",
	"email": "Email", "phone": "Phone", "channel": "Channel", "rating": "Rating", "message": "Message", "link": "Link", "vote": "Vote", "canvas": "Canvas",
	"reference": "Reference", "created_time": "Created time", "last_edited_time": "Last edited time", "created_by": "Created by", "last_edited_by": "Last edited by",
}

var listViewTypes = map[string]string{"table": "Table", "board": "Board"}

var startsSaid = map[string]string{
	workflowdoc.Link: "when someone starts it from its link", workflowdoc.Schedule: "on a schedule", workflowdoc.Webhook: "when a web request comes in",
	workflowdoc.Reaction: "when someone reacts with an emoji", workflowdoc.Keyword: "when a message has certain words",
	workflowdoc.Joined: "when someone joins a channel", workflowdoc.ListItem: "when a list item is added or changed",
}

var stepsSaid = map[string]string{
	"send_channel": "sends a message to a channel", "send_user": "sends a message to a person", "send_ephemeral": "shows someone a message only they see",
	"reply": "replies in a thread", "add_reaction": "adds a reaction", "remove_reaction": "takes a reaction off", "form": "asks for answers in a form",
	"branch": "goes on one of its ways", "repeat": "repeats steps", "delay": "waits", "collect": "gathers values", "convert": "turns a value into another kind",
	"channel_create": "makes a channel", "channel_archive": "archives a channel", "channel_restore": "brings an archived channel back",
	"channel_info": "reads about a channel", "channel_topic": "changes a channel’s topic", "channel_add": "adds people to a channel",
	"pin": "pins a message", "unpin": "unpins a message", "group_create": "makes a user group", "group_add": "adds people to a user group",
	"group_remove": "takes people out of a user group", "canvas_create": "makes a canvas", "canvas_copy": "copies a canvas", "canvas_update": "writes in a canvas",
	"canvas_share": "shares a canvas", "canvas_tab": "puts a canvas in a channel’s tabs", "canvas_reply": "shares a canvas in a thread",
	"list_add": "adds a list item", "list_update": "changes a list item", "list_delete": "deletes a list item", "list_item": "reads a list item",
	"list_find": "finds list items", "list_copy": "copies a list", "list_share": "shares a list", "list_due_digest": "sums up what is due",
	"list_due_remind": "reminds people of what is due", "list_notify": "tells people about a list item", "sheet_add_row": "adds a row to a spreadsheet",
}
