package messenger

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Files kept from being downloaded (admin › Security, an owner's to set). On a
// computer, but for those at the addresses the owner lists, a file is then
// neither downloaded nor seen: whatever gives its bytes asks here first, and of
// a picture gives one too small to be read (files_blurred.go). On a phone it is
// seen, and not downloaded. A canvas and a list are read in the messenger as
// ever; written out as a file, they stay too.
//
// A file goes by the workspaces it stands in, of the organization it is of, and
// by those of its reader's; one in none — in a direct message — by all of its
// reader's and of whoever put it up. What one of them keeps is kept.

// staying is how much of a file stays in the messenger for whoever asks for it.
type staying int

const (
	staysNot     staying = iota // seen and downloaded as any is
	staysUntaken                // seen, and not downloaded
	staysUnseen                 // neither
)

// filesOff is the refusal of a file kept from its reader where they are.
const filesOff = "file_downloads_off"

// filesKept says whether a change to a workspace's settings changes what is
// downloaded of its files.
func (set settings) filesKept(was settings) bool {
	return set.DownloadsOff != was.DownloadsOff || set.DownloadsOffPhones != was.DownloadsOffPhones || !slices.Equal(set.DownloadsFrom, was.DownloadsFrom)
}

func refuseStaying() error {
	return &slackapi.Error{Code: filesOff, Messages: []string{"[ERROR] A workspace this file is in keeps its files from being downloaded and read from where this request came from. " +
		"Its owner sets that, and the network addresses it doesn't hold for, in the messenger's admin pages › Security › File downloads."}}
}

// program says whether a caller is an app's token or an agent's key: whatever it
// says it runs on, it is kept as a computer is.
func (me caller) program() bool {
	return me.app != "" || me.bot != "" || me.account.ConnectionID != ""
}

// stayingAt is how much of its files a workspace keeps from where a request came
// from.
func stayingAt(ctx context.Context, keeps store.KeepsFiles, program bool) staying {
	switch {
	case !program && store.FromPhone(ctx):
		if keeps.Phones {
			return staysUntaken
		}
	case keeps.Computers && !fromAny(slackapi.AddressOf(ctx), keeps.From):
		return staysUnseen
	}
	return staysNot
}

// staysIn is how much stays of what one workspace alone keeps.
func staysIn(ctx context.Context, me caller, workspace string) (staying, error) {
	keeping, err := me.data.KeepingFiles(ctx)
	most := staysNot
	for _, one := range keeping {
		if one.Workspace == workspace {
			most = stayingAt(ctx, one, me.program())
		}
	}
	return most, err
}

// stays is how much of a file stays for the caller, where they are; for one
// nobody is known of, as by a link for anyone, by where the file stands alone.
func stays(ctx context.Context, data *store.Store, me caller, file store.File) (staying, error) {
	keeping, err := data.KeepingFiles(ctx)
	if err != nil || len(keeping) == 0 {
		return staysNot, err
	}
	return staysAmong(ctx, data, keeping, me, file)
}

func staysAmong(ctx context.Context, data *store.Store, keeping []store.KeepsFiles, me caller, file store.File) (staying, error) {
	in, err := data.FileWorkspaces(ctx, file.ID)
	if err != nil {
		return staysUnseen, err
	}
	theirs := []string{}
	if me.user.PK != 0 {
		theirs = me.heldBy(in)
	}
	if len(in) == 0 {
		of, err := data.MemberOf(ctx, file.User)
		if err != nil {
			return staysUnseen, err
		}
		for _, place := range of {
			in = append(in, place.ID)
		}
	}
	most := staysNot
	for _, one := range keeping {
		if slices.Contains(theirs, one.Workspace) || one.Org == file.Org && (slices.Contains(in, one.Workspace) || slices.Contains(in, store.EveryWorkspace)) {
			most = max(most, stayingAt(ctx, one, me.program()))
		}
	}
	return most, nil
}

// mayTake refuses writing a canvas's or a list's content out as a file for the
// caller where the workspaces it stands in keep that.
func mayTake(ctx context.Context, me caller, file store.File) error {
	kept, err := stays(ctx, me.data, me, file)
	if err == nil && kept != staysNot {
		err = refuseStaying()
	}
	return err
}

// readerNamed is whoever an address of what is written out was signed for, by
// their ID, as a caller of the workspaces they are in now.
func readerNamed(ctx context.Context, data *store.Store, id string) (caller, error) {
	pk, _, err := data.UserPK(ctx, id)
	if err != nil {
		return caller{}, err
	}
	places, err := data.MemberOf(ctx, pk)
	if err == nil && len(places) == 0 {
		err = store.ErrNotFound
	}
	if err != nil {
		return caller{}, err
	}
	return caller{data: data, user: store.User{PK: pk, ID: id}, workspace: places[0], workspaces: places}, nil
}

// listStays refuses an address a list is written out at, signed for a reader, where
// it is opened from may not have it; it says whether it did.
func listStays(ctx context.Context, response http.ResponseWriter, data *store.Store, reader, list string) bool {
	me, err := readerNamed(ctx, data, reader)
	if err == nil {
		file, missing := data.FileByID(ctx, list)
		if errors.Is(missing, store.ErrNotFound) {
			// One another server keeps, by its ID there.
			file, missing = store.File{ID: list}, nil
		}
		if err = missing; err == nil {
			err = mayTake(ctx, me, file)
		}
	}
	if err == nil || errors.Is(err, store.ErrNotFound) {
		return false
	}
	return refusedStaying(response, err)
}

// refusedStaying answers an address whose file stays, or that couldn't be asked.
func refusedStaying(response http.ResponseWriter, err error) bool {
	response.Header().Set("Cache-Control", "no-store")
	if refusedAs(err) == filesOff {
		http.Error(response, filesOff, http.StatusForbidden)
		return true
	}
	guard.Failed("whether a file stays", err)
	http.Error(response, "service_unavailable", http.StatusServiceUnavailable)
	return true
}

// stayMarks say of the files in one answer, or one event, how much of each stays
// for its reader: in the address they are given (stays), for their screens to
// offer no more. What the address opens is asked again as it is opened.
type stayMarks struct {
	w       *web
	ctx     context.Context
	reader  fileReader
	asked   bool
	keeping []store.KeepsFiles
	me      caller
}

func (marks *stayMarks) of(id string) string {
	// Only the screens draw by it.
	data := marks.w.service.Data()
	if marks.reader.by != bySignIn || data == nil {
		return ""
	}
	if !marks.asked {
		marks.asked = true
		keeping, err := data.KeepingFiles(marks.ctx)
		if err == nil && len(keeping) > 0 {
			marks.me, err = marks.w.people.standing(marks.ctx, account.Identity{UserID: marks.reader.who, SessionID: marks.reader.as})
		}
		if err != nil {
			if !isRefusal(err) {
				guard.Failed("what stays of the files answered", err)
			}
			return ""
		}
		marks.keeping = keeping
	}
	if len(marks.keeping) == 0 {
		return ""
	}
	file, err := data.FileByID(marks.ctx, id)
	if err != nil {
		return ""
	}
	kept, err := staysAmong(marks.ctx, data, marks.keeping, marks.me, file)
	if err != nil {
		guard.Failed("what stays of the files answered", err)
	}
	return map[staying]string{staysUntaken: amp + "stays=downloads", staysUnseen: amp + "stays=all"}[kept]
}
