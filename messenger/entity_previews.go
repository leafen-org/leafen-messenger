package messenger

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/appdoc"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// How much of what they lead to apps' links show, as the workspace's setting
// and the administrators of each app say, and a Work Object's full-size preview
// (attributes.full_size_preview): a picture or a PDF, read from the app by this
// server for whoever looks, or a page of the app's own, in a frame shut in —
// only where the workspace lets apps show those, over HTTPS, from a domain the
// app names.

const (
	// embedType is the kind of a preview that is a page of the app's own.
	embedType = "application/vnd.slack-embed"
	// mostPreviewPDF is the largest PDF read for a preview.
	mostPreviewPDF = 50 << 20
	// previewWait is how long more of one is waited for, and previewLife how
	// long its address here is good.
	previewWait = time.Minute
	previewLife = 10 * time.Minute
)

// linkPreviews are how much apps' links show, for the screens that draw them.
func linkPreviews(ctx context.Context, me caller) (linkPreviewsWire, error) {
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return linkPreviewsWire{}, err
	}
	apps, err := me.data.AdminAppPreviews(ctx, me.workspace.Org)
	return linkPreviewsWire{Shown: set.LinkPreviews, Apps: apps}, err
}

// embeddable says whether a page may stand in an app's preview: over HTTPS, at
// one of the domains the app names — *. is one name under a domain, and a port
// is named with it — and never at this server's own name, to whose pages a
// reader is signed in.
func embeddable(domains []string, link, own string) bool {
	at, err := url.Parse(link)
	if err != nil || at.Scheme != "https" || at.Hostname() == "" || at.User != nil {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(at.Hostname()), ".")
	if here, err := url.Parse(own); err == nil && here.Hostname() != "" {
		if mine := strings.ToLower(here.Hostname()); host == mine || strings.HasSuffix(host, "."+mine) {
			return false
		}
	}
	if port := at.Port(); port != "" && port != "443" {
		host += ":" + port
	}
	return slices.ContainsFunc(domains, func(domain string) bool {
		domain = strings.ToLower(domain)
		if under, any := strings.CutPrefix(domain, "*."); any {
			name, rest, _ := strings.Cut(host, ".")
			return name != "" && under != "" && rest == under
		}
		return domain != "" && host == domain
	})
}

// fullSize is what an entity says of its full-size preview, nil for nothing.
func fullSize(entity any) (attributes, full map[string]any) {
	body, _ := entity.(map[string]any)
	payload, _ := body["entity_payload"].(map[string]any)
	attributes, _ = payload["attributes"].(map[string]any)
	full, _ = attributes["full_size_preview"].(map[string]any)
	return attributes, full
}

func mimeOf(full map[string]any) string {
	kind, _ := full["mime_type"].(string)
	kind, _, _ = strings.Cut(kind, ";")
	return strings.ToLower(strings.TrimSpace(kind))
}

// scrubEmbed takes a page an app may not show out of an entity it puts on a
// message.
func scrubEmbed(manifest appdoc.Manifest, entity any, own string) {
	attributes, full := fullSize(entity)
	if link, _ := full["preview_url"].(string); link != "" && mimeOf(full) == embedType && !embeddable(domainsOf(manifest), link, own) {
		delete(attributes, "full_size_preview")
	}
}

func domainsOf(manifest appdoc.Manifest) []string {
	if manifest.Features.RichPreviews == nil {
		return nil
	}
	return manifest.Features.RichPreviews.DomainAllowlist
}

// entityPreview takes an entity's full-size preview out of what a screen is
// given, as the screen draws it: what kind it is and where it is read, or why
// the app can't give one; nil for none it has, or may show.
func (w *web) entityPreview(ctx context.Context, data *store.Store, one heardBy, workspace store.Workspace, reader string, entity map[string]any) (map[string]any, error) {
	attributes, full := fullSize(entity)
	if full == nil {
		return nil, nil
	}
	delete(attributes, "full_size_preview")
	if failed, _ := full["error"].(map[string]any); failed["code"] != nil && failed["code"] != "" {
		return map[string]any{"kind": "failed", "code": failed["code"], "message": failed["message"]}, nil
	}
	link, _ := full["preview_url"].(string)
	at, err := url.Parse(link)
	if full["is_supported"] != true || link == "" || err != nil || at.Hostname() == "" || at.Scheme != "https" && at.Scheme != "http" {
		return nil, nil
	}
	switch kind := mimeOf(full); {
	case kind == embedType:
		previews := one.manifest.Features.RichPreviews
		about, _ := entity["entity_type"].(string)
		if previews == nil || !previews.Active || about != "" && !slices.Contains(previews.EntityTypes, about) || !embeddable(previews.DomainAllowlist, link, w.origin()) {
			return nil, nil
		}
		set, err := settingsOf(ctx, data, workspace.ID)
		if err != nil || !set.EmbeddedApps {
			return nil, err
		}
		return map[string]any{"kind": "embed", "url": link, "same_origin": previews.AllowSameOrigin}, nil
	case strings.HasPrefix(kind, "image/"):
		return map[string]any{"kind": "image", "url": link}, nil
	case kind == "application/pdf":
		return map[string]any{"kind": "pdf", "url": Prefix + "entity-previews/" + keepEntityPDF(reader, link)}, nil
	}
	return nil, nil
}

// entityPDF is a PDF a preview is of: where the app has it, and whose screen
// it was given.
type entityPDF struct {
	reader, link string
	expires      time.Time
}

var entityPDFs = struct {
	mu  sync.Mutex
	all map[string]entityPDF
}{all: map[string]entityPDF{}}

func keepEntityPDF(reader, link string) string {
	key, now := newSecret("", 24), time.Now()
	entityPDFs.mu.Lock()
	defer entityPDFs.mu.Unlock()
	for old, one := range entityPDFs.all {
		if now.After(one.expires) {
			delete(entityPDFs.all, old)
		}
	}
	entityPDFs.all[key] = entityPDF{reader: reader, link: link, expires: now.Add(previewLife)}
	return key
}

// serveEntityPreview reads a preview's PDF from its app for the person whose
// screen it was given: the app learns neither who reads nor from where.
func (w *web) serveEntityPreview(response http.ResponseWriter, request *http.Request) {
	entityPDFs.mu.Lock()
	one, known := entityPDFs.all[request.PathValue("key")]
	entityPDFs.mu.Unlock()
	reader, signedIn := account.FromContext(request.Context())
	if !known || !signedIn || reader.UserID != one.reader || time.Now().After(one.expires) {
		http.NotFound(response, request)
		return
	}
	pdf, err := w.previewPDF(request.Context(), one.link)
	if err != nil {
		http.Error(response, "preview_unreachable", http.StatusBadGateway)
		return
	}
	defer pdf.Close()
	header := response.Header()
	header.Set("Content-Type", "application/pdf")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Content-Security-Policy", "default-src 'none'; sandbox; frame-ancestors 'none'")
	header.Set("Cache-Control", "private, no-store")
	// It goes on as it comes, never whole in memory: as many are read at once as
	// there are screens open on one, each for as long as its network takes. One
	// that turns out larger, or that the app cuts off, ends as a failed answer
	// rather than as a shorter PDF.
	if sent, err := io.Copy(response, io.LimitReader(pdf, mostPreviewPDF+1)); err != nil || sent > mostPreviewPDF {
		panic(http.ErrAbortHandler)
	}
}

var errNoPDF = errors.New("no PDF of a size to show is there")

// comingPDF is a PDF as it comes from its app, its beginning read already. The
// app is waited for, each time, no longer than previewWait; what whoever reads it
// takes of that isn't counted.
type comingPDF struct {
	from  *bufio.Reader
	body  io.Closer
	wait  *time.Timer
	leave context.CancelFunc
}

func (pdf *comingPDF) Read(into []byte) (int, error) {
	pdf.wait.Reset(previewWait)
	defer pdf.wait.Stop()
	return pdf.from.Read(into)
}

func (pdf *comingPDF) Close() error {
	pdf.wait.Stop()
	pdf.leave()
	return pdf.body.Close()
}

// previewPDF asks an app for a preview's PDF: what doesn't begin as one, or says
// it is too large, is none.
func (w *web) previewPDF(ctx context.Context, link string) (*comingPDF, error) {
	ctx, leave := context.WithCancel(ctx)
	wait := guard.After(previewWait, "a preview's PDF waited for", leave)
	pdf, err := w.askPDF(ctx, link)
	wait.Stop()
	if err != nil {
		leave()
		return nil, err
	}
	pdf.wait, pdf.leave = wait, leave
	return pdf, nil
}

func (w *web) askPDF(ctx context.Context, link string) (*comingPDF, error) {
	client := *w.outsideClient(ctx)
	client.CheckRedirect = func(_ *http.Request, before []*http.Request) error {
		if len(before) > 5 {
			return errNoPDF
		}
		return nil
	}
	asking, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	answer, err := client.Do(asking)
	if err != nil {
		return nil, err
	}
	from := bufio.NewReaderSize(answer.Body, 32<<10)
	// Shorter than that whole, it is all there is to look at.
	begins, err := from.Peek(1024)
	if err == io.EOF {
		err = nil
	}
	if err == nil && (answer.StatusCode != http.StatusOK || answer.ContentLength > mostPreviewPDF || !bytes.Contains(begins, []byte("%PDF-"))) {
		err = errNoPDF
	}
	if err != nil {
		answer.Body.Close()
		return nil, err
	}
	return &comingPDF{from: from, body: answer.Body}, nil
}
