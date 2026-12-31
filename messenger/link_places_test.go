package messenger

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
)

// Whoever an agent asks is told each address the server reads for a message's
// previews, whole and as it is read: www.… over http, what comes after a
// quote or a bracket too, and one in words that read as something else.
func TestWhatIsReadOfAMessageIsAskedAbout(t *testing.T) {
	_, service := serverWith(t)
	web := service.web
	for _, each := range []struct {
		text string
		read []string
	}{
		{"see www.typed.example/a?d=1", []string{"http://www.typed.example/a?d=1"}},
		{"WWW.typed.example/a, or (www.typed.example/b).", []string{"http://WWW.typed.example/a", "http://www.typed.example/b"}},
		{"가격은 https://typed.example/a?d=1&amp;e=2", []string{"https://typed.example/a?d=1&amp;e=2"}},
		{"https://typed.example/a'all{of}it^", []string{"https://typed.example/a'all{of}it^"}},
		{"<www.typed.example/a", []string{"http://www.typed.example/a"}},
		{`{"https://typed.example/named": 1}`, []string{"https://typed.example/named"}},
		{`{"a": "https://typed.example/first", "a": "https://typed.example/last"}`, []string{"https://typed.example/first", "https://typed.example/last"}},
		{`["www.typed.example/a"]`, []string{"http://www.typed.example/a"}},
		{"awww.nice", nil},
	} {
		for method, name := range map[string]string{"chat.postMessage": "text", "chat.update": "text", "files.completeUploadExternal": "initial_comment"} {
			read := messageLinks(linkedText(each.text), "")
			if !slices.Equal(read, each.read) {
				t.Fatalf("%q: %q is read, not %q", each.text, read, each.read)
			}
			places := web.linkPlaces(context.Background(), &slackapi.Call{Method: method, Args: map[string]any{name: each.text}})
			for _, link := range read {
				if !slices.Contains(places, account.OutsidePlace{ID: link, Name: link, Address: true}) {
					t.Errorf("%s %q: nobody is asked about %q, but %v", method, each.text, link, places)
				}
			}
			if len(read) == 0 && len(places) > 0 {
				t.Errorf("%s %q: asked about %v, which nothing reads", method, each.text, places)
			}
		}
	}
	quiet := &slackapi.Call{Method: "chat.postMessage", Args: map[string]any{"text": "www.typed.example/a", "unfurl_links": false, "unfurl_media": false}}
	if places := web.linkPlaces(context.Background(), quiet); len(places) != 0 {
		t.Errorf("a message with no previews asked about %v", places)
	}
}

// A name as long as the request was looked through again for each value under
// it, and a message of 256 KB held a processor for minutes.
func TestALongNameIsLookedAtOnce(t *testing.T) {
	values := make([]any, 1<<15)
	for index := range values {
		values[index] = "b"
	}
	values[0] = "https://a.example/b"
	began := time.Now()
	places := (&web{}).linkPlaces(context.Background(), &slackapi.Call{Method: "chat.postMessage", Args: map[string]any{"blocks": map[string]any{strings.Repeat("a", 1<<17): values}}})
	if took := time.Since(began); took > 10*time.Second || len(places) != 1 || places[0].ID != "https://a.example/b" {
		t.Errorf("%v, asked about %v", took, places)
	}
}
