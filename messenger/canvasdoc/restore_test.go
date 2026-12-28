package canvasdoc

import (
	"math/rand/v2"
	"testing"

	"github.com/reearth/ygo/crdt"
)

func line(id, words string, marks map[string]map[string]any) Node {
	one := Node{Type: Paragraph, Attrs: map[string]any{"id": id}}
	if words != "" {
		one.Content = []Node{{Type: Text, Text: words, Marks: marks}}
	}
	return one
}

func item(id, words string, within ...Node) Node {
	return Node{Type: ListItem, Attrs: map[string]any{"id": id}, Content: append([]Node{{Type: Paragraph, Attrs: map[string]any{"id": id + "-line"}, Content: []Node{{Type: Text, Text: words}}}}, within...)}
}

func bullets(id string, items ...Node) Node {
	return Node{Type: BulletList, Attrs: map[string]any{"id": id}, Content: items}
}

// Whatever was done to a canvas since a version of it, putting the version
// back has it say just what it said then.
func TestAVersionPutBackIsWhatItWas(t *testing.T) {
	bold := map[string]map[string]any{"bold": {}}
	pool := []Node{line("a", "the first line", nil), line("b", "one that is bold", bold), bullets("c", item("c1", "one", bullets("d", item("d1", "within"))), item("c2", "two")),
		line("e", "", nil), {Type: Quote, Attrs: map[string]any{"id": "f"}, Content: []Node{line("g", "quoted 😀 words", nil)}}, line("h", "the last line", nil)}
	other := []Node{line("a", "the very first line, longer", nil), line("b", "one that is bold", nil), bullets("c", item("c2", "two and more"), item("c3", "three")),
		line("e", "no longer empty", nil), {Type: Quote, Attrs: map[string]any{"id": "f"}, Content: []Node{line("g", "quoted 😁 words", nil), line("i", "more", nil)}}, line("j", "new", nil)}
	chosen := func(random *rand.Rand) []Node {
		some := []Node{}
		for at := range pool {
			if one := random.IntN(4); one == 1 {
				some = append(some, pool[at])
			} else if one > 1 {
				some = append(some, other[at])
			}
		}
		random.Shuffle(len(some), func(i, j int) {
			if random.IntN(3) == 0 {
				some[i], some[j] = some[j], some[i]
			}
		})
		return orLine(some)
	}
	for seed := range uint64(400) {
		random := rand.New(rand.NewPCG(seed, 7))
		was, now := chosen(random), chosen(random)
		canvas := sharedOf(t, now)
		if err := canvas.change(WithNames(canvas.doc, []Change{{Operation: "restore", Blocks: was}})[0]); err != nil {
			t.Fatal(err)
		}
		if read := canvas.blocks(t); !same(Node{Type: Quote, Content: read}, Node{Type: Quote, Content: was}) && was[0].Attr("id") != "" {
			t.Fatalf("seed %d: put back as\n%v\nfor\n%v\nover\n%v", seed, JSON(read), JSON(was), JSON(now))
		}
	}
}

// Someone writing in a line while the version is put back goes on in that line.
func TestAVersionPutBackLeavesWhoWritesInTheirLine(t *testing.T) {
	was := []Node{line("a", "first", nil), line("b", "second", nil), line("c", "last", nil)}
	canvas := sharedOf(t, []Node{line("a", "first", nil), line("b", "second, and more", nil), line("c", "last", nil), line("d", "added", nil)})
	theirs := crdt.New()
	if err := crdt.ApplyUpdateV1(theirs, crdt.EncodeStateAsUpdateV1(canvas.doc, nil), nil); err != nil {
		t.Fatal(err)
	}
	second := theirs.GetXmlFragment(Fragment).Children()[2].(*crdt.YXmlElement).Children()[0].(*crdt.YXmlText)
	theirs.Transact(func(txn *crdt.Transaction) { second.Insert(txn, second.Len(), " still", nil) })
	if err := canvas.change(WithNames(canvas.doc, []Change{{Operation: "restore", Blocks: was}})[0]); err != nil {
		t.Fatal(err)
	}
	if err := crdt.ApplyUpdateV1(canvas.doc, crdt.EncodeStateAsUpdateV1(theirs, nil), nil); err != nil {
		t.Fatal(err)
	}
	said := []string{}
	for _, block := range canvas.blocks(t) {
		said = append(said, Words([]Node{block}))
	}
	if len(said) != 3 || said[1] != "second still" {
		t.Errorf("put back while someone wrote in the second line, it says %q", said)
	}
}
