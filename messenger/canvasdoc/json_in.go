package canvasdoc

import (
	"encoding/json"
	"errors"
	"slices"
	"unicode/utf8"
)

// ErrNoBlocks is JSON that is no canvas's blocks.
var ErrNoBlocks = errors.New("canvasdoc: no blocks")

// written is a node as JSON writes it, and as the editor does.
type written struct {
	Type    string          `json:"type"`
	Text    string          `json:"text"`
	Attrs   map[string]any  `json:"attrs"`
	Marks   []writtenMark   `json:"marks"`
	Content json.RawMessage `json:"content"`
}

type writtenMark struct {
	Type  string         `json:"type"`
	Attrs map[string]any `json:"attrs"`
}

// What a node may hold and be set to, by its name: the editor's own rules
// (canvas/schema.ts). Blocks from anyone's hand are held to them, so whatever a
// file says, the editor opens the canvas made of it.
var (
	lines    = []string{Paragraph, Heading, Code, BulletList, OrderedList, TaskList, Bookmark}
	cards    = []string{Image, File, UserCard, Message}
	every    = append(append(slices.Clone(lines), cards...), Quote, Callout, Rule, Table, Columns, Placeholder)
	inline   = []string{Text, Break, User, Channel, Emoji, Date, Variable, Given}
	inCell   = append([]string{Paragraph, BulletList, OrderedList, TaskList}, cards...)
	inColumn = append(append(slices.Clone(lines), cards...), Quote, Callout, Rule, Placeholder)
	mayHold  = map[string][]string{
		Paragraph: inline, Heading: inline, Code: inline,
		BulletList: {ListItem}, OrderedList: {ListItem}, TaskList: {TaskItem}, ListItem: every, TaskItem: every,
		Quote: every, Callout: lines, Columns: {Column}, Column: inColumn,
		Table: {TableRow}, TableRow: {TableHeader, TableCell}, TableHeader: inCell, TableCell: inCell,
	}
	mayMark = []string{Bold, Italic, Underline, Strike, Span, Link}
)

const (
	mostWritten   = 4096
	mostSpan      = 100
	mostWidth     = 5000
	mostColumns   = 3
	mostNestedIn  = mostDepth
	mostOfAllText = 16 << 20
)

// setting reads one of a node's settings as the editor writes it, false for one
// it has none of.
func setting(kind, name string, value any) (any, bool) {
	whole := func(least, most float64) (any, bool) {
		number, ok := value.(float64)
		return number, ok && number == float64(int64(number)) && number >= least && number <= most
	}
	words, isWords := value.(string)
	isWords = isWords && len(words) <= mostWritten
	switch kind + " " + name {
	case Heading + " level":
		return whole(1, 3)
	case OrderedList + " start":
		return whole(0, 1<<30)
	case TaskItem + " checked":
		checked, ok := value.(bool)
		return checked, ok
	case Image + " width":
		return whole(1, mostWidth)
	case TableHeader + " colspan", TableHeader + " rowspan", TableCell + " colspan", TableCell + " rowspan":
		return whole(1, mostSpan)
	case TableHeader + " colwidth", TableCell + " colwidth":
		widths, ok := value.([]any)
		return widths, ok && len(widths) <= mostSpan && !slices.ContainsFunc(widths, func(width any) bool {
			number, ok := width.(float64)
			return !ok || number < 0 || number > mostWidth
		})
	case Code + " language", Image + " file", Image + " src", Image + " alt", File + " file", Given + " file", UserCard + " user", User + " user", Channel + " channel",
		Bookmark + " url", Placeholder + " kind", Placeholder + " title", Variable + " name", Variable + " kind", Emoji + " name", Date + " date", Date + " mark":
		return words, isWords
	}
	return nil, false
}

// FromJSON reads blocks as JSON writes them: what a canvas has none of is left
// out, a line that stands where a block does is a paragraph, and a block that
// may not be empty has an empty line. None has an ID yet.
func FromJSON(raw json.RawMessage) ([]Node, error) {
	reader := &jsonReader{}
	blocks, err := reader.within(raw, every, 0)
	return blocks, err
}

// LineFromJSON reads the parts of a line, a title's.
func LineFromJSON(raw json.RawMessage) ([]Node, error) {
	reader := &jsonReader{}
	return reader.within(raw, inline, 0)
}

type jsonReader struct{ parts, letters int }

func (reader *jsonReader) within(raw json.RawMessage, may []string, deep int) ([]Node, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	list := []written{}
	if json.Unmarshal(raw, &list) != nil || deep > mostNestedIn {
		return nil, ErrNoBlocks
	}
	nodes := []Node{}
	for _, one := range list {
		if reader.parts++; reader.parts > MostParts {
			return nil, ErrNoBlocks
		}
		if !slices.Contains(may, one.Type) {
			// A line's part among blocks is a line of its own.
			if slices.Contains(inline, one.Type) && slices.Contains(may, Paragraph) {
				part, ok, err := reader.node(one, deep)
				if err != nil {
					return nil, err
				} else if ok {
					nodes = append(nodes, Node{Type: Paragraph, Content: []Node{part}})
				}
			}
			continue
		}
		node, ok, err := reader.node(one, deep)
		if err != nil {
			return nil, err
		} else if ok {
			nodes = append(nodes, node)
		}
	}
	return nodes, nil
}

func (reader *jsonReader) node(one written, deep int) (Node, bool, error) {
	node := Node{Type: one.Type}
	if one.Type == Text {
		if reader.letters += len(one.Text); one.Text == "" || !utf8.ValidString(one.Text) || reader.letters > mostOfAllText {
			return node, false, nil
		}
		node.Text = one.Text
		for _, mark := range one.Marks {
			if !slices.Contains(mayMark, mark.Type) {
				continue
			}
			set := map[string]any{}
			if mark.Type == Link {
				href, _ := mark.Attrs["href"].(string)
				if href == "" || len(href) > mostWritten {
					continue
				}
				set["href"] = href
			}
			if node.Marks == nil {
				node.Marks = map[string]map[string]any{}
			}
			node.Marks[mark.Type] = set
		}
		return node, true, nil
	}
	for name, value := range one.Attrs {
		if kept, ok := setting(one.Type, name, value); ok {
			if node.Attrs == nil {
				node.Attrs = map[string]any{}
			}
			node.Attrs[name] = kept
		}
	}
	may, holds := mayHold[one.Type]
	if !holds {
		return node, true, nil
	}
	var err error
	if node.Content, err = reader.within(one.Content, may, deep+1); err != nil {
		return node, false, err
	}
	switch one.Type {
	case Paragraph, Heading, Code:
	case BulletList, OrderedList, TaskList, Table, TableRow:
		return node, len(node.Content) > 0, nil
	case Columns:
		node.Content = node.Content[:min(len(node.Content), mostColumns)]
		return node, len(node.Content) > 0, nil
	case ListItem, TaskItem:
		// Its own line is its first.
		if len(node.Content) == 0 || node.Content[0].Type != Paragraph {
			node.Content = append([]Node{{Type: Paragraph}}, node.Content...)
		}
	default:
		if len(node.Content) == 0 {
			node.Content = []Node{{Type: Paragraph}}
		}
	}
	return node, true, nil
}
