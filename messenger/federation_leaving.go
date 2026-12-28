package messenger

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A call that leaves for another server is about something kept there — a
// conversation, a canvas or a list, a comment on one —, which that server finds
// by the argument its method takes. What a barrier has to say of it is this
// server's alone to say, so it is asked here of everything the call names, told
// by what an ID is of and never by the argument it is in: whichever of them the
// method goes by there, and whatever is named beside it, was asked about.
//
// It is asked in one place, last before the call goes: askKeeper sends an
// outgoing, and leaving alone makes one.

// about is what one of remoteMethods is about.
type about byte

const (
	// aboutConversation is about a conversation, by that one's rule (writtenIn).
	aboutConversation about = iota + 1
	// aboutFile is about a canvas or a list, or what is kept beside one. Of one
	// that writes, those a barrier may have to do with are refused a call that
	// names none the keeper has for them.
	aboutFile
)

// remoteMethods are the methods a copy may ask its host to run for one of its
// people, and what each is about; one that doesn't say keeps the server from
// starting (registerSharedCanvases).
var remoteMethods = map[string]about{
	"conversations.tabs.list": aboutConversation, "conversations.tabs.add": aboutConversation, "conversations.tabs.remove": aboutConversation,
	"conversations.tabs.rename": aboutConversation, "conversations.tabs.reorder": aboutConversation, "conversations.tabs.setPostUpdates": aboutConversation,
	// One made as a channel's tab names the channel (slackLists.create's
	// channel_id is the messenger's own).
	"conversations.canvases.create": aboutConversation, canvasesCreateMethod: aboutConversation, slackListsCreateMethod: aboutConversation,
	canvasesInfoMethod: aboutFile, canvasesConnectMethod: aboutFile, canvasesGetContentMethod: aboutFile, canvasesSectionsLookupMethod: aboutFile, canvasesEditMethod: aboutFile,
	canvasesVersionsListMethod: aboutFile, canvasesVersionsGetMethod: aboutFile, canvasesVersionsRestoreMethod: aboutFile,
	slackListsFillMethod: aboutFile, slackListsInfoMethod: aboutFile, slackListsUpdateMethod: aboutFile, slackListsItemsListMethod: aboutFile, slackListsItemsInfoMethod: aboutFile,
	slackListsItemsCreateMethod: aboutFile, slackListsItemsUpdateMethod: aboutFile, slackListsItemsMoveMethod: aboutFile, slackListsItemsArchiveMethod: aboutFile,
	slackListsItemsDeleteMethod: aboutFile, slackListsItemsDeleteMultipleMethod: aboutFile, slackListsItemsRestoreMethod: aboutFile,
	slackListsColumnsEditMethod: aboutFile, slackListsViewsEditMethod: aboutFile,
	slackListsVersionsListMethod: aboutFile, slackListsVersionsGetMethod: aboutFile, slackListsVersionsRestoreMethod: aboutFile,
	slackListsDownloadStartMethod: aboutFile, slackListsDownloadGetMethod: aboutFile, slackListsItemsHistoryMethod: aboutFile,
	// A canvas's comments, with the files in them, and the reactions on its
	// lines are kept beside it.
	"files.comments.list": aboutFile, "files.comments.add": aboutFile, "files.comments.edit": aboutFile, "files.comments.delete": aboutFile, "files.comments.resolve": aboutFile,
	"files.reactions.list": aboutFile, "files.reactions.add": aboutFile, "files.reactions.remove": aboutFile,
	// What a channel says of itself and what is pinned in it are its host's,
	// told to every copy.
	"conversations.setTopic": aboutConversation, "conversations.setPurpose": aboutConversation, "pins.add": aboutConversation, "pins.remove": aboutConversation,
	// A group direct message with them is made a private channel there.
	conversationsMpimToPrivateMethod: aboutConversation,
	// So are the links at its top, and the folders they are in.
	"bookmarks.add": aboutConversation, "bookmarks.edit": aboutConversation, "bookmarks.list": aboutConversation, "bookmarks.move": aboutConversation, "bookmarks.remove": aboutConversation,
	"bookmarks.folders.add": aboutConversation, "bookmarks.folders.list": aboutConversation, "bookmarks.folders.remove": aboutConversation, "bookmarks.folders.rename": aboutConversation,
	// Who may post in it, answer in its threads and change its tabs are its
	// host's rules, which keep the host's people and the copy's alike.
	"conversations.rules": aboutConversation,
}

// outgoing is a call on its way to the server that keeps what it is about, all
// of it asked about (leaving).
type outgoing struct {
	keeper store.RemoteServer
	method string
	call   *slackapi.Call
	// reads is a canvas opened by someone a barrier has only read it.
	reads bool
}

// onlyCopied are the arguments that name what a method makes something new of: it
// is read, as a barrier leaves it to be.
var onlyCopied = map[string]bool{"copy_from_list_id": true, "template": true}

// namedThings are the IDs a call names, in the order of its arguments' names.
type namedThings struct{ conversations, files, comments []string }

func namedBy(call *slackapi.Call) namedThings {
	named := namedThings{}
	for _, name := range slices.Sorted(maps.Keys(call.Args)) {
		id := arg(call, name)
		if onlyCopied[name] || id == "" {
			continue
		}
		if rest, ok := strings.CutPrefix(id, "Fc"); ok && store.RemoteIDOK("F"+rest) {
			named.comments = append(named.comments, id)
			continue
		} else if !store.RemoteIDOK(id) {
			continue
		}
		switch id[0] {
		case 'F':
			named.files = append(named.files, id)
		case 'C', 'D', 'G':
			named.conversations = append(named.conversations, id)
		}
	}
	return named
}

// aboutWhich is the canvas or the list a call of one of remoteMethods is about,
// and the server that keeps it, "" for one kept here or not known: of several
// IDs that could be one's, the first another server is known to keep. "" is a
// call about a conversation.
func aboutWhich(ctx context.Context, data *store.Store, method string, call *slackapi.Call) (file, keeper string) {
	if remoteMethods[method] == aboutConversation {
		return "", ""
	}
	files := namedBy(call).files
	for _, id := range files {
		if keeper := keeperOf(ctx, data, id); keeper != "" {
			return id, keeper
		}
	}
	return cmpOr(files...), ""
}

// writesThere says whether one of remoteMethods writes in the canvas or the
// list it names: all that change one but taking back what one put there.
func writesThere(method string, call *slackapi.Call) bool {
	return call.Changes && method != filesCommentsDeleteMethod && method != filesReactionsRemoveMethod
}

// leaving has a call of someone here leave for the server that keeps what it is
// about, or refuses it for a barrier of this server's.
func (w *web) leaving(ctx context.Context, me caller, keeper store.RemoteServer, method string, call *slackapi.Call) (outgoing, error) {
	out := outgoing{keeper: keeper, method: method, call: call}
	if !call.Changes && method != canvasesConnectMethod {
		return out, nil
	}
	named := namedBy(call)
	for _, id := range named.conversations {
		channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
		if err == nil {
			err = w.writtenIn(ctx, me, channel, call)
		}
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return out, err
		}
	}
	writes, onFile := writesThere(method, call), remoteMethods[method] != aboutConversation
	if !writes && method != canvasesConnectMethod {
		return out, nil
	}
	// One kept here goes by the rule here. Known here by the messages it stands
	// in, another's only stays to be read with the direct message they are in.
	asked, there := []string{}, []string{}
	for _, id := range named.files {
		file, err := me.data.FileByID(ctx, id)
		known := err == nil
		own := known && fileKeeper(file) == ""
		if known && writes && (onFile || !own) {
			err = writtenOn(ctx, me, file)
		}
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return out, err
		}
		if own {
			there = append(there, id)
		} else {
			asked = append(asked, id)
		}
	}
	if may, err := mayBeParted(ctx, me); err != nil || !may {
		return out, err
	}
	refused := error(slackapi.Refuse(partedRefusal))
	for _, id := range asked {
		parted, err := w.partedThere(ctx, me, keeper, method, id)
		if goneThere(err) {
			refused = err
			continue
		} else if err != nil {
			return out, err
		}
		if parted && writes {
			return out, slackapi.Refuse(partedRefusal)
		}
		out.reads = out.reads || parted
		there = append(there, id)
	}
	if !onFile {
		return out, nil
	}
	if len(there) == 0 {
		return out, refused
	}
	for _, id := range named.comments {
		if in, err := w.commentThere(ctx, me, keeper, there, id); err != nil {
			return out, err
		} else if !in {
			return out, slackapi.Refuse("comment_not_found")
		}
	}
	return out, nil
}

// commentThere says whether a comment is one of those on some canvases or lists
// another server keeps.
func (w *web) commentThere(ctx context.Context, me caller, keeper store.RemoteServer, files []string, id string) (bool, error) {
	for _, file := range files {
		for cursor := ""; ; {
			answer, err := w.askAsThem(ctx, me, keeper, filesCommentsListMethod, map[string]any{"file": file, "cursor": cursor})
			if err != nil {
				return false, err
			}
			comments := objects(answer["comments"])
			if slices.ContainsFunc(comments, func(one map[string]any) bool { return mcpArg(one, "id") == id }) {
				return true, nil
			}
			more, _ := answer["response_metadata"].(map[string]any)
			next := mcpArg(more, "next_cursor")
			if next == "" || next == cursor || len(comments) == 0 {
				break
			}
			cursor = next
		}
	}
	return false, nil
}
