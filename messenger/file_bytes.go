package messenger

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// bytesOf are a file's bytes, wherever they are kept, and how many.
func (w *web) bytesOf(ctx context.Context, data *store.Store, file store.File) (io.ReadCloser, int64, error) {
	return w.bytesFrom(ctx, data, file, 0)
}

// bytesFrom are a file's bytes from a place in it on (from, in bytes),
// wherever they are kept, and how many it has in all: one kept here is read
// from that place, one another server keeps is asked for from there — what
// is before it is never read —, waited for no longer than a server is for
// as much (askWait, askPace). One kept here too (own_files.go) is read here
// where that server doesn't answer, or isn't asked any more.
func (w *web) bytesFrom(ctx context.Context, data *store.Store, file store.File, from int64) (io.ReadCloser, int64, error) {
	if strings.HasPrefix(file.URL, hostFilePrefix) {
		if !file.Apart {
			bytes, size, err := w.bytesThere(ctx, data, file, from)
			if file.OwnKey == "" || refusedAs(err) != "remote_unreachable" {
				return bytes, size, err
			}
		}
		file = ownKept(file)
	}
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if area == nil {
		return nil, 0, slackapi.Refuse("service_unavailable")
	}
	if file.StoredKey == "" {
		return nil, 0, slackapi.Refuse("file_not_found")
	}
	kept, err := area.Open(ctx, file.StoredKey)
	if err != nil {
		return nil, 0, slackapi.Refuse("file_not_found")
	}
	if _, err := kept.Seek(from, io.SeekStart); err != nil {
		kept.Close()
		return nil, 0, err
	}
	return kept, file.Size, nil
}

// bytesThere are they of a file another server keeps, asked of it.
func (w *web) bytesThere(ctx context.Context, data *store.Store, file store.File, from int64) (io.ReadCloser, int64, error) {
	server, id, _ := strings.Cut(strings.TrimPrefix(file.URL, hostFilePrefix), "/")
	known, err := data.RemoteServerByID(ctx, server)
	if err != nil {
		return nil, 0, slackapi.Refuse("file_not_found")
	}
	if from > 0 && from >= file.Size {
		return io.NopCloser(strings.NewReader("")), file.Size, nil
	}
	ctx, cancel := context.WithTimeout(ctx, askWait+time.Duration(file.Size/askPace)*time.Second)
	asked, err := w.signedRequest(ctx, data, http.MethodGet, known.Address, "files/"+id, nil)
	if err != nil {
		cancel()
		return nil, 0, err
	}
	if from > 0 {
		asked.Header.Set("Range", fmt.Sprintf("bytes=%d-", from))
	}
	answered, err := w.clientFor(ctx, data, known.Address).Do(asked)
	if err != nil {
		cancel()
		return nil, 0, slackapi.Refuse("remote_unreachable")
	}
	body := endsWith{answered.Body, cancel}
	if from > 0 && answered.StatusCode == http.StatusPartialContent && answered.ContentLength >= 0 {
		return body, from + answered.ContentLength, nil
	}
	if answered.StatusCode != http.StatusOK || answered.ContentLength < 0 {
		if plain := (hostSaidPlain{}); errors.As(hostPlain(answered), &plain) && plain.code == filesOff {
			body.Close()
			return nil, 0, refuseStaying()
		}
		body.Close()
		if answered.StatusCode >= http.StatusInternalServerError {
			return nil, 0, slackapi.Refuse("remote_unreachable")
		}
		return nil, 0, slackapi.Refuse("file_not_found")
	}
	// A host that gives it whole is read past what isn't asked for.
	if _, err := io.CopyN(io.Discard, body, from); err != nil && !errors.Is(err, io.EOF) {
		body.Close()
		return nil, 0, err
	}
	return body, answered.ContentLength, nil
}

// endsWith is a body read until it is closed, and what ends with it.
type endsWith struct {
	io.ReadCloser
	end func()
}

func (body endsWith) Close() error {
	defer body.end()
	return body.ReadCloser.Close()
}

// fileTextMost is the most of a file's words one answer holds, in bytes.
const fileTextMost = 64 << 10

// fileText puts a file's words on its object, when they are words: some of
// them from where the call says (content_from, in bytes), and where the
// rest begins (content_next). What agents read a file by; the names are
// ours. With its first part, a file of words that may be edited here says
// how many lines it has in all (the Web API's lines): it is never longer than
// one edit may make it, so they are counted at once.
func (w *web) fileText(ctx context.Context, me caller, call *slackapi.Call, file store.File, object *fileWire) error {
	if file.Given() || file.App != "" && !strings.HasPrefix(file.URL, hostFilePrefix) {
		return nil
	}
	from, _ := strconv.ParseInt(arg(call, "content_from"), 10, 64)
	if from < 0 || from > file.Size {
		return slackapi.Refuse("invalid_arguments")
	}
	if stay, err := stays(ctx, me.data, me, file); err != nil {
		return err
	} else if stay == staysUnseen {
		return refuseStaying()
	}
	kept, _, err := w.bytesFrom(ctx, me.data, file, from)
	if err != nil {
		return err
	}
	defer kept.Close()
	read, err := io.ReadAll(io.LimitReader(kept, fileTextMost+1))
	if err != nil {
		return err
	}
	whole := read
	if len(read) > fileTextMost {
		// Cut between two characters.
		cut := fileTextMost
		for cut > fileTextMost-utf8.UTFMax && !utf8.RuneStart(read[cut]) {
			cut--
		}
		read = read[:cut]
		object.ContentNext = from + int64(cut)
	}
	if !utf8.Valid(read) || slices.Contains(read, 0) {
		object.ContentNext = 0
		return nil
	}
	words := string(read)
	object.Content = &words
	if from > 0 {
		return nil
	}
	lines := bytes.Count(whole, []byte("\n")) + 1
	if object.ContentNext > 0 {
		if !wordsEditable(file) {
			return nil
		}
		rest, err := io.ReadAll(io.LimitReader(kept, mostWords))
		if err != nil {
			return err
		}
		lines += bytes.Count(rest, []byte("\n"))
	}
	object.Lines = lines
	// One from before they were kept, or brought from elsewhere, is counted once. Not kept, it is again the next time.
	if file.Lines == 0 && file.StoredKey != "" && ofWords(file.Mimetype) && file.Size <= mostWords {
		_ = me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetFileLines(file.PK, file.StoredKey, int64(lines)) })
	}
	return nil
}
