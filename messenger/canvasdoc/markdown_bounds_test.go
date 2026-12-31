package canvasdoc

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

// Markdown written to be heavy is read in time proportional to it, or
// refused for why, never taking the server's memory or stack: ::: blocks
// nested ten thousand deep, lists two thousand deep, a paragraph of a
// hundred thousand lines, tables whose rows say none of the many cells they
// have, one or a thousand of them; a column within a column, and one standing
// alone, are refused as the screens can't hold them.
func TestMarkdownBounds(t *testing.T) {
	for name, given := range map[string]struct {
		source  string
		refused string
	}{
		"nested blocks":      {strings.Repeat(":::column\n", 10_000) + strings.Repeat(":::\n", 10_000), "a column stands in a layout"},
		"nested layouts":     {strings.Repeat(":::layout\n:::column\n", 5_000) + strings.Repeat(":::\n", 10_000), "within column"},
		"deep lists":         {strings.Repeat("+ ", 2_000) + "x", "deep"},
		"a long paragraph":   {strings.Repeat("word\n", 100_000), ""},
		"a large table":      {"|a|b|\n|-|-|\n" + strings.Repeat("|x|y|\n", 5_000), ""},
		"a table too large":  {"|a|b|\n|-|-|\n" + strings.Repeat("|x|y|\n", 130_000), "line 1: a canvas has at most 500000 blocks"},
		"a wide table":       {"x\n\n|a|\n" + strings.Repeat("|-", 5_000) + "|\n" + strings.Repeat("x\n", 100_000), "line 3: a canvas has at most 500000 blocks"},
		"wide tables":        {strings.Repeat("|a|\n"+strings.Repeat("|-", 100)+"|\n"+strings.Repeat("x\n", 100)+"\n", 1_000), "a canvas has at most 500000 blocks"},
		"a column in column": {":::layout\n:::column\n:::column\nx\n:::\n:::\n:::\n", "within column"},
		"a column alone":     {":::column\nx\n:::\n", "a column stands in a layout"},
		"a long rule":        {strings.Repeat("- ", 40) + "\n\nwords", ""},
		"markers as code":    {"```\n" + strings.Repeat("+ ", 40) + "\n```", ""},
		"one-line lists":     {strings.Repeat("+ ", 500_000) + "x", "deep"},
	} {
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		start := time.Now()
		_, err := FromMarkdown(given.source, Places{})
		took := time.Since(start)
		runtime.ReadMemStats(&after)
		grew := int64(after.TotalAlloc - before.TotalAlloc)
		switch {
		case given.refused == "" && err != nil:
			t.Errorf("%s: refused: %v", name, err)
		case given.refused != "" && (err == nil || !strings.Contains(err.Error(), given.refused)):
			t.Errorf("%s: %v, want %q", name, err, given.refused)
		case took > 2*time.Second:
			t.Errorf("%s took %v", name, took)
		case grew > 200*int64(len(given.source))+(64<<20):
			t.Errorf("%s took %d MB for %d KB", name, grew>>20, len(given.source)>>10)
		}
	}
}
