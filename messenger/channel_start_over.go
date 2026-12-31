package messenger

import (
	"context"
	"errors"
	"strconv"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// conversationsStartOver makes a new channel as people are added to a private
// channel, so they don't see what was said before them: the channel is renamed
// "…-archived" and archived, and a new private channel of its name, topic and
// description takes its people — apps too — with those added: those of the
// workspace (users), where there are any — another organization's are invited
// to the new channel after it. The new one goes by all the old one goes by
// (store.CarryOver) and is managed by who managed that, and those added are
// asked of as an invitation asks: whoever is in a channel starts it over, and
// is let go of nothing by it. The messenger's own method, for its screens.
func (w *web) conversationsStartOver(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	switch {
	case channel.Kind != "private":
		return nil, slackapi.Refuse("method_not_supported_for_channel_type")
	case channel.Archived:
		return nil, slackapi.Refuse("is_archived")
	case !channel.IsMember:
		return nil, slackapi.Refuse("not_in_channel")
	// A code channel's name may be none a channel is made by (agent_channel_name.go).
	case !channelNameRule.MatchString(channel.Name):
		return nil, slackapi.Refuse("invalid_name_specials")
	}
	if err := w.refuseAct(ctx, me, channel, "can_archive"); err != nil {
		return nil, err
	}
	// Started over for someone of another organization (outside, the
	// messenger's own argument), nothing is put away where they can't be
	// invited.
	if flag(call, "outside") {
		if err := w.mayInviteOutside(ctx, me, channel); err != nil {
			return nil, err
		}
	}
	// It begins again where it is, whichever workspace is the caller's first.
	if me, _, err = asIn(ctx, me, channel); err != nil {
		return nil, err
	}
	added, err := w.addedToNew(ctx, me, channel, listed(call, "users"))
	if err != nil {
		return nil, err
	}
	people, err := w.startingOver(ctx, me, channel)
	if err != nil {
		return nil, err
	}
	aside, err := w.asideName(ctx, me, channel)
	if err != nil {
		return nil, err
	}
	shown, err := joinLinesShown(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	// All of it or none: refused at any step, the channel is as it was. The new
	// one takes the name the old one lets go of, so none is asked of it.
	old := channel
	old.Name = aside
	renamed, archived := w.renaming(me, channel, aside), w.archiving(me, old, true, "", false)
	made := making{place: me.workspace, kind: "private", name: channel.Name, inPlace: true}
	came := joining{lines: true, shown: shown}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		// Two at once make one new channel.
		if open, err := writer.IsOpen(channel.PK); err != nil {
			return err
		} else if !open {
			return slackapi.Refuse("is_archived")
		}
		if err := w.keepSet(writer, me, &renamed); err != nil {
			return err
		}
		if err := w.keepSet(writer, me, &archived); err != nil {
			return err
		}
		if err := w.keepMade(writer, me, &made); err != nil {
			return err
		}
		fresh := made.made.PK
		if channel.OrgWide || len(channel.Workspaces) > 1 {
			if err := writer.PlaceChannel(fresh, channel.Workspaces, channel.OrgWide); err != nil {
				return err
			}
		}
		if err := writer.SetTopic(fresh, channel.Topic, me.user.PK, w.now()); err != nil {
			return err
		}
		if err := writer.SetPurpose(fresh, channel.Purpose, me.user.PK, w.now()); err != nil {
			return err
		}
		managers, err := w.carryOver(writer, me, channel, made)
		if err != nil {
			return err
		}
		// Its people come with it but for those it keeps out by now, who are left
		// behind; one added whom it keeps out is refused, and all of it with them.
		if came.people, err = lettingIn(writer, fresh, people); err != nil {
			return err
		}
		came.people = append(came.people, added...)
		came.channel.PK = fresh
		if err := w.keepJoined(writer, me, &came); err != nil {
			return err
		}
		// Let in by whoever let them into the old one.
		if err := writer.LetInAs(channel.PK, fresh); err != nil {
			return err
		}
		begun := store.Channel{PK: fresh, ID: made.made.ID, Kind: made.kind, Name: made.name}
		for _, manager := range managers {
			if err := setManager(writer, me, begun, manager, true, w.now()); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if _, err := w.tellSet(ctx, me, renamed); err != nil {
		return nil, err
	}
	w.tellRenamed(ctx, me, channel, aside)
	if err := w.tellArchived(ctx, me, archived, true, false); err != nil {
		return nil, err
	}
	fresh, err := w.tellMade(ctx, me, made)
	if err != nil {
		return nil, err
	}
	if _, err := w.tellJoined(ctx, me, came); err != nil {
		return nil, err
	}
	return slackapi.Answer(conversationsStartOverAnswer{Channel: conversationNamedWire{ID: fresh.ID, Name: fresh.Name}, Archived: channel.ID}), nil
}

// carryOver has the new channel go by all the old one goes by, recorded as set
// on it, and answers who managed the old one.
func (w *web) carryOver(writer *store.Writer, me caller, channel store.Channel, made making) ([]int64, error) {
	over, err := writer.CarryOver(channel.PK, made.made.PK)
	if err != nil {
		return nil, err
	}
	// Whoever starts it over is in it already: one its groups keep out makes none.
	if out, err := writer.MembersOutsideGroups(made.made.PK); err != nil {
		return nil, err
	} else if len(out) > 0 {
		return nil, slackapi.Refuse("restricted_action")
	}
	entity := namedChannel(store.AuditedChannel{ID: made.made.ID, Kind: made.kind, Name: made.name})
	for _, group := range over.Groups {
		if err := w.audit(writer, me, "channel_access_group_added", entity, map[string]any{"group_id": group.ID, "group_name": group.Name}); err != nil {
			return nil, err
		}
	}
	for _, hold := range over.Holds {
		w.holdsSettled.Store(false)
		if err := w.audit(writer, me, "legal_hold_policy_updated", map[string]any{"type": "legal_hold", "legal_hold": map[string]any{"id": hold.ID, "name": hold.Name}},
			map[string]any{"channel_added": made.made.ID}); err != nil {
			return nil, err
		}
	}
	return over.Managers, nil
}

// lettingIn are those of some people a channel lets in.
func lettingIn(writer *store.Writer, channel int64, people []store.Person) ([]store.Person, error) {
	let := []store.Person{}
	for _, person := range people {
		if err := writer.MayJoin(channel, person.PK); err == nil {
			let = append(let, person)
		} else if !errors.Is(err, store.ErrRestricted) {
			return nil, restrictedRefusal(err)
		}
	}
	return let, nil
}

// addedToNew are those a channel is started over for who aren't in it: whoever
// starts it over adds whom they may add to the old one, and nobody else.
func (w *web) addedToNew(ctx context.Context, me caller, channel store.Channel, ids []string) ([]store.Person, error) {
	added := []store.Person{}
	if len(ids) == 0 {
		return added, nil
	}
	adds, err := w.adding(ctx, me, channel)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		person, why, err := w.invitee(ctx, me, channel, id)
		if err == nil && why == "" {
			if in, err := me.data.IsMember(ctx, channel.PK, person.PK); err != nil {
				return nil, err
			} else if in {
				continue
			}
			why, err = adds.why(ctx, person)
		}
		if err != nil {
			return nil, err
		} else if why != "" {
			return nil, slackapi.Refuse(why)
		}
		added = append(added, person)
	}
	return added, nil
}

// startingOver are whom a channel started over begins with, beside whoever
// starts it: its people still here.
func (w *web) startingOver(ctx context.Context, me caller, channel store.Channel) ([]store.Person, error) {
	members, err := me.data.MemberIDs(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	people := []store.Person{}
	for _, id := range members {
		if id == me.user.ID {
			continue
		}
		if person, err := w.hereIn(ctx, me, channel, id); err != nil {
			return nil, err
		} else if person.Here() {
			people = append(people, person)
		}
	}
	return people, nil
}

// asideName is the name a channel started over is put away by: its own with
// "-archived", and a number where one was put away by that before.
func (w *web) asideName(ctx context.Context, me caller, channel store.Channel) (string, error) {
	for n := 1; ; n++ {
		end := "-archived"
		if n > 1 {
			end += "-" + strconv.Itoa(n)
		}
		name := []rune(channel.Name)
		aside := string(name[:min(len(name), mostChannelName-len(end))]) + end
		taken, err := me.data.NameTakenIn(ctx, me.workspace.Org, aside, w.channelPlaces(ctx, me, channel), channel.PK)
		if err != nil || !taken {
			return aside, err
		}
	}
}

// hereIn is someone as the first of a channel's workspaces that has them
// knows them; Here says whether one does.
func (w *web) hereIn(ctx context.Context, me caller, channel store.Channel, id string) (person store.Person, err error) {
	for _, place := range w.channelPlaces(ctx, me, channel) {
		person, err = me.data.PersonByID(ctx, store.Workspace{ID: place, Org: me.workspace.Org}, id)
		if errors.Is(err, store.ErrNotFound) {
			return store.Person{}, nil
		} else if err != nil || person.Here() {
			return person, err
		}
	}
	return person, nil
}
