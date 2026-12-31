package messenger

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
)

// A device somewhere: what it says it is, and the address it is at.
type device struct{ agent, address string }

var (
	atWork = device{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)", "203.0.113.9"}
	atHome = device{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)", "198.51.100.7"}
	phone  = device{"Mozilla/5.0 (iPhone; CPU iPhone OS 26_0 like Mac OS X)", "198.51.100.7"}
)

// staysServer is listServer that is told where a request came from.
func staysServer(t *testing.T) (http.Handler, *Service, map[string]string) {
	t.Helper()
	routes, service, ids := listServerChecked(t, func(checks *account.Checks) {
		checks.SessionAlive = func(context.Context, account.Identity) (bool, error) { return true, nil }
	})
	filesFor(service)
	service.UseClientAddress(func(request *http.Request) string { return request.Header.Get("X-Test-Address") })
	return routes, service, ids
}

func (from device) asked(routes http.Handler, request *http.Request) *httptest.ResponseRecorder {
	request.Header.Set("User-Agent", from.agent)
	request.Header.Set("X-Test-Address", from.address)
	response := httptest.NewRecorder()
	routes.ServeHTTP(response, request)
	return response
}

func (from device) call(t *testing.T, routes http.Handler, who, method string, args map[string]string) map[string]any {
	t.Helper()
	form := url.Values{}
	for name, value := range args {
		form.Set(name, value)
	}
	request := httptest.NewRequest(http.MethodPost, "/messenger/api/"+method, strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if token, is := strings.CutPrefix(who, "Bearer "); is {
		request.Header.Set("Authorization", "Bearer "+token)
	} else {
		request.Header.Set("X-Test-Account", who)
	}
	answer := map[string]any{}
	if response := from.asked(routes, request); json.Unmarshal(response.Body.Bytes(), &answer) != nil {
		t.Fatalf("%s: %s", method, response.Body)
	}
	return answer
}

// gets is what an address gives there: "whole", "blurred" for a picture's
// colours alone, or its refusal.
func (from device) gets(t *testing.T, routes http.Handler, address string, body []byte) string {
	t.Helper()
	response := from.asked(routes, httptest.NewRequest(http.MethodGet, address, nil))
	said := response.Body.Bytes()
	switch {
	case response.Code == http.StatusOK && bytes.Equal(said, body):
		return "whole"
	case response.Code == http.StatusOK && response.Header().Get("Content-Type") == "image/png":
		drawn, _, err := image.Decode(bytes.NewReader(said))
		if err != nil || drawn.Bounds().Dx() > blurredSide || drawn.Bounds().Dy() > blurredSide || response.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("a picture that stays: %v, %v", err, response.Header())
		}
		return "blurred"
	case response.Code == http.StatusForbidden && strings.TrimSpace(string(said)) == filesOff:
		return "kept"
	}
	return strconv.Itoa(response.Code) + " " + string(said)
}

func syntheticPicture(t *testing.T) []byte {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, 240, 120))
	for at := range picture.Pix {
		picture.Pix[at] = 0xff
	}
	picture.Set(3, 3, color.Black)
	var written bytes.Buffer
	if err := png.Encode(&written, picture); err != nil {
		t.Fatal(err)
	}
	return written.Bytes()
}

// TestFilesKeptFromDownloading has the owner keep files from computers but at
// the office's addresses, and then from phones: whoever reads them, an app and a
// person's agent too, gets of each file what where they are lets them.
func TestFilesKeptFromDownloading(t *testing.T) {
	routes, service, ids := staysServer(t)
	const owner, member, guest = "admin00000000001", "member0000000002", "third00000000003"
	plans := channelOf(t, routes, owner, "plans")
	for _, who := range []string{member, guest} {
		ok(t, call(t, routes, who, "conversations.join", map[string]string{"channel": plans}), "join")
	}
	ok(t, call(t, routes, owner, "admin.users.setGuest", map[string]string{"user_id": ids[guest], "channel_ids": plans}), "a guest")
	picture := syntheticPicture(t)
	contents := map[string][]byte{"note.txt": []byte("SYNTHETIC WORDS"), "seen.png": picture, "film.mp4": []byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom")}
	files := map[string]string{}
	for name, body := range contents {
		files[name] = textFile(t, routes, owner, plans, name, string(body))
	}
	app := ok(t, call(t, routes, owner, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Synthetic Reader"},"features":{"bot_user":{"display_name":"reader"}},` +
		`"oauth_config":{"scopes":{"bot":["files:read","channels:join","channels:history"]}}}`}), "an app")["app_id"].(string)
	bot := ok(t, call(t, routes, owner, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	ok(t, asToken(t, routes, bot, "conversations.join", map[string]any{"channel": plans}), "join")

	// An agent's key reads as whoever gave it, on whatever it says it runs on.
	agent := http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.Header.Get("X-Test-Account") == "agent" {
			request.Header.Del("X-Test-Account")
			request = request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: member, Name: "Mo Member", ConnectionID: "key"}))
		}
		routes.ServeHTTP(response, request)
	})
	see := func(when string, from device, who, words, seen, taken string) {
		t.Helper()
		for name, file := range files {
			one := ok(t, from.call(t, agent, who, "files.info", map[string]string{"file": file}), name)["file"].(map[string]any)
			want := words
			if name == "seen.png" {
				want = seen
			}
			if got := from.gets(t, routes, one["url_private"].(string), contents[name]); got != want {
				t.Errorf("%s, %s for %s from %s: %s, not %s", when, name, who, from.address, got, want)
			}
			if got := from.gets(t, routes, one["url_private_download"].(string), contents[name]); got != taken {
				t.Errorf("%s, %s downloaded by %s from %s: %s, not %s", when, name, who, from.address, got, taken)
			}
			// The screens are told of it in the address, and nobody else.
			said := map[string]string{"whole": "", "kept": "all"}[words]
			if said == "" && taken == "kept" {
				said = "downloads"
			}
			if who == "agent" || strings.HasPrefix(who, "Bearer ") {
				said = ""
			}
			address, err := url.Parse(one["url_private"].(string))
			if err != nil || address.Query().Get("stays") != said {
				t.Errorf("%s, %s for %s from %s says stays=%q, not %q", when, name, who, from.address, address.Query().Get("stays"), said)
			}
		}
		content := from.call(t, agent, who, "files.info", map[string]string{"file": files["note.txt"], "content": "true"})
		if read := content["ok"] == true; read != (words == "whole") || !read && (content["error"] != "restricted_action" || content["detail"] != filesOff) {
			t.Errorf("%s, the note's words for %s from %s: %v", when, who, from.address, content)
		}
	}
	people := []string{owner, member, guest}
	programs := []string{"Bearer " + bot, "agent"}
	everyone := append(people, programs...)
	for _, who := range everyone {
		see("as it comes", atHome, who, "whole", "whole", "whole")
		see("as it comes", phone, who, "whole", "whole", "whole")
	}
	before := ok(t, atHome.call(t, routes, member, "files.info", map[string]string{"file": files["note.txt"]}), "info")["file"].(map[string]any)["url_private"].(string)
	set := func(settings string) {
		t.Helper()
		ok(t, call(t, routes, owner, "admin.settings.set", map[string]string{"settings": settings}), settings)
	}
	set(`{"file_downloads_off":true,"file_downloads_ips":["203.0.113.0/24"]}`)
	if got := atHome.gets(t, routes, before, contents["note.txt"]); got != "kept" {
		t.Errorf("an address given before it was set: %s", got)
	}
	for _, who := range people {
		see("kept from computers", atHome, who, "kept", "blurred", "kept")
		see("kept from computers", atWork, who, "whole", "whole", "whole")
		see("kept from computers", phone, who, "whole", "whole", "whole")
	}
	for _, who := range programs {
		see("kept from computers", atHome, who, "kept", "blurred", "kept")
		see("kept from computers", atWork, who, "whole", "whole", "whole")
		// A program says it is a phone as easily.
		see("kept from computers", phone, who, "kept", "blurred", "kept")
	}
	// In a window of its own a picture that stays is no picture at all, a page of
	// it neither, and its address opened by an app's token goes by where that is.
	info := ok(t, atHome.call(t, routes, member, "files.info", map[string]string{"file": files["seen.png"], "pages": "true"}), "info")["file"].(map[string]any)
	if got := atHome.gets(t, routes, info["url_private"].(string)+"&page=0", nil); got != "kept" {
		t.Errorf("a page of one that stays: %s", got)
	}
	plain, _, _ := strings.Cut(info["url_private"].(string), "?")
	for from, want := range map[device]int{atHome: http.StatusForbidden, atWork: http.StatusOK} {
		request := httptest.NewRequest(http.MethodGet, strings.Replace(plain, files["seen.png"], files["note.txt"], 1), nil)
		request.Header.Set("Authorization", "Bearer "+bot)
		if got := from.asked(routes, request).Code; got != want {
			t.Errorf("by the app's token from %s: %d, not %d", from.address, got, want)
		}
	}

	set(`{"file_downloads_off":false,"file_downloads_off_mobile":true}`)
	for _, who := range people {
		see("kept from phones", phone, who, "whole", "whole", "kept")
	}
	for _, who := range everyone {
		see("kept from phones", atHome, who, "whole", "whole", "whole")
	}
	// In a window of its own a phone shows a film, and would save an archive.
	archive := textFile(t, routes, owner, plans, "all.zip", "PK synthetic")
	for file, wants := range map[string][2]string{files["film.mp4"]: {"200", "200"}, archive: {"page", "200"}} {
		one := ok(t, phone.call(t, routes, member, "files.info", map[string]string{"file": file}), "info")["file"].(map[string]any)
		for at, headers := range [][]string{{"Sec-Fetch-Dest", "document", "Sec-Fetch-Site", "same-origin", "Referer", "https://leafen.test/messenger/client"}, {"Sec-Fetch-Dest", "empty", "Sec-Fetch-Site", "same-origin"}} {
			if got := fmt.Sprint(opening(t, routes, one["url_private"].(string), append(headers, "User-Agent", phone.agent)...)); got != wants[at] {
				t.Errorf("kept from phones, %s asked for by %v: %s, not %s", one["name"], headers[:2], got, wants[at])
			}
		}
	}
	set(`{"file_downloads_off":true,"file_downloads_ips":[]}`)
	for _, who := range everyone {
		see("kept from every computer", atWork, who, "kept", "blurred", "kept")
	}
	if prefs := ok(t, call(t, routes, member, "team.prefs.get", nil), "prefs"); strings.Contains(asJSON(t, prefs), "203.0.113") {
		t.Errorf("a member is told the addresses: %v", prefs)
	}
	_ = service
}

// TestFilesKeptWhereTheyStand has one of two workspaces keep its files: those in
// it stay, for whoever reads them, and those of its people's direct messages; the
// other's don't, but for its people, who are somewhere the first has a say of
// only where a file is in it.
func TestFilesKeptWhereTheyStand(t *testing.T) {
	routes, service, ids := staysServer(t)
	const owner, member, third = "admin00000000001", "member0000000002", "third00000000003"
	first := ok(t, call(t, routes, owner, "team.info", nil), "team")["team"].(map[string]any)["id"].(string)
	second := ok(t, call(t, routes, owner, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"}), "second")["team"].(string)
	ok(t, call(t, routes, owner, "admin.users.assign", map[string]string{"team_id": second, "user_id": ids[third]}), "assign")
	in := func(name, team string) string {
		t.Helper()
		return ok(t, call(t, routes, owner, "conversations.create", map[string]string{"name": name, "team_id": team}), name)["channel"].(map[string]any)["id"].(string)
	}
	here, there := in("here", first), in("there", second)
	put := func(who, channel, name string) string {
		t.Helper()
		return textFile(t, routes, who, channel, name, name)
	}
	direct := ok(t, call(t, routes, member, "conversations.open", map[string]string{"users": ids[third]}), "open")["channel"].(map[string]any)["id"].(string)
	files := map[string]string{"here": put(owner, here, "here"), "there": put(owner, there, "there"), "both": put(owner, there, "both"), "direct": put(member, direct, "direct")}
	ok(t, call(t, routes, owner, "admin.settings.set", map[string]string{"team_id": first, "settings": `{"file_downloads_off":true}`}), "kept")
	read := func(who, name string) string {
		t.Helper()
		return atHome.gets(t, routes, ok(t, atHome.call(t, routes, who, "files.info", map[string]string{"file": files[name]}), name)["file"].(map[string]any)["url_private"].(string), []byte(name))
	}
	for who, wants := range map[string]map[string]string{
		owner: {"here": "kept", "there": "whole", "both": "whole"},
		third: {"there": "whole", "both": "whole", "direct": "kept"},
	} {
		for name, want := range wants {
			if got := read(who, name); got != want {
				t.Errorf("one %s for %s: %s, not %s", name, who, got, want)
			}
		}
	}
	ok(t, call(t, routes, owner, "files.share", map[string]string{"channel": here, "file": files["both"]}), "put in the first too")
	for _, who := range []string{owner, third} {
		if got := read(who, "both"); got != "kept" {
			t.Errorf("one in both for %s: %s", who, got)
		}
	}
	// One not sent yet is its writer's own; so is the first's say over it, who is in it.
	waits := uploadFor(t, routes, "draft.txt", func(method string, args map[string]string) map[string]any {
		return call(t, routes, member, method, args)
	})
	said := service.web.given(t.Context(), personReads(account.Identity{UserID: member, SessionID: "s"}), "", []byte(`{"url":"`+markedOf(t, service, waits, "draft.txt")+`"}`))
	draft := struct{ URL string }{}
	if err := json.Unmarshal(said, &draft); err != nil {
		t.Fatal(err)
	}
	if got := atHome.gets(t, routes, draft.URL, []byte("draft.txt")); got != "whole" {
		t.Errorf("one its writer hasn't sent: %s", got)
	}
}

// TestWhatIsWrittenOutStays has a list, a workflow's answers and a link for
// anyone kept as a file is, a canvas and a list being read as ever.
func TestWhatIsWrittenOutStays(t *testing.T) {
	routes, service, ids := staysServer(t)
	const owner, member = "admin00000000001", "member0000000002"
	set := func(settings string) {
		t.Helper()
		ok(t, call(t, routes, owner, "admin.settings.set", map[string]string{"settings": settings}), settings)
	}
	list := ok(t, call(t, routes, owner, "slackLists.create", map[string]string{"name": "Tasks"}), "a list")["list_id"].(string)
	ok(t, call(t, routes, owner, "slackLists.access.set", map[string]string{"list_id": list, "access_level": "read", "user_ids": ids[member]}), "given")
	plans := channelOf(t, routes, owner, "plans")
	note := textFile(t, routes, owner, plans, "note.txt", "SYNTHETIC WORDS")
	link := ok(t, call(t, routes, owner, "files.sharedPublicURL", map[string]string{"file": note}), "a link")["file"].(map[string]any)["permalink_public"].(string)
	link = link[strings.Index(link, Prefix):]
	hook, _ := workflowOf(t, routes, owner, "Hook", map[string]any{"type": "webhook"}, step("say", "send_channel", map[string]any{"channel": plans, "message": words("Hi")}))
	address := func(from device, who string) (string, map[string]any) {
		t.Helper()
		started := from.call(t, routes, who, "slackLists.download.start", map[string]string{"list_id": list})
		if started["ok"] != true {
			return "", started
		}
		got := ok(t, from.call(t, routes, who, "slackLists.download.get", map[string]string{"list_id": list, "job_id": started["job_id"].(string)}), "get")
		return got["download_url"].(string), nil
	}
	whole := func(from device, address string) bool {
		t.Helper()
		return from.asked(routes, httptest.NewRequest(http.MethodGet, address, nil)).Code == http.StatusOK
	}
	early, _ := address(atHome, member)
	answers := func(from device) string {
		t.Helper()
		got, _ := ok(t, from.call(t, routes, owner, "workflows.responses", map[string]string{"workflow_id": hook}), "answers")["download_url"].(string)
		return got
	}
	earlyAnswers := answers(atHome)
	if !whole(atHome, early) || !whole(atHome, earlyAnswers) || !whole(atHome, link+"/note.txt") {
		t.Fatal("what is written out isn't, with nothing set")
	}
	for name, one := range map[string]struct {
		settings string
		from     device
	}{
		"computers": {`{"file_downloads_off":true,"file_downloads_ips":["203.0.113.0/24"],"file_downloads_off_mobile":false}`, atHome},
		"phones":    {`{"file_downloads_off":false,"file_downloads_off_mobile":true}`, phone},
	} {
		set(one.settings)
		for _, who := range []string{owner, member} {
			if got, refused := address(one.from, who); got != "" || refused["error"] != "restricted_action" || refused["detail"] != filesOff {
				t.Errorf("a list written out for %s, kept from %s: %q %v", who, name, got, refused)
			}
			if info := ok(t, one.from.call(t, routes, who, "slackLists.info", map[string]string{"list_id": list}), "the list itself"); info["downloads_off"] != true {
				t.Errorf("the list itself for %s, kept from %s: %v", who, name, info["downloads_off"])
			}
			if got, refused := address(atWork, who); got == "" || !whole(atWork, got) {
				t.Errorf("a list written out for %s at work, kept from %s: %v", who, name, refused)
			}
		}
		if whole(one.from, early) || whole(one.from, earlyAnswers) || whole(one.from, link+"/note.txt?download=1") {
			t.Errorf("kept from %s, an address given before gives what is written out", name)
		}
		if got := answers(one.from); got != "" {
			t.Errorf("kept from %s, a workflow's answers are given: %s", name, got)
		}
		page := one.from.asked(routes, httptest.NewRequest(http.MethodGet, link, nil)).Body.String()
		if shows := strings.Contains(page, "SYNTHETIC WORDS"); shows != (name == "phones") || shows != whole(one.from, link+"/note.txt") {
			t.Errorf("kept from %s, a link for anyone's page: %s", name, page)
		}
		if !whole(atWork, link+"/note.txt?download=1") {
			t.Errorf("kept from %s, a link for anyone at work gives nothing", name)
		}
	}
	_ = service
}

// TestWhoKeepsFiles has the owners alone set it, addresses and ranges only.
func TestWhoKeepsFiles(t *testing.T) {
	routes, service, ids := staysServer(t)
	const owner, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, owner, "admin.users.setAdmin", map[string]string{"user_id": ids[member]}), "setAdmin")
	set := func(who, settings string) map[string]any {
		t.Helper()
		return call(t, routes, who, "admin.settings.set", map[string]string{"settings": settings})
	}
	for _, settings := range []string{`{"file_downloads_off":true}`, `{"file_downloads_ips":["203.0.113.9"]}`, `{"file_downloads_off_mobile":true}`} {
		if got := set(member, settings); got["ok"] == true {
			t.Errorf("an administrator who owns nothing set %s", settings)
		}
	}
	many := []string{}
	for at := range mostTokenIPs + 1 {
		many = append(many, "203.0.113."+strconv.Itoa(at))
	}
	for settings, want := range map[string]string{`{"file_downloads_ips":["the office"]}`: "invalid_ip_range", `{"file_downloads_ips":` + asJSON(t, many) + `}`: "too_many_ip_ranges"} {
		if got := set(owner, settings); got["error"] != want {
			t.Errorf("%s: %v, not %s", settings, got, want)
		}
	}
	got := ok(t, set(owner, `{"file_downloads_off":true,"file_downloads_ips":["203.0.113.9","2001:db8::/32"]}`), "set")["settings"].(map[string]any)
	if got["file_downloads_off"] != true || asJSON(t, got["file_downloads_ips"]) != `["203.0.113.9","2001:db8::/32"]` {
		t.Errorf("set: %v", got)
	}
	// Kept as it is, an administrator changes the rest.
	ok(t, set(member, `{"discoverable":"closed"}`), "another setting")
	if keeping, err := service.Data().KeepingFiles(t.Context()); err != nil || len(keeping) != 1 || !keeping[0].Computers || keeping[0].Phones || len(keeping[0].From) != 2 {
		t.Errorf("kept: %v %v", keeping, err)
	}
}

// TestFilesKeptFromLinkedServers has one server's workspace keep its files in a
// channel shared with another: the other's people get nothing of them, told why,
// but what they put up themselves.
func TestFilesKeptFromLinkedServers(t *testing.T) {
	atA, atB, channel := sharedPair(t)
	const admin, member = "admin00000000001", "member0000000002"
	put := func(at, who, email, name string) {
		t.Helper()
		got := ok(t, callAt(t, at, who, email, "files.getUploadURLExternal", map[string]string{"filename": name, "length": strconv.Itoa(len(name))}), "url")
		answer, err := http.Post(onServer(at, got["upload_url"].(string)), "text/plain", strings.NewReader(name))
		if err != nil || answer.StatusCode != http.StatusOK {
			t.Fatalf("upload: %v %v", answer, err)
		}
		answer.Body.Close()
		ok(t, callAt(t, at, who, email, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + got["file_id"].(string) + `"}]`, "channel_id": channel}), "sent")
	}
	put(atA, admin, "ada@a.test", "theirs.txt")
	put(atB, member, "mo@b.test", "ours.txt")
	addresses := map[string]string{}
	eventually(t, "both files on B", func() bool {
		for _, one := range ok(t, callAt(t, atB, member, "mo@b.test", "conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any) {
			if files, _ := one.(map[string]any)["files"].([]any); len(files) > 0 {
				file := files[0].(map[string]any)
				addresses[file["name"].(string)], _ = file["url_private"].(string)
			}
		}
		return addresses["theirs.txt"] != "" && addresses["ours.txt"] != ""
	})
	opens := func(when string, wants map[string]string) {
		t.Helper()
		for name, want := range wants {
			answer, err := http.Get(onServer(atB, addresses[name]))
			if err != nil {
				t.Fatal(err)
			}
			said, _ := io.ReadAll(answer.Body)
			answer.Body.Close()
			if got := strings.TrimSpace(string(said)); got != want {
				t.Errorf("%s, %s: %d %q, not %q", when, name, answer.StatusCode, got, want)
			}
		}
	}
	opens("with nothing kept", map[string]string{"theirs.txt": "theirs.txt", "ours.txt": "ours.txt"})
	ok(t, callAt(t, atA, admin, "ada@a.test", "admin.settings.set", map[string]string{"settings": `{"file_downloads_off":true}`}), "kept")
	opens("kept there", map[string]string{"theirs.txt": filesOff, "ours.txt": "ours.txt"})
}

// onServer is an address a server answered, on that server.
func onServer(at, address string) string {
	if strings.HasPrefix(address, "/") {
		return strings.TrimSuffix(at, "/messenger") + address
	}
	return address
}
