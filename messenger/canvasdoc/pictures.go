package canvasdoc

import "cmp"

// Pictures are the addresses of the pictures blocks show from where they are
// kept, rather than a file.
func Pictures(blocks []Node) []string {
	shown := []string{}
	for _, node := range blocks {
		if node.Type == Image && node.Attr("src") != "" {
			shown = append(shown, node.Attr("src"))
		}
		shown = append(shown, Pictures(node.Content)...)
	}
	return shown
}

// Linked are blocks with a line that links to it in place of each picture that
// doesn't stay.
func Linked(blocks []Node, stays func(address string) bool) []Node {
	linked := make([]Node, 0, len(blocks))
	for _, node := range blocks {
		if address := node.Attr("src"); node.Type == Image && address != "" && !stays(address) {
			node = Node{Type: Paragraph, Content: []Node{{Type: Text, Text: cmp.Or(node.Attr("alt"), address), Marks: map[string]map[string]any{Link: {"href": address}}}}}
		} else if node.Content != nil {
			node.Content = Linked(node.Content, stays)
		}
		linked = append(linked, node)
	}
	return linked
}
