package messenger

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

// A posted message's links get previews a moment later, as the Web API's unfurl
// attachments on it — a page with neither a picture nor an icon and one that
// fails get none — and its writer alone removes one, which an edit does not
// bring back.
func TestLinkPreviews(t *testing.T) {
	routes, service := serverWith(t)
	service.UseLinkPreviews(func(_ context.Context, _ string, link string) (LinkPreview, error) {
		switch link {
		case "https://example.org/plan":
			return LinkPreview{URL: link, Title: "The plan", Description: "What we do next", ImageURL: "https://example.org/plan.png"}, nil
		case "https://example.org/fails":
			return LinkPreview{}, errors.New("unreachable")
		}
		// Words alone, as a page with no tags of its own reads (example.com).
		return LinkPreview{URL: link, Title: "Bare page", Description: "Its first paragraph"}, nil
	})
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	text := "See <https://example.org/plan> and <https://example.org/bare|bare> and <https://example.org/fails>"
	ts := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": text}), "post")["ts"].(string)
	previews := func() []any {
		for wait := 0; wait < 100; wait++ {
			message := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans, "limit": "1"}), "history")["messages"].([]any)[0].(map[string]any)
			if attachments, ok := message["attachments"].([]any); ok {
				return attachments
			}
			time.Sleep(20 * time.Millisecond)
		}
		return nil
	}
	cards := previews()
	if len(cards) != 1 {
		t.Fatalf("previews: %v", cards)
	}
	card := cards[0].(map[string]any)
	if card["from_url"] != "https://example.org/plan" || card["title"] != "The plan" || card["text"] != "What we do next" ||
		card["service_name"] != "example.org" || card["thumb_url"] != "https://example.org/plan.png" || card["id"] != float64(1) {
		t.Fatalf("the preview: %v", card)
	}
	if got := call(t, routes, member, "chat.deleteAttachment", map[string]string{"channel": plans, "ts": ts, "attachment": "1"}); got["error"] != "cant_update_message" {
		t.Fatalf("someone else removed it: %v", got)
	}
	ok(t, call(t, routes, admin, "chat.deleteAttachment", map[string]string{"channel": plans, "ts": ts, "attachment": "1"}), "remove")
	ok(t, call(t, routes, admin, "chat.update", map[string]string{"channel": plans, "ts": ts, "text": text + " again"}), "edit")
	time.Sleep(200 * time.Millisecond)
	message := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans, "limit": "1"}), "history")["messages"].([]any)[0].(map[string]any)
	if message["attachments"] != nil {
		t.Fatalf("a removed preview came back: %v", message["attachments"])
	}
	if got := messageLinks("x <https://a.test/1> <https://a.test/2> <https://a.test/3> <https://a.test/4> <https://a.test/5> <https://a.test/6> <https://a.test/1>", ""); len(got) != maxUnfurls {
		t.Fatalf("links read: %v", got)
	}
	blocks := `[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"link","url":"https://b.test/x"},{"type":"text","text":" and "},{"type":"link","url":"mailto:x@b.test"}]}]}]`
	if got := messageLinks("", blocks); len(got) != 1 || got[0] != "https://b.test/x" {
		t.Fatalf("links in rich text: %v", got)
	}
}

// A link being kept is offered what its page calls itself, read as a posted
// message's previews are: neither a page of a website the workspace blocked,
// nor one that isn't a page of the web, is asked for.
func TestLinkNamedByItsPage(t *testing.T) {
	routes, service := serverWith(t)
	asked := []string{}
	service.UseLinkPreviews(func(_ context.Context, _ string, link string) (LinkPreview, error) {
		asked = append(asked, link)
		if link == "https://example.org/fails" {
			return LinkPreview{}, errors.New("unreachable")
		}
		if link == "https://example.org/bare" {
			return LinkPreview{URL: link, Title: "Bare page", Description: "Its first paragraph"}, nil
		}
		return LinkPreview{URL: link, Title: "The plan", Description: "What we do next", IconURL: "https://example.org/icon.png"}, nil
	})
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"blocked_previews":["example.com"]}`}), "settings")
	for link, title := range map[string]any{"https://example.org/plan": "The plan", "https://example.org/fails": nil, "https://news.example.com/x": nil} {
		if got := ok(t, call(t, routes, member, "links.preview", map[string]string{"link": link}), link); got["title"] != title {
			t.Errorf("%s: %v", link, got)
		}
	}
	// What its card would say is told of a page a message shows one of, and of no other.
	if got := ok(t, call(t, routes, member, "links.preview", map[string]string{"link": "https://example.org/plan"}), "read again"); got["site"] != "example.org" || got["text"] != "What we do next" {
		t.Errorf("a page with a card: %v", got)
	}
	if got := ok(t, call(t, routes, member, "links.preview", map[string]string{"link": "https://example.org/bare"}), "bare"); got["title"] != "Bare page" || got["site"] != nil || got["text"] != nil {
		t.Errorf("a page with no card: %v", got)
	}
	for _, link := range []string{"", "mailto:x@example.org", "file:///etc/hosts", "javascript:alert(1)"} {
		if got := call(t, routes, member, "links.preview", map[string]string{"link": link}); got["error"] != "invalid_link" {
			t.Errorf("%q: %v", link, got)
		}
	}
	if len(asked) != 3 {
		t.Fatalf("pages asked for: %v", asked)
	}
	// Said in a message, its line among the conversation's links has its name and its site's icon.
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "<https://example.org/plan>"}), "post")
	for wait := 0; ; wait++ {
		line := ok(t, call(t, routes, admin, "conversations.links", map[string]string{"channel": plans}), "links")["links"].([]any)[0].(map[string]any)
		if line["title"] == "The plan" && line["icon"] == "https://example.org/icon.png" {
			break
		}
		if wait == 100 {
			t.Fatalf("the link's line: %v", line)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// A card its writer took away as they wrote (card: false) never comes, and its
// page isn't read: not as the message goes, nor as it is edited; one put back
// by an edit does.
func TestLinkSentWithoutItsCard(t *testing.T) {
	routes, service := serverWith(t)
	read := make(chan string, 20)
	service.UseLinkPreviews(func(_ context.Context, _ string, link string) (LinkPreview, error) {
		read <- link
		return LinkPreview{URL: link, Title: "A page", ImageURL: link + ".png"}, nil
	})
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	blocks := func(card, more string) string {
		return `[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"link","url":"https://example.org/away"` + card + `},{"type":"text","text":" and "},{"type":"link","url":"https://example.org/` + more + `"}]}]}]`
	}
	// The cards once the page read last is on the message, by their links.
	shown := func(last string) (links []string) {
		for wait := 0; wait < 100; wait++ {
			links = nil
			message := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans, "limit": "1"}), "history")["messages"].([]any)[0].(map[string]any)
			attachments, _ := message["attachments"].([]any)
			for _, one := range attachments {
				links = append(links, one.(map[string]any)["from_url"].(string))
			}
			if slices.Contains(links, "https://example.org/"+last) {
				return links
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("%s has no card: %v", last, links)
		return nil
	}
	ts := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "<https://example.org/away> and <https://example.org/kept>", "blocks": blocks(`,"card":false`, "kept")}), "post")["ts"].(string)
	if got := shown("kept"); len(got) != 1 {
		t.Fatalf("as it went: %v", got)
	}
	ok(t, call(t, routes, admin, "chat.update", map[string]string{"channel": plans, "ts": ts, "text": "edited", "blocks": blocks(`,"card":false`, "other")}), "edit")
	if got := shown("other"); len(got) != 1 {
		t.Fatalf("as it was edited: %v", got)
	}
	close(read)
	for link := range read {
		if link == "https://example.org/away" {
			t.Fatal("the page of a card taken away was read")
		}
	}
}
