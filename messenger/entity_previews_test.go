package messenger

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
	"leafen.org/leafen/leafen-messenger/messenger/appdoc"
)

// A page of an app's own stands in its preview from the domains it names alone.
func TestEmbeddable(t *testing.T) {
	const own = "https://chat.synthetic.example"
	for _, one := range []struct {
		domains []string
		link    string
		shown   bool
	}{
		{[]string{"app.example.com"}, "https://app.example.com/embed/1?q=2", true},
		{[]string{"App.Example.com"}, "https://APP.example.com./embed", true},
		{[]string{"app.example.com"}, "https://app.example.com:443/embed", true},
		{[]string{"app.example.com"}, "http://app.example.com/embed", false},
		{[]string{"app.example.com"}, "https://app.example.com:8443/embed", false},
		{[]string{"app.example.com:8443"}, "https://app.example.com:8443/embed", true},
		{[]string{"app.example.com"}, "https://one.app.example.com/embed", false},
		{[]string{"app.example.com"}, "https://app.example.com.other.example/embed", false},
		{[]string{"app.example.com"}, "https://app.example.com@other.example/embed", false},
		{[]string{"app.example.com"}, "https://reader@app.example.com/embed", false},
		{[]string{"app.example.com"}, "javascript:alert(1)", false},
		{[]string{"app.example.com"}, "data:text/html,1", false},
		{[]string{"*.example.com"}, "https://one.example.com/embed", true},
		{[]string{"*.example.com"}, "https://example.com/embed", false},
		{[]string{"*.example.com"}, "https://one.two.example.com/embed", false},
		{[]string{"", "*."}, "https://example.com/embed", false},
		{nil, "https://app.example.com/embed", false},
		// The server's own name and those under it, whoever names them.
		{[]string{"chat.synthetic.example"}, "https://chat.synthetic.example/messenger", false},
		{[]string{"chat.synthetic.example:8443"}, "https://chat.synthetic.example:8443/messenger", false},
		{[]string{"*.chat.synthetic.example"}, "https://a.chat.synthetic.example/", false},
	} {
		if shown := embeddable(one.domains, one.link, own); shown != one.shown {
			t.Errorf("%v shows %q: %v", one.domains, one.link, shown)
		}
	}
}

// What an app may not show is taken off its card, and the rest left on it.
func TestScrubEmbed(t *testing.T) {
	manifest := appdoc.Manifest{}
	manifest.Features.RichPreviews = &appdoc.RichPreviews{Active: true, DomainAllowlist: []string{"app.example.com"}}
	for link, kept := range map[string]bool{"https://app.example.com/1": true, "https://other.example/1": false} {
		attributes := map[string]any{"title": "synthetic", "full_size_preview": map[string]any{"is_supported": true, "mime_type": embedType, "preview_url": link}}
		scrubEmbed(manifest, map[string]any{"entity_payload": map[string]any{"attributes": attributes}}, "https://chat.synthetic.example")
		if _, has := attributes["full_size_preview"]; has != kept || attributes["title"] == nil {
			t.Errorf("%s: %v", link, attributes)
		}
	}
	scrubEmbed(manifest, nil, "")
}

// A preview's PDF is read by this server, for the person it was given and while
// it is good; what isn't one, or is too large, isn't passed on.
func TestServeEntityPreview(t *testing.T) {
	asked := http.Header{}
	app := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		asked = request.Header.Clone()
		response.Header().Set("Content-Type", "application/pdf")
		switch request.URL.Path {
		case "/pdf":
			_, _ = response.Write([]byte("%PDF-1.7 synthetic"))
		case "/moved":
			http.Redirect(response, request, "/pdf", http.StatusFound)
		case "/round":
			http.Redirect(response, request, "/round", http.StatusFound)
		case "/page":
			_, _ = response.Write([]byte("<script>synthetic</script>"))
		case "/large":
			response.Header().Set("Content-Length", strconv.Itoa(mostPreviewPDF+len("%PDF-1.7 ")))
			_, _ = response.Write([]byte("%PDF-1.7 "))
			_, _ = response.Write(make([]byte, mostPreviewPDF))
		default:
			http.Error(response, "%PDF- not here", http.StatusNotFound)
		}
	}))
	defer app.Close()
	shut := &web{appClient: newAppClient(outbound.Public)}
	open := &web{appClient: app.Client()}
	read := func(w *web, key, who string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, Prefix+"entity-previews/"+key, nil)
		request.SetPathValue("key", key)
		request.Header.Set("Cookie", "synthetic=1")
		if who != "" {
			request = request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: who, SessionID: "s"}))
		}
		response := httptest.NewRecorder()
		w.serveEntityPreview(response, request)
		return response
	}
	for path, status := range map[string]int{"/pdf": 200, "/moved": 200, "/round": 502, "/page": 502, "/large": 502, "/none": 502} {
		if got := read(open, keepEntityPDF("reader", app.URL+path), "reader"); got.Code != status || status == 200 && got.Body.String() != "%PDF-1.7 synthetic" || strings.Contains(got.Body.String(), "script") {
			t.Errorf("%s: %d %.40q", path, got.Code, got.Body.String())
		}
	}
	key := keepEntityPDF("reader", app.URL+"/pdf")
	got := read(open, key, "reader")
	if asked.Get("Cookie") != "" || asked.Get("Referer") != "" || got.Header().Get("Cache-Control") != "private, no-store" || got.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("asked with %v, answered with %v", asked, got.Header())
	}
	for who, why := range map[string]string{"": "nobody", "another": "another person"} {
		if got := read(open, key, who); got.Code != http.StatusNotFound {
			t.Errorf("read by %s: %d", why, got.Code)
		}
	}
	if got := read(shut, key, "reader"); got.Code != http.StatusBadGateway {
		t.Errorf("an address inside: %d", got.Code)
	}
	entityPDFs.mu.Lock()
	one := entityPDFs.all[key]
	one.expires = time.Now().Add(-time.Second)
	entityPDFs.all[key] = one
	entityPDFs.mu.Unlock()
	if got := read(open, key, "reader"); got.Code != http.StatusNotFound {
		t.Errorf("read once it is over: %d", got.Code)
	}
}

// heldWriter is a reader's screen: it says as what it is sent reaches it.
type heldWriter struct {
	http.ResponseWriter
	came chan int
}

func (screen heldWriter) Write(piece []byte) (int, error) {
	screen.came <- len(piece)
	return screen.ResponseWriter.Write(piece)
}

// A preview's PDF goes on as it comes, not once the whole of it is here: as many
// are read at once as there are screens open on one. One that turns out larger
// than any is, or that the app cuts off, ends as a failed answer.
func TestEntityPreviewGoesOnAsItComes(t *testing.T) {
	more := make(chan struct{})
	app := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		_, _ = response.Write(append([]byte("%PDF-1.7 "), make([]byte, 64<<10)...))
		response.(http.Flusher).Flush()
		switch request.URL.Path {
		case "/slow":
			<-more
		case "/endless":
			for sent := 0; sent <= mostPreviewPDF; sent += 1 << 20 {
				_, _ = response.Write(make([]byte, 1<<20))
			}
		case "/cut":
			panic(http.ErrAbortHandler)
		}
		_, _ = response.Write([]byte("the end"))
	}))
	defer app.Close()
	w := &web{appClient: app.Client()}
	read := func(path string, screen http.ResponseWriter) (cut bool) {
		key := keepEntityPDF("reader", app.URL+path)
		request := httptest.NewRequest(http.MethodGet, Prefix+"entity-previews/"+key, nil)
		request.SetPathValue("key", key)
		defer func() { cut = recover() == http.ErrAbortHandler }()
		w.serveEntityPreview(screen, request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: "reader", SessionID: "s"})))
		return false
	}

	came, whole, done := make(chan int, 1<<10), httptest.NewRecorder(), make(chan bool, 1)
	go func() { done <- read("/slow", heldWriter{whole, came}) }()
	select {
	case <-came:
	case <-time.After(10 * time.Second):
		t.Error("nothing of a PDF went on before all of it had come")
	}
	close(more)
	if cut := <-done; cut || whole.Code != http.StatusOK || !strings.HasSuffix(whole.Body.String(), "the end") {
		t.Errorf("one that comes slowly: cut off %v, %d, %d bytes", cut, whole.Code, whole.Body.Len())
	}
	for _, path := range []string{"/endless", "/cut"} {
		if !read(path, httptest.NewRecorder()) {
			t.Errorf("%s: answered as a whole PDF", path)
		}
	}
}
