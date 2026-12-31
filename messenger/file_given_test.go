package messenger

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// opening asks for a file's address as a browser or a program would, answering
// what came: its status, or "page" for the messenger's own.
func opening(t *testing.T, routes http.Handler, address string, headers ...string) any {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, address, nil)
	for at := 0; at < len(headers); at += 2 {
		request.Header.Set(headers[at], headers[at+1])
	}
	response := httptest.NewRecorder()
	routes.ServeHTTP(response, request)
	if response.Code == http.StatusOK && strings.HasPrefix(response.Header().Get("Content-Type"), "text/html") {
		return "page"
	}
	return response.Code
}

// theirFile is a file's address as someone reads it on the last message of a
// channel.
func theirFile(t *testing.T, answer map[string]any) string {
	t.Helper()
	for _, one := range ok(t, answer, "history")["messages"].([]any) {
		if files, _ := one.(map[string]any)["files"].([]any); len(files) > 0 {
			return files[0].(map[string]any)["url_private"].(string)
		}
	}
	t.Fatal("no file in the channel")
	return ""
}

// TestFileAddressEndsWithItsReader has someone given a file's address, then ends
// what lets them read it one way after another: the address they hold ends with
// it, and the one beside them who may still read keeps theirs.
func TestFileAddressEndsWithItsReader(t *testing.T) {
	ended := map[string]bool{}
	routes, service := serverChecked(t, func(checks *account.Checks) {
		checks.SessionAlive = func(_ context.Context, person account.Identity) (bool, error) {
			return person.SessionID != "" && !ended[person.UserID], nil
		}
	})
	filesFor(service)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "a team")
	id := func(who string) string {
		return ok(t, call(t, routes, who, "auth.test", nil), "auth.test")["user_id"].(string)
	}
	m, other := id(member), id(third)
	begun := func(name string) (string, string, string) {
		t.Helper()
		channel := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": name, "is_private": "true"}), "a channel")["channel"].(map[string]any)["id"].(string)
		ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": channel, "users": m + "," + other}), "invite")
		file := textFile(t, routes, admin, channel, "plan.txt", "SYNTHETIC WORDS")
		return channel, file, theirFile(t, call(t, routes, member, "conversations.history", map[string]string{"channel": channel}))
	}
	for name, end := range map[string]func(channel, file string){
		"out of the channel": func(channel, _ string) {
			ok(t, call(t, routes, admin, "conversations.kick", map[string]string{"channel": channel, "user": m}), "kick")
		},
		"signed out": func(string, string) { ended[member] = true },
		"the file gone": func(_, file string) {
			ok(t, call(t, routes, admin, "files.delete", map[string]string{"file": file}), "delete")
		},
		"out of the workspace": func(string, string) {
			ok(t, call(t, routes, admin, "admin.users.remove", map[string]string{"user_id": m}), "remove")
		},
	} {
		channel, file, address := begun("plans-" + strings.ReplaceAll(name, " ", "-"))
		beside := theirFile(t, call(t, routes, third, "conversations.history", map[string]string{"channel": channel}))
		if got, besides := opening(t, routes, address), opening(t, routes, beside); got != http.StatusOK || besides != http.StatusOK {
			t.Fatalf("%s: before it %v, and %v beside", name, got, besides)
		}
		end(channel, file)
		if got := opening(t, routes, address); got == http.StatusOK {
			t.Errorf("%s: the address still opens", name)
		}
		if got := opening(t, routes, beside); (got == http.StatusOK) == (name == "the file gone") {
			t.Errorf("%s: %v for the one beside", name, got)
		}
		delete(ended, member)
		if name == "out of the workspace" {
			ok(t, call(t, routes, admin, "admin.users.restore", map[string]string{"user_id": m}), "restore")
		}
	}
	channel, _, address := begun("plans-kept")
	ok(t, call(t, routes, admin, "conversations.archive", map[string]string{"channel": channel}), "archive")
	if got := opening(t, routes, address); got != http.StatusOK {
		t.Errorf("an archived channel's file, which is still read: %v", got)
	}
	// A path alone, and one given to someone changed to another's, open nothing.
	plain, _, _ := strings.Cut(address, "?")
	for _, one := range []string{plain, strings.Replace(address, "member0000000002", third, 1), strings.Replace(address, "exp=1", "exp=2", 1)} {
		if got := opening(t, routes, one); got == http.StatusOK {
			t.Errorf("%s opens", one)
		}
	}
	// One put up and not sent yet is its writer's alone.
	waits := uploadFor(t, routes, "draft.png", func(method string, args map[string]string) map[string]any {
		return call(t, routes, member, method, args)
	})
	for who, want := range map[string]int{member: http.StatusOK, third: http.StatusNotFound} {
		said := service.web.given(t.Context(), personReads(account.Identity{UserID: who, SessionID: "s"}), "", []byte(`{"url":"`+markedOf(t, service, waits, "draft.png")+`"}`))
		got := struct{ URL string }{}
		if err := json.Unmarshal(said, &got); err != nil {
			t.Fatal(err)
		}
		if status := opening(t, routes, got.URL); status != want {
			t.Errorf("a draft's file for %s: %v", who, status)
		}
	}
}

// TestFileAddressIsOneBrowsers opens an address a person was given as their own
// browser does on the messenger's pages, and as someone it was passed on to: in
// a window of its own it is the messenger's page, which opens it as whoever is
// signed in there, and another site's page gets nothing.
func TestFileAddressIsOneBrowsers(t *testing.T) {
	routes, service, _ := listServer(t)
	filesFor(service)
	const admin = "admin00000000001"
	plans := channelOf(t, routes, admin, "plans")
	// A film, as a browser's player is given no words.
	textFile(t, routes, admin, plans, "plan.mp4", "\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom")
	address := theirFile(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans}))
	plain, _, _ := strings.Cut(address, "?")
	const page = "text/html,application/xhtml+xml,*/*;q=0.8"
	for name, one := range map[string]struct {
		address string
		headers []string
		want    any
	}{
		"a picture on the page":           {address, []string{"Sec-Fetch-Dest", "image", "Sec-Fetch-Site", "same-origin"}, 200},
		"a new window beside it":          {address, []string{"Sec-Fetch-Dest", "document", "Sec-Fetch-Site", "same-origin", "Referer", "https://leafen.test/messenger/client"}, 200},
		"a link in someone's words":       {address, []string{"Sec-Fetch-Dest", "document", "Sec-Fetch-Site", "same-origin"}, "page"},
		"its download in them":            {address + "&download=1", []string{"Sec-Fetch-Dest", "document", "Sec-Fetch-Site", "same-origin"}, "page"},
		"a link in a document":            {address, []string{"Sec-Fetch-Dest", "document", "Sec-Fetch-Site", "same-origin", "Referer", "https://leafen.test/p/1"}, "page"},
		"pasted":                          {address, []string{"Sec-Fetch-Dest", "document", "Sec-Fetch-Site", "none"}, "page"},
		"its download pasted":             {address + "&download=1", []string{"Sec-Fetch-Dest", "document", "Sec-Fetch-Site", "none"}, "page"},
		"followed from a mail":            {address, []string{"Sec-Fetch-Dest", "document", "Sec-Fetch-Site", "cross-site"}, "page"},
		"a path alone":                    {plain, []string{"Sec-Fetch-Dest", "document", "Sec-Fetch-Site", "same-origin"}, "page"},
		"a path alone, drawn":             {plain, []string{"Sec-Fetch-Dest", "image", "Sec-Fetch-Site", "same-origin"}, 403},
		"another site's picture":          {address, []string{"Sec-Fetch-Dest", "image", "Sec-Fetch-Site", "cross-site"}, 403},
		"a film's own window, playing it": {address, []string{"Sec-Fetch-Dest", "video", "Sec-Fetch-Site", "cross-site"}, 200},
		"another site's film":             {address, []string{"Sec-Fetch-Dest", "video", "Sec-Fetch-Site", "cross-site", "Referer", "https://elsewhere.test/"}, 403},
		"without https, a new window":     {address, []string{"Accept", page}, "page"},
		// A page that signs a browser in and goes on stands at what it goes on to.
		"gone on to from itself":           {address, []string{"Sec-Fetch-Dest", "document", "Sec-Fetch-Site", "same-origin", "Referer", "https://leafen.test" + address}, "page"},
		"its download, from itself":        {address + "&download=1", []string{"Sec-Fetch-Dest", "document", "Sec-Fetch-Site", "same-origin", "Referer", "https://leafen.test" + address + "&download=1"}, "page"},
		"without https, from itself":       {address, []string{"Accept", page, "Referer", "http://example.com" + address}, "page"},
		"without https, from the page":     {address, []string{"Accept", page, "Referer", "http://example.com" + plain}, 200},
		"without https, from a document":   {address, []string{"Accept", page, "Referer", "http://example.com/p/1"}, "page"},
		"without https, from another site": {address, []string{"Accept", page, "Referer", "http://elsewhere.test/"}, "page"},
		"without https, a picture":         {address, []string{"Accept", "image/avif,image/webp,*/*;q=0.8"}, 200},
		"without https, a download":        {address + "&download=1", []string{"Accept", page}, 200},
		"without https, on a screen":       {address + "&download=1", []string{"Accept", page, "Referer", "http://example.com/messenger/client"}, 200},
		"without https, gone on to":        {address + "&download=1", []string{"Accept", page, "Referer", "http://example.com" + address + "&download=1"}, "page"},
		"without https, nobody's":          {plain + "?download=1", []string{"Accept", page}, "page"},
		"without https, in a document":     {address + "&download=1", []string{"Accept", page, "Referer", "http://example.com/p/1"}, "page"},
	} {
		if got := opening(t, routes, one.address, one.headers...); got != one.want {
			t.Errorf("%s: %v, not %v", name, got, one.want)
		}
	}
	// The messenger's page goes on to the file where the browser says nothing of
	// where it goes from, and what it went on to is passed on a moment later.
	file, _, _ := strings.Cut(strings.TrimPrefix(plain, filesPath), "/")
	gone := ok(t, call(t, routes, admin, "files.addresses", map[string]string{"files": file, "window": "true"}), "addresses")["files"].(map[string]any)[file].(map[string]any)
	for _, which := range []string{"url_private", "url_private_download"} {
		went, unsaid := gone[which].(string), []string{"Sec-Fetch-Dest", "document", "Sec-Fetch-Site", "same-origin"}
		if got := opening(t, routes, went, unsaid...); got != http.StatusOK {
			t.Errorf("%s gone on to: %v", which, got)
		}
		now := service.web.now
		service.web.now = func() time.Time { return now().Add(windowLife + time.Second) }
		if window, drawn := opening(t, routes, went, unsaid...), opening(t, routes, went, "Sec-Fetch-Dest", "video", "Sec-Fetch-Site", "cross-site"); window != "page" || drawn != http.StatusOK {
			t.Errorf("%s a moment later: %v in a window, %v for the rest of what plays in it", which, window, drawn)
		}
		service.web.now = now
	}
}

// markedOf is a file's address as the messenger answers it, before it is given
// to its reader.
func markedOf(t *testing.T, service *Service, file, name string) string {
	t.Helper()
	marked := service.web.markedAddress(t.Context(), store.File{ID: file, Name: name}, filePath(store.File{ID: file, Name: name}))
	if !strings.Contains(marked, ownParam) {
		t.Fatalf("no mark: %s", marked)
	}
	return marked
}

// TestFileAddressSomeoneWrote has someone who can't read a file, and an app,
// write addresses that look like its own wherever a message, an app's card or
// a remote file takes one: none is given to who reads them, whatever server it
// leads to, nor is one with a mark that is another file's. The file's own
// address, beside them, is.
func TestFileAddressSomeoneWrote(t *testing.T) {
	routes, service, _ := listServer(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	plans := channelOf(t, routes, admin, "plans")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	textFile(t, routes, admin, plans, "plan.txt", "SYNTHETIC WORDS")
	address := theirFile(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans}))
	plain, _, _ := strings.Cut(address, "?")
	another, wrote := markedOf(t, service, "FANOTHER", "x.png"), 0
	_, mark, _ := strings.Cut(another, "?")
	for where, one := range map[string]string{"another server's": "https://elsewhere.test" + plain, "this server's": "https://leafen.test" + plain, "a path alone": plain,
		"a path marked as another": plain + "?" + mark, "another server's, signed": "https://elsewhere.test" + address} {
		card := `{"fallback":"x","title":"t","text":"x","title_link":"` + one + `","thumb_url":"` + one + `","image_url":"` + one + `","author_icon":"` + one + `","footer_icon":"` + one +
			`","from_url":"` + one + `","url":"` + one + `","url_private":"` + one + `","url_private_download":"` + one + `","thumb_360":"` + one + `","thumb_video":"` + one + `"}`
		for how, args := range map[string]map[string]string{
			"in a card":     {"attachments": "[" + card + "]"},
			"in a picture":  {"blocks": `[{"type":"image","image_url":"` + one + `","alt_text":"x"}]`},
			"in a link":     {"blocks": `[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"link","url":"` + one + `","text":"x"}]}]}]`},
			"in metadata":   {"metadata": `{"event_type":"synthetic","event_payload":` + card + `}`},
			"in its words":  {"text": "<" + one + "|x> " + one},
			"with an entry": {"text": `"url_private":"` + one + `"`},
		} {
			args["channel"] = plans
			if args["text"] == "" {
				args["text"] = "x"
			}
			if sent := call(t, routes, member, "chat.postMessage", args); sent["ok"] != true {
				continue
			}
			wrote++
			said, err := json.Marshal(call(t, routes, admin, "conversations.history", map[string]string{"channel": plans, "limit": "1", "include_all_metadata": "true"})["messages"])
			if err != nil {
				t.Fatal(err)
			}
			if one == "https://elsewhere.test"+address {
				said = []byte(strings.ReplaceAll(strings.ReplaceAll(string(said), strings.ReplaceAll(address, "&", amp), ""), address, ""))
			}
			if strings.Contains(string(said), "sig=") || strings.Contains(string(said), "as=s.") {
				t.Errorf("%s %s is given: %s", where, how, said)
			}
		}
	}
	if wrote < 20 {
		t.Errorf("%d messages were taken", wrote)
	}
}

// TestFileAddressInSomeonesWords has a file's address with its mark, which
// nobody is told, stand in the middle of someone's words: it is given to no one
// there, though a quote comes right before it, and is where it stands alone.
func TestFileAddressInSomeonesWords(t *testing.T) {
	routes, service, _ := listServer(t)
	filesFor(service)
	const admin = "admin00000000001"
	file := textFile(t, routes, admin, channelOf(t, routes, admin, "plans"), "plan.txt", "SYNTHETIC WORDS")
	marked := markedOf(t, service, file, "plan.txt")
	reader := personReads(account.Identity{UserID: admin, SessionID: "s"})
	for words, given := range map[string]bool{marked: true, `"` + marked: false, `https://elsewhere.test/?q="` + marked: false, "https://elsewhere.test" + marked: false} {
		said, err := json.Marshal(map[string]string{"text": words})
		if err != nil {
			t.Fatal(err)
		}
		got := string(service.web.given(t.Context(), reader, "", said))
		if strings.Contains(got, "sig=") != given || strings.Contains(got, ownParam) {
			t.Errorf("%s: %s", words, got)
		}
	}
}

// TestFileAddressIsAnApps gives a file's address to an app and to a person's
// agent: it opens for a while with nothing sent, and by their token or key once
// it ended, and neither after the app is taken out or the key is.
func TestFileAddressIsAnApps(t *testing.T) {
	alive := true
	routes, service := serverChecked(t, func(checks *account.Checks) {
		checks.SessionAlive = func(_ context.Context, person account.Identity) (bool, error) {
			return person.ConnectionID != "" && alive, nil
		}
	})
	filesFor(service)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "a team")
	plans := channelOf(t, routes, admin, "plans")
	textFile(t, routes, admin, plans, "plan.txt", "SYNTHETIC WORDS")
	installed := func(scopes string) (string, string) {
		app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Synthetic Reader"},"features":{"bot_user":{"display_name":"reader"}},` +
			`"oauth_config":{"scopes":{"bot":[` + scopes + `]}}}`}), "an app")["app_id"].(string)
		return app, ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	}
	app, bot := installed(`"files:read","channels:join","channels:history"`)
	_, blind := installed(`"channels:join","channels:history"`)
	for _, token := range []string{bot, blind} {
		ok(t, asToken(t, routes, token, "conversations.join", map[string]any{"channel": plans}), "join")
	}
	address := theirFile(t, asToken(t, routes, bot, "conversations.history", map[string]any{"channel": plans}))
	key := personReads(account.Identity{UserID: admin, ConnectionID: "c"})
	plain, _, _ := strings.Cut(address[strings.Index(address, Prefix):], "?")
	file, name, _ := strings.Cut(strings.TrimPrefix(plain, filesPath), "/")
	theirs := struct {
		URL string `json:"url_private"`
	}{}
	if err := json.Unmarshal(service.web.given(t.Context(), key, "", []byte(`{"url_private":"`+markedOf(t, service, file, name)+`"}`)), &theirs); err != nil {
		t.Fatal(err)
	}
	see := func(when string, app, agent, byToken any) {
		t.Helper()
		if a, b, c := opening(t, routes, address), opening(t, routes, theirs.URL), opening(t, routes, plain, "Authorization", "Bearer "+bot); a != app || b != agent || c != byToken {
			t.Errorf("%s: the app's %v, the agent's %v, by the token %v; not %v %v %v", when, a, b, c, app, agent, byToken)
		}
	}
	see("given", 200, 200, 200)
	for whose, one := range map[string]string{"the app's": address, "the agent's": theirs.URL} {
		if window, program := opening(t, routes, one, "Sec-Fetch-Dest", "document", "Sec-Fetch-Site", "none"), opening(t, routes, one, "Accept", "text/markdown, text/html, */*"); window != "page" || program != 200 {
			t.Errorf("%s address: %v in a browser's window, %v to a program", whose, window, program)
		}
	}
	if got := opening(t, routes, plain, "Authorization", "Bearer "+blind); got != 403 {
		t.Errorf("by a token that may read no files: %v", got)
	}
	now := service.web.now
	service.web.now = func() time.Time { return now().Add(61 * time.Minute) }
	see("an hour on", 403, 403, 200)
	service.web.now = now
	alive = false
	ok(t, call(t, routes, admin, "admin.apps.uninstall", map[string]string{"app_id": app}), "uninstall")
	see("taken out", 403, 403, 403)
}
