package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// acceptSharedInvite takes another server's invitation by its link: the
// link's server is asked — its key first matched to the link's fingerprint
// — to take this person in, and answers the channel, which becomes one here
// by the same ID, kept by that server.
func (w *web) acceptSharedInvite(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	if err := w.outsideRefused(); err != nil {
		return nil, err
	}
	// named is the fingerprint of the key a link says its server has.
	var host, invite, secret, named string
	// When it came, where it was sent here by name; a link's is its host's
	// word, which could send another now. In Unix milliseconds.
	var made int64
	var key ed25519.PublicKey
	if direct := arg(call, "invite_id"); direct != "" && arg(call, "link") == "" {
		// One sent to this person by name, by a server already known.
		got, err := me.data.IncomingInviteByID(ctx, direct)
		if err != nil || got.User != me.user.PK || got.Status != "pending" {
			return nil, slackapi.Refuse("invite_not_found")
		}
		known, err := me.data.RemoteServerByID(ctx, got.Server)
		if err != nil {
			return nil, slackapi.Refuse("invite_not_found")
		}
		if secret, err = me.data.Unseal(got.Secret); err != nil {
			return nil, err
		}
		raw, _ := base64.StdEncoding.DecodeString(known.PublicKey)
		host, invite, key, made = got.Host, got.ID, ed25519.PublicKey(raw), got.MadeMs
	} else {
		link, err := readInviteLink(arg(call, "link"))
		if err != nil {
			return nil, err
		}
		host, invite, secret = link.host, link.invite, link.secret
		if host == w.issuer() {
			return nil, slackapi.Refuse("invite_from_same_org")
		}
		named = link.key
	}
	// Where the workspace shares nothing, no server is asked anything.
	if err := w.refuseAcross(ctx, me, me.workspace.ID, "connect"); err != nil {
		return nil, err
	}
	if strings.HasPrefix(invite, dmInvitePrefix) {
		if err := w.refuseAcross(ctx, me, me.workspace.ID, "dms"); err != nil {
			return nil, err
		}
	}
	if key == nil {
		// An administrator taking it themselves may reach a tailnet's address.
		ctx = withTailnet(ctx, w.isAdminCaller(ctx, me))
		key = knownKeyAt(ctx, me.data, host, named)
	}
	if key == nil {
		// Counted as any fetch of a server not known yet.
		if !w.federationRates.allow("fetch:"+host, unknownPerAddress, w.now()) || !w.federationRates.allow("fetch", unknownPerMinute, w.now()) {
			return nil, slackapi.Refuse("ratelimited")
		}
		if key, err = w.fetchIdentity(ctx, host); err != nil {
			return nil, plainOr(err, "remote_unreachable")
		}
		if fingerprint(key) != named {
			return nil, slackapi.Refuse("invalid_link")
		}
	}
	// Its answers are its key's, the one the link names.
	ctx = expectingAnswer(ctx, key, false)
	asked := accepted{Invite: invite, Secret: secret, KeepsAnswered: true, Reopens: true}
	asked.Team.ID, asked.Team.Name, asked.Team.Domain = me.workspace.ID, me.workspace.Name, me.workspace.Domain
	asked.User.ID, asked.User.Name, asked.User.Email = me.user.ID, w.callerName(ctx, me), me.account.Email
	// What it is to is seen first: a name that can't be here, a copy here
	// already, are known before the invitation is used.
	told, err := w.lookOrTake(ctx, me, host, "invite.look", asked)
	if err != nil {
		return nil, err
	}
	if made == 0 {
		// A host that says its second alone, at the start of it.
		made = max(told.CreatedMs, told.Created*1000)
	}
	if err := refuseBeforeCut(ctx, me.data, "S"+strings.ToUpper(fingerprint(key)), made); err != nil {
		return nil, err
	}
	if err := w.federation.cutsFirst(ctx, me.data, "S"+strings.ToUpper(fingerprint(key))); err != nil {
		return nil, err
	}
	if told.DM {
		answer, err := w.federate(ctx, me.data, host, "invite.accept", asked)
		if err != nil {
			return nil, err
		}
		return w.takeDMCopy(ctx, me, host, key, invite, made, answer)
	}
	server := "S" + strings.ToUpper(fingerprint(key))
	copied, err := me.data.CopyOf(ctx, server, told.Channel.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	name := cmpOr(arg(call, "channel_name"), told.Channel.Name)
	there := copied != 0
	if !there {
		if err := w.mayMakeCopy(ctx, me, told.Channel.ID, name); err != nil {
			return nil, err
		}
	}
	// One more of this server's people in a copy shared already tells its
	// apps of no new sharing.
	before := false
	if there {
		if err := mayJoinCopy(ctx, me.data, copied, (*store.Writer).MayJoinInvited, me.user.PK); err != nil {
			return nil, err
		}
		if _, before, err = me.data.CopyShared(ctx, copied); err != nil {
			return nil, err
		}
	}
	looked := told.Channel.ID
	if told, err = w.lookOrTake(ctx, me, host, "invite.accept", asked); err != nil {
		return nil, err
	}
	if told.Channel.ID != looked {
		return nil, slackapi.Refuse("invalid_link")
	}
	kind := "public"
	if told.Channel.Private || flag(call, "is_private") {
		kind = "private"
	}
	status := map[bool]string{true: "approved", false: "accepted"}[told.Implicit]
	// Kept by the ID of the invitation its host made of it — a share link's
	// own for each who takes it; a host that names none, the link's.
	taken := cmpOr(told.Invite, invite)
	aside := ""
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		// Its key was fetched at its address, or known there: it takes the
		// place of another known there before.
		var err error
		if aside, err = writer.KnowServerInPlace(store.RemoteServer{ID: server, Name: told.Team.Name, Address: host, PublicKey: base64.StdEncoding.EncodeToString(key),
			Trust: "trusted", CreatedAt: w.now().Unix()}, w.now()); err != nil {
			return err
		}
		if err := writer.KnowTeam(told.Team.ID, server, told.Team.Name, w.now()); err != nil {
			return err
		}
		// Its host answered in between: an organization cut off here
		// meanwhile, though another server's then, is not connected again by it.
		if err := writer.MadeBeforeCut(server, made); err != nil {
			return err
		}
		if !there {
			// Whoever takes it here didn't make it: who did its host says (fillCopy).
			made, err := writer.ImportedConversation(told.Channel.ID, store.Conversation{Kind: kind, Org: me.workspace.Org, Workspaces: []string{me.workspace.ID}, Name: name,
				At: w.now(), Members: []int64{me.user.PK}})
			if err != nil {
				return err
			}
			// Its host knows it by its ID alone.
			if made.ID != told.Channel.ID {
				return slackapi.Refuse("invalid_link")
			}
			copied = made.PK
			if err := writer.HostedBy(copied, server); err != nil {
				return err
			}
		} else {
			// One more of this server's people in the copy there is; put
			// away as it was shared no more, it is the channel again.
			if err := writer.SetArchived(copied, false, w.now()); err != nil {
				return err
			}
			if err := writer.JoinInvited(copied, me.user.PK, w.now()); err != nil {
				return restrictedRefusal(err)
			}
		}
		if _, err := writer.LetNobodyMore(copied, told.Limited != nil && *told.Limited); err != nil {
			return err
		}
		accepting, _ := json.Marshal(map[string]any{"accepting_user": map[string]any{"id": me.user.ID, "name": me.account.Name},
			"inviting_user": map[string]any{"id": told.Inviter.ID, "name": store.RemoteName(told.Inviter.Name)}})
		if err := writer.TakeIncomingInvite(invite, "accepted"); err != nil {
			return err
		}
		if err := writer.TookInvite(store.ConnectInvite{ID: taken, Conversation: copied, Server: server, Team: told.Team.ID, InvitedBy: me.user.PK, Status: status,
			CreatedAt: w.now().Unix(), Direction: "incoming", Accepting: string(accepting), Host: host}); err != nil {
			return err
		}
		if err := auditShared(writer, me, copied, "external_shared_channel_invite_accepted", server, nil, w.now()); err != nil || !told.Implicit {
			return err
		}
		return w.fillCopy(writer, me.workspace.Org, copied, server, told)
	}); err != nil {
		return nil, wordsRefused(err)
	}
	w.letGoSetAside(ctx, me.data, aside)
	w.tellMayGoOn(ctx, me.data, server)
	if told.Implicit {
		// Its newest messages come before it opens; the rest after.
		if more, err := w.federation.fillPage(ctx, coming{conversation: copied}); err != nil || more {
			w.federation.fill(copied)
		}
	}
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, told.Channel.ID)
	if err != nil {
		return nil, err
	}
	w.live.Send([]string{me.account.UserID}, realtime.Event{"type": "channel_joined", "channel": conversationObject(me, channel, nil)})
	if told.Implicit && !before {
		w.tellShared(ctx, me.data, channel, told.Team.ID)
	}
	if accounts, err := me.data.MemberAccounts(ctx, copied); err == nil && there {
		w.live.Send(accounts, realtime.Event{"type": "channel_unarchive", "channel": channel.ID, "user": me.user.ID})
	}
	return slackapi.Answer(acceptSharedInviteAnswer{ImplicitApproval: told.Implicit, ChannelID: channel.ID, InviteID: taken}), nil
}

// inviteAddress is what an invitation's link carries (inviteLink): the server
// it is of, the invitation and its secret, and the fingerprint of that server's
// key.
type inviteAddress struct{ host, invite, secret, key string }

func readInviteLink(link string) (inviteAddress, error) {
	read, err := url.Parse(link)
	if err != nil || read.Scheme == "" {
		return inviteAddress{}, slackapi.Refuse("invalid_link")
	}
	at := strings.LastIndex(read.Path, "/connect/")
	if at < 0 {
		return inviteAddress{}, slackapi.Refuse("invalid_link")
	}
	host, fine := federationAddress(read.Scheme + "://" + read.Host + read.Path[:at])
	if !fine {
		return inviteAddress{}, slackapi.Refuse("invalid_link")
	}
	return inviteAddress{host: host, invite: read.Path[at+len("/connect/"):], secret: read.Query().Get("s"), key: read.Query().Get("fp")}, nil
}

// lookOrTake asks an invitation's host what it is to, or takes it.
func (w *web) lookOrTake(ctx context.Context, me caller, host, op string, asked accepted) (sharedChannel, error) {
	told := sharedChannel{}
	err := w.federateInto(ctx, me.data, host, op, asked, &told)
	var refusal *slackapi.Error
	switch {
	case errors.Is(err, errAnswerShape):
		return sharedChannel{}, slackapi.Refuse("invalid_link")
	case asRefusal(err, &refusal):
		return sharedChannel{}, refusal
	case err != nil:
		return sharedChannel{}, slackapi.Refuse("remote_unreachable")
	case !told.DM && !store.RemoteIDOK(told.Channel.ID):
		return told, slackapi.Refuse("invalid_link")
	}
	return told, nil
}

// mayMakeCopy refuses a copy of a channel that couldn't be made here: its
// name is none a channel may have, or is another's, or its ID is.
func (w *web) mayMakeCopy(ctx context.Context, me caller, id, name string) error {
	if !channelNameRule.MatchString(name) {
		return slackapi.Refuse("invalid_name_specials")
	}
	if _, err := me.data.ConversationPK(ctx, id); err == nil {
		return slackapi.Refuse("invalid_link")
	} else if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	taken, err := me.data.NameTakenIn(ctx, me.workspace.Org, name, []string{me.workspace.ID}, 0)
	if err == nil && taken {
		err = slackapi.Refuse("name_taken")
	}
	return err
}

// sharedChannel is a shared channel as its host sends it.
type sharedChannel struct {
	// DM is for an invitation to direct messages.
	DM       bool `json:"dm"`
	Implicit bool `json:"implicit_approval"`
	// Limited is whether this organization brings nobody more of its people into
	// it (copy_nobody_more.go); nil of a server of before, which doesn't say.
	Limited *bool  `json:"limited"`
	Invite  string `json:"invite_id"`
	// Created is when the invitation was made, as its host says, in Unix
	// seconds and milliseconds.
	Created   int64 `json:"created"`
	CreatedMs int64 `json:"created_ms"`
	Channel   struct {
		ID, Name, Topic, Purpose string
		Private                  bool `json:"is_private"`
		// When it was made, in Unix seconds, and by whom, by the ID they have
		// there; none before an administrator there approves it, nor of a
		// server of before.
		Created int64
		Creator struct{ ID, Name string }
	} `json:"channel"`
	Members []struct {
		ID, Name string
	} `json:"members"`
	Team struct{ ID, Name string } `json:"team"`
	// Inviter is who sent the invitation, by the ID they have there.
	Inviter struct{ ID, Name string } `json:"inviting_user"`
	// Yours are the IDs in it of this server's people (hostSays.yours).
	Yours []string `json:"yours"`
}

// fillCopy puts into the copy of a shared channel what its host sent: its
// topic and description, who made it and when, its people of other servers
// by the IDs they have there; and has its messages come
// (federation_history.go). Nobody else here comes into it by its host's word.
func (w *web) fillCopy(writer *store.Writer, org string, conversation int64, server string, told sharedChannel) error {
	if err := writer.SetTopic(conversation, cutTo(told.Channel.Topic, maxTopic), 0, w.now()); err != nil {
		return err
	}
	if err := writer.SetPurpose(conversation, cutTo(told.Channel.Purpose, maxTopic), 0, w.now()); err != nil {
		return err
	}
	// The host names one of its own alone, whatever ID of theirs it has.
	if maker := told.Channel.Creator; maker.ID != "" {
		user, err := writer.RemoteUser(org, server, maker.ID, maker.Name, "", w.now())
		if err != nil {
			return err
		}
		if err := writer.MadeThere(conversation, user.PK, min(told.Channel.Created, w.now().Unix())); err != nil {
			return err
		}
	}
	for _, member := range told.Members {
		if slices.Contains(told.Yours, member.ID) {
			continue
		}
		user, err := writer.RemoteUser(org, server, member.ID, member.Name, "", w.now())
		if err != nil {
			return err
		}
		if err := writer.Join(conversation, user.PK, w.now()); err != nil && !errors.Is(err, store.ErrRestricted) {
			return err
		}
	}
	return writer.Fill(conversation)
}
