package messenger

import (
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/canvasdoc"
	"leafen.org/leafen/leafen-messenger/messenger/listdoc"
	"leafen.org/leafen/leafen-messenger/messenger/richtext"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// naming is what each name in a channel's things becomes as they go from one
// Leafen to another: this server's names the part's as they leave
// (bring_in_pack.go), the part's this server's as they come (bring_in_make.go).
// Everything that names anything goes through it — words, cells, a canvas's
// blocks, what a workflow is told —, and what it doesn't know is no name there:
// a person's ID of this server's written in a part by hand names nobody.
type naming struct {
	// kind is what an ID in words is of (nameOfPerson …), "" for no name.
	kind func(id string) string
	// person and channel give the name in an ID's place, "" for none, and the
	// words that stand in a line then.
	person, channel func(id string) (to, words string)
	group           func(id string) (words string)
	// file is a file's, a canvas's or a list's, "" for one that isn't there.
	file func(id string) string
	// link is an address as it goes: itself, another, or "" for its words alone.
	link func(address string) string
}

// The kinds of what an ID names.
const (
	nameOfPerson  = "person"
	nameOfChannel = "channel"
	nameOfGroup   = "group"
	nameOfFile    = "file"
	nameOfOther   = "other"
)

// gone stands in a line for a name that isn't said.
const gone = "…"

// namesInText is everything words name by itself, in this order: someone or
// something called as mrkdwn writes it, an address with its label, an address,
// and an ID as it is written — this server's, or one of a part's names. Each is
// taken once: what stands in its place is not looked at again.
var (
	namesInText = regexp.MustCompile(`<(@|#|!subteam\^)([^<>|\s]+)(?:\|[^<>]*)?>|<((?:https?://|share:)[^<>|\s]+)(?:\|([^<>]*))?>|((?:https?://|share:)[^\s<>|"'\x60)\]]+)|\b(` + someID + `)\b`)
	wholeID     = regexp.MustCompile(`^(?:` + someID + `)$`)
)

const someID = `[A-Z][A-Z0-9]{8,}|role:[a-z0-9]{1,16}|channel:this|file:[1-9][0-9]{0,4}`

// text is words with the names in them.
func (n naming) text(words string) string {
	var said strings.Builder
	done := 0
	for _, at := range namesInText.FindAllStringSubmatchIndex(words, -1) {
		part := func(group int) string {
			if at[2*group] < 0 {
				return ""
			}
			return words[at[2*group]:at[2*group+1]]
		}
		said.WriteString(words[done:at[0]])
		done = at[1]
		switch {
		case part(1) != "":
			said.WriteString(n.called(part(1), part(2)))
		case part(3) != "":
			to, label := n.link(part(3)), n.text(part(4))
			switch {
			case to == "":
				said.WriteString(label)
			case label == "":
				said.WriteString("<" + to + ">")
			default:
				said.WriteString("<" + to + "|" + label + ">")
			}
		case part(5) != "":
			// A sentence's end isn't the address's.
			address := strings.TrimRight(part(5), ".,;:!?")
			to := n.link(address)
			if to == "" {
				to = gone
			}
			said.WriteString(to + part(5)[len(address):])
		default:
			to, _ := n.id(part(6))
			if to == "" {
				to = gone
			}
			said.WriteString(to)
		}
	}
	said.WriteString(words[done:])
	return said.String()
}

// called is someone or something called in words.
func (n naming) called(sign, id string) string {
	switch sign {
	case "@":
		to, words := n.person(id)
		if to != "" {
			return "<@" + to + ">"
		}
		return words
	case "#":
		to, words := n.channel(id)
		if to != "" {
			return "<#" + to + ">"
		}
		return words
	}
	return n.group(id)
}

// id is the name in the place of an ID that stands alone, "" where there is
// none to give, and whether it is an ID at all.
func (n naming) id(id string) (string, bool) {
	to := ""
	switch n.kind(id) {
	case "":
		return id, false
	case nameOfPerson:
		to, _ = n.person(id)
	case nameOfChannel:
		to, _ = n.channel(id)
	case nameOfFile:
		to = n.file(id)
	}
	return to, true
}

// word is what a workflow's step is told, or a cell or a view says, where
// nothing says what kind of name it is: an ID, some between commas, or words.
func (n naming) word(word string) string {
	kept := []string{}
	for _, part := range strings.Split(word, ",") {
		part = strings.TrimSpace(part)
		if !wholeID.MatchString(part) {
			return n.text(word)
		}
		to, named := n.id(part)
		if !named {
			return n.text(word)
		}
		if to != "" {
			kept = append(kept, to)
		}
	}
	return strings.Join(kept, ",")
}

// rich is rich text's JSON with the names in it, nil for a part of a line that
// is gone with its name.
func (n naming) rich(node any) any {
	switch is := node.(type) {
	case []any:
		kept := []any{}
		for _, one := range is {
			if one = n.rich(one); one != nil {
				kept = append(kept, one)
			}
		}
		return kept
	case map[string]any:
		words := func(text string) any {
			if text == "" {
				return nil
			}
			part := map[string]any{"type": "text", "text": text}
			if style, styled := is["style"]; styled {
				part["style"] = style
			}
			return part
		}
		one := func(name string, find func(string) (string, string)) any {
			id, _ := is[name].(string)
			to, said := find(id)
			if to == "" {
				return words(said)
			}
			part := map[string]any{"type": is["type"], name: to}
			if style, styled := is["style"]; styled {
				part["style"] = style
			}
			return part
		}
		switch is["type"] {
		case "user":
			return one("user_id", n.person)
		case "channel":
			return one("channel_id", n.channel)
		case "usergroup":
			id, _ := is["usergroup_id"].(string)
			return words(n.group(id))
		case "team":
			return nil
		case "link":
			address, _ := is["url"].(string)
			label, _ := is["text"].(string)
			to := n.link(address)
			if to == "" {
				return words(n.text(label))
			}
			part := map[string]any{"type": "link", "url": to}
			if label = n.text(label); label != "" {
				part["text"] = label
			}
			if style, styled := is["style"]; styled {
				part["style"] = style
			}
			return part
		}
		kept := map[string]any{}
		for _, name := range inOrder(is) {
			switch value := is[name].(type) {
			case string:
				if name == "type" || name == "name" && is["type"] != nil {
					kept[name] = value
				} else {
					kept[name] = n.text(value)
				}
			case []any, map[string]any:
				if value := n.rich(value); value != nil {
					kept[name] = value
				}
			default:
				kept[name] = value
			}
		}
		return kept
	case string:
		return n.text(is)
	}
	return node
}

// raw is rich of JSON as it is kept, nil for what is none.
func (n naming) raw(raw json.RawMessage) json.RawMessage {
	var node any
	if len(raw) == 0 || json.Unmarshal(raw, &node) != nil || node == nil {
		return nil
	}
	kept, _ := json.Marshal(n.rich(node))
	return kept
}

// inOrder are a map's names in their order: the roles of a part are numbered as
// they come, and the same channel gives the same part each time.
func inOrder[T any](some map[string]T) []string {
	names := make([]string, 0, len(some))
	for name := range some {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// blocks are a canvas's blocks, or the parts of a line, with the names in them.
func (n naming) blocks(nodes []canvasdoc.Node) []canvasdoc.Node {
	kept := make([]canvasdoc.Node, 0, len(nodes))
	said := func(words string, marks map[string]map[string]any) {
		if words != "" {
			kept = append(kept, canvasdoc.Node{Type: canvasdoc.Text, Text: words, Marks: marks})
		}
	}
	for _, node := range nodes {
		switch node.Type {
		case canvasdoc.User:
			if to, words := n.person(node.Attr("user")); to != "" {
				kept = append(kept, canvasdoc.Node{Type: canvasdoc.User, Attrs: map[string]any{"user": to}})
			} else {
				said(words, nil)
			}
			continue
		case canvasdoc.Channel:
			if to, words := n.channel(node.Attr("channel")); to != "" {
				kept = append(kept, canvasdoc.Node{Type: canvasdoc.Channel, Attrs: map[string]any{"channel": to}})
			} else {
				said(words, nil)
			}
			continue
		case canvasdoc.UserCard:
			if to, words := n.person(node.Attr("user")); to != "" {
				kept = append(kept, canvasdoc.Node{Type: canvasdoc.UserCard, Attrs: map[string]any{"user": to}})
			} else if words != "" {
				kept = append(kept, canvasdoc.Node{Type: canvasdoc.Paragraph, Content: []canvasdoc.Node{{Type: canvasdoc.Text, Text: words}}})
			}
			continue
		case canvasdoc.Message:
			// What was said stays where it was.
			continue
		case canvasdoc.File, canvasdoc.Given, canvasdoc.Image:
			if id := node.Attr("file"); id != "" || node.Type != canvasdoc.Image {
				to := n.file(id)
				if to == "" {
					continue
				}
				attrs := map[string]any{"file": to}
				if alt := node.Attr("alt"); alt != "" {
					attrs["alt"] = n.text(alt)
				}
				if wide := node.Attrs["width"]; wide != nil && node.Type == canvasdoc.Image {
					attrs["width"] = wide
				}
				kept = append(kept, canvasdoc.Node{Type: node.Type, Attrs: attrs})
				continue
			}
			to := n.link(node.Attr("src"))
			if to == "" {
				continue
			}
			kept = append(kept, canvasdoc.Node{Type: canvasdoc.Image, Attrs: map[string]any{"src": to, "alt": n.text(node.Attr("alt"))}})
			continue
		case canvasdoc.Bookmark:
			if to := n.link(node.Attr("url")); to != "" {
				kept = append(kept, canvasdoc.Node{Type: canvasdoc.Bookmark, Attrs: map[string]any{"url": to}})
			}
			continue
		case canvasdoc.Variable, canvasdoc.Placeholder:
			attrs := maps.Clone(node.Attrs)
			for _, name := range []string{"name", "title"} {
				if words := node.Attr(name); words != "" {
					attrs[name] = n.text(words)
				}
			}
			node.Attrs = attrs
			kept = append(kept, node)
			continue
		case canvasdoc.Text:
			marks := map[string]map[string]any{}
			for name, settings := range node.Marks {
				if name == canvasdoc.Link {
					href, _ := settings["href"].(string)
					to := n.link(href)
					if to == "" {
						continue
					}
					settings = map[string]any{"href": to}
				}
				marks[name] = settings
			}
			said(n.text(node.Text), marks)
			continue
		}
		held := len(node.Content)
		node.Content = n.blocks(node.Content)
		if held > 0 && len(node.Content) == 0 && node.Type != canvasdoc.Paragraph && node.Type != canvasdoc.Heading {
			node.Content = []canvasdoc.Node{{Type: canvasdoc.Paragraph}}
		}
		kept = append(kept, node)
	}
	return kept
}

// cell is a cell's value, by its column, nil for one that is empty then.
func (n naming) cell(column listdoc.Column, value json.RawMessage) json.RawMessage {
	some := func(find func(string) string) json.RawMessage {
		kept := []string{}
		for _, id := range listdoc.Strings(value) {
			if to := find(id); to != "" && !slices.Contains(kept, to) {
				kept = append(kept, to)
			}
		}
		if len(kept) == 0 {
			return nil
		}
		raw, _ := json.Marshal(kept)
		return raw
	}
	switch column.Holds() {
	case "", "message", "reference", "vote":
		// What was said, and who voted, stay where they were.
		return nil
	case "user":
		return some(func(id string) string { to, _ := n.person(id); return to })
	case "channel":
		return some(func(id string) string { to, _ := n.channel(id); return to })
	case "attachment", "canvas":
		return some(n.file)
	case "rich_text":
		return n.raw(value)
	case "link":
		links := []listdoc.Link{}
		if json.Unmarshal(value, &links) != nil {
			return nil
		}
		kept := []listdoc.Link{}
		for _, link := range links {
			if link.URL = n.link(link.URL); link.URL != "" {
				link.DisplayName = n.text(link.DisplayName)
				kept = append(kept, link)
			}
		}
		if len(kept) == 0 {
			return nil
		}
		raw, _ := json.Marshal(kept)
		return raw
	case "email", "phone", "date", "select":
		return value
	}
	return value
}

// column is a column with what its new cells hold named.
func (n naming) column(column listdoc.Column) listdoc.Column {
	column.Name, column.Key = n.text(column.Name), n.text(column.Key)
	if column.Options == nil {
		return column
	}
	options := *column.Options
	options.EmojiTeam = ""
	options.Choices = slices.Clone(options.Choices)
	for at := range options.Choices {
		options.Choices[at].Label = n.text(options.Choices[at].Label)
	}
	options.Default = n.standing(column, options.Default)
	column.Options = &options
	return column
}

// standing is what a column's new cells begin with, as a cell of it is given
// ({"user": ["U…"]}), or as it is kept.
func (n naming) standing(column listdoc.Column, value json.RawMessage) json.RawMessage {
	given := map[string]json.RawMessage{}
	if len(value) == 0 {
		return nil
	}
	if json.Unmarshal(value, &given) != nil {
		return n.cell(column, value)
	}
	held, there := given[column.Holds()]
	if !there {
		return nil
	}
	if held = n.cell(column, held); held == nil {
		return nil
	}
	raw, _ := json.Marshal(map[string]json.RawMessage{column.Holds(): held})
	return raw
}

// view is a view of a list: one that shows only what is someone's shows that of
// whoever has their role, all of it where nobody has.
func (n naming) view(view listdoc.View, columns []listdoc.Column) listdoc.View {
	view.Name, view.CreatedBy, view.CreatedAt = n.text(view.Name), "", 0
	filters := []listdoc.Filter{}
	for _, filter := range view.Filters {
		column, _ := listdoc.ColumnOf(columns, filter.Column)
		values := []string{}
		for _, value := range filter.Values {
			switch column.Holds() {
			case "user":
				if value != listdoc.Viewer {
					value, _ = n.person(value)
				}
			case "", "vote":
				value = n.word(value)
			case "channel":
				value, _ = n.channel(value)
			case "attachment", "canvas":
				value = n.file(value)
			case "select", "date":
			default:
				value = n.text(value)
			}
			if value != "" {
				values = append(values, value)
			}
		}
		if len(filter.Values) > 0 && len(values) == 0 {
			continue
		}
		filter.Values = values
		filters = append(filters, filter)
	}
	view.Filters = filters
	return view
}

// The inputs of a workflow's steps that name something, and what.
var stepNames = map[string]string{"users": nameOfPerson, "channel": nameOfChannel, "group": nameOfGroup, "canvas": nameOfFile, "list": nameOfFile, "file": nameOfOther}

// workflow is what a workflow does, with the names in it: the steps an app does
// left out, by how many. only is who alone may press a button that was for
// someone nobody is here.
func (n naming) workflow(does workflowdoc.Definition, only string) (workflowdoc.Definition, int) {
	left := 0
	trigger := does.Trigger
	channels := []string{}
	for _, id := range trigger.Channels {
		if to, _ := n.channel(id); to != "" {
			channels = append(channels, to)
		}
	}
	trigger.Channels = channels
	if trigger.List != "" {
		trigger.List = n.file(trigger.List)
	}
	trigger.Equals = n.word(trigger.Equals)
	groups := [][]string{}
	for _, group := range trigger.Groups {
		words := []string{}
		for _, word := range group {
			words = append(words, n.text(word))
		}
		groups = append(groups, words)
	}
	trigger.Groups = groups
	variables := slices.Clone(trigger.Variables)
	for at := range variables {
		variables[at].Key = n.text(variables[at].Key)
	}
	trigger.Variables = variables
	var steps func(steps []workflowdoc.Step) []workflowdoc.Step
	steps = func(some []workflowdoc.Step) []workflowdoc.Step {
		kept := []workflowdoc.Step{}
		for _, step := range some {
			if _, _, apps := step.App(); apps {
				left++
				continue
			}
			step.Inputs = n.inputs(step.Inputs, only)
			step.Steps = steps(step.Steps)
			branches := slices.Clone(step.Branches)
			for at := range branches {
				branches[at].Name = n.text(branches[at].Name)
				conditions := slices.Clone(branches[at].Conditions)
				for one := range conditions {
					conditions[one].Value = n.word(conditions[one].Value)
				}
				branches[at].Conditions, branches[at].Steps = conditions, steps(branches[at].Steps)
			}
			step.Branches = branches
			kept = append(kept, step)
		}
		return kept
	}
	return workflowdoc.Definition{Trigger: trigger, Steps: steps(does.Steps)}, left
}

func (n naming) inputs(inputs map[string]json.RawMessage, only string) map[string]json.RawMessage {
	kept := map[string]json.RawMessage{}
	for _, name := range inOrder(inputs) {
		var value any
		if json.Unmarshal(inputs[name], &value) != nil {
			continue
		}
		switch {
		case name == "message" || name == "topic" || name == "content":
			value = n.rich(value)
		case name == "buttons":
			value = n.buttons(inputs[name], only)
		case stepNames[name] == nameOfOther:
			// A sheet is in another service: whoever has it run chooses one.
			continue
		default:
			value = n.told(value)
		}
		if raw, err := json.Marshal(value); err == nil && string(raw) != "null" {
			kept[name] = raw
		}
	}
	return kept
}

// told is what a step is told besides a message: names, some of them in lists
// and by the columns they go in.
func (n naming) told(value any) any {
	switch is := value.(type) {
	case string:
		return n.word(is)
	case []any:
		kept := []any{}
		for _, one := range is {
			if was, ok := one.(string); ok {
				now := n.word(was)
				if now == "" && was != "" {
					continue
				}
				one = now
			} else {
				one = n.told(one)
			}
			kept = append(kept, one)
		}
		return kept
	case map[string]any:
		if is["type"] == "rich_text" {
			return n.rich(is)
		}
		kept := map[string]any{}
		for _, name := range inOrder(is) {
			kept[name] = n.told(is[name])
		}
		return kept
	}
	return value
}

func (n naming) buttons(raw json.RawMessage, only string) any {
	buttons := []workflowdoc.Button{}
	if json.Unmarshal(raw, &buttons) != nil {
		return nil
	}
	kept := []workflowdoc.Button{}
	for _, button := range buttons {
		button.Label = n.text(button.Label)
		// One that only opens an address goes with it.
		if button.URL != "" && !strings.Contains(button.URL, "{{") {
			if button.URL = n.link(button.URL); !richtext.Opens(button.URL) && !strings.HasPrefix(button.URL, linkMark) {
				continue
			}
		}
		if len(button.Only) > 0 {
			// Never anyone's to press for want of whom it was for.
			people := []string{}
			for _, id := range button.Only {
				if to := n.word(id); to != "" {
					people = append(people, to)
				}
			}
			if len(people) == 0 && only != "" {
				people = []string{only}
			}
			button.Only = people
		}
		kept = append(kept, button)
	}
	return kept
}
