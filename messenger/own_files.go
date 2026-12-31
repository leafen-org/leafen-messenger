package messenger

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"leafen.org/leafen/internal/storedfiles"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What someone here puts in a conversation another server keeps is kept by
// that server, and here too, as a place for it stands (store's own_files.go):
// it stays theirs once the sharing ends, the channel is deleted or that server
// is gone. It is kept as it is put up (uploadTo), under the key it has here
// already, so its bytes are here once. What went before, or came back with a
// channel's history, is brought from that server on the side, a file at a
// time (ownFiles). While the two still share it, that server's word on it
// goes first — it may have deleted or hidden it —, and the one here opens
// where that server doesn't answer.

const (
	// ownFilesEvery is how often files of people here whose bytes are only at
	// another server are looked for, beside when one comes.
	ownFilesEvery = time.Hour
	// ownFilesPace is the rest between two of them: a server is asked for
	// fewer than it takes from one in a minute (requestsPerServer).
	ownFilesPace = 250 * time.Millisecond
	// ownFilesAtOnce is how many are read from the messenger's file at a time.
	ownFilesAtOnce = 100
)

// keepOwn keeps here the bytes of a file the caller put at a server, by its
// ID there.
func (w *web) keepOwn(ctx context.Context, me caller, server, id string, file putFile) {
	if file.kept == "" || me.remote != "" || !store.RemoteIDOK(id) {
		return
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.KeepOwn(hostFilePrefix+server+"/"+id, file.kept, file.size, w.now())
	}); err != nil {
		// It is brought from there as those before it are.
		guard.Failed("own file kept", err)
	}
}

// ownFiles brings here the bytes of the files people here put at other
// servers that aren't here yet.
type ownFiles struct {
	web  *web
	wake chan struct{}
}

// look has it look for them now.
func (own *ownFiles) look() {
	if own == nil {
		return
	}
	select {
	case own.wake <- struct{}{}:
	default:
	}
}

func (own *ownFiles) run() {
	next := time.NewTimer(0)
	defer next.Stop()
	for {
		select {
		case <-own.web.loops.over():
			return
		case <-own.wake:
		case <-next.C:
		}
		if !own.web.unheld() {
			return
		}
		if err := own.bring(own.web.loops.ctx()); err != nil && own.web.loops.ctx().Err() == nil {
			guard.Failed("own files brought", err)
		}
		next.Reset(ownFilesEvery)
	}
}

// bring brings those there are. A server that doesn't answer is left until
// the next time; a file it doesn't give is asked for again in a day, later
// each time.
func (own *ownFiles) bring(ctx context.Context) error {
	w := own.web
	data := w.service.Data()
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if data == nil || area == nil {
		return nil
	}
	away := map[string]bool{}
	for after := int64(0); ; {
		files, err := data.OwnMissing(ctx, hostFilePrefix, w.now(), after, ownFilesAtOnce)
		if err != nil {
			return err
		}
		for _, file := range files {
			after = file.PK
			server, _, _ := strings.Cut(strings.TrimPrefix(file.URL, hostFilePrefix), "/")
			if away[server] {
				continue
			}
			err := own.bringOne(ctx, data, area, file)
			switch {
			case ctx.Err() != nil, errors.Is(err, storedfiles.ErrNoRoom):
				// One the disk has no room for waits until it has.
				return ctx.Err()
			case errors.Is(err, errHostAway):
				away[server] = true
			case err != nil:
				if err := data.Write(ctx, func(writer *store.Writer) error { return writer.OwnNotCome(file.URL, w.now()) }); err != nil {
					return err
				}
			}
			select {
			case <-w.loops.over():
				return nil
			case <-time.After(ownFilesPace):
			}
		}
		if len(files) < ownFilesAtOnce {
			break
		}
	}
	return data.Write(ctx, func(writer *store.Writer) error { return writer.ForgetOwn(w.now().Add(-uploadLife)) })
}

// errHostAway is a server that gives no file now: gone, off, or refusing.
var errHostAway = errors.New("messenger: a file's host doesn't answer")

func (own *ownFiles) bringOne(ctx context.Context, data *store.Store, area *storedfiles.Area, file store.File) error {
	w := own.web
	bytes, known, err := w.hostFile(ctx, data, file)
	if err != nil || known.Trust == "blocked" || w.plainWith(known.Address) != "" {
		return errHostAway
	}
	ctx, cancel := context.WithTimeout(ctx, askWait+time.Duration(file.Size/askPace)*time.Second)
	defer cancel()
	bytes.ctx = ctx
	defer bytes.Close()
	if err := bytes.begin(); errors.Is(err, store.ErrNotFound) {
		return err
	} else if err != nil {
		return errHostAway
	}
	stored, err := area.Put(ctx, bytes, bytes.size)
	if err != nil {
		return err
	}
	return data.Write(context.WithoutCancel(ctx), func(writer *store.Writer) error {
		return writer.KeepOwn(file.URL, stored.Key, stored.Size, w.now())
	})
}

// ownKept is a file someone here put at another server, as one kept here:
// what it is read by once that server isn't asked.
func ownKept(file store.File) store.File {
	file.StoredKey, file.URL = file.OwnKey, ""
	return file
}

// theirOwn says whether a file here was put up by someone of a server, which
// is given it whether or not a channel is shared with it still: what its
// people put here stays theirs.
func theirOwn(request *http.Request, data *store.Store, file store.File, server string) bool {
	from, err := data.PutUpFrom(request.Context(), file.PK, server)
	return err == nil && from
}
