package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What came into the messenger from outside, by a link of another Leafen's: a
// channel, the canvases, lists and files that came with it and its workflows,
// what is copied of one of those, and what one of those workflows wrote on
// (turn.wrote); what it says in a channel has its ID. An agent that reads
// one asks its person before it sends anything outside (app.Service's
// AgentSends); the server asks which did, and what a request of an agent's reads.

// came are those of some things that came in (bringin.Service's Came).
func (service *Service) came(ctx context.Context, by account.Identity, parts []bringin.PartIn, asked bringin.Asked) ([]bringin.Came, error) {
	w, data, err := service.opened()
	if errors.Is(err, errNotOpen) {
		// Nothing of it is read while it is off.
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	of := map[string]string{} // the bringing in of what came itself
	for _, part := range parts {
		ref := broughtRef{}
		if err := json.Unmarshal(part.Brought.Ref, &ref); len(part.Brought.Ref) > 0 && err != nil {
			return nil, err
		}
		for _, id := range slices.Concat(ref.Files, ref.Workflows, []string{ref.Channel}) {
			of[id] = part.Of
		}
	}
	made, err := data.CameOf(ctx, asked.IDs)
	if err != nil {
		return nil, err
	}
	came, more := []bringin.Came{}, []string{}
	for _, id := range asked.IDs {
		from, here := of[id]
		for _, one := range made[id] {
			if before, _, marked := strings.Cut(store.BroughtOf(one).Of, "/"); marked {
				from, here = before, true
			}
		}
		if here && id != "" {
			came, more = append(came, bringin.Came{ID: id, Of: from}), append(more, id)
		}
	}
	if len(came) == 0 {
		return nil, nil
	}
	shown, err := data.ShownOf(ctx, more)
	if err != nil {
		return nil, err
	}
	named := func(string) string { return "" }
	if by.UserID != "" {
		if me, err := w.standingAs(ctx, by); err == nil {
			named = func(id string) string { return w.cameAs(ctx, me, id) }
		} else if !isRefusal(err) {
			return nil, err
		}
	}
	for index := range came {
		came[index].Shown = shown[came[index].ID]
		came[index].Name = named(came[index].ID)
	}
	return came, nil
}

// cameAs is what someone finds a channel, a file or a workflow under, "" for
// one they may not open.
func (w *web) cameAs(ctx context.Context, me caller, id string) string {
	for _, place := range me.places() {
		if channel, err := me.data.ConversationByID(ctx, me.user.PK, place, id); err == nil {
			if readable(me, channel) {
				return "#" + channel.Name
			}
			return ""
		}
	}
	if file, err := w.fileOpened(ctx, me, id); err == nil {
		if file.Title != "" {
			return file.Title
		}
		return file.Name
	}
	if workflow, err := me.data.WorkflowByID(ctx, id); err == nil && workflow.Org == me.workspace.Org {
		return workflow.Title
	}
	return ""
}

// searches are the methods that find things by the words in them, or tell of
// items of lists they weren't asked for by the list's ID; namesAlone those that
// name a channel or a file and say no more of it.
var (
	searches   = []string{searchMessagesMethod, searchFilesMethod, searchAllMethod, slackListsItemsAssignedMethod, todosListMethod}
	namesAlone = []string{filesListMethod, conversationsMembersMethod, chatGetPermalinkMethod}
)

// AgentReads says how much of what a request names, or its answer has, it gives
// an agent the words of. What isn't one of the methods is a file's bytes or a
// canvas's room, by its ID. A change gives the words of what it is made to
// alone where that is a canvas, a list or a workflow, and then not of a message
// it writes or the channel that goes in.
func AgentReads(request *http.Request) account.Reading {
	method, api := strings.CutPrefix(request.URL.Path, Prefix+"api/")
	switch {
	case !api:
		return account.ReadsNamed
	case slices.Contains(searches, method):
		return account.ReadsAll
	case slices.Contains(namesAlone, method):
		return account.ReadsNames
	case slackapi.MethodChanges(method) && !slices.ContainsFunc([]string{"canvases.", "slackLists.", "workflows."}, func(kind string) bool { return strings.HasPrefix(method, kind) }):
		return account.ReadsNames
	}
	return account.ReadsNamed
}
