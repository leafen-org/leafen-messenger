package messenger

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Opening a file's address: who opens it — whoever it was given to
// (file_given.go), or who the request itself says it is by a token or a key —,
// and whether they are still let in and may still read the file, asked each
// time.

// fileAsked is the file a request's address opens, and who opens it, nobody for
// whoever holds an export's.
func (w *web) fileAsked(request *http.Request, data *store.Store) (store.File, caller, error) {
	ctx, id, query := request.Context(), request.PathValue("id"), request.URL.Query()
	if query.Get("sig") != "" && !query.Has("as") {
		file, err := w.fileHeld(ctx, data, id, query)
		return file, caller{}, err
	}
	// A person's address is their own browser's, on the messenger's screens: one
	// passed on is opened as whoever opens it, on the messenger's page. So is an
	// app's or an agent's, which a program opens, in a browser's window.
	by, _, _ := strings.Cut(query.Get("as"), ".")
	own, window := by == bySignIn, inOwnWindow(request)
	if !own {
		window = request.Header.Get("Sec-Fetch-Dest") == "document"
	}
	if own && fromElsewhere(request) || window && !fromScreens(request) && !w.wentOn(ctx, query, id) {
		return store.File{}, caller{}, slackapi.Refuse("invalid_signature")
	}
	me, err := w.openedBy(request, id)
	if err != nil {
		return store.File{}, caller{}, err
	}
	read := w.fileToOpen
	if looksAtHidden(request) {
		read = w.hiddenLookedAt
	}
	file, err := read(ctx, me, id)
	return file, me, err
}

// fileHeld is a file at an address signed as the file's alone, which opens it
// for whoever holds it: those in an export (lastingFiles), which is read where
// nobody is signed in, and those the messenger gave before a reader was in them.
func (w *web) fileHeld(ctx context.Context, data *store.Store, id string, query url.Values) (store.File, error) {
	what := "file:"
	if query.Get("thumb") != "" {
		what = "thumb:"
	} else if query.Has("canvas") {
		what = canvasExportKind
	}
	if !w.signedOK(ctx, what+id, query) {
		return store.File{}, slackapi.Refuse("invalid_signature")
	}
	file, err := data.FileByID(ctx, id)
	if err == nil && (file.Deleted || file.Hidden || file.CutOff) {
		err = store.ErrNotFound
	}
	return file, found(err, "file_not_found")
}

// openedBy is who a request opens a file as, refused for nobody, for one whose
// sign-in, key or app is no more, and for one kept out of the messenger.
func (w *web) openedBy(request *http.Request, file string) (caller, error) {
	ctx, query := request.Context(), request.URL.Query()
	// What the request itself carries goes before what its address says.
	if as, came, err := w.api.ByToken(request, filesInfoMethod, map[string]any{"file": file}); came {
		me, _ := as.(caller)
		if err == nil && me.data == nil {
			err = slackapi.Refuse("not_allowed_token_type")
		}
		return me, err
	}
	if person, ok := account.FromRequest(request); ok {
		return w.people.standing(ctx, person)
	}
	reader, ok := readerOf(query)
	if !ok || !w.signedOK(ctx, reader.opens(file), query) {
		return caller{}, slackapi.Refuse("invalid_signature")
	}
	person := account.Identity{UserID: reader.who}
	switch reader.by {
	case bySignIn:
		person.SessionID = reader.as
	case byKey:
		person.ConnectionID = reader.as
	default:
		return w.appStanding(ctx, reader.who, reader.as)
	}
	if w.checks.SessionAlive != nil {
		if alive, err := w.checks.SessionAlive(ctx, person); err != nil {
			return caller{}, err
		} else if !alive {
			return caller{}, slackapi.Refuse("account_inactive")
		}
	}
	return w.people.standing(ctx, person)
}

// standing is a person as they stand in the messenger now, by their account
// alone: what comes by an address says no name of theirs. It brings nobody in —
// one who never came is refused as one who was taken out is.
func (p *people) standing(ctx context.Context, person account.Identity) (caller, error) {
	data := p.service.Data()
	if data == nil {
		return caller{}, slackapi.Refuse("service_unavailable")
	}
	p.mu.Lock()
	known, ok := p.known[person.UserID]
	p.mu.Unlock()
	me := caller{data: data, account: person, user: known.user, workspace: known.workspace, workspaces: known.workspaces, paused: known.paused}
	if !ok || known.data != data || known.workspace.ID == "" {
		user, err := data.UserOfAccount(ctx, person.UserID)
		if err != nil {
			return caller{}, found(err, "account_inactive")
		}
		places, err := data.MemberOf(ctx, user.PK)
		if err != nil {
			return caller{}, err
		}
		if len(places) == 0 {
			return caller{}, slackapi.Refuse("account_inactive")
		}
		me.user, me.workspace, me.workspaces = user, places[0], places
		if me.paused, err = data.AccessPaused(ctx, me.workspace.Org, user.PK); err != nil {
			return caller{}, err
		}
	}
	return me, p.letIn(ctx, me)
}

// appStanding is an app as it stands now, by its installation: its bot, or
// whom it acts for (user, U…).
func (w *web) appStanding(ctx context.Context, id, user string) (caller, error) {
	data := w.service.Data()
	installation, err := data.InstallationByID(ctx, id)
	if err != nil {
		return caller{}, found(err, "account_inactive")
	}
	as := int64(0)
	if user != "" {
		if as, _, err = data.UserPK(ctx, user); err != nil {
			return caller{}, found(err, "account_inactive")
		}
	}
	me, _, err := w.installedAs(ctx, data, installation, as)
	return me, err
}

// fileToOpen is a file as whoever opens its address may read it now
// (fileOpened), or one they put up and have not sent yet, which its writer alone
// sees (draftWaiting).
func (w *web) fileToOpen(ctx context.Context, me caller, id string) (store.File, error) {
	file, err := w.fileOpened(ctx, me, id)
	if err == nil || !isRefusal(err) {
		return file, err
	}
	upload, waits := me.data.Upload(ctx, id)
	if waits != nil || upload.StoredKey == "" || upload.User != me.user.PK {
		return file, err
	}
	return putUp(upload), nil
}

// putUp is an upload not sent yet as the file it will be.
func putUp(upload store.Upload) store.File {
	file := store.File{ID: upload.ID, Name: upload.Filename, Size: upload.Length, StoredKey: upload.StoredKey}
	file.Mimetype, file.Filetype = fileKind(upload.Filename)
	return file
}

// hiddenLookedAt is a file a rule hid, for an owner looking over its alert
// (lookLink): nobody else reads it.
func (w *web) hiddenLookedAt(ctx context.Context, me caller, id string) (store.File, error) {
	file, err := me.data.FileByID(ctx, id)
	if err != nil {
		return file, found(err, "file_not_found")
	}
	if me.app == "" {
		for _, place := range me.places() {
			me.workspace = place
			if place.Org != file.Org {
				continue
			}
			if err := w.ownerOnly(ctx, me); err == nil {
				return file, nil
			} else if !isRefusal(err) {
				return file, err
			}
		}
	}
	return file, slackapi.Refuse("file_not_found")
}

// inOwnWindow says whether a request opens an address in a window of its own,
// not for a screen to draw or an app to read.
func inOwnWindow(request *http.Request) bool {
	header := request.Header
	if request.Method != http.MethodGet || header.Get("Authorization") != "" {
		return false
	}
	if drawn := header.Get("Sec-Fetch-Dest"); drawn != "" {
		return drawn == "document"
	}
	// On an address without https a browser says no more than what it takes: a
	// screen's download looks like any other, but for whose it is and the page it
	// says it is from.
	if !strings.Contains(header.Get("Accept"), "text/html") {
		return false
	}
	query, from := request.URL.Query(), askedFrom(request)
	return query.Get("download") == "" || !query.Has("as") || request.Referer() != "" && (!strings.HasPrefix(from.Path, Prefix) || from.Query().Has("as"))
}

// fromScreens says whether one of the messenger's own screens opened an address
// in a window: it is among those of this server the page it names is. A link
// someone wrote names none (rel=noreferrer), and one in a document or a comment
// elsewhere on the server names that: whoever presses it is not whom it was
// given to. Nor is a page a screen that stands at a given address itself, as
// one that signs a browser in and goes on does: it was sent there by whoever
// passed the address on.
func fromScreens(request *http.Request) bool {
	site, from := request.Header.Get("Sec-Fetch-Site"), askedFrom(request)
	return strings.HasPrefix(from.Path, Prefix) && !from.Query().Has("as") && (site == "same-origin" || site == "" && from.Host == request.Host)
}

// fromElsewhere says whether another site's page asks for it. The page a
// browser makes around a film or a sound opened in a window of its own is of no
// site (servedfiles), so it asks for the rest of what it plays as another
// site's would, but names no page it asks from.
func fromElsewhere(request *http.Request) bool {
	site, from := request.Header.Get("Sec-Fetch-Site"), askedFrom(request)
	if site != "cross-site" && site != "same-site" {
		return false
	}
	drawn := request.Header.Get("Sec-Fetch-Dest")
	return drawn != "video" && drawn != "audio" || from.Host != "" && from.Host != request.Host
}

// askedFrom is the page a request says it was made from, the zero one where it
// says none.
func askedFrom(request *http.Request) url.URL {
	asked, err := url.Parse(request.Referer())
	if err != nil {
		return url.URL{}
	}
	return *asked
}
