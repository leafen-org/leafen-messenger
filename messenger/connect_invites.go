package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/mail"
	"net/url"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Sharing a channel with another Leafen server: one in the channel invites
// someone of another organization (conversations.inviteShared) and is given a
// link carrying this server's address, the invitation and its one-use secret,
// and this server's key's fingerprint; on their own server they accept it
// (connect_accept.go), which asks this one — signed — to take them in. This
// server, the channel's host, keeps it: once the invitation is approved (at
// once, by default) their server is sent the channel as it is and, from then
// on, what happens in it.

func (w *web) registerConnect(api *slackapi.API) {
	api.Handle(conversationsInviteSharedMethod, changing(w.inviteShared))
	api.Handle(conversationsListConnectInvitesMethod, reading(w.listConnectInvites))
	api.Handle(conversationsAcceptSharedInviteMethod, changing(w.acceptSharedInvite))
	api.Handle(conversationsInviteSharedDMMethod, changing(w.inviteSharedDM))
	w.registerConnectApproval(api)
	w.registerConnectTeams(api)
	w.registerShareLinks(api)
	w.registerConnectIgnored(api)
}

func (w *web) inviteShared(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	switch {
	case channel.Kind != "public" && channel.Kind != "private":
		return nil, slackapi.Refuse("invalid_channel_type")
	case channel.Archived:
		return nil, slackapi.Refuse("channel_archived")
	case channel.General:
		return nil, slackapi.Refuse("cannot_share_mandatory_channel")
	case !channel.IsMember:
		return nil, slackapi.Refuse("not_in_channel")
	}
	emails, users := listed(call, "emails"), listed(call, "user_ids")
	if len(emails)+len(users) == 0 {
		return nil, slackapi.Refuse("recipients_not_specified")
	}
	if len(emails)+len(users) > 1 {
		return nil, slackapi.Refuse("too_many_emails")
	}
	if err := w.refuseAct(ctx, me, channel, "can_invite_external"); err != nil {
		return nil, err
	}
	if err := w.mayInviteOutside(ctx, me, channel); err != nil {
		return nil, err
	}
	// What the inviter writes to them, mailed with it and shown where it
	// waits (a note of theirs).
	if len([]rune(arg(call, "message"))) > mostInviteNote {
		return nil, slackapi.Refuse("message_too_long")
	}
	if len(users) == 1 {
		return w.inviteByName(ctx, me, channel, users[0], call)
	}
	address, err := mail.ParseAddress(emails[0])
	if err != nil {
		return nil, slackapi.Refuse("invalid_email")
	}
	private, err := w.identity(ctx, me.data)
	if err != nil {
		return nil, err
	}
	made, secret := w.now(), newSecret("", 16)
	sealed, err := me.data.Seal(secret)
	if err != nil {
		return nil, err
	}
	invite := store.ConnectInvite{ID: newSecret("I", 8), Conversation: channel.PK, Email: strings.ToLower(address.Address), InvitedBy: me.user.PK, Status: "pending",
		CreatedAt: made.Unix(), MadeMs: made.UnixMilli(), Secret: sealed, Limited: postsOnly(call), Direction: "outgoing", Note: strings.TrimSpace(arg(call, "message"))}
	// A workspace whose administrators look at invitations first keeps a
	// member's waiting, with no link yet.
	if invite.Requested, err = w.asksFirst(ctx, me, channel); err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.AddConnectInvite(invite); err != nil {
			return err
		}
		return auditShared(writer, me, channel.PK, "external_shared_channel_invite_created", "", map[string]any{"email": invite.Email}, w.now())
	}); err != nil {
		return nil, err
	}
	if invite.Requested == 1 {
		w.tellAsked(ctx, me, invite, map[string]any{"invite_id": invite.ID, "email": invite.Email})
		return slackapi.Answer(inviteSharedAnswer{InviteID: invite.ID, Requested: true}), nil
	}
	w.mailConnect(ctx, invite)
	return slackapi.Answer(inviteSharedAnswer{InviteID: invite.ID, URL: inviteLink(w.issuer(), invite.ID, secret, private)}), nil
}

// postsOnly says whether whom an invitation is for may only post in its
// channel, as they do unless it says they invite others too.
func postsOnly(call *slackapi.Call) bool {
	_, given := call.Args["external_limited"]
	return !given || flag(call, "external_limited")
}

// mostInviteNote is how long a note to another organization's person is.
const mostInviteNote = 560

// mayInviteOutside refuses whoever may invite nobody of another organization
// to a channel: where a workspace it is in shares nothing, or on a server
// nobody outside reaches or reaches only in the clear (a guest invites
// nobody — guests.go).
func (w *web) mayInviteOutside(ctx context.Context, me caller, channel store.Channel) error {
	// The caller's own workspace keeping everything in is refused by its Web
	// API name; one of several the channel is in, by the reason.
	inside := w.refuseAcross(ctx, me, me.workspace.ID, "connect")
	if inside == nil || channel.OrgWide || len(channel.Workspaces) > 1 {
		if err := refuseClosed(ctx, me.data, channel); err != nil {
			return err
		}
	}
	if inside != nil {
		return inside
	}
	return w.outsideRefused()
}

// inviteLink is the link an invitation travels as.
func inviteLink(host, invite, secret string, private ed25519.PrivateKey) string {
	return host + "/connect/" + invite + "?" + url.Values{"s": {secret}, "fp": {fingerprint(private.Public().(ed25519.PublicKey))}}.Encode()
}

// isAdminCaller says whether whoever calls looks after the workspace.
func (w *web) isAdminCaller(ctx context.Context, me caller) bool {
	person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	return err == nil && isAdmin(person.Role)
}

// accepted is what an accepting server says of who accepts.
type accepted struct {
	Invite string `json:"invite_id"`
	Secret string `json:"secret"`
	// KeepsAnswered says the accepting server keeps the invitation by the
	// ID this one answers (invite_id), as one that knows share links does;
	// an older one keeps it by the ID it asked with (keptAs).
	KeepsAnswered bool `json:"keeps_answered_id"`
	// Reopens says the accepting server opens direct messages that ended
	// again as an invitation to them is taken (connect_again.go).
	Reopens bool `json:"reopens"`
	Team    struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Domain string `json:"domain"`
	} `json:"team"`
	User struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Email string `json:"email"`
	} `json:"user"`
}

// takeLook tells another server's person what an invitation of this one's is
// to, before they take it: a channel by its name there, so one its
// server can't make is said before the invitation is used.
func (w *web) takeLook(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	asked := accepted{}
	if err := json.Unmarshal(body, &asked); err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	invite, channel, _, err := w.mayAccept(ctx, data, key, asked)
	if errors.Is(err, errDMInvite) {
		direct, err := w.mayAcceptDM(ctx, data, key, asked)
		if err != nil {
			return nil, err
		}
		return map[string]any{"dm": true, "created": direct.CreatedAt, "created_ms": direct.MadeMs}, nil
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"channel": sharedName(channel), "created": invite.CreatedAt, "created_ms": invite.MadeMs}, nil
}

// refuseBeforeCut refuses an invitation from before an administrator here
// last cut its other side's server off, however it comes: only one made
// since — made, in Unix milliseconds, so one made the same second just
// after is — connects them again.
func refuseBeforeCut(ctx context.Context, data *store.Store, server string, made int64) error {
	cut, err := data.CutMoment(ctx, server)
	if err == nil && cut != 0 && made <= cut {
		return slackapi.Refuse("invite_before_cutoff")
	}
	return err
}

func sharedName(channel store.Channel) map[string]any {
	return map[string]any{"id": channel.ID, "name": channel.Name, "is_private": channel.Kind == "private"}
}

// errDMInvite is an invitation to direct messages, not a channel's.
var errDMInvite = errors.New("messenger: an invitation to direct messages")

// mayAccept is the invitation another server's person takes, its channel,
// and whether they took it before: taking it again gives them the same,
// so one whose server stopped half way is never left out.
func (w *web) mayAccept(ctx context.Context, data *store.Store, key ed25519.PublicKey, asked accepted) (store.ConnectInvite, store.Channel, bool, error) {
	refused := func(code string) (store.ConnectInvite, store.Channel, bool, error) {
		return store.ConnectInvite{}, store.Channel{}, false, slackapi.Refuse(code)
	}
	invite, err := data.ConnectInviteByID(ctx, asked.Invite)
	if errors.Is(err, store.ErrNotFound) {
		if _, err := data.DMInviteByID(ctx, asked.Invite); err == nil {
			return invite, store.Channel{}, false, errDMInvite
		}
	}
	if err != nil {
		return invite, store.Channel{}, false, found(err, "invite_not_found")
	}
	var by struct {
		User struct{ ID string } `json:"accepting_user"`
	}
	_ = json.Unmarshal([]byte(invite.Accepting), &by)
	again := (invite.Status == "accepted" || invite.Status == "approved") && invite.Server == "S"+strings.ToUpper(fingerprint(key)) && by.User.ID != "" && by.User.ID == asked.User.ID
	switch {
	case invite.ExpiresAt > 0:
		// A share link anyone may take (connect_links.go).
		if invite, again, err = linkTaken(ctx, data, key, asked, invite, w.now()); err != nil {
			return store.ConnectInvite{}, store.Channel{}, false, err
		}
	case invite.Requested == 1 || invite.Requested == 3:
		return refused("invite_not_found")
	case invite.Direction != "outgoing" || !isSecret(data, invite.Secret, asked.Secret):
		return refused("invalid_link")
	case invite.Status != "pending" && !again:
		return refused("invite_used")
	case inviteOver(invite, w.now()):
		return refused("invite_expired")
	case invite.Email != "" && !strings.EqualFold(invite.Email, asked.User.Email):
		return refused("email_does_not_match")
	}
	if err := refuseBeforeCut(ctx, data, "S"+strings.ToUpper(fingerprint(key)), invite.MadeMs); err != nil {
		return store.ConnectInvite{}, store.Channel{}, false, err
	}
	channel, err := data.ChannelByPK(ctx, 0, invite.Conversation)
	if err != nil {
		return refused("channel_not_found")
	}
	// Archived since — started over without its history, it may be —, it
	// lets nobody new in, and sends nothing of what was said in it.
	if channel.Archived {
		return refused("is_archived")
	}
	if set, err := sharingOf(ctx, data, channel); err != nil {
		return invite, channel, false, err
	} else if !set.ConnectOn {
		return refused("restricted_action")
	}
	// Whoever invited them brings them in: one who is here no more doesn't.
	if _, err := w.callerOfConversation(ctx, data, invite); err != nil {
		return refused("invite_not_found")
	}
	return invite, channel, again, nil
}

// takeAccepted is another server's person accepting an invitation of this
// one's: their server becomes known by its key, they a person of it here,
// and — approved — a member of the channel, their server sent the channel.
func (w *web) takeAccepted(ctx context.Context, data *store.Store, from string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	asked := accepted{}
	if err := json.Unmarshal(body, &asked); err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if err := w.federation.cutsFirst(ctx, data, "S"+strings.ToUpper(fingerprint(key))); err != nil {
		return nil, err
	}
	invite, channel, again, err := w.mayAccept(ctx, data, key, asked)
	if errors.Is(err, errDMInvite) {
		return w.takeDMAccepted(ctx, data, from, key, asked)
	}
	if err != nil {
		return nil, err
	}
	// The accepting server keeps it by the ID of the invitation it took —
	// one made of a share link, the first time it is taken (takenByLink).
	inviter, err := w.callerOfConversation(ctx, data, invite)
	if err != nil {
		return nil, err
	}
	// Waiting or not, the accepting server learns whose it is by name too.
	limited, err := data.Limited(ctx, channel.PK, "S"+strings.ToUpper(fingerprint(key)))
	if err != nil {
		return nil, err
	}
	waits := map[string]any{"implicit_approval": false, "limited": limited && invite.Limited, "channel": sharedName(channel),
		"team": map[string]any{"id": inviter.workspace.ID, "name": inviter.workspace.Name}, "invite_id": invite.ID, "inviting_user": invitedBy(w.callerName(ctx, inviter), inviter)}
	if again {
		if invite.Status == "accepted" {
			return waits, nil
		}
		return w.admit(ctx, data, invite.ID)
	}
	server := store.RemoteServer{ID: "S" + strings.ToUpper(fingerprint(key)), Name: asked.Team.Name, Address: from,
		PublicKey: base64.StdEncoding.EncodeToString(key), Trust: "trusted", CreatedAt: w.now().Unix()}
	accepting, _ := json.Marshal(map[string]any{"accepting_team": map[string]any{"id": asked.Team.ID, "name": asked.Team.Name, "domain": asked.Team.Domain},
		"accepting_user": map[string]any{"id": asked.User.ID, "name": asked.User.Name, "email": asked.User.Email}})
	set, err := sharingOf(ctx, data, channel)
	if err != nil {
		return nil, err
	}
	status := "approved"
	if set.ConnectApproval {
		status = "accepted"
	}
	keep := func(writer *store.Writer) error {
		return writer.DecideConnectInvite(invite.ID, "pending", status, server.ID, asked.Team.ID, string(accepting), w.now())
	}
	if invite.ExpiresAt > 0 {
		link := invite
		if !asked.KeepsAnswered {
			accepting = keptByLink(accepting, link.ID)
		}
		invite = takenByLink(link, server.ID, asked.Team.ID, asked.User.Email, status, string(accepting), w.now())
		waits["invite_id"] = invite.ID
		keep = func(writer *store.Writer) error { return writer.TakeByLink(invite, w.now()) }
	}
	aside, taker := "", store.User{}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		// One not known yet had its key fetched at the address it asks from
		// (verify): it takes the place of another known there before.
		var err error
		if aside, err = writer.KnowServerInPlace(server, w.now()); err != nil {
			return err
		}
		// Waiting on an administrator's approval, it is connected then.
		know := writer.KnowTeam
		if set.ConnectApproval {
			know = writer.MeetTeam
		}
		if err := know(asked.Team.ID, server.ID, asked.Team.Name, w.now()); err != nil {
			return err
		}
		// Read again where it is written, its organization's cuts with it
		// though it was another server's: an organization cut off meanwhile,
		// or the invitation taken by someone else, stays so.
		if err := writer.MadeBeforeCut(server.ID, invite.MadeMs); err != nil {
			return err
		}
		if taker, err = writer.RemoteUser(channel.Org, server.ID, asked.User.ID, asked.User.Name, "", w.now()); err != nil {
			return err
		}
		return keep(writer)
	}); errors.Is(err, store.ErrMoved) {
		// Taken meanwhile: the same person's it is theirs again, else used;
		// a share link turned off or run out meanwhile lets nobody in.
		return w.takeAccepted(ctx, data, from, key, body)
	} else if err != nil {
		return nil, wordsRefused(err)
	}
	w.letGoSetAside(ctx, data, aside)
	w.tellMayGoOn(ctx, data, server.ID)
	accepts := map[string]any{"approval_required": set.ConnectApproval}
	if person, err := personAt(ctx, data, inviter.workspace, taker.PK); err == nil {
		accepts["accepting_user"] = w.personSaid(ctx, data, inviter.workspace, person, asked.Team.ID)
	}
	w.tellInvite(ctx, data, invite.ID, "shared_channel_invite_accepted", accepts)
	if set.ConnectApproval {
		// Its administrators approve it first; the accepting server is told then.
		if invite, err = data.ConnectInviteByID(ctx, invite.ID); err != nil {
			return nil, err
		}
		w.askToShare(ctx, inviter, invite)
		return waits, nil
	}
	return w.admit(ctx, data, invite.ID)
}

// invitedBy is who sent an invitation as the accepting server is told it.
func invitedBy(name string, inviter caller) map[string]any {
	return map[string]any{"id": inviter.user.ID, "name": name}
}

// admit brings an approved invitation's person into its channel, and is the
// channel as the accepting server is sent it. Whoever sent it brings them in,
// or, no longer here, the administrator who approved it (by).
func (w *web) admit(ctx context.Context, data *store.Store, id string, by ...caller) (map[string]any, error) {
	invite, err := data.ConnectInviteByID(ctx, id)
	if err != nil {
		return nil, err
	}
	var accepting struct {
		Team struct{ ID string } `json:"accepting_team"`
		User struct{ ID string } `json:"accepting_user"`
	}
	_ = json.Unmarshal([]byte(invite.Accepting), &accepting)
	inviter, err := w.callerOfConversation(ctx, data, invite)
	if err != nil && len(by) > 0 {
		inviter, err = by[0], nil
	}
	if err != nil {
		return nil, err
	}
	shared, err := inviter.data.ChannelByPK(ctx, inviter.user.PK, invite.Conversation)
	if err != nil {
		return nil, err
	}
	var person store.User
	if err := data.Write(ctx, func(writer *store.Writer) error {
		var err error
		person, err = writer.RemoteUser(shared.Org, invite.Server, accepting.User.ID, "", "", w.now())
		return err
	}); err != nil {
		return nil, err
	}
	// One more of its people comes into a channel shared with it already; one
	// who takes theirs again is in it.
	before, err := data.SharedBesides(ctx, shared.PK, invite.Server, invite.ID)
	if err == nil && !before {
		before, err = data.IsMember(ctx, shared.PK, person.PK)
	}
	if err != nil {
		return nil, err
	}
	if people, err := data.PeopleByPK(ctx, inviter.workspace, []int64{person.PK}); err == nil {
		if remote, ok := people[person.PK]; ok {
			if _, err := w.addPeople(ctx, inviter, shared, []store.Person{remote}); err != nil {
				return nil, err
			}
		}
	}
	w.federation.forget()
	if !before {
		w.tellShared(ctx, data, shared, accepting.Team.ID)
	}
	snapshot, err := w.channelSnapshot(ctx, inviter, shared)
	if err != nil {
		return nil, err
	}
	// The accepting server's people go by the IDs they have there.
	yours := []string{}
	if theirs, err := data.TheirIDs(ctx, invite.Server); err == nil {
		for _, member := range snapshot["members"].([]map[string]any) {
			if there, known := theirs[mcpArg(member, "id")]; known {
				member["id"] = there
				yours = append(yours, there)
			}
		}
	}
	limited, err := data.Limited(ctx, shared.PK, invite.Server)
	if err != nil {
		return nil, err
	}
	return map[string]any{"implicit_approval": true, "limited": limited, "invite_id": keptAs(invite), "channel": snapshot["channel"], "members": snapshot["members"], "yours": yours,
		"team": map[string]any{"id": inviter.workspace.ID, "name": inviter.workspace.Name}, "inviting_user": invitedBy(w.callerName(ctx, inviter), inviter)}, nil
}

// callerOfConversation is the one who sent an invitation, as the messenger
// acts for them: someone here, or an app's bot while its app is installed, in
// the first of the channel's workspaces they are of.
func (w *web) callerOfConversation(ctx context.Context, data *store.Store, invite store.ConnectInvite) (caller, error) {
	channel, err := data.ChannelByPK(ctx, 0, invite.Conversation)
	if err != nil {
		return caller{}, err
	}
	places, err := inWorkspaces(ctx, data, channel)
	if err != nil {
		return caller{}, err
	}
	refused := slackapi.Refuse("team_not_found")
	for at, place := range places {
		by, err := w.actorOf(ctx, data, place, invite.InvitedBy)
		if err == nil {
			return by, nil
		}
		if at == 0 {
			refused = err
		}
	}
	return caller{}, refused
}

// firstWorkspace is the workspace that stands for a channel: the first it is
// in, the organization's own first for one all of it shares.
func firstWorkspace(channel store.Channel) string {
	if len(channel.Workspaces) > 0 {
		return channel.Workspaces[0]
	}
	return channel.OrgFirst
}

// channelSnapshot is a shared channel as its host sends it: what it is and
// its people. What was said in it its copy asks for (channel.history).
func (w *web) channelSnapshot(ctx context.Context, me caller, channel store.Channel) (map[string]any, error) {
	ids, err := me.data.MemberIDs(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	members, called := []map[string]any{}, w.namedOutside(ctx, me.data)
	for _, id := range ids {
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if err != nil {
			continue
		}
		members = append(members, map[string]any{"id": person.ID, "name": called(person), "bot": person.Kind == "bot"})
	}
	said := map[string]any{"id": channel.ID, "name": channel.Name, "is_private": channel.Kind == "private", "topic": channel.Topic,
		"purpose": channel.Purpose, "created": channel.CreatedAt}
	// Whoever made it, though they left it since.
	if maker, err := me.data.PersonByID(ctx, me.workspace, channel.Creator); err == nil && !outsider(maker) {
		said["creator"] = map[string]any{"id": maker.ID, "name": called(maker)}
	}
	return map[string]any{"channel": said, "members": members}, nil
}
