package messenger

import (
	"context"
	"errors"
	"strings"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/ids"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What the admin pages' invitations show besides the list: an invitation
// given more time, and the workspace's link as their "초대 링크" tab lists it —
// who made it, when, how many came by it, until when it works. Their names are
// ours, as the rest of invitations'.
func (w *web) registerInviteLinks(api *slackapi.API) {
	api.Handle(usersInvitesExtendMethod, changing(w.invitesExtend))
	api.Handle(usersInvitesLinksMethod, reading(w.invitesLinks))
}

// invitesExtend gives an invitation to an address its whole time again: the
// link it went with works that long. One that ran out goes out once more, as
// its person was told it no longer works. Where the server doesn't mail, its
// link comes back to be handed on.
func (w *web) invitesExtend(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, invite, err := w.invitedAgain(ctx, call)
	if err != nil {
		return nil, err
	}
	if !invite.Waits(w.now()) {
		return w.inviteAnew(ctx, me, invite)
	}
	invite.ExpiresAt = w.now().Add(inviteLife).Unix()
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.KeepInvite(invite) }); err != nil {
		return nil, err
	}
	w.invitesChanged(ctx, me)
	// The server's link is told its new end too, though its mail went before.
	if _, err := w.service.inviteLink(ctx, me.data, invite); err != nil {
		return nil, err
	}
	return w.inviteGiven(ctx, me, invite)
}

// invitesLinks are the workspace's links not turned off — each person's who
// made one —, for its admins: those that let someone in, and those that don't
// now, run out or a member's while administrators approve each invitation.
// One's own link is had from users.invites.link, and one is turned off by
// users.invites.revoke.
func (w *web) invitesLinks(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, role, err := w.inviter(ctx, call)
	if err != nil {
		return nil, err
	}
	if !isAdmin(role) {
		return nil, slackapi.Refuse("not_an_admin")
	}
	found, err := me.data.InviteLinks(ctx, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	makers := []int64{}
	for _, link := range found {
		makers = append(makers, link.InvitedBy)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, makers)
	if err != nil {
		return nil, err
	}
	links := []inviteLinkWire{}
	for _, link := range found {
		works, err := letsIn(ctx, me.data, w.checks.MayAct, link, w.now())
		if err != nil {
			return nil, err
		}
		object := inviteLinkWire{ID: link.ID, DateCreated: link.CreatedAt, DateExpires: link.ExpiresAt, Uses: link.Uses, IsExpired: !works}
		if by, ok := people[link.InvitedBy]; ok {
			object.CreatedBy = by.ID
		}
		// Its code, as the list shows a link: the address's end.
		if path, err := w.service.inviteLink(ctx, me.data, link); err == nil {
			object.Code = linkCode(path)
		}
		links = append(links, object)
	}
	return slackapi.Answer(inviteLinksAnswer{Links: links}), nil
}

// linkDays are how long a link may be set to work: a day, a week, thirty days,
// or with no end ("never").
var linkDays = map[string]int{"1": 1, "7": 7, "30": 30, "never": 0}

// invitesLink is the caller's own link — each who invites has one —, made when
// they have none that works. Its settings change: how long it works from now
// (expires: 1, 7, 30 or never) and whether its maker hears of who comes in by
// it (notify); off turns it off and renew makes it anew, the one before letting
// nobody in; look answers it as it is, "" when none works, making none. While administrators approve each invitation, all but turning
// one's own off is theirs alone (invite_approval.go).
func (w *web) invitesLink(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.linker(ctx, call)
	if err != nil {
		return nil, err
	}
	renew, off, expires, notify := flag(call, "renew"), flag(call, "off"), arg(call, "expires"), arg(call, "notify")
	look := flag(call, "look")
	days, lasting := linkDays[expires]
	if expires != "" && !lasting || notify != "" && notify != "true" && notify != "false" || look && (renew || off || expires != "" || notify != "") {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	link, err := me.data.LinkOf(ctx, me.workspace.ID, me.user.PK)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	now := w.now()
	made := err != nil || renew || off || !link.Waits(now)
	if made && look {
		return slackapi.Answer(inviteLinkAnswer{}), nil
	}
	if made {
		old := link.ID
		link = store.Invite{Workspace: me.workspace.ID, Role: "member", InvitedBy: me.user.PK, CreatedAt: now.Unix(), ExpiresAt: now.Add(inviteLinkLife).Unix(), Notify: true}
		if link.ID, err = ids.Named("I", 10); err != nil {
			return nil, err
		}
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			if old != "" {
				if err := writer.EndInvite(old, now); err != nil {
					return err
				}
				if err := auditInvite(writer, me, store.Invite{ID: old, Role: link.Role}, "invite_link_revoked", now); err != nil {
					return err
				}
			}
			if off {
				return nil
			}
			// The rule may have been turned on since it was looked at.
			if err := invitesUnasked(ctx, me); err != nil {
				return err
			}
			if err := writer.KeepInvite(link); err != nil {
				return err
			}
			return auditInvite(writer, me, link, "invite_link_created", now)
		}); err != nil {
			return nil, err
		}
		w.invitesChanged(ctx, me, me.user.PK)
		if off {
			return slackapi.Answer(inviteLinkAnswer{}), nil
		}
	}
	if expires != "" || notify != "" {
		if expires != "" {
			link.ExpiresAt = 0
			if days > 0 {
				link.ExpiresAt = now.Add(time.Duration(days) * 24 * time.Hour).Unix()
			}
		}
		if notify != "" {
			link.Notify = notify == "true"
		}
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.KeepInvite(link) }); err != nil {
			return nil, err
		}
		w.invitesChanged(ctx, me, me.user.PK)
	}
	path, err := w.service.inviteLink(ctx, me.data, link)
	if err != nil {
		return nil, err
	}
	most := store.MostLinkUses
	return slackapi.Answer(inviteLinkAnswer{Link: path, DateExpires: &link.ExpiresAt, Notify: &link.Notify, Uses: &link.Uses, MostUses: &most}), nil
}

// longInvites has the server's links of the invitations that were given more
// time than they were made with work that long: links of before were left
// with their first end. It says whether the messenger was there to ask.
func (w *web) longInvites(ctx context.Context) bool {
	data := w.service.Data()
	w.service.mu.RLock()
	ready := w.service.inviteAddress != nil
	w.service.mu.RUnlock()
	if data == nil || !ready {
		return false
	}
	invites, err := data.LongInvites(ctx, w.now(), inviteLife)
	if err != nil {
		return false
	}
	for _, invite := range invites {
		// One whose sender may act no more stays as it is.
		_, _ = w.service.inviteLink(ctx, data, invite)
	}
	return true
}

// linkCode is the end of an invite link's address that tells it from
// another: its invitation's code.
func linkCode(path string) string {
	if _, code, found := strings.Cut(path, "invitation="); found {
		return code
	}
	return path[strings.LastIndex(path, "/")+1:]
}
