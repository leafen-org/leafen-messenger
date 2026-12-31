package messenger

import (
	"context"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/typedvalues"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A message deleted, and the files it was sent with. They are files of their
// own, among everyone's who read the conversation, and stay there as the
// message goes, which the answer says (files_left) — unless the person who
// deletes it, on the messenger's own screens, has them go too (files): those
// nowhere but on it (here), those somewhere else as well (elsewhere), or taken
// back with its words, to be sent again (back). An app or an agent deletes the
// message alone: what it was let do, or its person said yes to, was that, and
// files.delete asks of a file.

// What becomes of a deleted message's files, as chat.delete's files says it.
const (
	filesHere      = "here"
	filesElsewhere = "elsewhere"
	filesBack      = "back"
)

func (w *web) chatDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, message, err := w.message(ctx, me, call, "ts")
	if err != nil {
		return nil, err
	}
	if err := w.deletable(ctx, me, channel, message); err != nil {
		return nil, err
	}
	answer := chatDeleteAnswer{Channel: channel.ID, TS: store.TS(message.TS)}
	_, away := w.hostElsewhere(ctx, me.data, channel)
	// Read before it goes: where a file is besides.
	going, back := []store.File{}, false
	if how := typedvalues.Split(arg(call, "files")); len(how) > 0 && ownScreen(me, call) {
		here, elsewhere, err := w.goesWith(ctx, me, message, away)
		if err != nil {
			return nil, err
		}
		if slices.Contains(how, filesHere) {
			going = append(going, here...)
		}
		if slices.Contains(how, filesElsewhere) {
			going = append(going, elsewhere...)
		}
		if back = slices.Contains(how, filesBack); back {
			going = append(slices.Clone(here), elsewhere...)
		}
	}
	if err := w.takeAway(ctx, me, channel, message); err != nil {
		return nil, err
	}
	gone := map[int64]bool{}
	for _, file := range going {
		if back {
			err = w.fileBack(ctx, me, file, channel, message)
		} else {
			err = w.deleteFile(ctx, me, file)
		}
		if err != nil && !errors.Is(err, store.ErrFileKept) {
			return nil, err
		}
		gone[file.PK] = err == nil
	}
	for _, file := range message.Files {
		if !gone[file.PK] {
			answer.FilesLeft = append(answer.FilesLeft, saidFile(file))
		}
	}
	return slackapi.Answer(answer), nil
}

// chatDeleteFiles says which files may go with a message its caller is about
// to delete (chat.delete.files, the messenger's own), those nowhere else apart
// from those that are.
func (w *web) chatDeleteFiles(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, message, err := w.message(ctx, me, call, "ts")
	if err != nil {
		return nil, err
	}
	if err := w.deletable(ctx, me, channel, message); err != nil {
		return nil, err
	}
	_, away := w.hostElsewhere(ctx, me.data, channel)
	here, elsewhere, err := w.goesWith(ctx, me, message, away)
	if err != nil {
		return nil, err
	}
	answer := chatDeleteFilesAnswer{Here: []chatFileWire{}, Elsewhere: []chatFileWire{}}
	for _, file := range here {
		answer.Here = append(answer.Here, saidFile(file))
	}
	for _, file := range elsewhere {
		answer.Elsewhere = append(answer.Elsewhere, saidFile(file))
	}
	return slackapi.Answer(answer), nil
}

// goesWith is the one rule of which of a message's files its deleter may have
// go with it: their own, as files.delete has it (ownFile), that were uploaded —
// not a canvas or a list, which stand by themselves, nor one an app keeps
// elsewhere —, where the conversation is this server's: another's has its copy,
// which stays there. Those nowhere but on the message apart from the rest.
func (w *web) goesWith(ctx context.Context, me caller, message store.Stored, away bool) (here, elsewhere []store.File, err error) {
	if away {
		return nil, nil, nil
	}
	for _, file := range message.Files {
		if file.User != me.user.PK || file.Given() || file.App != "" || strings.HasPrefix(file.URL, hostFilePrefix) {
			continue
		}
		stands, err := me.data.StandsElsewhere(ctx, file, message.Conversation, message.TS)
		if err != nil {
			return nil, nil, err
		}
		if stands {
			elsewhere = append(elsewhere, file)
		} else {
			here = append(here, file)
		}
	}
	return here, elsewhere, nil
}

// fileBack takes a file off a deleted message, so it is its owner's alone
// again as it waits in their box; one a hold or a rule keeps stays on it,
// store.ErrFileKept.
func (w *web) fileBack(ctx context.Context, me caller, file store.File, channel store.Channel, message store.Stored) error {
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.TakeFileOff(file.PK, channel.PK, message.TS) }); err != nil {
		return err
	}
	w.fileLeftMessages(ctx, me, file, []store.FileShare{{Conversation: channel.PK, TS: message.TS}})
	return nil
}

// ownScreen says whether a person made a call themselves, on the messenger's
// own screens: no app's token, no installed app's request, no agent's key.
func ownScreen(me caller, call *slackapi.Call) bool {
	return me.app == "" && me.account.App == (account.App{}) && call.Person.App.ID == "" && !me.account.Key()
}

func saidFile(file store.File) chatFileWire {
	return chatFileWire{ID: file.ID, Name: cmpOr(file.Title, file.Name)}
}

// deleteMessage takes a message away and tells whoever sees it.
func (w *web) deleteMessage(ctx context.Context, me caller, channel store.Channel, message store.Stored) error {
	now := w.now()
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.Delete(channel.PK, message.TS, me.user.PK, now)
	}); err != nil {
		return err
	}
	w.tellDeleted(ctx, me, channel, message.TS)
	if message.Metadata != "" {
		if people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{message.User}); err == nil {
			w.tellMetadata(ctx, me, channel, nil, messageObject(message, people, me.workspace.ID))
		}
	}
	// Its files are no longer shared there.
	for _, file := range message.Files {
		w.tellFileUnshared(ctx, me, channel, file.ID)
	}
	return nil
}
