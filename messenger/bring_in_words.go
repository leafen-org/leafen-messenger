package messenger

import (
	"encoding/json"

	"leafen.org/leafen/leafen-messenger/messenger/canvasdoc"
)

// drawn are a canvas's title and its blocks as they come in, false where they
// are none a canvas has. Nothing outside is read as a canvas is opened: a
// picture kept elsewhere, and a page's card, are links to press.
func (a *arriving) drawn(one partCanvas) (canvasdoc.Canvas, bool) {
	title, bad := canvasdoc.LineFromJSON(one.Title)
	blocks, worse := canvasdoc.FromJSON(json.RawMessage(one.Blocks))
	made := canvasdoc.Canvas{Title: a.blocks(title), Blocks: a.blocks(pressed(blocks))}
	if one.Cover != "" {
		made.Cover = a.fileOf(one.Cover)
	}
	return made, bad == nil && worse == nil
}

// pressed are blocks whose outside pictures and pages' cards are links.
func pressed(blocks []canvasdoc.Node) []canvasdoc.Node {
	blocks = canvasdoc.Linked(blocks, func(string) bool { return false })
	for at, block := range blocks {
		if address := block.Attr("url"); block.Type == canvasdoc.Bookmark && address != "" {
			blocks[at] = canvasdoc.Node{Type: canvasdoc.Paragraph, Content: []canvasdoc.Node{{Type: canvasdoc.Text, Text: address, Marks: map[string]map[string]any{canvasdoc.Link: {"href": address}}}}}
		} else if block.Content != nil {
			blocks[at].Content = pressed(block.Content)
		}
	}
	return blocks
}
