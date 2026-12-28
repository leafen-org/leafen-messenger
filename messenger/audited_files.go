package messenger

import (
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// The audit log's records of files, canvases and lists: made, put somewhere,
// opened to someone, taken back, downloaded and deleted.

// fileKindNamed is what a record calls a file: a canvas and a list by what they
// are, as the Audit Logs API's actions on each begin.
func fileKindNamed(file store.File) string {
	switch file.Filetype {
	case store.CanvasFiletype:
		return "canvas"
	case store.ListFiletype:
		return "list"
	}
	return "file"
}

func fileEntity(file store.File) map[string]any {
	kind := fileKindNamed(file)
	named := map[string]any{"id": file.ID, "name": file.Name, "filetype": file.Filetype}
	if file.Given() {
		named["name"] = file.Title
	}
	return map[string]any{"type": kind, kind: named}
}

// auditFile records what was done to a file: file_deleted, canvas_deleted or
// list_deleted, by what it is.
func auditFile(writer *store.Writer, me caller, file store.File, what string, details map[string]any, at time.Time) error {
	return auditAt(writer, me, fileKindNamed(file)+"_"+what, fileEntity(file), details, at)
}

// placeSaid is a conversation as a record's details name it: a direct message by
// what it is alone.
func placeSaid(channel store.AuditedChannel) map[string]any {
	return map[string]any{"channel": map[string]any{"id": channel.ID, "name": channel.Name, "privacy": channel.Kind}}
}

// madeOf makes a file of an upload of the caller's.
func madeOf(writer *store.Writer, me caller, upload store.Upload, title string, at time.Time) (store.File, error) {
	mimetype, filetype := fileKind(upload.Filename)
	file, err := writer.CompleteUpload(upload.ID, me.user.PK, me.workspace.Org, title, mimetype, filetype, at)
	if err != nil {
		return file, err
	}
	return file, auditFile(writer, me, file, "uploaded", nil, at)
}

// placeFile puts a file on a message, from whoever by says, and records where it
// was shared: one uploaded with the message as one there was already.
func placeFile(writer *store.Writer, me caller, file store.File, conversation, ts, by int64, at time.Time) error {
	if err := writer.ShareFile(file.PK, conversation, ts, by, at); err != nil {
		return err
	}
	return sharedIn(writer, me, file, conversation, at)
}

func sharedIn(writer *store.Writer, me caller, file store.File, conversation int64, at time.Time) error {
	channel, err := writer.AuditedChannel(conversation)
	if err != nil {
		return err
	}
	return auditFile(writer, me, file, "shared", placeSaid(channel), at)
}

// putFiles puts files on a message as they came with it.
func putFiles(writer *store.Writer, me caller, files []store.File, conversation, ts int64, at time.Time) error {
	for _, file := range files {
		if err := placeFile(writer, me, file, conversation, ts, me.user.PK, at); err != nil {
			return err
		}
	}
	return nil
}

func isPicked(picked map[string]store.File, file store.File) bool {
	for _, one := range picked {
		if one.PK == file.PK {
			return true
		}
	}
	return false
}

// shareOriginals puts the files of what a message forwards on it.
func (w *web) shareOriginals(writer *store.Writer, me caller, said saying, conversation, ts int64) error {
	files, err := writer.ShareOriginals(said.attachments, conversation, ts, said.by(me), w.now())
	if err != nil {
		return err
	}
	for _, file := range files {
		if err := sharedIn(writer, me, file, conversation, w.now()); err != nil {
			return err
		}
	}
	return nil
}

// reachRank orders what someone may do with a canvas or a list.
var reachRank = map[string]int{"": 0, "read": 1, store.AccessComment: 2, "write": 3}

// changeReach changes who may open a canvas or a list, and records each way it
// changed: what a person or a conversation may do with it, what its link does,
// and whose it is. Nothing is recorded of what stayed as it was.
func changeReach(writer *store.Writer, me caller, file store.File, at time.Time, change func() error) error {
	was, err := writer.FileReach(file.PK)
	if err != nil {
		return err
	}
	if err := change(); err != nil {
		return err
	}
	now, err := writer.FileReach(file.PK)
	if err != nil {
		return err
	}
	say := func(what string, details map[string]any, before, after string) error {
		if before != "" {
			details["previous_value"] = before
		}
		if after != "" {
			details["new_value"] = after
		}
		return auditFile(writer, me, file, what, details, at)
	}
	person := func(user int64) (map[string]any, error) {
		who, err := writer.AuditedPerson(file.Org, user)
		return map[string]any{"user_id": who.ID, "user_name": who.Name}, err
	}
	if was.Owner != now.Owner {
		details, err := person(now.Owner)
		if err != nil {
			return err
		}
		if err := say("ownership_transferred", details, "", ""); err != nil {
			return err
		}
	}
	if was.Everyone != now.Everyone {
		what := "linksharing_enabled"
		if now.Everyone == "" {
			what = "linksharing_disabled"
		}
		if err := say(what, map[string]any{}, was.Everyone, now.Everyone); err != nil {
			return err
		}
	}
	for _, whom := range now.Whom(was) {
		before, after := was.Given[whom], now.Given[whom]
		// Who it was handed to, and from, is said by that.
		if before == after || was.Owner != now.Owner && (whom.User != 0 && (whom.User == was.Owner || whom.User == now.Owner)) {
			continue
		}
		var details map[string]any
		if whom.Conversation == 0 {
			details, err = person(whom.User)
		} else {
			var channel store.AuditedChannel
			channel, err = writer.AuditedChannel(whom.Conversation)
			details = placeSaid(channel)
			moved := map[bool]string{true: "shared", false: "unshared"}[before == ""]
			if err == nil && (before == "" || after == "") {
				err = auditFile(writer, me, file, moved, placeSaid(channel), at)
			}
		}
		if err != nil {
			return err
		}
		what := "access_downgraded"
		switch {
		case before == "":
			what = "access_added"
		case after == "":
			what = "access_revoked"
		case reachRank[after] > reachRank[before]:
			what = "access_upgraded"
		}
		if err := say(what, details, before, after); err != nil {
			return err
		}
	}
	return nil
}
