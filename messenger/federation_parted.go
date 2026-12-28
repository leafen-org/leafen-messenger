package messenger

import (
	"context"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A barrier parts an organization's own people, whom the server keeping a
// canvas or a list they were both given knows of no barrier among: it would
// have them speak in it. So this server says, by the rule it keeps its own by
// (store.PartedOverGiven): what they have between them there only stays to be
// read — nothing is changed in it or said of it, and its live document comes
// from its keeper and takes nothing there. Whom it was given to is the keeper's
// to know, and is asked as it matters: what is kept here of it (which server
// has it) says nothing of where it stands, and it is a tab, a message's link or
// someone's by name with no word of it here.

// goneThere says whether a server refused a canvas or a list as one the caller may
// not open, or that isn't there.
func goneThere(err error) bool {
	var refusal *slackapi.Error
	return errors.As(err, &refusal) && slices.Contains([]string{"canvas_not_found", "list_not_found", "file_not_found"}, refusal.Code)
}

// mayBeParted says whether a barrier here may have to do with what the caller
// writes on another server: never for one of that server's own people.
func mayBeParted(ctx context.Context, me caller) (bool, error) {
	if me.remote != "" {
		return false, nil
	}
	return me.data.MayBeParted(ctx, me.workspace.Org, me.user.PK)
}

// partedThere says whether a canvas or a list another server keeps only stays
// to be read by the caller, one a barrier may have to do with (mayBeParted). Its
// keeper is asked whom it is given to; one it has nothing of for them is refused
// as it says so (goneThere).
func (w *web) partedThere(ctx context.Context, me caller, keeper store.RemoteServer, method, id string) (bool, error) {
	asks := []struct{ method, name string }{{canvasesInfoMethod, "canvas_id"}, {slackListsInfoMethod, "list_id"}}
	if strings.HasPrefix(method, "slackLists.") {
		slices.Reverse(asks)
	}
	var gone error
	for _, ask := range asks {
		answer, err := w.askAsThem(ctx, me, keeper, ask.method, map[string]any{ask.name: id})
		if err == nil {
			return partedOver(ctx, me, keeper, answer)
		} else if !goneThere(err) {
			return false, err
		}
		if gone == nil {
			gone = err
		}
	}
	return false, gone
}

// partedOver is partedThere by what its keeper answered of it (canvases.info,
// slackLists.info).
func partedOver(ctx context.Context, me caller, keeper store.RemoteServer, answer map[string]any) (bool, error) {
	if may, err := mayBeParted(ctx, me); err != nil || !may {
		return false, err
	}
	return me.data.PartedOverGiven(ctx, me.workspace.Org, me.user.PK, givenThere(keeper, answer))
}

// givenThere is whom such an answer says the canvas or the list is given to:
// whose it is, the people and the conversations it names, and the channel it is
// the own one of.
func givenThere(keeper store.RemoteServer, answer map[string]any) store.GivenElsewhere {
	about := givenObject(answer)
	given := store.GivenElsewhere{Server: keeper.ID, Conversations: []string{}, People: []string{}}
	add := func(list *[]string, id string) {
		if id != "" {
			*list = append(*list, id)
		}
	}
	add(&given.People, cmpOr(mcpArg(about, "owner"), mcpArg(about, "user")))
	add(&given.Conversations, mcpArg(about, "channel_canvas_of"))
	// A canvas's are on it, a list's beside it.
	for _, from := range []map[string]any{about, answer} {
		for _, one := range objects(from["users"]) {
			add(&given.People, mcpArg(one, "id"))
		}
		for _, one := range objects(from["channels"]) {
			add(&given.Conversations, mcpArg(one, "id"))
		}
	}
	return given
}

// givenObject is what canvases.info or slackLists.info answers of the canvas
// or the list itself.
func givenObject(answer map[string]any) map[string]any {
	for _, name := range []string{"canvas", "list"} {
		if one, ok := answer[name].(map[string]any); ok {
			return one
		}
	}
	return map[string]any{}
}

// onlyRead has an answer about a canvas or a list say it may only be read, and
// what the caller holds of it, as one kept here does (heldOf).
func onlyRead(answer map[string]any) {
	about := givenObject(answer)
	if access := mcpArg(about, "access"); access != "" && access != "read" && mcpArg(about, "held") == "" {
		about["held"] = access
	}
	about["access"] = "read"
	for _, may := range []string{"can_comment", "can_share"} {
		if _, said := about[may]; said {
			about[may] = false
		}
	}
}

// givenAsTheirs has whom a canvas or a list is given to, in an answer to
// another server, name that server's people as they are known there, as theirIDs
// has whoever else it names.
func givenAsTheirs(answer map[string]any, theirs map[string]string) {
	users := objects(answer["users"])
	if canvas, ok := answer["canvas"].(map[string]any); ok {
		users = append(users, objects(canvas["users"])...)
		if there, known := theirs[mcpArg(canvas, "owner")]; known {
			canvas["owner"] = there
		}
	}
	for _, one := range users {
		if there, known := theirs[mcpArg(one, "id")]; known {
			one["id"] = there
		}
	}
}

// readsAlong says whether a message a screen sends about a canvas it only
// reads goes on to the canvas's room: what it asks of the document, and who
// shows themselves there. Its changes, whole or in parts, don't. Each message
// begins with its kind, one byte, and one about the document with a second.
func readsAlong(message []byte) bool {
	const document, presence, whoIsThere, asksForIt = 0, 1, 3, 0
	if len(message) == 0 {
		return false
	}
	switch message[0] {
	case document:
		return len(message) > 1 && message[1] == asksForIt
	case presence, whoIsThere:
		return true
	}
	return false
}
