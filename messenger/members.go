package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// registerMembers adds the methods that put people into channels.
func (w *web) registerMembers(api *slackapi.API) {
	api.Handle(conversationsInviteMethod, changing(w.conversationsInvite))
	api.Handle("admin.teams.settings.setDefaultChannels", changing(w.defaultChannels((*store.Writer).SetDefaultChannels)))
	api.Handle("admin.settings.addDefaultChannels", changing(w.defaultChannels((*store.Writer).AddDefaultChannels)))
}

// conversationsInvite is Slack's conversations.invite: a member of a channel
// adds people of its workspace to it. Each comes in with a join line that
// names who added them ("<inviter> added <person>").
func (w *web) conversationsInvite(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, people, errs, err := w.invitees(ctx, call)
	if err != nil {
		return nil, err
	}
	if channel, err = w.addPeople(ctx, me, channel, people); err != nil {
		return nil, err
	}
	// Added for a message of the caller's that named them (mentioned_in, a screen's own argument).
	w.tellLateMentions(ctx, me, channel, people, arg(call, "mentioned_in"))
	return slackapi.Answer(conversationsInviteAnswer{Channel: conversationObject(me, channel, nil), Errors: errs}), nil
}

// invitees are whom a conversations.invite adds to its channel, and who of
// those it names can't be — with force the others come in all the same —; a
// refusal where it adds nobody.
func (w *web) invitees(ctx context.Context, call *slackapi.Call) (me caller, channel store.Channel, people []store.Person, errs []conversationInviteFailureWire, err error) {
	if me, err = w.people.member(ctx, call); err != nil {
		return me, channel, nil, nil, err
	}
	if channel, err = w.channelOf(ctx, me, call); err != nil {
		return me, channel, nil, nil, err
	}
	refuse := func(err error) (caller, store.Channel, []store.Person, []conversationInviteFailureWire, error) {
		return me, channel, nil, nil, err
	}
	ids := listed(call, "users")
	adds, err := w.adding(ctx, me, channel)
	if err != nil {
		return refuse(err)
	}
	// Who can't be added: with force the others are, and each is said.
	force := flag(call, "force")
	errs = []conversationInviteFailureWire{}
	refused := func(id, why string) error {
		if !force {
			return slackapi.Refuse(why)
		}
		errs = append(errs, conversationInviteFailureWire{User: id, Error: why})
		return nil
	}
	for _, id := range ids {
		if id == me.user.ID {
			if err := refused(id, "cant_invite_self"); err != nil {
				return refuse(err)
			}
			continue
		}
		person, why, err := w.invitee(ctx, me, channel, id)
		if err == nil && why == "" {
			var in bool
			if in, err = me.data.IsMember(ctx, channel.PK, person.PK); in {
				why = "already_in_channel"
			}
		}
		if err == nil && why == "" {
			why, err = adds.why(ctx, person)
		}
		if err != nil {
			return refuse(err)
		} else if why != "" {
			if err := refused(id, why); err != nil {
				return refuse(err)
			}
			continue
		}
		people = append(people, person)
	}
	if len(people) == 0 {
		if len(errs) > 0 {
			failures := []map[string]any{}
			for _, one := range errs {
				failures = append(failures, slackapi.Answer(one))
			}
			return refuse(&slackapi.Error{Code: errs[0].Error, Errors: failures})
		}
		return refuse(slackapi.Refuse("no_user"))
	}
	return me, channel, people, errs, nil
}

// adder is whom someone may add to a channel.
type adder struct {
	me      caller
	channel store.Channel
	// members says whether the organization's people are theirs to add, by the
	// channel's rules; an app's bot isn't one.
	members bool
	// admin says whether they add guests as an administrator does (guestAdded):
	// an administrator, and an app's bot.
	admin bool
}

func (w *web) adding(ctx context.Context, me caller, channel store.Channel) (adder, error) {
	one := adder{me: me, channel: channel, admin: me.bot != "" || me.unjudged()}
	var err error
	if one.members, err = w.mayAct(ctx, me, channel, addsPeople); err != nil || one.admin {
		return one, err
	}
	self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	one.admin = err == nil && isAdmin(self.Role)
	return one, err
}

// why is what keeps them from adding someone, "" for nothing; a refusal where
// they may add nobody.
func (one adder) why(ctx context.Context, person store.Person) (string, error) {
	if !one.members && person.Kind != "bot" {
		return "", refusedAdding(one.channel)
	}
	return guestAdded(ctx, one.me, one.admin, one.channel, person)
}

// invitee is whom a call names to add to a channel, as the workspaces the
// channel is in know them; one of the organization in none of them can't see
// it and isn't added (invitee_cant_see_channel; the store keeps every other way
// in to the same, channel_places.go). A frontline member isn't added to one
// shared with another organization (frontline_connect.go).
func (w *web) invitee(ctx context.Context, me caller, channel store.Channel, id string) (store.Person, string, error) {
	var found store.Person
	for _, place := range w.channelPlaces(ctx, me, channel) {
		person, err := me.data.PersonByID(ctx, store.Workspace{ID: place, Org: me.workspace.Org}, id)
		if errors.Is(err, store.ErrNotFound) {
			return person, "user_not_found", nil
		} else if err != nil {
			return person, "", err
		}
		if person.Here() && !person.Deactivated {
			if channel.ExtShared && person.Kind == "person" {
				if frontline, err := me.data.IsFrontline(ctx, me.workspace.Org, person.PK); err != nil || frontline {
					return person, "user_is_restricted", err
				}
			}
			return person, "", nil
		}
		found = person
	}
	if found.Kind == "person" {
		if role, err := me.data.OrgRole(ctx, me.workspace.Org, found.PK); err != nil {
			return found, "", err
		} else if role != "" {
			return found, "invitee_cant_see_channel", nil
		}
	}
	return found, "user_not_found", nil
}

// addPeople puts those of the people who aren't in a channel into it, each
// with a join line naming the caller, and answers the channel as it is then.
func (w *web) addPeople(ctx context.Context, me caller, channel store.Channel, people []store.Person) (store.Channel, error) {
	return w.bringIn(ctx, me, channel, people, true)
}

// bringIn is addPeople, with the join lines (lines) or without them: a code
// channel's first members come in with none.
func (w *web) bringIn(ctx context.Context, me caller, channel store.Channel, people []store.Person, lines bool) (store.Channel, error) {
	inviter, _ := json.Marshal(map[string]string{"inviter": me.user.ID})
	now := w.now()
	joined := map[string]int64{}
	shown, err := joinLinesShown(ctx, me.data, me.workspace.ID)
	if err != nil {
		return channel, err
	}
	// A channel another server keeps lets them in there first, and says so
	// in the channel itself. Those it let in before it refused one, or could be
	// reached no more, are in it here too.
	host, elsewhere := w.hostElsewhere(ctx, me.data, channel)
	var refused error
	if elsewhere {
		people, refused = w.joinElsewhere(ctx, me, host, channel, people)
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		for _, person := range people {
			member, err := writer.IsMember(channel.PK, person.PK)
			if err != nil {
				return err
			}
			if member {
				continue
			}
			// Whom its host let in is in it, whatever it said of others since.
			join := writer.Join
			if elsewhere {
				join = writer.JoinInvited
			}
			if err := join(channel.PK, person.PK, now); err != nil {
				return restrictedRefusal(err)
			}
			if err := recordCame(writer, channel.PK, person.PK, me.user.PK, now); err != nil {
				return err
			}
			if said, err := writer.JoinLineSaid(channel.PK, true, shown); err != nil {
				return err
			} else if !said || elsewhere || !lines {
				// In, with no line: 0 for its line's time.
				joined[person.ID] = 0
				continue
			}
			line := store.Message{Conversation: channel.PK, User: person.PK, Subtype: "channel_join", At: now}
			if person.PK != me.user.PK && me.user.ID != "" {
				line.Metadata = string(inviter)
			}
			ts, err := writer.Post(line)
			if err != nil {
				return err
			}
			if err := writer.ReadUpTo([]store.ReadPosition{{Conversation: channel.PK, User: person.PK, TS: ts}}); err != nil {
				return err
			}
			joined[person.ID] = ts
		}
		return nil
	})
	if err != nil {
		return channel, err
	} else if len(joined) == 0 {
		return channel, refused
	}
	if channel, err = me.data.ChannelByPK(ctx, me.user.PK, channel.PK); err != nil {
		return channel, err
	}
	for _, person := range people {
		w.canvases.recheckPerson(person.PK)
	}
	for id, ts := range joined {
		if ts > 0 {
			message := joinMessage(id, ts)
			if id != me.user.ID && me.user.ID != "" {
				message["inviter"] = me.user.ID
			}
			w.sendMessage(ctx, me, channel, message)
		}
		if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
			event := realtime.Event{"type": "member_joined_channel", "user": id, "channel": channel.ID, "channel_type": memberChannelType(channel.Kind), "team": me.workspace.ID}
			if id != me.user.ID && me.user.ID != "" {
				event["inviter"] = me.user.ID
			}
			w.live.Send(accounts, event)
		}
		w.personJoined(ctx, me, id, channel)
	}
	return channel, refused
}

// defaultChannels is the messenger's admin.teams.settings.setDefaultChannels:
// a workspace's owner or admin — or its organization's — names the channels
// every new member of the workspace a call names (team_id) comes into, beside
// its general channel — those, and no others. And it is
// admin.settings.addDefaultChannels, which adds some to those there are: what
// a channel made for everyone does, whoever else set others meanwhile.
func (w *web) defaultChannels(keep func(writer *store.Writer, workspace string, channels []int64) error) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.adminIn(ctx, call)
		if err != nil {
			return nil, err
		}
		pks := []int64{}
		for _, id := range listed(call, "channel_ids") {
			channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
			// One of another workspace is no default of this one: one that can't be
			// is said of them all.
			if errors.Is(err, store.ErrNotFound) || (err == nil && (channel.Kind != "public" || !slices.Contains(w.channelPlaces(ctx, me, channel), me.workspace.ID))) {
				return nil, slackapi.Refuse("one_or_more_invalid_channels")
			}
			if err != nil {
				return nil, err
			}
			pks = append(pks, channel.PK)
		}
		was, err := me.data.DefaultChannels(ctx, me.workspace.ID)
		if err != nil {
			return nil, err
		}
		return slackapi.Result{}, me.data.Write(ctx, func(writer *store.Writer) error {
			if err := keep(writer, me.workspace.ID, pks); err != nil {
				return err
			}
			now, err := writer.DefaultsNow(me.workspace.ID)
			if err != nil || slices.Equal(was, now) {
				return err
			}
			return auditPref(writer, me, "enterprise_default_channels", was, now, w.now())
		})
	}
}

// memberChannelType is a channel's kind as Slack's member_joined_channel and
// member_left_channel say it: a letter, C for a public channel, G for a
// private one.
func memberChannelType(kind string) string {
	return map[string]string{"public": "C", "private": "G"}[kind]
}
