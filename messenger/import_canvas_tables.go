package messenger

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"

	"leafen.org/leafen/leafen-messenger/messenger/canvasdoc"
)

// canvasTable is what of a table Markdown has no words for: whether its first
// row, and its first column, are headers.
type canvasTable struct{ row, column bool }

// errTooManyCells refuses a canvas whose tables have more cells than a canvas
// may have.
var errTooManyCells = errors.New("more cells of tables than a canvas has")

// table writes a table, a line to each of its rows: a cell of several rows or
// columns at the first of them, with nothing at the others. Every row is
// written as wide as the widest, so a short page may ask for more cells than
// memory holds: they are counted before they are written.
func (w *canvasWriter) table(table *html.Node) {
	if w.tooMany {
		return
	}
	// A table's name, which one here has no place for, is a line over it.
	for part := table.FirstChild; part != nil; part = part.NextSibling {
		if part.Data == "caption" {
			w.blocks(part, "")
		}
	}
	rows := tableRows(table)
	width := 0
	written, kept := [][]string{}, canvasTable{row: true, column: true}
	// How many rows more a cell above reaches down, by column.
	reach := []int{}
	for at, row := range rows {
		line := []string{}
		skip := func() {
			for len(line) < len(reach) && reach[len(line)] > 0 {
				reach[len(line)]--
				line = append(line, "")
			}
		}
		for _, cell := range row {
			skip()
			head := cell.Data == "th"
			kept.row = kept.row && (at > 0 || head)
			kept.column = kept.column && (len(line) > 0 || head)
			words := w.cellWords(cell)
			for wide := spanOf(cell, "colspan"); wide > 0 && len(line) <= canvasdoc.MostParts; wide-- {
				for len(reach) <= len(line) {
					reach = append(reach, 0)
				}
				reach[len(line)] = min(spanOf(cell, "rowspan"), len(rows)-at) - 1
				line, words = append(line, words), ""
			}
		}
		skip()
		width = max(width, len(line))
		written = append(written, line)
		// Each is two parts of a canvas at the least, itself and its line.
		if w.tooMany = 2*(w.squares+width*len(written)) > canvasdoc.MostParts; w.tooMany {
			return
		}
	}
	w.squares += width * len(written)
	if width == 0 {
		return
	}
	w.tables = append(w.tables, kept)
	for at, line := range written {
		w.out.WriteString("| " + strings.Join(append(line, slices.Repeat([]string{""}, width-len(line))...), " | ") + " |\n")
		if at == 0 {
			w.out.WriteString("|" + strings.Repeat(" --- |", width) + "\n")
		}
	}
	w.out.WriteString("\n")
}

// cellWords is what a cell holds, its lines parted as a table's are.
func (w *canvasWriter) cellWords(cell *html.Node) string {
	inside := &canvasWriter{here: w.here, cell: true}
	inside.blocks(cell, "")
	lines := []string{}
	for _, line := range strings.Split(strings.TrimSpace(inside.out.String()), "\n") {
		if line != "" {
			lines = append(lines, canvasdoc.InCell(line))
		}
	}
	return strings.Join(lines, "<br>")
}

// tableRows are a table's rows, each its cells; a table within a cell has its
// own.
func tableRows(table *html.Node) [][]*html.Node {
	rows := [][]*html.Node{}
	for part := table.FirstChild; part != nil; part = part.NextSibling {
		switch part.Data {
		case "thead", "tbody", "tfoot":
			rows = append(rows, tableRows(part)...)
		case "tr":
			cells := []*html.Node{}
			for cell := part.FirstChild; cell != nil; cell = cell.NextSibling {
				if cell.Data == "td" || cell.Data == "th" {
					cells = append(cells, cell)
				}
			}
			rows = append(rows, cells)
		}
	}
	return rows
}

// spanOf is how many rows or columns a cell is of.
func spanOf(cell *html.Node, name string) int {
	for _, attr := range cell.Attr {
		if attr.Key == name {
			over, _ := strconv.Atoi(attr.Val)
			return max(1, min(over, 1000))
		}
	}
	return 1
}
