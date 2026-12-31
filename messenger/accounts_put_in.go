package messenger

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Accounts of this server put in a workspace with no invitation to take up: a
// company group's people (idp_groups_places.go), and whoever an inviter picks
// that no invitation can be sent to (invite_accounts.go).

// placing is what accounts are put in a workspace as.
type placing struct {
	// role is what they are there, and until when a guest stays one (0 for no
	// end).
	role  string
	until int64
	// channels are those they come into beside the ones a newcomer does.
	channels []int64
	// many has the workspace's people see them when all are in, with no line
	// for each in its channels, and tells none of them that they are.
	many bool
	// about is what the audit log says of it beside the workspace, and kept
	// what is written with it.
	about map[string]any
	kept  func(*store.Writer) error
}

// putAccountsIn puts some accounts of the server in a workspace, those in it
// already as they are: each in its general and default channels (a guest in
// those given alone), with what an invitation to their address there waits
// with. It answers those who came.
func (w *web) putAccountsIn(ctx context.Context, me caller, people []account.Account, as placing) ([]store.User, error) {
	if len(people) == 0 {
		return nil, nil
	}
	now, place, guest := w.now(), me.workspace, isGuest(as.role)
	shown, err := joinLinesShown(ctx, me.data, place.ID)
	if err != nil {
		return nil, err
	}
	invites := map[string]store.Invite{}
	for _, one := range people {
		// An address only claimed takes up nobody's invitation.
		if one.Email == "" || !one.Proven {
			continue
		}
		invite, err := me.data.InviteTo(ctx, place.ID, strings.ToLower(one.Email))
		if errors.Is(err, store.ErrNotFound) || err == nil && !invite.Waits(now) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if guest {
			// In what they are put in now, and no more.
			invite.Channels = nil
		}
		invites[one.UserID] = invite
	}
	details := map[string]any{"team_id": place.ID}
	maps.Copy(details, as.about)
	came, joined, claimed := []store.User{}, map[int64]map[int64]int64{}, []store.Claimed{}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		came, claimed = came[:0], claimed[:0]
		clear(joined)
		for _, one := range people {
			user, err := writer.Person(one.UserID, now)
			if err != nil {
				return err
			}
			if role, err := writer.WorkspaceRole(place.ID, user.PK); err != nil {
				return err
			} else if role != "" {
				continue
			}
			if err := joinOrganization(writer, place.Org, place.ID, user, "member", one.Name, one.Email, me.audited(), now); err != nil {
				return err
			}
			role, err := writer.ComesAs(place.ID, user.PK, as.role)
			if err != nil {
				return err
			}
			if err := writer.JoinWorkspace(place.ID, user.PK, role, now); err != nil {
				return err
			}
			if isGuest(role) && as.until != 0 {
				if err := writer.GuestUntil(place.ID, user.PK, as.until); err != nil {
					return err
				}
			}
			var into []int64
			if !isGuest(role) {
				if into, err = writer.JoinGeneral(place.ID, user.PK, now); err != nil {
					return err
				}
			}
			if into, err = joinMore(writer, place, user, as.channels, into, now); err != nil {
				return err
			}
			var already []int64
			if invite, invited := invites[one.UserID]; invited {
				if already, err = writer.InviteeSaid(invite.Invitee); err != nil {
					return err
				}
				if into, claimed, err = takeInvitation(writer, place, user, invite, into, claimed, now); err != nil {
					return err
				}
			}
			if !as.many {
				joined[user.PK] = map[int64]int64{}
				if err := sayJoined(writer, into, user.PK, me.user.PK, now, joined[user.PK], shown, already...); err != nil {
					return err
				}
			} else {
				for _, channel := range into {
					if err := errors.Join(writer.CameInto(channel, user.PK), recordCame(writer, channel, user.PK, me.user.PK, now)); err != nil {
						return err
					}
				}
			}
			if err := w.audit(writer, me, "user_added_to_team", map[string]any{"type": "user", "user": map[string]any{"id": user.ID, "name": one.Name, "email": one.Email}},
				details); err != nil {
				return err
			}
			came = append(came, user)
		}
		if as.kept == nil {
			return nil
		}
		return as.kept(writer)
	}); err != nil {
		return nil, err
	}
	w.inviteesInCanvases(ctx, claimed)
	for _, one := range people {
		w.people.forget(one.UserID)
	}
	pks := make([]int64, 0, len(came))
	for _, user := range came {
		pks = append(pks, user.PK)
	}
	if err := w.leadsCame(ctx, me, place, pks...); err != nil {
		return nil, err
	}
	seen, err := me.data.PeopleByPK(ctx, me.workspace, pks)
	if err != nil {
		return nil, err
	}
	for _, user := range came {
		if as.many {
			// The apps installed there hear of each all the same.
			event := userEvent(userEventWire{Type: teamJoinEvent, User: userRecord(place, seen[user.PK])})
			event[placesKey] = []string{place.ID}
			w.live.Send(nil, event)
		} else {
			w.people.tellCame(ctx, me.data, user, place)
			w.people.announceJoins(ctx, me.data, user, place, joined[user.PK])
		}
		w.live.Send([]string{seen[user.PK].AccountID}, workspaceChanged(workspaceChangedEventWire{}))
	}
	if !as.many {
		w.people.tellInviteesCame(ctx, me.data, claimed, place)
	} else {
		w.mayBeBrought(ctx, me.data, place, came)
	}
	if len(invites) > 0 {
		w.invitesChanged(ctx, me)
	}
	if !as.many {
		w.tellAdded(ctx, me, place, slices.Collect(maps.Values(seen)))
	}
	return came, nil
}

// joinMore puts a newcomer of a workspace in some channels beside those they are in,
// but for any they may not come into, and answers all they are in.
func joinMore(writer *store.Writer, place store.Workspace, user store.User, channels, into []int64, now time.Time) ([]int64, error) {
	for _, channel := range channels {
		if slices.Contains(into, channel) {
			continue
		}
		if err := writer.Join(channel, user.PK, now); errors.Is(err, store.ErrNotInPlaces) || errors.Is(err, store.ErrRestricted) {
			continue
		} else if err != nil {
			return into, err
		}
		if err := writer.LetIn(place.ID, user.PK, channel); err != nil {
			return into, err
		}
		into = append(into, channel)
	}
	return into, nil
}

// takeInvitation gives a newcomer what an invitation to their address holds:
// its channels, and what was said to the invited (with the canvases that
// called on them, to rewrite once kept).
func takeInvitation(writer *store.Writer, place store.Workspace, user store.User, invite store.Invite, into []int64, claimed []store.Claimed,
	now time.Time) ([]int64, []store.Claimed, error) {
	into, err := joinMore(writer, place, user, invite.Channels, into, now)
	if err != nil {
		return into, claimed, err
	}
	if invite.Invitee != 0 && invite.Invitee != user.PK {
		one, err := writer.ClaimInvitee(invite.Invitee, user.PK, place)
		if err != nil {
			return into, claimed, err
		}
		claimed = append(claimed, one)
	}
	return into, claimed, writer.TakeInvite(invite.ID, user.PK, now)
}

// invitedChannels are the channels a call's invitations bring people into
// (channel_ids), as the caller may bring them: those they find in this
// workspace, whose rules let them add people and, invited as guests, take them.
func (w *web) invitedChannels(ctx context.Context, me caller, call *slackapi.Call, kind string) ([]int64, error) {
	given, err := names(call, "channel_ids")
	if err != nil {
		return nil, err
	}
	channels := []int64{}
	for _, id := range given {
		channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
		if err != nil {
			return nil, found(err, "channel_not_found")
		}
		// One of another workspace than this one the invited don't come into.
		if channel.Kind != "public" && (channel.Kind != "private" || !channel.IsMember) || !slices.Contains(w.channelPlaces(ctx, me, channel), me.workspace.ID) {
			return nil, slackapi.Refuse("channel_not_found")
		}
		// Whoever comes by the invitation is added to it.
		if err := w.refuseAct(ctx, me, channel, addsPeople); err != nil {
			return nil, err
		}
		if kind != "member" {
			if rules, err := me.data.RulesOfChannel(ctx, channel.PK); err != nil || rules.Guests != nil {
				return nil, errors.Join(err, restrictedRefusal(store.ErrRestricted))
			}
		}
		channels = append(channels, channel.PK)
	}
	if kind != "member" {
		if len(channels) == 0 || kind == "single_channel_guest" && len(channels) > 1 {
			return nil, slackapi.Refuse("channels_required")
		}
	}
	return channels, nil
}
