package messenger

import (
	"cmp"
	"slices"
	"strings"

	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What a question says of a canvas, a list or a link given to people: what
// it is, whom it is given to and what they can then do.

var accessWords = map[string]meant.Line{"read": meant.MessengerCanView, "comment": meant.MessengerCanCommentCanvas, "write": meant.MessengerCanEdit, "owner": meant.MessengerOwns}

func (asked *question) shared() error {
	field := "canvas_id"
	if strings.HasPrefix(asked.call.Method, "slackLists.") {
		field = "list_id"
	}
	file, _, err := asked.web.givenByID(asked.ctx, asked.me, arg(asked.call, field))
	if err != nil {
		return err
	}
	asked.on(titled(file.Title))
	if !strings.Contains(asked.call.Method, ".access.") {
		return nil
	}
	whom, err := asked.whom("user_ids")
	if err != nil {
		return err
	}
	channels, err := names(asked.call, "channel_ids")
	if err != nil {
		return err
	}
	for _, id := range channels {
		place, err := asked.place(id)
		if err != nil {
			return err
		}
		whom = append(whom, place)
	}
	sets, everyone := strings.HasSuffix(asked.call.Method, ".access.set"), flag(asked.call, "everyone")
	if everyone {
		// Everyone's is set by itself: whoever else it names isn't given it.
		whom = []meant.Value{meant.Said(meant.PagesKindWorkspace)}
	}
	asked.tell(meant.Field(meant.MessengerLabelWho, meant.List(whom)))
	if level, named := accessWords[arg(asked.call, "access_level")]; named && sets {
		asked.tell(meant.Field(meant.MessengerLabelCanDo, meant.Said(level)))
	}
	// Opening it to everyone, or giving its ownership away, isn't sharing it
	// with someone.
	switch {
	case sets && everyone:
		asked.named = &meant.PagesSharesWithWorkspace
	case sets && arg(asked.call, "access_level") == "owner":
		asked.named = &meant.DriveGivesAway
	}
	return nil
}

// linkWords are a link's roles as the person reads them.
var linkWords = map[string]meant.Line{"reader": meant.MessengerCanView, "commenter": meant.MessengerCanComment, "writer": meant.MessengerCanEdit}

// linkShared names what a link names as the person sees it, the
// conversation it was put in, who of its people get access — those asked,
// else all who can't open it —, who of them comes in as a guest, and what
// they can then do.
func (asked *question) linkShared() error {
	channel, err := asked.web.conversation(asked.ctx, asked.me, asked.call)
	if err != nil {
		return err
	}
	link := arg(asked.call, "link")
	found, err := asked.web.reachOf(asked.ctx, asked.me, channel.PK, link)
	if err != nil {
		return err
	}
	asked.on(titled(cmp.Or(found.card.Title, link)))
	place, err := asked.place(channel.ID)
	if err != nil {
		return err
	}
	chosen := listArg(asked.call, "users")
	come, err := asked.web.comeAsGuests(asked.ctx, asked.me, link, found)
	if err != nil {
		return err
	}
	whom, guests := []store.Person{}, []store.Person{}
	for _, at := range found.cant {
		if len(chosen) > 0 && !slices.Contains(chosen, found.users[at]) {
			continue
		}
		person, err := asked.me.data.PersonByID(asked.ctx, asked.me.workspace, found.users[at])
		if err != nil {
			return err
		}
		if whom = append(whom, person); slices.Contains(come, person.ID) {
			guests = append(guests, person)
		}
	}
	named, err := asked.calledIn(whom...)
	if err == nil {
		err = asked.withPlaces(whom, named)
	}
	if err != nil {
		return err
	}
	asked.tell(meant.Field(meant.MessengerLabelConversation, place), meant.Field(meant.MessengerLabelWho, meant.List(named)))
	if len(guests) > 0 {
		if named, err = asked.calledIn(guests...); err != nil {
			return err
		}
		asked.tell(meant.Field(meant.PagesRoleGuest, meant.List(named)))
	}
	if level, ok := linkWords[arg(asked.call, "role")]; ok {
		asked.tell(meant.Field(meant.MessengerLabelCanDo, meant.Said(level)))
	}
	return nil
}
