package messenger

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/filenames"
	"leafen.org/leafen/internal/servedfiles"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A file's bytes are read at its address (file_given.go says whose it is, and
// file_opened.go who opens it).

// sign signs what an address opens until a time, with the messenger's key.
func (w *web) sign(ctx context.Context, what string, until int64) (string, error) {
	data := w.service.Data()
	if data == nil {
		return "", errNotOpen
	}
	key, err := data.LinkKey(ctx)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	_, _ = fmt.Fprintf(mac, "%s:%d", what, until)
	return hex.EncodeToString(mac.Sum(nil))[:40], nil
}

// signedOK checks an address's signature and that its time hasn't passed.
func (w *web) signedOK(ctx context.Context, what string, query url.Values) bool {
	until, err := strconv.ParseInt(query.Get("exp"), 10, 64)
	if err != nil || until < w.now().Unix() {
		return false
	}
	want, err := w.sign(ctx, what, until)
	return err == nil && hmac.Equal([]byte(want), []byte(query.Get("sig")))
}

// filePath is a file's own address, which says whose bytes and opens nothing by
// itself: it is given to whoever is answered it (given).
func filePath(file store.File) string { return filesPath + file.ID + "/" + url.PathEscape(file.Name) }

// stillPath is that of a clip's still picture, and of a remote file's.
func stillPath(file store.File) string { return filesPath + file.ID + "/thumb.jpg?thumb=1" }

// serveFile answers a file's bytes at its address, to whoever may read it as it
// is opened. pages answer an address that opens nothing in a window of its own:
// the messenger's page knows who is signed in there.
func (w *web) serveFile(pages http.Handler) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		data := w.service.Data()
		w.service.mu.RLock()
		area := w.service.files
		w.service.mu.RUnlock()
		if data == nil || area == nil {
			http.Error(response, "service_unavailable", http.StatusServiceUnavailable)
			return
		}
		// What a browser kept of a picture on a screen is no answer to its
		// address opened in a window.
		response.Header().Add("Vary", "Sec-Fetch-Dest, Accept")
		file, me, err := w.fileAsked(request, data)
		if err == nil {
			// One an owner exported (fileHeld) is out already, and one its reader
			// put up and hasn't sent is theirs.
			kept := staysNot
			if me.data != nil && file.PK != 0 {
				kept, err = stays(request.Context(), data, me, file)
			}
			if err == nil && (kept == staysNot || kept == staysUntaken && !saves(request, file)) {
				w.answerFile(response, request, file, me)
				return
			}
			if err == nil && !taking(request) && !inOwnWindow(request) && drawnAlone(request, file) {
				w.serveBlurred(response, request, data, asStill(request, file))
				return
			}
			if err == nil {
				err = refuseStaying()
			}
		}
		var refusal *slackapi.Error
		if !errors.As(err, &refusal) {
			guard.Failed("file opened", err)
			http.Error(response, "file_unreadable", http.StatusInternalServerError)
			return
		}
		if inOwnWindow(request) {
			pages.ServeHTTP(response, request)
			return
		}
		response.Header().Set("Cache-Control", "no-store")
		status := http.StatusForbidden
		if refusal.Code == "file_not_found" {
			status = http.StatusNotFound
		}
		http.Error(response, refusal.Code, status)
	}
}

// taking says whether a file's address is opened to download it.
func taking(request *http.Request) bool {
	query := request.URL.Query()
	return query.Get("download") != "" && query.Get("thumb") == ""
}

// saves says whether a browser saves what it is given at a file's address: asked
// to, or in a window of its own, of a kind no window shows. The messenger's
// screens read one of those to draw it.
func saves(request *http.Request, file store.File) bool {
	query := request.URL.Query()
	return taking(request) || inOwnWindow(request) && query.Get("thumb") == "" && !query.Has("page") && !servedfiles.Decide(file.Name, file.Mimetype, false).InPlace()
}

// drawnAlone says whether a file's address is opened for a picture: a picture's
// own, or a clip's still.
func drawnAlone(request *http.Request, file store.File) bool {
	query := request.URL.Query()
	return query.Get("thumb") != "" || strings.HasPrefix(file.Mimetype, "image/") && !query.Has("page") && !query.Has("canvas")
}

// asStill is a file as its address asks for it: its still picture, for one
// opened for that.
func asStill(request *http.Request, file store.File) store.File {
	if request.URL.Query().Get("thumb") != "" {
		file.StoredKey, file.Mimetype, file.Name = file.ThumbKey, "image/jpeg", file.ID+".jpg"
	}
	return file
}

// answerFile answers what an address asks of a file its reader (me, nobody where
// none is known) may read: a canvas as an export downloads it, a PDF's page, a
// clip's still picture, or its bytes.
func (w *web) answerFile(response http.ResponseWriter, request *http.Request, file store.File, me caller) {
	query, data := request.URL.Query(), w.service.Data()
	still := query.Get("thumb") != ""
	if query.Has("canvas") {
		w.serveCanvasHTML(response, request, data, file)
		return
	}
	// A PDF's page, drawn (file_pdf.go).
	if query.Has("page") && !still {
		w.servePDFPage(response, request, data, file)
		return
	}
	taken := taking(request)
	// A shared channel's file its host keeps is fetched from there.
	if file.StoredKey == "" && strings.HasPrefix(file.URL, hostFilePrefix) && !still {
		if taken {
			w.noteDownload(request, readThrough(data, me), file, me.user.ID)
		}
		w.serveHostFile(response, request, file)
		return
	}
	file = asStill(request, file)
	if file.StoredKey == "" {
		http.NotFound(response, request)
		return
	}
	w.serveKept(response, request, file, func() {
		if taken {
			w.noteDownload(request, readThrough(data, me), file, me.user.ID)
		}
	})
	if !still {
		w.learnPicture(request, data, file)
	}
}

// serveKept answers a file's bytes kept here; opened hears that they are.
func (w *web) serveKept(response http.ResponseWriter, request *http.Request, file store.File, opened func()) {
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if area == nil {
		http.Error(response, "service_unavailable", http.StatusServiceUnavailable)
		return
	}
	bytes, err := area.Open(request.Context(), file.StoredKey)
	if err != nil {
		http.NotFound(response, request)
		return
	}
	defer bytes.Close()
	opened()
	response.Header().Set("Cache-Control", fileKeptFor(request))
	if err := servedfiles.ServeByAddress(response, request, servedfiles.File{Name: filenames.Kept(file.Name), Type: file.Mimetype, Modified: bytes.ModTime()},
		request.URL.Query().Get("download") != "", bytes); err != nil {
		guard.Failed("file answered", err)
		http.Error(response, "file_unreadable", http.StatusInternalServerError)
	}
}

// fileKeptFor is how long a browser keeps a file opened at its address: an hour as
// its reader's screens draw it, and in a window of its own asked again each
// time, so it doesn't open again once they signed out.
func fileKeptFor(request *http.Request) string {
	if inOwnWindow(request) {
		return "private, no-cache"
	}
	return "private, max-age=3600"
}
