package canvasdoc

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Markdown writes a canvas's blocks as the Markdown FromMarkdown reads.
func Markdown(blocks []Node) string {
	return strings.TrimRight(blocksText(blocks), "\n") + "\n"
}

func blocksText(blocks []Node) string {
	parts := []string{}
	for _, block := range blocks {
		parts = append(parts, blockText(block))
	}
	return strings.Join(parts, "\n\n")
}

func blockText(block Node) string {
	switch block.Type {
	case Heading:
		return strings.Repeat("#", max(1, min(level(block), 3))) + " " + lineText(block.Content)
	case BulletList, OrderedList, TaskList:
		return listText(block)
	case Quote:
		return prefixed(blocksText(block.Content), "> ", "> ")
	case Callout:
		return "::: {.callout}\n" + blocksText(block.Content) + "\n:::"
	case Columns:
		parts := []string{"::: {.layout}"}
		for _, column := range block.Content {
			parts = append(parts, "::: {.column}\n"+blocksText(column.Content)+"\n:::")
		}
		return strings.Join(append(parts, ":::"), "\n")
	case Code:
		words := codeText(block.Content)
		fence := "```"
		for strings.Contains(words, fence) {
			fence += "`"
		}
		return fence + block.Attr("language") + "\n" + words + "\n" + fence
	case Rule:
		return "---"
	case Table:
		return tableText(block)
	case Image:
		address := block.Attr("file")
		if address == "" {
			address = block.Attr("src")
		}
		return "![" + Escaped(block.Attr("alt")) + "](" + address + ")"
	case File:
		return "![](" + block.Attr("file") + ")"
	case UserCard:
		return "![](@" + block.Attr("user") + ")"
	case Message:
		return "![](#" + block.Attr("channel") + "/" + block.Attr("ts") + ")"
	case Bookmark:
		return "![](" + block.Attr("url") + ")"
	case Placeholder:
		return "![" + Escaped(block.Attr("title")) + "](canvas_placeholder:" + block.Attr("kind") + ")"
	}
	return wordsText(block.Content)
}

// begins is what a line of words may begin with that would make it something
// else: a heading, a quote, a list's line, a ::: block — or, of nothing but
// such signs, what makes a table or a heading of the line over it. What comes
// before the sign that does is kept apart.
var begins = regexp.MustCompile(`^(?:(\d{1,9})[.)](?:\s|$)|([ \t|:]+)-[ \t|:-]*$|[#>+-]|:::|=+[ \t]*$)`)

// LineOfWords keeps a line of Markdown words, whatever it begins with. The
// blanks it begins with are none of them, in Markdown: four would make it
// code.
func LineOfWords(line string) string {
	line = strings.TrimLeft(line, " \t")
	found := begins.FindStringSubmatchIndex(line)
	if found == nil {
		return line
	}
	sign := max(found[3], found[5], 0)
	return line[:sign] + `\` + line[sign:]
}

// wordsText writes a paragraph's parts, or a list line's.
func wordsText(parts []Node) string {
	lines := strings.Split(lineText(parts), "\n")
	for i, line := range lines {
		lines[i] = LineOfWords(line)
	}
	return strings.Join(lines, "\n")
}

// listText writes a list, a line to each of its items.
func listText(list Node) string {
	lines := []string{}
	number := 1
	if start, err := strconv.Atoi(fmt.Sprint(list.Attrs["start"])); err == nil {
		number = start
	}
	for _, item := range list.Content {
		mark := "- "
		switch {
		case list.Type == OrderedList:
			mark = strconv.Itoa(number) + ". "
			number++
		case list.Type == TaskList && item.Attrs["checked"] == true:
			mark = "- [x] "
		case list.Type == TaskList:
			mark = "- [ ] "
		}
		inside := []string{}
		for _, part := range item.Content {
			switch part.Type {
			case BulletList, OrderedList, TaskList:
				inside = append(inside, listText(part))
			default:
				inside = append(inside, wordsText(part.Content))
			}
		}
		indent := "  "
		if list.Type == OrderedList {
			indent = "   "
		}
		lines = append(lines, prefixed(strings.Join(inside, "\n"), mark, indent))
	}
	return strings.Join(lines, "\n")
}

// prefixed puts first before a text's first line and rest before the others.
func prefixed(words, first, rest string) string {
	lines := strings.Split(words, "\n")
	for i := range lines {
		if i == 0 {
			lines[i] = strings.TrimRight(first+lines[i], " ")
		} else if lines[i] != "" || strings.TrimSpace(rest) != "" {
			lines[i] = strings.TrimRight(rest+lines[i], " ")
		}
	}
	return strings.Join(lines, "\n")
}

// formats in the order Markdown opens them, the outermost first.
var formats = []struct{ name, open, end string }{{Bold, "**", "**"}, {Italic, "_", "_"}, {Strike, "~~", "~~"}}

// LineBreak is what breaks a line of Markdown within its block: a backslash,
// a blank before it where the line ends in one, whose break isn't read
// otherwise.
func LineBreak(line string) string {
	if strings.HasSuffix(line, `\`) {
		return " \\\n"
	}
	return "\\\n"
}

// lineText writes a line's parts. A format's signs stand right against the
// words they hold, so blanks at its ends go outside of them.
func lineText(parts []Node) string {
	var line strings.Builder
	for _, part := range parts {
		switch part.Type {
		case Text:
			line.WriteString(formatted(part))
		case Break:
			line.WriteString(LineBreak(line.String()))
		case User:
			line.WriteString("<@" + part.Attr("user") + ">")
		case Channel:
			line.WriteString("<#" + part.Attr("channel") + ">")
		case Emoji:
			line.WriteString(":" + part.Attr("name") + ":")
		case Date:
			line.WriteString("![](slack_date:" + part.Attr("date") + ")")
		case Variable:
			line.WriteString("![" + Escaped(part.Attr("name")) + "](canvas_variable:" + part.Attr("kind") + ")")
		case Given:
			line.WriteString("![](" + part.Attr("file") + ")")
		}
	}
	return line.String()
}

func formatted(part Node) string {
	words := part.Text
	if _, span := part.Marks[Span]; span {
		return InCode(words)
	}
	inner := strings.TrimSpace(words)
	if inner == "" || len(part.Marks) == 0 {
		return Escaped(words)
	}
	before, after, _ := strings.Cut(words, inner)
	inner = Escaped(inner)
	if link, ok := part.Marks[Link]; ok {
		if href, _ := link["href"].(string); href != "" {
			inner = "[" + inner + "](" + href + ")"
		}
	}
	for i := len(formats) - 1; i >= 0; i-- {
		if _, ok := part.Marks[formats[i].name]; ok {
			inner = formats[i].open + inner + formats[i].end
		}
	}
	return before + inner + after
}

// spelled is a sign written by its name or number, as HTML does: "&amp;".
var spelled = regexp.MustCompile(`^&(?:#\d{1,7}|#[xX][0-9a-fA-F]{1,6}|[a-zA-Z][a-zA-Z0-9]*);`)

// InCode writes words as code within a line.
func InCode(words string) string {
	fence := "`"
	for strings.Contains(words, fence) {
		fence += "`"
	}
	// A blank at each end is none of the code's: one that ends in a backquote,
	// or in blanks of its own, has them.
	if strings.Trim(words, " ") != "" && (strings.Trim(words, "`") != words || strings.HasPrefix(words, " ") && strings.HasSuffix(words, " ")) {
		words = " " + words + " "
	}
	return fence + words + fence
}

// Escaped keeps a text's signs from being read as Markdown.
func Escaped(words string) string {
	var line strings.Builder
	for i, r := range words {
		if strings.ContainsRune("\\`*_[]~<", r) || (strings.ContainsRune("#>+-", r) && i == 0) || (r == '&' && spelled.MatchString(words[i:])) {
			line.WriteByte('\\')
		}
		line.WriteRune(r)
	}
	return line.String()
}

// Words are a canvas's words alone, a line to each block, for search and
// for a card's first lines.
func Words(blocks []Node) string {
	lines := []string{}
	var gather func(blocks []Node)
	gather = func(blocks []Node) {
		for _, block := range blocks {
			line, inline := "", false
			for _, part := range block.Content {
				switch part.Type {
				case Text:
					line, inline = line+part.Text, true
				case Break:
					line, inline = line+"\n", true
				case User:
					line, inline = line+"<@"+part.Attr("user")+">", true
				case Channel:
					line, inline = line+"<#"+part.Attr("channel")+">", true
				case Emoji:
					line, inline = line+":"+part.Attr("name")+":", true
				case Date:
					line, inline = line+part.Attr("date"), true
				case Variable:
					line, inline = line+"{{"+part.Attr("name")+"}}", true
				case Given:
					// Named by its ID alone here: its name is its own.
					inline = true
				}
			}
			switch {
			case inline:
				lines = append(lines, line)
			case block.Type == Image && block.Attr("alt") != "":
				lines = append(lines, block.Attr("alt"))
			default:
				gather(block.Content)
			}
		}
	}
	gather(blocks)
	return strings.Join(lines, "\n")
}

// TitleText is a title's line as plain text, its emoji by their names.
func TitleText(title []Node) string {
	return strings.TrimSpace(Words([]Node{{Type: Title, Content: title}}))
}
