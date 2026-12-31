package canvasdoc

import (
	"reflect"
	"strings"
	"testing"
)

// A table read as Markdown may be written back, however many cells it has and
// whatever is written in them: an app that changes a line of a canvas writes
// all of it, and one cell it couldn't would keep the whole from being written.
func TestATableReadIsWrittenBack(t *testing.T) {
	cell := func(blocks ...Node) Node { return Node{Type: TableCell, Content: blocks} }
	line := func(lines ...string) Node {
		made := Node{Type: Paragraph}
		for i, words := range lines {
			if i > 0 {
				made.Content = append(made.Content, Node{Type: Break})
			}
			made.Content = append(made.Content, Node{Type: Text, Text: words})
		}
		return made
	}
	code := func(words string) Node {
		return Node{Type: Paragraph, Content: []Node{{Type: Text, Text: words, Marks: map[string]map[string]any{Span: nil}}}}
	}
	list := func(kind, item string, lines ...Node) Node {
		made := Node{Type: kind}
		for _, one := range lines {
			made.Content = append(made.Content, Node{Type: item, Content: []Node{one}})
		}
		return made
	}
	nested := list(BulletList, ListItem, Node{Type: Paragraph}, line("last"))
	nested.Content[0].Content = append(nested.Content[0].Content, list(BulletList, ListItem, line("in"), line("# in")))
	cells := map[string]Node{
		"signs":              cell(line("# no heading"), line("> no quote"), line("+ no list"), line("1. nor this"), line("::: {.callout}")),
		"signs on a line on": cell(line("a", "# b"), line("a", "==="), line("a", "---"), line("a", "|-|-|"), line("a", ":-:"), line("a", "> b", "- c", "2) d")),
		"a break in words":   cell(line("a <br> is a line's end", "<BR/>")),
		"a backslash":        cell(line(`a\ `, "b"), line(`c\`)),
		"code":               cell(code("a<br>b"), code("`"), code("a``b"), code("| x")),
		"a list":             cell(list(OrderedList, ListItem, line("a", "= b"), line("# c")), line("after")),
		"a list in a list":   cell(nested),
	}
	for name, one := range cells {
		table := Node{Type: Table, Content: []Node{{Type: TableRow, Content: []Node{one, cell(line("beside"))}}, {Type: TableRow, Content: []Node{cell(line("under")), one}}}}
		told := Markdown([]Node{table})
		again, err := FromMarkdown(told, Places{})
		if err != nil {
			t.Errorf("%s: %q isn't written back: %v", name, told, err)
			continue
		}
		if Markdown(again) != told || Words(again) != Words([]Node{table}) {
			t.Errorf("%s: %q was written back as %q", name, told, Markdown(again))
		}
	}
	// Words alone, out of a table, are no other thing either.
	for _, one := range []Node{line("a|b", "|-|-|"), line("a", "=="), line("a", "# b"), line("::: {.callout}")} {
		if again := mustRead(t, Markdown([]Node{one})); len(again) != 1 || again[0].Type != Paragraph || Words(again) != Words([]Node{one}) {
			t.Errorf("%q was written back as %q", Words([]Node{one}), Markdown(again))
		}
	}
	// Two thousand cells, the first row a header.
	large := "| a | b | c | d |\n| --- | --- | --- | --- |\n" + strings.Repeat("| x | y |  | z |\n", 499)
	blocks := mustRead(t, large)
	if rows := blocks[0].Content; len(blocks) != 1 || len(rows) != 500 || rows[0].Content[0].Type != TableHeader || rows[1].Content[0].Type != TableCell {
		t.Fatalf("a large table: %d blocks of %d rows", len(blocks), len(rows))
	}
	if told := Markdown(blocks); told != large || !reflect.DeepEqual(mustRead(t, told), blocks) {
		t.Errorf("a large table is told as %d characters, not %d", len(told), len(large))
	}
}

// A cell the screens made a header, or none, after it was made the other is
// that wherever the canvas is read, and says no more than that.
func TestACellIsTheHeaderItIsSaidToBe(t *testing.T) {
	cell := func(kind, words string, head any) Node {
		return Node{Type: kind, Attrs: map[string]any{"head": head}, Content: []Node{{Type: Paragraph, Content: []Node{{Type: Text, Text: words}}}}}
	}
	table := Node{Type: Table, Content: []Node{
		{Type: TableRow, Content: []Node{cell(TableCell, "a", true), cell(TableHeader, "b", nil)}},
		{Type: TableRow, Content: []Node{cell(TableHeader, "c", false), cell(TableCell, "d", nil)}},
	}}
	state, err := New(Canvas{Blocks: []Node{table}})
	if err != nil {
		t.Fatal(err)
	}
	canvas, err := Read(state)
	if err != nil {
		t.Fatal(err)
	}
	told, err := HTML(canvas.Blocks, func(markdown string) (string, error) { return markdown, nil })
	if err != nil {
		t.Fatal(err)
	}
	if want := "<thead>\n<tr>\n<th>a</th>\n<th>b</th>\n</tr>\n</thead>\n<tbody>\n<tr>\n<td>c</td>\n<td>d</td>\n</tr>\n</tbody>"; !strings.Contains(told, want) {
		t.Errorf("the table is %q", told)
	}
	for _, row := range canvas.Blocks[0].Content {
		for _, one := range row.Content {
			if _, said := one.Attrs["head"]; said {
				t.Errorf("%q says it still: %v", Words(one.Content), one.Attrs)
			}
		}
	}
}
