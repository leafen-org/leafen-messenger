package canvasdoc

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// lists hold lines of their own, and are none themselves.
var lists = map[string]bool{BulletList: true, OrderedList: true, TaskList: true}

// Lines are what each line of a canvas says, by its ID. A line is what a
// person takes hold of: what stands right on the page, but a list — each of
// its lines is one, wherever the list is. A line of a list is its own words
// and whether it is done, not what is listed under it; any other is all it
// holds. Where one stands is no part of what it says.
func Lines(blocks []Node) map[string]string {
	lines := map[string]string{}
	var gather func(blocks []Node, onPage bool)
	gather = func(blocks []Node, onPage bool) {
		for _, block := range blocks {
			item := block.Type == ListItem || block.Type == TaskItem
			if id := block.Attr("id"); id != "" && (item || onPage && !lists[block.Type]) {
				said := strings.Builder{}
				say(&said, block, item)
				lines[id] = said.String()
			}
			gather(block.Content, false)
		}
	}
	gather(blocks, true)
	return lines
}

// say writes all a block says, so that two that say the same are written the
// same; without the lists in it, for a list's line (alone).
func say(said *strings.Builder, node Node, alone bool) {
	said.WriteString(node.Type)
	for _, name := range slices.Sorted(maps.Keys(node.Attrs)) {
		if value := node.Attrs[name]; value != nil && name != "id" && !placing[name] {
			said.WriteString(" " + name + "=")
			sayValue(said, value)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(node.Marks)) {
		said.WriteString(" *" + name)
		if settings := node.Marks[name]; len(settings) > 0 {
			sayValue(said, settings)
		}
	}
	if node.Type == Text {
		said.WriteString(strconv.Quote(node.Text))
	}
	said.WriteString("(")
	for _, child := range node.Content {
		if !alone || !lists[child.Type] {
			say(said, child, false)
		}
	}
	said.WriteString(")")
}

func sayValue(said *strings.Builder, value any) {
	if written, err := json.Marshal(value); err == nil {
		said.Write(written)
	}
}

// Edited are the lines of a canvas that don't say what they said before,
// those written since among them, and the lines that are gone.
func Edited(before, now []Node) (edited, gone []string) {
	was, is := Lines(before), Lines(now)
	for id, said := range is {
		if old, there := was[id]; !there || old != said {
			edited = append(edited, id)
		}
	}
	for id := range was {
		if _, there := is[id]; !there {
			gone = append(gone, id)
		}
	}
	slices.Sort(edited)
	slices.Sort(gone)
	return edited, gone
}

// cardLetters is how many letters of a canvas a card of it draws at most, a block
// of it counted as blockLetters (canvasBeginning.ts).
const (
	cardLetters  = 1500
	blockLetters = 20
)

// SameBeginning says whether two canvases' blocks are the same as far as a card
// draws them.
func SameBeginning(one, other []Node) bool {
	return reflect.DeepEqual(beginning(one), beginning(other))
}

// beginning are the blocks a card has room for: no fewer than it draws, for what
// has no letters within a block isn't counted.
func beginning(blocks []Node) []Node {
	left := cardLetters
	for at, block := range blocks {
		if left <= 0 {
			return blocks[:at]
		}
		left -= blockLetters + letters(block)
	}
	return blocks
}

func letters(node Node) int {
	many := utf8.RuneCountInString(node.Text)
	for _, part := range node.Content {
		many += letters(part)
	}
	return many
}
