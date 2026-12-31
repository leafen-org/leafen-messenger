package canvasdoc

import (
	"encoding/json"
	"testing"
)

// What a canvas may have goes as JSON and comes back as it was, what Markdown
// has no words for too; what the editor has no place for is left out, and no
// block is left as it can't open one.
func TestFromJSON(t *testing.T) {
	for _, kept := range []string{
		`[{"type":"paragraph"},{"content":[{"text":"a  ","type":"text"}],"type":"paragraph"},{"type":"paragraph"}]`,
		`[{"content":[{"marks":[{"attrs":{},"type":"bold"},{"attrs":{"href":"https://a.test/"},"type":"link"},{"attrs":{},"type":"underline"}],"text":"x","type":"text"},{"type":"hardBreak"},{"attrs":{"user":"U1"},"type":"mention"}],"type":"paragraph"}]`,
		`[{"content":[{"content":[{"attrs":{"colwidth":[200]},"content":[{"content":[{"text":"1","type":"text"}],"type":"paragraph"}],"type":"tableHeader"},{"attrs":{"colspan":2,"rowspan":1},"content":[{"type":"paragraph"},{"type":"paragraph"}],"type":"tableCell"}],"type":"tableRow"}],"type":"table"}]`,
		`[{"attrs":{"level":2},"content":[{"text":"h","type":"text"}],"type":"heading"},{"attrs":{"start":3},"content":[{"content":[{"type":"paragraph"},{"content":[{"attrs":{"checked":true},"content":[{"type":"paragraph"}],"type":"taskItem"}],"type":"taskList"}],"type":"listItem"}],"type":"orderedList"}]`,
		`[{"content":[{"content":[{"attrs":{"alt":"a","file":"F1","width":300},"type":"image"}],"type":"column"},{"content":[{"type":"paragraph"}],"type":"column"}],"type":"columns"},{"type":"horizontalRule"},{"attrs":{"language":"go"},"content":[{"text":"a\n\n b","type":"text"}],"type":"codeBlock"}]`,
	} {
		blocks, err := FromJSON(json.RawMessage(kept))
		if err != nil {
			t.Fatal(err)
		}
		if again, _ := json.Marshal(JSON(blocks)); string(again) != kept {
			t.Errorf("read as %s, not %s", again, kept)
		}
		state, err := New(Canvas{Blocks: blocks})
		if err != nil {
			t.Fatal(err)
		}
		read, err := Read(state)
		if err != nil {
			t.Fatal(err)
		}
		if again, _ := json.Marshal(JSON(Fresh(read.Blocks))); string(again) != kept {
			t.Errorf("kept as %s, not %s", again, kept)
		}
	}
	for given, want := range map[string]string{
		`[{"type":"script","text":"x"},{"type":"paragraph","attrs":{"onload":"x","id":"p1"},"content":[{"type":"table"},{"type":"text","text":"a","marks":[{"type":"blink"}]}]}]`: `[{"content":[{"text":"a","type":"text"}],"type":"paragraph"}]`,
		`[{"type":"text","text":"loose"},{"type":"tableRow"},{"type":"table","content":[{"type":"paragraph"}]}]`:                                                                  `[{"content":[{"text":"loose","type":"text"}],"type":"paragraph"}]`,
		`[{"type":"bulletList","content":[{"type":"listItem","content":[{"type":"bulletList"}]}]},{"type":"callout"}]`:                                                            `[{"content":[{"content":[{"type":"paragraph"}],"type":"listItem"}],"type":"bulletList"},{"content":[{"type":"paragraph"}],"type":"callout"}]`,
		`[{"type":"heading","attrs":{"level":9}},{"type":"image","attrs":{"width":-1,"src":7}}]`:                                                                                  `[{"type":"heading"},{"type":"image"}]`,
	} {
		blocks, err := FromJSON(json.RawMessage(given))
		if again, _ := json.Marshal(JSON(blocks)); err != nil || string(again) != want {
			t.Errorf("%s is read as %s, not %s (%v)", given, again, want, err)
		}
	}
	for _, none := range []string{`{}`, `"x"`, `[1]`, `not`} {
		if _, err := FromJSON(json.RawMessage(none)); err == nil {
			t.Errorf("%s is read", none)
		}
	}
}
