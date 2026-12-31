package messenger

import (
	"context"
	"errors"
	"slices"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Someone coming in by an invitation: the server asks whether one still
// waits, or how one that doesn't ended, and tells of whoever came by it — let
// into the workspace, its channels, as what it said, and whoever invited them
// told.

// Invitations are what the server asks and tells of the messenger's
// invitations, for its registration (account.Invitations).
func (service *Service) Invitations() account.Invitations {
	return account.Invitations{Waits: service.inviteWaits, Ended: service.inviteEnded, TakenOut: service.inviteTakenOut, Arrived: service.inviteArrived}
}

func (service *Service) inviteWaits(ctx context.Context, id string) (bool, error) {
	data := service.Data()
	if data == nil {
		return false, errNotOpen
	}
	invite, err := data.InviteByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	service.mu.RLock()
	acts := service.mayAct
	service.mu.RUnlock()
	return letsIn(ctx, data, acts, invite, time.Now())
}

// inviteEnded is how an invitation that lets no one in stands for the account
// that opened its link. Someone in the workspace now goes on into it,
// whatever became of the invitation. So does the one another invitation to
// the same address waits for, sent again in this one's place: the workspace is
// theirs to join there. For anyone else it was taken or taken back; one that
// ran out, or that another took the place of, says neither.
func (service *Service) inviteEnded(ctx context.Context, id, userID string) (account.InvitationEnd, error) {
	data := service.Data()
	if data == nil {
		return "", errNotOpen
	}
	invite, err := data.InviteByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if userID != "" {
		if user, err := data.UserOfAccount(ctx, userID); err == nil {
			places, err := data.MemberOf(ctx, user.PK)
			if err != nil {
				return "", err
			}
			if slices.ContainsFunc(places, func(place store.Workspace) bool { return place.ID == invite.Workspace }) {
				return account.InvitationIn, nil
			}
		} else if !errors.Is(err, store.ErrNotFound) {
			return "", err
		}
	}
	if invite.Email != "" {
		if again, err := data.InviteTo(ctx, invite.Workspace, invite.Email); err == nil && again.Waits(time.Now()) {
			if userID == "" {
				return "", nil
			}
			return account.InvitationIn, nil
		} else if err != nil && !errors.Is(err, store.ErrNotFound) {
			return "", err
		}
	}
	switch {
	case invite.AcceptedAt != 0:
		return account.InvitationTaken, nil
	case invite.RevokedAt != 0:
		return account.InvitationWithdrawn, nil
	}
	return "", nil
}

// inviteTakenOut says whether another took the account that opens an
// invitation out of its workspace since it was made: deactivated there, or a
// guest whose time ran out. It gives them nothing back then — an
// administrator does, or an invitation made after. Whoever left by themselves
// comes back by the one they have.
func (service *Service) inviteTakenOut(ctx context.Context, id, userID string) (bool, error) {
	data := service.Data()
	if data == nil {
		return false, errNotOpen
	}
	invite, err := data.InviteByID(ctx, id)
	if err != nil {
		return false, err
	}
	user, err := data.UserOfAccount(ctx, userID)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return data.TakenOutSince(ctx, invite.Workspace, user, invite.CreatedAt)
}

// comesAs is the role an invitation lets someone in with: what they were made
// since (stands, "" for nobody), or a guest where the invitation says one.
func comesAs(invite store.Invite, stands string) string {
	if stands == "" || isGuest(invite.Role) && !isGuest(stands) {
		return invite.Role
	}
	return stands
}

// inviteArrived lets in someone who came by an invitation: into the
// workspace as what it said, its newcomers' channels and the invitation's
// own; whoever is in already comes into the channels alone. Whoever invited
// them hears of it in their direct messages.
func (service *Service) inviteArrived(ctx context.Context, arrival account.Arrival) error {
	data := service.Data()
	service.mu.RLock()
	w := service.web
	service.mu.RUnlock()
	if data == nil || w == nil {
		return errNotOpen
	}
	invite, err := data.InviteByID(ctx, arrival.ID)
	if err != nil {
		return err
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(workspaces, func(one store.Workspace) bool { return one.ID == invite.Workspace })
	if at < 0 {
		return store.ErrNotFound
	}
	workspace, now := workspaces[at], w.now()
	shown, err := joinLinesShown(ctx, data, workspace.ID)
	if err != nil {
		return err
	}
	var user store.User
	var claimed []store.Claimed
	fresh := false
	joined := map[int64]int64{}
	name, email := w.accountName(ctx, arrival.UserID)
	if err := data.Write(ctx, func(writer *store.Writer) error {
		clear(joined)
		claimed = claimed[:0]
		if user, err = writer.Person(arrival.UserID, now); err != nil {
			return err
		}
		role, err := writer.WorkspaceRole(workspace.ID, user.PK)
		if err != nil {
			return err
		}
		channels := slices.Clone(invite.Channels)
		already, err := writer.InviteeSaid(invite.Invitee)
		if err != nil {
			return err
		}
		if fresh = role == ""; fresh {
			if err := joinOrganization(writer, workspace.Org, workspace.ID, user, "member", name, email, store.AuditedPerson{}, now); err != nil {
				return err
			}
			// As what they were made since they were invited: an owner or an
			// administrator too, which no invitation says by itself.
			stands, err := writer.WorkspaceRole(workspace.ID, invite.Invitee)
			if err != nil {
				return err
			}
			as, err := writer.ComesAs(workspace.ID, user.PK, comesAs(invite, stands))
			if err != nil {
				return err
			}
			if isGuest(as) && !isGuest(stands) && invite.Invitee != 0 {
				// Invited anew as a guest before the person was told: of the
				// invitation's channels alone.
				if _, _, err := writer.KeepOnly(invite.Invitee, workspace.ID, channels); err != nil {
					return err
				}
			} else if isGuest(as) && !isGuest(invite.Role) {
				// Made a guest before the invitation was told: the channels
				// they were left in are all of theirs (ClaimInvitee).
				channels = nil
			}
			if err := writer.JoinWorkspace(workspace.ID, user.PK, as, now); err != nil {
				return err
			}
			if invite.GuestUntil != 0 && isGuest(as) {
				if err := writer.GuestUntil(workspace.ID, user.PK, invite.GuestUntil); err != nil {
					return err
				}
			}
			if !isGuest(as) {
				general, err := writer.JoinGeneral(workspace.ID, user.PK, now)
				if err != nil {
					return err
				}
				if err := sayJoined(writer, general, user.PK, 0, now, joined, shown, already...); err != nil {
					return err
				}
			}
		}
		for _, channel := range channels {
			member, err := writer.IsMember(channel, user.PK)
			if err != nil {
				return err
			}
			if member {
				// Theirs by the invitation as well.
				if err := writer.LetIn(workspace.ID, user.PK, channel); err != nil {
					return err
				}
				continue
			}
			// One of another workspace than the invitation's isn't theirs to come
			// into, nor one that lets nobody more in since.
			if err := writer.Join(channel, user.PK, now); errors.Is(err, store.ErrNotInPlaces) || errors.Is(err, store.ErrRestricted) {
				continue
			} else if err != nil {
				return err
			}
			if err := writer.LetIn(workspace.ID, user.PK, channel); err != nil {
				return err
			}
			if err := sayJoined(writer, []int64{channel}, user.PK, invite.InvitedBy, now, joined, shown, already...); err != nil {
				return err
			}
		}
		if invite.Email == "" && fresh {
			if err := writer.UseInviteLink(invite.ID); err != nil {
				return err
			}
		}
		// What was the invited person's is theirs now.
		if invite.Invitee != 0 && invite.Invitee != user.PK {
			one, err := writer.ClaimInvitee(invite.Invitee, user.PK, workspace)
			if err != nil {
				return err
			}
			claimed = append(claimed, one)
		}
		return writer.TakeInvite(invite.ID, user.PK, now)
	}); err != nil {
		return err
	}
	w.inviteesInCanvases(ctx, claimed)
	w.people.forget(arrival.UserID)
	if fresh {
		w.people.tellCame(ctx, data, user, workspace)
	}
	w.people.announceJoins(ctx, data, user, workspace, joined)
	w.invitesChanged(ctx, caller{data: data, user: user, workspace: workspace}, invite.InvitedBy)
	if fresh {
		if err := w.leadsCame(ctx, caller{data: data, user: user}, workspace, user.PK); err != nil {
			return err
		}
	}
	if len(claimed) > 0 {
		// Theirs just became more: their own screens read them all.
		w.live.Send([]string{arrival.UserID}, workspaceChanged(workspaceChangedEventWire{}, workspace.ID))
	}
	w.people.tellInviteesCame(ctx, data, claimed, workspace)
	// A link's maker hears of it while their link says so (the invitation's
	// settings).
	if !fresh || invite.Email == "" && !invite.Notify || invite.InvitedBy == 0 || invite.InvitedBy == user.PK {
		return nil
	}
	// Whoever asked not to be told of these again isn't.
	if prefs, err := data.Prefs(ctx, invite.InvitedBy); err != nil || prefs[prefArrivals] == "false" {
		return err
	}
	return w.greetInviter(ctx, caller{data: data, user: user, workspace: workspace}, invite.InvitedBy)
}

// greetInviter tells whoever invited a newcomer that they came, in the
// direct messages between them.
func (w *web) greetInviter(ctx context.Context, newcomer caller, inviter int64) error {
	channel, err := w.directBetween(ctx, newcomer, inviter)
	if err != nil {
		return err
	}
	var ts int64
	if err := newcomer.data.Write(ctx, func(writer *store.Writer) error {
		if ts, err = writer.Post(store.Message{Conversation: channel.PK, User: newcomer.user.PK, Subtype: "joiner_notification_for_inviter", At: w.now()}); err != nil {
			return err
		}
		// The line is the newcomer's own: theirs to have read, the inviter's
		// alone to see as new. What was written to them there before they came
		// they have yet to read.
		return writer.ReadOwn(channel.PK, newcomer.user.PK, 0, ts)
	}); err != nil {
		return err
	}
	w.sendMessage(ctx, newcomer, channel, map[string]any{"type": "message", "subtype": "joiner_notification_for_inviter", "user": newcomer.user.ID, "text": "", "ts": store.TS(ts)})
	return nil
}
