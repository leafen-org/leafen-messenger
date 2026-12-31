package canvasdoc

import (
	"maps"
	"regexp"
	"strconv"
	"strings"
)

// placing are the settings of a table's cells and rows that keep each in its
// column and its place as several people change the table: nothing it says.
var placing = map[string]bool{"cols": true, "since": true}

// unplaced are settings without those.
func unplaced(settings map[string]any) map[string]any {
	left := map[string]any{}
	for name, value := range settings {
		if !placing[name] {
			left[name] = value
		}
	}
	return left
}

// headAttr says of a cell that it is a header, or none, where it was made the
// other: a screen that made it anew would lose what someone else writes in it.
const headAttr = "head"

// asCell is a table's cell as it was read: a header, or none, as it is said to be.
func asCell(node Node) Node {
	said, ok := node.Attrs[headAttr].(bool)
	if !ok || node.Type != TableCell && node.Type != TableHeader {
		return node
	}
	node.Type, node.Attrs = TableCell, maps.Clone(node.Attrs)
	if said {
		node.Type = TableHeader
	}
	delete(node.Attrs, headAttr)
	return node
}

// mostSquares is how large a table is written with an empty cell wherever a
// wider or a higher one reaches: spans that make it larger are nobody's table.
const mostSquares = 100_000

// squares are a table's cells row by row, each at the first of the columns and
// the rows it covers, nil at the others and where there is none.
func squares(table Node) [][]*Node {
	if rows, ok := spread(table); ok {
		return rows
	}
	rows := make([][]*Node, len(table.Content))
	for i, row := range table.Content {
		for at := range row.Content {
			rows[i] = append(rows[i], &row.Content[at])
		}
	}
	return rows
}

func spread(table Node) (rows [][]*Node, ok bool) {
	rows = make([][]*Node, len(table.Content))
	covered := make([][]bool, len(table.Content))
	width, filled := 0, 0
	for top, row := range table.Content {
		left := 0
		for i := range row.Content {
			for left < len(covered[top]) && covered[top][left] {
				left++
			}
			wide := max(1, number(row.Content[i].Attrs["colspan"]))
			high := max(1, min(number(row.Content[i].Attrs["rowspan"]), len(rows)-top))
			if wide > mostSquares || filled+wide*high > mostSquares {
				return nil, false
			}
			filled += wide * high
			for at := top; at < top+high; at++ {
				if more := left + wide - len(covered[at]); more > 0 {
					covered[at], rows[at] = append(covered[at], make([]bool, more)...), append(rows[at], make([]*Node, more)...)
				}
				for column := left; column < left+wide; column++ {
					covered[at][column] = true
				}
			}
			rows[top][left] = &row.Content[i]
			left += wide
			width = max(width, left)
		}
	}
	if width*len(rows) > mostSquares {
		return nil, false
	}
	for i := range rows {
		rows[i] = append(rows[i], make([]*Node, width-len(rows[i]))...)
	}
	return rows, true
}

// lineBreak is what parts a cell's lines, where it is but words of them.
var lineBreak = regexp.MustCompile(`(?i)(\\<br\s*/?)>`)

// InCell is Markdown as a table's cell has it, but for its lines' ends.
func InCell(words string) string {
	return strings.ReplaceAll(lineBreak.ReplaceAllString(words, `$1\>`), "|", `\|`)
}

// tableText writes a table as Markdown, whose cells are all of one column and
// one row: where a wider or a higher one reaches stand empty ones, so that
// each is under its column.
func tableText(table Node) string {
	lines := []string{}
	for i, row := range squares(table) {
		cells := []string{}
		for _, cell := range row {
			parts := []string{}
			if cell != nil {
				for _, block := range cell.Content {
					parts = append(parts, strings.ReplaceAll(InCell(blockText(block)), "\n", "<br>"))
				}
			}
			cells = append(cells, strings.Join(parts, "<br>"))
		}
		lines = append(lines, "| "+strings.Join(cells, " | ")+" |")
		if i == 0 {
			lines = append(lines, "|"+strings.Repeat(" --- |", len(cells)))
		}
	}
	return strings.Join(lines, "\n")
}

var (
	cellBreak = regexp.MustCompile(`(?i)(\\*)<br\s*/?>`)
	// A list's line with nothing in it, and the blank line after it, which
	// would end the list before what stands under it.
	emptyItem = regexp.MustCompile(`(?m)^([ \t]*(?:[-*+]|\d{1,9}[.)])[ \t]*\n)\n`)
)

// cellLines has a cell's text on lines: a <br> parts blocks, but one after a backslash the lines of one — and in code it
// is the code's.
func cellLines(source string) string {
	parted := func(words string) string {
		return cellBreak.ReplaceAllStringFunc(words, func(found string) string {
			slashes := found[:strings.IndexByte(found, '<')]
			if len(slashes)%2 == 1 {
				return slashes + "\n"
			}
			return slashes + "\n\n"
		})
	}
	// Code ends at as many backquotes as it begins with: where such a run is
	// last.
	run := func(at int) (end int) {
		for end = at; end < len(source) && source[end] == '`'; end++ {
		}
		return end
	}
	last := map[int]int{}
	for at := 0; at < len(source); at++ {
		if end := run(at); end > at {
			last[end-at] = at
			at = end
		}
	}
	var lines strings.Builder
	from := 0
	for at := 0; at < len(source); {
		end := run(at)
		switch signs := end - at; {
		case source[at] == '\\':
			at += 2
		case signs == 0:
			at++
		case last[signs] <= at:
			at = end
		default:
			lines.WriteString(parted(source[from:at]))
			from, at = at, end
			for close := 0; close != signs; {
				for source[at] != '`' {
					at++
				}
				end = run(at)
				close, at = end-at, end
			}
			lines.WriteString(source[from:at])
			from = at
		}
	}
	lines.WriteString(parted(source[from:]))
	return emptyItem.ReplaceAllString(lines.String(), "$1")
}

// apartAt stands around the number of what a page has apart from its Markdown,
// where it is to have it.
const apartAt = "\ue003"

var apartPlace = regexp.MustCompile(`(<p>)?` + apartAt + `(\d+)` + apartAt + `(</p>\n?)?`)

// apartHTML is a block Markdown has no words for: a table, whose cells may be
// of several columns, rows or blocks; a callout or columns, which are the
// canvas's own (named in a page as the screens' schema.ts names them).
func apartHTML(block Node, page func(markdown string) (string, error)) (string, error) {
	switch block.Type {
	case Callout:
		inside, err := HTML(block.Content, page)
		return "<div data-callout=\"\">\n" + inside + "</div>\n", err
	case Columns:
		var written strings.Builder
		written.WriteString("<div data-columns=\"\">\n")
		for _, column := range block.Content {
			inside, err := HTML(column.Content, page)
			if err != nil {
				return "", err
			}
			written.WriteString("<div data-column=\"\">\n" + inside + "</div>\n")
		}
		written.WriteString("</div>\n")
		return written.String(), nil
	}
	return tableHTML(block, page)
}

// tableHTML is a table as a page has it: its cells as wide and as high as they
// are, headers where they are, and in each the blocks it holds.
func tableHTML(table Node, page func(markdown string) (string, error)) (string, error) {
	var written strings.Builder
	written.WriteString("<table>\n")
	head := headed(table)
	for i, row := range table.Content {
		switch {
		case i == 0 && head:
			written.WriteString("<thead>\n")
		case i == 0 || i == 1 && head:
			written.WriteString("<tbody>\n")
		}
		written.WriteString("<tr>\n")
		for _, cell := range row.Content {
			made, err := cellHTML(cell, page)
			if err != nil {
				return "", err
			}
			written.WriteString(made)
		}
		written.WriteString("</tr>\n")
		if i == 0 && head {
			written.WriteString("</thead>\n")
		} else if i == len(table.Content)-1 {
			written.WriteString("</tbody>\n")
		}
	}
	written.WriteString("</table>\n")
	return written.String(), nil
}

func cellHTML(cell Node, page func(markdown string) (string, error)) (string, error) {
	inside, err := HTML(cell.Content, page)
	if err != nil {
		return "", err
	}
	inside = strings.TrimSpace(inside)
	if line, one := strings.CutPrefix(inside, "<p>"); one && strings.Count(inside, "<p>") == 1 && strings.HasSuffix(line, "</p>") {
		inside = strings.TrimSuffix(line, "</p>")
	}
	kind, spans := "td", ""
	if cell.Type == TableHeader {
		kind = "th"
	}
	for _, span := range []string{"colspan", "rowspan"} {
		if over := number(cell.Attrs[span]); over > 1 {
			spans += " " + span + `="` + strconv.Itoa(over) + `"`
		}
	}
	return "<" + kind + spans + ">" + inside + "</" + kind + ">\n", nil
}

// SetHeaders makes a table's first row, and its first column, headers or none:
// its other cells are none.
func SetHeaders(table Node, row, column bool) {
	for top := range table.Content {
		cells := table.Content[top].Content
		for left := range cells {
			cells[left].Type = TableCell
			if row && top == 0 || column && left == 0 {
				cells[left].Type = TableHeader
			}
		}
	}
}

// headed is whether a table's first row is its header, with none of its cells
// reaching into the rows under it.
func headed(table Node) bool {
	if len(table.Content) == 0 || len(table.Content[0].Content) == 0 {
		return false
	}
	for _, cell := range table.Content[0].Content {
		if cell.Type != TableHeader || number(cell.Attrs["rowspan"]) > 1 {
			return false
		}
	}
	return true
}
