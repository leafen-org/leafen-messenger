package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A link other Leafens take things by can give a channel as it is now
// (internal/bringin): what it is called and is for, its tabs and bookmarks, its
// canvases and lists with the files in them, and its workflows, never what is
// said in it (bring_in_pack.go). What is changed of those goes to whoever has
// the link, so an agent that read what came from outside asks its person first
// here too (AgentSends), and writes in none of its canvases over a live
// connection, where there is nobody to ask (opensHere).

// saysAlone begin the methods that name a channel and change nothing of it but
// what is said there, who is in it or what runs. Any other is taken to change
// what the channel is.
var saysAlone = []string{
	"apps.", "calls.", "chat.", "files.", "functions.", "huddles.", "imports.", "reminders.", "users.",
	"conversations.addToDirect", "conversations.invite", "conversations.startOver",
	"workflows.runs.", "workflows.steps.", "workflows.triggers.permissions.", "workflows.triggers.trip",
}

func begins(method string, starts []string) bool {
	return slices.ContainsFunc(starts, func(start string) bool { return strings.HasPrefix(method, start) })
}

// givenAs is the place something of these channels goes to, by a link that
// gives one of them as it is now; false where none does.
func (w *web) givenAs(ctx context.Context, id string, channels []string) (account.OutsidePlace, bool, error) {
	if w.checks.GivenNow == nil || len(channels) == 0 {
		return account.OutsidePlace{}, false, nil
	}
	links, err := w.checks.GivenNow(ctx, bringin.KindChannel, channels)
	if err != nil || len(links) == 0 {
		return account.OutsidePlace{}, false, err
	}
	names := make([]string, len(links))
	for at, link := range links {
		names[at] = link.Name
	}
	return account.OutsidePlace{ID: id, Name: strings.Join(names, ", "), Taken: true}, true, nil
}

// fileGiven is that of a canvas, a list or a file, by the channels that have it.
func (w *web) fileGiven(ctx context.Context, me caller, file store.File) (account.OutsidePlace, bool, error) {
	channels, err := me.data.ChannelsWith(ctx, file.PK)
	if err != nil {
		return account.OutsidePlace{}, false, err
	}
	return w.givenAs(ctx, file.ID, channels)
}

// givenByLinks are the places a call changes that such a link gives.
func (asked *question) givenByLinks() ([]account.OutsidePlace, error) {
	places, method := []account.OutsidePlace{}, asked.call.Method
	add := func(place account.OutsidePlace, given bool, err error) error {
		if given {
			places = append(places, place)
		}
		return err
	}
	// What is said on one stays.
	if !strings.HasPrefix(method, "files.comments.") {
		for _, id := range asked.filesWritten() {
			file, err := asked.me.data.FileByID(asked.ctx, id)
			if errors.Is(err, store.ErrNotFound) {
				continue
			} else if err != nil {
				return nil, err
			}
			if err := add(asked.web.fileGiven(asked.ctx, asked.me, file)); err != nil {
				return nil, err
			}
		}
	}
	if begins(method, saysAlone) {
		return places, nil
	}
	for _, one := range conversationsNamed(asked.call) {
		channel, err := asked.web.conversationCalled(asked.ctx, asked.me, one)
		if refusedAlone(err) != nil {
			return nil, err
		} else if err != nil {
			continue
		}
		if err := add(asked.web.givenAs(asked.ctx, channel.ID, []string{channel.ID})); err != nil {
			return nil, err
		}
	}
	if !strings.HasPrefix(method, "workflows.") {
		return places, nil
	}
	// A workflow, by the channels it stands in and those it is told to start in.
	workflow := arg(asked.call, "workflow_id")
	channels, err := asked.me.data.ChannelsOfWorkflow(asked.ctx, workflow)
	if err != nil {
		return nil, err
	}
	// dropped error: what a call gives was read as JSON, or as words, and always encodes
	written, _ := json.Marshal(asked.call.Args)
	for _, id := range idsWritten(string(written)) {
		if id[0] == 'C' || id[0] == 'G' {
			channels = append(channels, id)
		}
	}
	return places, add(asked.web.givenAs(asked.ctx, cmpOr(workflow, method), channels))
}
