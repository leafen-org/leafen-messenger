package canvasdoc

import (
	"bytes"
	"encoding/json"
	"reflect"
	"unicode/utf16"

	"github.com/reearth/ygo/crdt"
)

// restore has what a parent holds, from a place on, stand as an earlier
// version has it (blocks), by changing no more than differs from how it stands
// (stands, read before the transaction): a block still there as it was stays,
// and of a line still there only the words that differ go — so someone writing
// in it meanwhile goes on where they are, and not wherever a canvas put in anew
// leaves them.
func restore(parent *crdt.YXmlFragment, txn *crdt.Transaction, at int, stands, blocks []Node) {
	now := []*crdt.YXmlElement{}
	for _, child := range parent.Children()[at:] {
		if block, ok := child.(*crdt.YXmlElement); ok {
			now = append(now, block)
		}
	}
	if len(now) != len(stands) || parent.Len() != at+len(now) {
		// Not blocks alone, as no canvas is written: it is put in anew.
		parent.Delete(txn, at, parent.Len()-at)
		insert(txn, parent, at, blocks)
		return
	}
	places := map[string]int{}
	for i, block := range stands {
		places[block.Attr("id")] = i
	}
	next, coming := 0, []Node{}
	put := func(until int) {
		if until > next {
			parent.Delete(txn, at, until-next)
		}
		insert(txn, parent, at, coming)
		at, next, coming = at+len(coming), until, []Node{}
	}
	for _, block := range blocks {
		found, ok := places[block.Attr("id")]
		if block.Attr("id") == "" {
			// One with no ID (a table's row, a cell) is known by its place alone.
			found, ok = next+len(coming), next+len(coming) < len(now)
		}
		if !ok || found < next || !restored(now[found], txn, stands[found], block) {
			coming = append(coming, block)
			continue
		}
		put(found)
		at, next = at+1, found+1
	}
	put(len(now))
}

// restored has a block stand as an earlier version has it, false for one that
// is of another kind or set otherwise, which is put in anew.
func restored(now *crdt.YXmlElement, txn *crdt.Transaction, stands, block Node) bool {
	stands, block = asKept(stands), asKept(block)
	if same(stands, block) {
		return true
	}
	if stands.Type != block.Type || !same(Node{Attrs: unplaced(stands.Attrs)}, Node{Attrs: unplaced(block.Attrs)}) || block.Type == Code {
		return false
	}
	for name := range placing {
		if stood, value := stands.Attrs[name], block.Attrs[name]; value == nil && stood != nil {
			now.DeleteAttribute(txn, name)
		} else if value != nil && !reflect.DeepEqual(value, stood) {
			now.SetAttributeValue(txn, name, value)
		}
	}
	if block.Type != Paragraph && block.Type != Heading {
		if len(block.Content) == 0 {
			return false
		}
		restore(&now.YXmlFragment, txn, 0, stands.Content, block.Content)
		return true
	}
	if children := now.Children(); len(children) == 1 && plain(stands) && plain(block) {
		if words, ok := children[0].(*crdt.YXmlText); ok {
			reword(words, txn, saying(stands), saying(block))
			return true
		}
	}
	now.Delete(txn, 0, now.Len())
	insertMade(now.Insert, txn, 0, inside(txn, block))
	return true
}

// reword changes the part of some words that differs from others.
func reword(text *crdt.YXmlText, txn *crdt.Transaction, from, to string) {
	was, is := utf16.Encode([]rune(from)), utf16.Encode([]rune(to))
	start, end := 0, 0
	for start < len(was) && start < len(is) && was[start] == is[start] {
		start++
	}
	// Never between the two halves of one letter.
	if start > 0 && utf16.IsSurrogate(rune(was[start-1])) && was[start-1] < 0xdc00 {
		start--
	}
	for end < len(was)-start && end < len(is)-start && was[len(was)-1-end] == is[len(is)-1-end] {
		end++
	}
	if end > 0 && utf16.IsSurrogate(rune(was[len(was)-end])) && was[len(was)-end] >= 0xdc00 {
		end--
	}
	if gone := len(was) - start - end; gone > 0 {
		text.Delete(txn, start, gone)
	}
	if come := is[start : len(is)-end]; len(come) > 0 {
		text.Insert(txn, start, string(utf16.Decode(come)), nil)
	}
}

// plain is a line of words alone, in no format.
func plain(line Node) bool {
	for _, part := range line.Content {
		if part.Type != Text || len(part.Marks) > 0 {
			return false
		}
	}
	return true
}

// saying is what a plain line says.
func saying(line Node) string {
	words := ""
	for _, part := range line.Content {
		words += part.Text
	}
	return words
}

// same is whether two nodes are written alike.
func same(a, b Node) bool {
	one, err := json.Marshal(JSON([]Node{a}))
	if err != nil {
		return false
	}
	other, err := json.Marshal(JSON([]Node{b}))
	return err == nil && bytes.Equal(one, other)
}
