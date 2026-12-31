package messenger

import (
	"context"
	"errors"
	"maps"
	"net/url"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Files, as Slack's Web API takes them now: files.getUploadURLExternal
// gives an address for a file's bytes (its name and length said first),
// the bytes go there by POST (raw, or a form's "file"), and
// files.completeUploadExternal makes them files — shared in a conversation
// as one message with its first words, in a thread too, when it names one.
// files.info and files.delete read and delete one. A file's bytes are read
// at its address (url_private), given to whoever is answered it
// (file_given.go), the messenger's own screens loading it as a picture; what
// isn't a picture a browser shows safely comes as a download.

// UploadMost is the most an upload's request may carry: a file of the
// largest size and the form around it. The server's own limit on a request's
// body must let it through (its routes' body limits).
const UploadMost = maxFileSize + 64<<10

// maxFileSize is the most a file may hold.
const maxFileSize = 1 << 30

func (w *web) registerFiles(api *slackapi.API) {
	api.Handle(filesGetUploadURLExternalMethod, changing(w.filesGetUploadURL))
	api.Handle(filesCompleteUploadExternalMethod, changing(w.filesCompleteUpload))
	api.Handle(filesEditMethod, changing(w.filesEdit))
	api.Handle(filesShareMethod, changing(w.filesShare))
	api.Handle(filesInfoMethod, reading(w.filesInfo))
	api.Handle(filesDeleteMethod, changing(w.filesDelete))
	api.Handle(filesListMethod, reading(w.filesList))
	w.registerRestore(api)
	api.Handle(filesAddressesMethod, reading(w.filesAddresses))
	api.Handle(filesInfosMethod, reading(w.filesInfos))
	api.Handle(filesBringMethod, changing(w.filesBring))
	api.Handle(conversationsLinksMethod, reading(w.conversationsLinks))
	api.Handle(conversationsLinkSharesMethod, reading(w.conversationsLinkShares))
	w.registerRemoteFiles(api)
}

// tellFileShared tells those who read a conversation a file was shared
// there, as Slack's file_shared.
func (w *web) tellFileShared(ctx context.Context, me caller, channel store.Channel, file, by string) {
	said := w.fileSaid(fileSharedEvent, file)
	said.ChannelID, said.UserID = channel.ID, by
	w.tellChannel(ctx, me, channel, fileEvent(said))
}

// filesOn puts a message's files on its record.
func (w *web) filesOn(ctx context.Context, message store.Stored, object *messageWire, people map[int64]store.Person) {
	if len(message.Files) == 0 || message.Deleted {
		return
	}
	object.Files = make([]map[string]any, 0, len(message.Files))
	for _, file := range message.Files {
		object.Files = append(object.Files, w.fileObject(ctx, file, people))
	}
	no := false
	object.Upload, object.DisplayAsBot = true, &no
}

// messageWithFiles is a message's object (messageObject) with its files.
func (w *web) messageWithFiles(ctx context.Context, message store.Stored, people map[int64]store.Person, team string) map[string]any {
	record := messageRecord(message, people, team)
	w.filesOn(ctx, message, &record, people)
	return slackapi.Fields(record)
}

// file is the file a call names (file), as its caller may read it: theirs,
// or on a message in a conversation they may read.
func (w *web) file(ctx context.Context, me caller, call *slackapi.Call) (store.File, error) {
	return w.fileOpened(ctx, me, arg(call, "file"))
}

// fileFor is a file as a person or a bot (reader) of the caller's
// organization may read it now, by its ID, which anyone may come to know:
// the one rule of every way by which a file goes on from its ID —
// file_not_found for one that was deleted or that they may not read.
func fileFor(ctx context.Context, me caller, reader int64, id string) (store.File, error) {
	file, err := me.data.FileByID(ctx, id)
	if err == nil && (file.Deleted || file.Org != me.workspace.Org) {
		err = store.ErrNotFound
	}
	if err != nil {
		return file, found(err, "file_not_found")
	}
	may, err := me.data.MayReadFile(ctx, reader, file)
	if err == nil && !may {
		err = slackapi.Refuse("file_not_found")
	}
	return file, err
}

func (w *web) filesInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	file, err := w.file(ctx, me, call)
	if err != nil {
		// A canvas or a list that was deleted says that and no more of itself to
		// whoever has its ID, which a message linking to it gives them.
		if gone, missing := me.data.FileByID(ctx, arg(call, "file")); missing == nil && gone.Deleted && gone.Given() && !gone.Hidden && gone.Org == me.workspace.Org {
			err = slackapi.Refuse("file_deleted")
		}
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{file.User})
	if err != nil {
		return nil, err
	}
	object, err := w.wholeFile(ctx, me, file, people)
	if err != nil {
		return nil, err
	}
	if flag(call, "content") {
		if err := w.fileText(ctx, me, call, file, &object); err != nil {
			return nil, err
		}
	}
	if flag(call, "pages") {
		if kept, err := stays(ctx, me.data, me, file); err != nil {
			return nil, err
		} else if kept != staysUnseen {
			w.filePages(ctx, me, file, &object)
		}
	}
	// Opened on a person's screen, it is among those they opened last.
	if flag(call, "opened") {
		w.noteOpened(ctx, me, file)
	}
	// The Web API's answer has its comments — the older kind, which no file
	// here has — and a cursor beside it.
	return slackapi.Answer(fileInfoAnswer{File: object, Comments: []any{}}), nil
}

// filesAddresses answers files' addresses anew, for a screen left open
// longer than those it has open them: of the files named (files, at most a
// hundred), those the caller still reads. window is the messenger's page
// asking, to go on to them (goesOn). The names are ours.
func (w *web) filesAddresses(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	wanted, err := names(call, "files")
	if err != nil {
		return nil, err
	}
	if len(wanted) == 0 || len(wanted) > 100 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	addresses := map[string]fileAddressesWire{}
	for _, id := range wanted {
		file, err := w.fileOpened(ctx, me, id)
		if refusal := (&slackapi.Error{}); errors.As(err, &refusal) {
			continue
		} else if err != nil {
			return nil, err
		}
		object := w.fileRecord(ctx, file, nil)
		if flag(call, "window") {
			object.URLPrivate, object.URLPrivateDownload = w.goesOn(ctx, object.URLPrivate, id), w.goesOn(ctx, object.URLPrivateDownload, id)
		}
		addresses[id] = fileAddressesWire{URLPrivate: object.URLPrivate, URLPrivateDownload: object.URLPrivateDownload, ThumbVideo: object.ThumbVideo}
	}
	return slackapi.Answer(filesAddressesAnswer{Files: addresses}), nil
}

func (w *web) filesDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, file, err := w.ownFile(ctx, call)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{}, w.deleteEverywhere(ctx, me, file, file.Given())
}

// ownFile is the file a files.delete deletes: one of the caller's own.
func (w *web) ownFile(ctx context.Context, call *slackapi.Call) (caller, store.File, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, store.File{}, err
	}
	file, err := w.file(ctx, me, call)
	if err == nil && file.User != me.user.PK {
		err = slackapi.Refuse("cant_delete_file")
	}
	return me, file, err
}

// deleteFile deletes a file for everyone: whoever it reached hears it went.
// Its bytes are the server's to let go of, once nothing holds them and no
// backup is reading them (its clean-up of the large-file folder).
func (w *web) deleteFile(ctx context.Context, me caller, file store.File) error {
	return w.removeFile(ctx, me, file, false, false)
}

// deleteForNow is deleteFile for a person deleting a file: a canvas or a
// list may be put back for a day (files_restore.go).
func (w *web) deleteForNow(ctx context.Context, me caller, file store.File) error {
	return w.removeFile(ctx, me, file, file.Given(), false)
}

// removeFile deletes a file here: for now, to be put back, or for good; there
// says the server that keeps it deleted it too (taken_away.go).
func (w *web) removeFile(ctx context.Context, me caller, file store.File, forNow, there bool) error {
	given := file.Given()
	accounts := map[string]bool{}
	if given {
		reached, err := me.data.FileAccounts(ctx, file.PK)
		if err != nil {
			return err
		}
		for _, account := range reached {
			accounts[account] = true
		}
	}
	// Kept by a hold or a rule, a canvas is kept as it is now.
	if file.Filetype == store.CanvasFiletype {
		if err := w.canvases.keepNow(ctx, file.ID); err != nil {
			return err
		}
	}
	// The apps of where it reached hear someone deleted it (the Events API
	// tells its workspace), read before what it reached is gone with it; let go
	// of by the rules that keep files, no app hears of it.
	gone := fileEvent(fileEventWire{Type: fileDeletedEvent, FileID: file.ID})
	if me.user.PK != 0 {
		w.placeFileEvent(ctx, me.data, file, me.workspace.ID, nil, gone)
	}
	// The servers it is a tab on hear it went, as they are told of it here.
	servers := map[string]bool{}
	if given {
		servers, _ = me.data.TabServers(ctx, file.ID)
	}
	comments, err := me.data.CommentsWith(ctx, file.PK)
	if err != nil {
		return err
	}
	var shares []store.FileShare
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		// Let go of by the rules that keep files, nobody deleted it. The record
		// is of where the file is, which goes with it.
		if me.user.PK != 0 {
			if err := auditFile(writer, me, file, "deleted", nil, w.now()); err != nil {
				return err
			}
		}
		var err error
		if forNow {
			shares, err = writer.DeleteForNow(file.PK, w.now())
		} else {
			shares, err = writer.DeleteFile(file.PK, w.now())
		}
		return err
	}); err != nil {
		return err
	}
	w.toServers(ctx, me.data, servers, file.ID, gone, "")
	if given {
		w.canvases.close(file.ID)
	}
	// Everyone it reached hears it went, as Slack's file_deleted, and whose it
	// is, who may have it waiting in a message.
	if owner, err := me.data.AccountsOf(ctx, []int64{file.User}); err == nil && owner[file.User] != "" {
		accounts[owner[file.User]] = true
	}
	seen := map[int64]bool{}
	for _, share := range shares {
		if seen[share.Conversation] {
			continue
		}
		seen[share.Conversation] = true
		if members, err := me.data.MemberAccounts(ctx, share.Conversation); err == nil {
			for _, account := range members {
				accounts[account] = true
			}
		}
	}
	gone["event_ts"] = store.TS(w.now().UnixMicro())
	w.live.SendWatching(file.ID, w.live.Watchers(file.ID), gone)
	w.live.Send(slices.Collect(maps.Keys(accounts)), gone)
	err = errors.Join(w.fileLeftComments(ctx, me, comments), w.emptiedGo(ctx, me, shares, there))
	w.fileLeftMessages(ctx, me, file, shares)
	return err
}

// stillOnSlack says a file's bytes are on Slack still, not here: one of a
// message brought from Slack (a bridge's, an import's) before they came, or
// that never could.
func stillOnSlack(file store.File) bool {
	address, err := url.Parse(file.URL)
	return file.App == "" && file.StoredKey == "" && err == nil && slackHost(address)
}
