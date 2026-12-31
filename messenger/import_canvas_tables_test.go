package messenger

import (
	"errors"
	"strings"
	"testing"

	"leafen.org/leafen/leafen-messenger/messenger/canvasdoc"
)

// A canvas brought in by an import has its tables: their rows and columns,
// lists and lines in a cell, headers only where they were, and a cell of
// several at the first of them; and what is written in it is words, whatever
// signs are in it, so no cell keeps the canvas from coming.
func TestTablesOfACanvasBroughtIn(t *testing.T) {
	read := func(page string) []canvasdoc.Node {
		t.Helper()
		blocks, err := canvasBlocks(strings.NewReader(page), func(id string) string { return map[string]string{"U01": "U0HERE"}[id] })
		if err != nil {
			t.Fatalf("%s: %v", page, err)
		}
		return blocks
	}
	heads := func(table canvasdoc.Node) string {
		found := []string{}
		for _, row := range table.Content {
			line := ""
			for _, cell := range row.Content {
				line += map[string]string{canvasdoc.TableHeader: "h", canvasdoc.TableCell: "-"}[cell.Type]
			}
			found = append(found, line)
		}
		return strings.Join(found, " ")
	}
	for _, one := range []struct{ page, told, heads string }{
		{`<p>before</p><table><thead><tr><th>Name</th><th>Who</th></tr></thead><tbody><tr><td>a <b>bold</b> word</td><td><control><a>@U01</a></control></td></tr></tbody></table><p>after</p>`,
			"before\n\n| Name | Who |\n| --- | --- |\n| a **bold** word | <@U0HERE> |\n\nafter\n", "hh --"},
		{`<table><tr><td><p>one</p><p>two</p></td><td><ul><li>a<ul><li>b</li></ul></li><li>c</li></ul></td></tr><tr><td></td><td><ul class="checklist"><li class="checked">done</li><li>not</li></ul></td></tr></table>`,
			"| one<br>two | - a<br>  - b<br>- c |\n| --- | --- |\n|  | - [x] done<br>- [ ] not |\n", "-- --"},
		{`<table><tr><th>r</th><td rowspan="2">down</td><td>x</td></tr><tr><th>s</th><td>y</td></tr><tr><th colspan="2">wide</th><td>z</td></tr></table>`,
			"| r | down | x |\n| --- | --- | --- |\n| s |  | y |\n| wide |  | z |\n", "h-- h-- h--"},
		{`<table><tr><td># no heading</td><td>a|b</td></tr><tr><td><h2>Large</h2><blockquote>said</blockquote><pre>x | y` + "\n" + `z</pre><hr></td><td>* a_b * <table><tr><td>inner</td></tr></table></td></tr></table>`,
			"| \\# no heading | a\\|b |\n| --- | --- |\n| Large<br>said<br>`x \\| y`<br>`z` | \\* a\\_b \\*<br>inner |\n", "-- --"},
		// What a quote can't hold is its words, as in a cell.
		{`<blockquote><h2>Large</h2><ul><li>a<ol><li>b</li></ol></li></ul><table><tr><td>c</td></tr></table><hr><pre>` + "```\nd" + `</pre></blockquote><blockquote>e</blockquote>`,
			"> Large\n>\n> a\n>\n> b\n>\n> c\n>\n> ````\n> ```\n> d\n> ````\n\n> e\n", ""},
	} {
		blocks := read(one.page)
		if told := canvasdoc.Markdown(blocks); told != one.told {
			t.Errorf("%s\nis %q, not\n   %q", one.page, told, one.told)
		}
		for _, block := range blocks {
			if block.Type == canvasdoc.Table && heads(block) != one.heads {
				t.Errorf("%s: its headers are %s, not %s", one.page, heads(block), one.heads)
			}
		}
	}
	// One of our own export comes back as it was, its headers too.
	own := "a **line** of 1. x\\\n\\# and on\n\n| \\# a | b\\|c |\n| --- | --- |\n| one<br>two\\<br>three | - a<br>  - b<br>- `x \\| y` |\n" +
		"| - [x] done<br>- [ ] not | 1. c<br>2. _d_<br>   - e\\<br>     f |\n\nafter\n\n- [ ] do\n  - [x] did\n"
	made, err := canvasdoc.FromMarkdown(own, canvasdoc.Places{})
	if err != nil {
		t.Fatal(err)
	}
	for _, headers := range [][2]bool{{true, false}, {false, false}, {false, true}, {true, true}} {
		canvasdoc.SetHeaders(made[1], headers[0], headers[1])
		page, err := canvasdoc.HTML(made, markdownHTML)
		if err != nil {
			t.Fatal(err)
		}
		if again := read(`<div class="quip-canvas-content">` + page + `</div>`); canvasdoc.Markdown(again) != own || len(again) != len(made) || heads(again[1]) != heads(made[1]) {
			t.Errorf("%s\nis %q, headers %s, not %s", page, canvasdoc.Markdown(again), heads(again[1]), heads(made[1]))
		}
	}
	// Out of a table too, what is written is words.
	written := []string{"1. not a list", "# not a heading", "2 * 3 * 4", "a_b_c", "=== x", "see https://a.test/x_y_z now"}
	blocks := read("<p>" + strings.Join(written, "</p><p>") + "</p><ul><li># so here</li></ul><blockquote>- and here</blockquote>")
	if words := canvasdoc.Words(blocks); words != strings.Join(append(written, "# so here", "- and here"), "\n") {
		t.Errorf("the words are %q", words)
	}
	if address := blocks[5].Content[1]; address.Text != "https://a.test/x_y_z" || address.Marks[canvasdoc.Link]["href"] != "https://a.test/x_y_z" {
		t.Errorf("the address is %+v", address)
	}
	if named := canvasdoc.Markdown(read("<table><caption>Who comes</caption><tr><th>a</th></tr></table>")); named != "Who comes\n\n| a |\n| --- |\n" {
		t.Errorf("a table with a name is %q", named)
	}
	// One of more cells than a canvas holds stays out, and takes no more to be
	// read than what it says: cells that say they are of many more, and short
	// rows, or a table after a table, beside a very wide one.
	wide := "<tr>" + strings.Repeat(`<td colspan="1000"></td>`, 100) + "</tr>"
	for _, page := range []string{
		"<table><tr>" + strings.Repeat(`<td colspan="1000" rowspan="1000">x</td>`, 5_000) + "</tr></table>",
		"<table>" + strings.Repeat("<tr><td>x</td></tr>", 100_000) + wide + "</table>",
		strings.Repeat("<table>"+wide+"</table>", 1_000),
	} {
		if _, err := canvasBlocks(strings.NewReader(page), func(string) string { return "" }); !errors.Is(err, errTooManyCells) {
			t.Errorf("a table of more cells than a canvas has: %v", err)
		}
	}
}
