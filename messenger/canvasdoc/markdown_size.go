package canvasdoc

import (
	"bytes"
	"regexp"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// A canvas made of Markdown is as large as one made on a screen may be:
// MostParts blocks and lines of words, its tables' cells among them. So a
// table told in Markdown may be written back, however many cells it has.

// tooLarge refuses Markdown of more than that.
func tooLarge(line int) error {
	return badAt(line, "a canvas has at most %d blocks and lines of words", MostParts)
}

// partsOf is how many of them some blocks are (Measure): the words that
// stand together in a line are one.
func partsOf(blocks []Node) int {
	parts, words := 0, false
	for _, block := range blocks {
		if block.Type != Text {
			parts += 1 + partsOf(block.Content)
		} else if !words {
			parts++
		}
		words = block.Type == Text
	}
	return parts
}

// delimiters is the line under a table's first row, which says how many
// columns it has.
var delimiters = regexp.MustCompile(`^[ \t]*\|?(?:[ \t]*:?-+:?[ \t]*\|)*[ \t]*:?-+:?[ \t]*\|?[ \t]*\n?$`)

// tableSizes counts a table's cells before they are made: every row has as
// many as the first, those it doesn't say made empty, so a short text may ask
// for more of them than a server's memory holds. Past what a canvas may have,
// no table is made and the page says at which line (tooLarge). A cell is two
// parts at the least, itself and its line.
type tableSizes struct{}

var pageRead = parser.NewContextKey()

func (tableSizes) Extend(reads goldmark.Markdown) {
	// Before the tables are made (extension.Table's 200).
	reads.Parser().AddOptions(parser.WithParagraphTransformers(util.Prioritized(tableSizes{}, 150)))
}

func (tableSizes) Transform(paragraph *ast.Paragraph, from text.Reader, read parser.Context) {
	p, _ := read.Get(pageRead).(*page)
	lines := paragraph.Lines()
	if p == nil {
		return
	}
	for i := 1; i < lines.Len() && p.over == 0; i++ {
		under := lines.At(i)
		line := under.Value(from.Source())
		if bytes.IndexByte(line, '-') < 0 || !delimiters.Match(line) {
			continue
		}
		columns := bytes.Count(bytes.Trim(line, " \t\n|"), []byte("|")) + 1
		if p.cells += columns * (lines.Len() - i); 2*p.cells > MostParts {
			p.over = p.line(paragraph)
		}
		break
	}
	if p.over > 0 {
		lines.SetSliced(0, min(1, lines.Len()))
	}
}
