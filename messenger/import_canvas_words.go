package messenger

import (
	"io"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"

	"leafen.org/leafen/leafen-messenger/messenger/canvasdoc"
)

// A canvas of an export as Markdown: Slack gives its canvases as HTML (a
// canvas's download), headings, lines, lists and checklists, quotes, code,
// tables, and the people it names as controls; the canvas here is made of the
// Markdown (canvasdoc.FromMarkdown). Whatever else it holds comes as its
// words, and what is written in it stays words, whatever signs are in it.

// canvasPerson is a person a canvas's HTML names (@U…).
var canvasPerson = regexp.MustCompile(`^@([UW][A-Z0-9]+)$`)

// canvasBlocks is a canvas's HTML as blocks, the people it names as they are
// here (by the IDs the export has for them; one not here stays a name).
func canvasBlocks(page io.Reader, here func(id string) string) ([]canvasdoc.Node, error) {
	root, err := html.Parse(page)
	if err != nil {
		return nil, err
	}
	written := &canvasWriter{here: here}
	written.blocks(root, "")
	if written.tooMany {
		return nil, errTooManyCells
	}
	blocks, err := canvasdoc.FromMarkdown(strings.TrimSpace(written.out.String())+"\n", canvasdoc.Places{})
	if err != nil {
		return nil, err
	}
	// Markdown has every table's first row a header, and no column.
	tables := written.tables
	for _, block := range blocks {
		if block.Type == canvasdoc.Table && len(tables) > 0 {
			canvasdoc.SetHeaders(block, tables[0].row, tables[0].column)
			tables = tables[1:]
		}
	}
	return blocks, nil
}

type canvasWriter struct {
	out  strings.Builder
	here func(string) string
	// The headers of the tables written, how many cells they have, and whether
	// those are more than a canvas has.
	tables  []canvasTable
	squares int
	tooMany bool
	// Whether it is within a table's cell, which holds lines and lists alone,
	// and within code, whose signs are its own.
	cell, code bool
}

func classOf(node *html.Node) string {
	for _, attr := range node.Attr {
		if attr.Key == "class" {
			return attr.Val
		}
	}
	return ""
}

// inLine are the elements that stand within a line of words.
var inLine = map[string]bool{"a": true, "b": true, "code": true, "control": true, "del": true, "em": true, "i": true, "s": true,
	"span": true, "strike": true, "strong": true, "u": true}

// blocks writes a node's blocks, each line led by lead (a quote's). A quote
// holds lines and code alone, and a cell lines and lists: whatever else is in
// one comes as its words, as a block it can't hold would keep the whole canvas
// from being read.
func (w *canvasWriter) blocks(node *html.Node, lead string) {
	// Words with no block of their own, those beside each other a line.
	words := ""
	line := func() {
		w.words(lead, words)
		words = ""
	}
	defer line()
	within := w.cell || lead != ""
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.TextNode || inLine[child.Data] {
			words += w.inline(child)
			continue
		}
		line()
		if child.Type != html.ElementNode {
			continue
		}
		switch child.Data {
		case "h1", "h2", "h3", "h4", "h5", "h6":
			if within {
				w.words(lead, w.inline(child))
				continue
			}
			level := min(int(child.Data[1]-'0'), 3)
			w.line(lead, strings.Repeat("#", level)+" "+strings.ReplaceAll(w.inline(child), "\n", " "))
		case "p":
			w.words(lead, w.inline(child))
		case "ul", "ol":
			if lead != "" {
				w.blocks(child, lead)
				continue
			}
			w.list(child, "")
		case "blockquote":
			if within {
				w.blocks(child, lead)
				continue
			}
			w.blocks(child, "> ")
			w.out.WriteString("\n")
		case "table":
			if within {
				w.blocks(child, lead)
				continue
			}
			w.table(child)
		case "pre":
			if w.cell {
				for _, one := range strings.Split(textOf(child), "\n") {
					if strings.TrimSpace(one) != "" {
						w.line(lead, canvasdoc.InCode(one))
					}
				}
				continue
			}
			code := canvasdoc.Node{Type: canvasdoc.Code, Content: []canvasdoc.Node{{Type: canvasdoc.Text, Text: strings.TrimRight(textOf(child), "\n")}}}
			for _, one := range strings.Split(strings.TrimRight(canvasdoc.Markdown([]canvasdoc.Node{code}), "\n"), "\n") {
				w.out.WriteString(lead + one + "\n")
			}
			w.blank(lead)
		case "hr":
			if !within {
				w.line(lead, "---")
			}
		case "br":
		default:
			w.blocks(child, lead)
		}
	}
}

// list writes a list's items, a checklist's as tasks.
func (w *canvasWriter) list(list *html.Node, lead string) {
	tasks := strings.Contains(classOf(list), "checklist")
	number := 0
	for item := list.FirstChild; item != nil; item = item.NextSibling {
		if item.Type != html.ElementNode || item.Data != "li" {
			continue
		}
		number++
		mark := "- "
		if list.Data == "ol" {
			mark = strconv.Itoa(number) + ". "
		}
		// What stands in the item is under its words.
		under := lead + strings.Repeat(" ", len(mark))
		done, box := checkbox(item)
		if tasks || box {
			mark = "- [ ] "
			if done || strings.Contains(classOf(item), "checked") {
				mark = "- [x] "
			}
			under = lead + "  "
		}
		// The item's own words, then what is nested in it.
		words, nested := []string{}, []*html.Node{}
		for part := item.FirstChild; part != nil; part = part.NextSibling {
			if part.Type == html.ElementNode && (part.Data == "ul" || part.Data == "ol") {
				nested = append(nested, part)
				continue
			}
			words = append(words, w.inline(part))
		}
		w.out.WriteString(lead + mark + linesOfWords(under, strings.Join(words, "")) + "\n")
		for _, inner := range nested {
			w.list(inner, under)
		}
	}
	w.out.WriteString("\n")
}

// checkbox is whether a list's item is a task, as a page of our own export has
// one, and whether it is done.
func checkbox(item *html.Node) (done, box bool) {
	for part := item.FirstChild; part != nil && !box; part = part.NextSibling {
		if box = part.Data == "input" && part.Type == html.ElementNode; box {
			for _, attr := range part.Attr {
				done = done || attr.Key == "checked"
			}
		}
	}
	return done, box
}

// words writes a paragraph, whose words are words whatever they begin with.
func (w *canvasWriter) words(lead, words string) {
	w.line(lead, linesOfWords(lead, words))
}

// linesOfWords are words on the lines they break into, each but the first
// after lead.
func linesOfWords(lead, words string) string {
	written := ""
	for i, line := range strings.Split(strings.TrimSpace(words), "\n") {
		if i > 0 {
			written += canvasdoc.LineBreak(written) + lead
		}
		line = canvasdoc.LineOfWords(strings.TrimSpace(line))
		// A backslash that a blank was after would keep what comes next.
		if ends := len(line) - len(strings.TrimRight(line, `\`)); ends%2 == 1 {
			line += `\`
		}
		written += line
	}
	return written
}

// blank ends a block, in the quote it is in.
func (w *canvasWriter) blank(lead string) { w.out.WriteString(strings.TrimSpace(lead) + "\n") }

func (w *canvasWriter) line(lead, words string) {
	if strings.TrimSpace(words) == "" {
		return
	}
	w.out.WriteString(lead + strings.TrimSpace(words) + "\n")
	w.blank(lead)
}

// inline is a node's words with their marks.
func (w *canvasWriter) inline(node *html.Node) string {
	if node.Type == html.TextNode {
		words := strings.ReplaceAll(node.Data, "\n", " ")
		if w.code {
			return words
		}
		return escapedWords(words)
	}
	if node.Type != html.ElementNode {
		return ""
	}
	inner := func() string {
		words := ""
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			words += w.inline(child)
		}
		return words
	}
	switch node.Data {
	case "br":
		if w.code {
			return " "
		}
		return "\n"
	case "b", "strong":
		return wrap("**", inner())
	case "i", "em":
		return wrap("_", inner())
	case "s", "del", "strike":
		return wrap("~~", inner())
	case "code":
		if w.code {
			return inner()
		}
		w.code = true
		words := inner()
		w.code = false
		if strings.TrimSpace(words) == "" {
			return words
		}
		return canvasdoc.InCode(words)
	case "control":
		// A person it names, as they are here.
		words := strings.TrimSpace(textOf(node))
		if found := canvasPerson.FindStringSubmatch(words); found != nil {
			if id := w.here(found[1]); id != "" {
				return "<@" + id + ">"
			}
		}
		return escapedWords(words)
	case "a":
		words := inner()
		for _, attr := range node.Attr {
			if attr.Key == "href" && (strings.HasPrefix(attr.Val, "https://") || strings.HasPrefix(attr.Val, "http://")) {
				return "[" + words + "](" + attr.Val + ")"
			}
		}
		return words
	}
	return inner()
}

// webAddress is an address among words, which Markdown reads as one: its
// signs stay as they are.
var webAddress = regexp.MustCompile(`https?://[^\s<>]+`)

// escapedWords are words with no sign of theirs read as Markdown's.
func escapedWords(words string) string {
	var written strings.Builder
	from := 0
	for _, at := range webAddress.FindAllStringIndex(words, -1) {
		written.WriteString(canvasdoc.Escaped(words[from:at[0]]) + words[at[0]:at[1]])
		from = at[1]
	}
	written.WriteString(canvasdoc.Escaped(words[from:]))
	return written.String()
}

// wrap marks words, the spaces around them left outside.
func wrap(mark, words string) string {
	trimmed := strings.TrimSpace(words)
	if trimmed == "" {
		return words
	}
	start := words[:strings.Index(words, trimmed)]
	return start + mark + trimmed + mark + words[len(start)+len(trimmed):]
}

func textOf(node *html.Node) string {
	if node.Type == html.TextNode {
		return node.Data
	}
	words := ""
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		words += textOf(child)
	}
	return words
}
