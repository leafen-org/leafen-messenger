package messenger

import (
	"bytes"
	"context"
	"crypto/hmac"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A file's address names the file, and is nobody's right to it: within the
// messenger it is a path alone (filePath). As an answer, an event of the live
// line or an app's delivery goes out, each address in it is given to whoever
// reads it (given): who they are, by what they are here, and until when, signed
// with the file. A browser sends no sign-in with a picture, a video or a
// download, so the address says whose it is; the sign-in, the person's place and
// their right to the file are asked each time one is opened (file_opened.go), so
// it ends with any of them, and before its time.

// filesPath is what a file's address begins with.
const filesPath = Prefix + "files/"

// fileReader is whom a file's address is given to: a person by the sign-in or
// the connection's key they read it with, or an app by its installation, as its
// bot or as someone (as).
type fileReader struct{ by, who, as string }

const (
	bySignIn = "s"
	byKey    = "k"
	byApp    = "a"
)

func (reader fileReader) String() string { return reader.by + "." + reader.who + "." + reader.as }

// readerOf is whom an address says it was given to, false for nobody.
func readerOf(query url.Values) (fileReader, bool) {
	parts := strings.Split(query.Get("as"), ".")
	if len(parts) != 3 || parts[1] == "" || parts[0] != byApp && parts[2] == "" {
		return fileReader{}, false
	}
	return fileReader{parts[0], parts[1], parts[2]}, true
}

// personReads is a person as the reader of what is sent to them, the zero
// reader for one with neither a sign-in nor a key.
func personReads(person account.Identity) fileReader {
	switch {
	case person.UserID == "":
	case person.SessionID != "":
		return fileReader{bySignIn, person.UserID, person.SessionID}
	case person.ConnectionID != "":
		return fileReader{byKey, person.UserID, person.ConnectionID}
	}
	return fileReader{}
}

// appReads is an app as the reader of what is sent to it, as its bot.
func appReads(installation store.Installation) fileReader {
	return fileReader{byApp, installation.ID, ""}
}

// callReads is whom a call's answer goes to.
func callReads(call *slackapi.Call) fileReader {
	if call.Token == nil {
		return personReads(call.Person)
	}
	me, ok := call.As.(caller)
	if !ok || me.installation.ID == "" {
		return fileReader{}
	}
	reader := appReads(me.installation)
	if me.bot == "" {
		reader.as = me.user.ID
	}
	return reader
}

// until is when an address given now ends. A screen's lasts between three and
// six hours, the same one for three so a browser finds what it has already; an
// app's and an agent's, who can send their token instead, half an hour to one.
func (reader fileReader) until(now time.Time) int64 {
	if reader.by == bySignIn {
		return now.Truncate(3 * time.Hour).Add(6 * time.Hour).Unix()
	}
	return now.Truncate(30 * time.Minute).Add(time.Hour).Unix()
}

// opens is what is signed for a reader's address of a file.
func (reader fileReader) opens(file string) string { return "given:" + reader.String() + ":" + file }

// windowLife is how long an address the messenger's page goes on to opens in a
// window of its own (goesOn): as long as it takes to go there.
const windowLife = 10 * time.Second

// goesOn is a file's address with a mark of the messenger's page that goes on to
// it (FilePage.tsx), which opens it in its window whether or not the browser
// says where it goes from; copied from there a moment later, it is an address
// passed on.
func (w *web) goesOn(ctx context.Context, address *string, file string) *string {
	if address == nil || !strings.HasPrefix(*address, filesPath) {
		return address
	}
	until := w.now().Add(windowLife).Unix()
	sig, err := w.sign(ctx, "window:"+file, until)
	if err != nil {
		return address
	}
	marked := withParam(*address, "window="+strconv.FormatInt(until, 10)+"."+sig)
	return &marked
}

// wentOn says whether a file's address has that mark, and its moment hasn't
// passed.
func (w *web) wentOn(ctx context.Context, query url.Values, file string) bool {
	until, sig, _ := strings.Cut(query.Get("window"), ".")
	return w.signedOK(ctx, "window:"+file, url.Values{"exp": {until}, "sig": {sig}})
}

// amp is an ampersand as the messenger's JSON writes one.
const amp = `\u0026`

// ownParam is what ends an address of a file the messenger wrote itself, with a
// mark only it can make, of that file alone: an answer carries what people and
// apps wrote beside it, and theirs may look like one of ours, wherever it leads.
const ownParam = "of="

// ownMark is a file's mark, by the key the addresses are signed with: an event
// that waits for an app over a restart is still given to it.
func (w *web) ownMark(ctx context.Context, file string) (string, error) {
	return w.sign(ctx, "own:"+file, 0)
}

// markedAddress is a file's address as the messenger answers it: marked, to be
// given to whoever is answered (given), or plain for what an export writes
// (forExport).
func (w *web) markedAddress(ctx context.Context, file store.File, path string) string {
	if ctx.Value(forExportKey{}) != nil {
		return path
	}
	mark, err := w.ownMark(ctx, file.ID)
	if err != nil {
		return path
	}
	return withParam(path, ownParam+mark)
}

type forExportKey struct{}

// forExport is the context an export's files are read in: nobody is answered them,
// so their addresses are left as they are.
func forExport(ctx context.Context) context.Context {
	return context.WithValue(ctx, forExportKey{}, true)
}

// withParam is an address with one more thing said after its path.
func withParam(address, param string) string {
	if strings.Contains(address, "?") {
		return address + "&" + param
	}
	return address + "?" + param
}

// given is an answer's or an event's JSON with the files' addresses in it given
// to its reader, and without a mark for nobody known. Only those the messenger
// marked are (markedAddress), where they stand alone or, whole for an app or an
// agent, after this server's own (origin, "" on the screens).
func (w *web) given(ctx context.Context, reader fileReader, origin string, said []byte) []byte {
	if !bytes.Contains(said, []byte(ownParam)) {
		return said
	}
	until, staying := reader.until(w.now()), stayMarks{w: w, ctx: ctx, reader: reader}
	var out []byte
	from, signedFile, mark, signed := 0, "", "", ""
	for at := 0; ; {
		next := bytes.Index(said[at:], []byte(filesPath))
		if next < 0 {
			break
		}
		start := at + next
		length := bytes.IndexByte(said[start:], '"')
		if length < 0 {
			break
		}
		at = start + length
		file, param := markedFile(said[start:at])
		if file == "" {
			continue
		}
		if file != signedFile {
			var err error
			if mark, err = w.ownMark(ctx, file); err != nil {
				guard.Failed("a file's mark", err)
				return said
			}
			sig, err := w.sign(ctx, reader.opens(file), until)
			if err != nil {
				guard.Failed("a file's address signed", err)
				return said
			}
			signedFile, signed = file, "as="+url.QueryEscape(reader.String())+amp+"exp="+strconv.FormatInt(until, 10)+amp+"sig="+sig+staying.of(file)
		}
		param += start
		end := param + len(ownParam) + len(mark)
		if end > at || !hmac.Equal(said[param+len(ownParam):end], []byte(mark)) {
			continue
		}
		// What it is said in begins at a quote of the JSON's own, not at one in someone's words.
		quote := bytes.LastIndexByte(said[:start], '"')
		before, begins := string(said[quote+1:start]), quote < 1 || said[quote-1] != '\\'
		if reader.by != "" && begins && (before == "" || before == origin) {
			out = append(append(out, said[from:param]...), signed...)
			from = end
			continue
		}
		// Nobody's: the mark goes, with what joined it.
		out, from = append(out, said[from:param]...), end
		if joined := bytes.TrimSuffix(bytes.TrimSuffix(out, []byte(amp)), []byte("&")); len(joined) < len(out) {
			out = joined
		} else if rest := said[end:at]; len(rest) == 0 {
			out = out[:len(out)-1]
		} else {
			from += len(rest) - len(bytes.TrimPrefix(bytes.TrimPrefix(rest, []byte(amp)), []byte("&")))
		}
	}
	if out == nil {
		return said
	}
	return append(out, said[from:]...)
}

// markedFile is the file an address in some JSON names and where in it a mark is
// said (ownParam), "" for one that says none.
func markedFile(address []byte) (string, int) {
	query := bytes.IndexByte(address, '?') + 1
	file, _, named := bytes.Cut(address[len(filesPath):], []byte("/"))
	if query == 0 || !named || len(file) == 0 || bytes.IndexByte(address[:query], '\\') >= 0 {
		return "", 0
	}
	for at := query; ; {
		if bytes.HasPrefix(address[at:], []byte(ownParam)) {
			return string(file), at
		}
		next := bytes.IndexAny(address[at:], `&\`)
		if next < 0 {
			return "", 0
		}
		if at += next + 1; address[at-1] == '\\' {
			at = min(at+len(amp)-1, len(address))
		}
	}
}

// answered is a method's answer as its caller is given it: the names of
// channels they don't read left out (channelsNamed), what lets someone in too
// for one that only reads (key_openers.go), and its files' addresses theirs.
func (w *web) answered(ctx context.Context, call *slackapi.Call, said []byte) ([]byte, error) {
	named, err := w.channelsNamed(ctx, call, said)
	if err == nil && toldNoOpeners(call) {
		named, err = withoutOpeners(named)
	}
	if err != nil {
		return nil, err
	}
	origin := ""
	if call.Token != nil || call.Person.ConnectionID != "" {
		// Where no address is known they aren't whole either.
		origin, _ = w.api.Origin(call)
	}
	return w.given(ctx, callReads(call), origin, named), nil
}

// forApp is what an app is sent, in JSON: the messenger's addresses in it whole,
// and its files' the app's own.
func (w *web) forApp(ctx context.Context, installation store.Installation, what any, origin string) (json.RawMessage, error) {
	whole, err := slackapi.Whole(what, origin, Prefix)
	if err != nil {
		return nil, err
	}
	said, err := json.Marshal(whole)
	if err != nil {
		return nil, err
	}
	return w.given(ctx, appReads(installation), origin, said), nil
}

// heardAs is an event as one connection of the live line is sent it.
func (w *web) heardAs(ctx context.Context, person account.Identity, said []byte) []byte {
	if person.Grade == account.GradeRead {
		plain, err := withoutOpeners(said)
		if err != nil {
			guard.Failed("an event for a key that only reads", err)
			return []byte(`{}`)
		}
		said = plain
	}
	return w.given(ctx, personReads(person), "", said)
}
