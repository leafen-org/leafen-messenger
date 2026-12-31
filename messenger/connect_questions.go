package messenger

import (
	"encoding/json"
	"net/mail"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// An agent's person is asked before it opens anything to another
// organization: before it invites one of theirs, or makes a link that does,
// takes an invitation of theirs, approves one, or lets them invite others —
// each time, never for an hour, as those it lets in read what was said before
// they came. Nothing is asked of another server before the yes.
func init() {
	questions[conversationsInviteSharedMethod] = asking{ko: "다른 조직의 사람을 채널에 초대", en: "Invite another organization’s person to a channel", once: true, about: (*question).invitesOutsider}
	questions[conversationsInviteSharedLinkMethod] = asking{ko: "다른 조직에 줄 채널 초대 링크 만들기", en: "Make a link that invites other organizations to a channel", once: true, about: (*question).invitesByLink}
	questions[conversationsInviteSharedDMMethod] = asking{ko: "다른 조직의 사람을 다이렉트 메시지에 초대", en: "Invite another organization’s person to direct messages", once: true, about: (*question).invitesToTalk}
	questions[conversationsAcceptSharedInviteMethod] = asking{ko: "다른 조직의 초대 수락", en: "Accept another organization’s invitation", once: true, about: (*question).takesInvite}
	adminQuestions[conversationsExternalInvitePermissionsSetMethod] = asking{ko: "다른 조직이 채널에 사람을 더 초대하게 하기", en: "Let another organization invite more people to a channel", once: true, about: (*question).lettingInvite}
	adminQuestions[teamExternalTeamsDisconnectMethod] = asking{ko: "다른 조직과 연결 끊기", en: "Disconnect another organization", about: (*question).partsWith}
	adminQuestions[conversationsRequestSharedInviteApproveMethod] = asking{ko: "다른 조직의 사람을 채널에 초대하도록 승인", en: "Approve inviting another organization’s person to a channel", once: true, about: (*question).sharedInvite}
	adminQuestions[conversationsApproveSharedInviteMethod] = asking{ko: "다른 조직의 채널 참여 승인", en: "Approve another organization joining a channel", once: true, about: (*question).sharedInvite}
}

// connectUnasked are the changes of what is shared with other organizations an
// agent's person isn't asked about, each with why. Every other one asks
// (AgentAsks), as administrators' and apps' do: one made and not put here or
// in the questions asks in plain words.
var connectUnasked = map[string]string{
	conversationsDeclineSharedInviteMethod:     "turns another organization down; nobody comes in",
	conversationsRequestSharedInviteDenyMethod: "turns a member's request to invite someone down; nobody comes in",
	conversationsIgnoreSharedInviteMethod:      "puts an invitation away; its sender blocked with it is let through again as easily",
	conversationsDisableSharedInviteLinkMethod: "a link lets nobody in any more; another is asked about",
}

// connects says whether a method is one of what is shared with other
// organizations.
func connects(method string) bool {
	if strings.HasPrefix(method, "team.externalTeams.") {
		return true
	}
	return strings.HasPrefix(method, "conversations.") && (strings.Contains(method, "Shared") || strings.Contains(method, "externalInvite"))
}

// opensOutside is what whoever of another organization comes into a channel
// has there: what was said before too, and whether they bring others.
func (asked *question) opensOutside(channel store.Channel, posts bool) {
	asked.on(meant.Text("#"+channel.Name, 81))
	if channel.Kind == "private" {
		asked.add("비공개 채널입니다.", "It is a private channel.")
	}
	asked.tell(meant.MessengerReadsEarlier,
		meant.Field(meant.CardMayDo, meant.Said(map[bool]meant.Line{true: meant.CardPostsOnly, false: meant.CardPostsAndInvites}[posts])))
}

// invitesOutsider is an invitation to a channel for one person of another
// organization, by their address or, met before, by name.
func (asked *question) invitesOutsider() error {
	channel, err := asked.web.conversation(asked.ctx, asked.me, asked.call)
	if err != nil {
		return err
	}
	if emails := listed(asked.call, "emails"); len(emails) > 0 {
		address, err := mail.ParseAddress(emails[0])
		if err != nil {
			return slackapi.Refuse("invalid_email")
		}
		asked.tell(meant.Field(meant.MessengerLabelInvited, meant.Whole(address.Address)))
	} else if ids := listed(asked.call, "user_ids"); len(ids) == 0 {
		return slackapi.Refuse("recipients_not_specified")
	} else if who, err := asked.people("user_ids"); err != nil {
		return err
	} else if team, err := outsideTeamName(asked.ctx, asked.me.data, ids[0]); err != nil {
		return err
	} else {
		asked.add("초대할 사람: %s", "Whom: %s", withOrganization(who, team))
	}
	asked.opensOutside(channel, postsOnly(asked.call))
	asked.note(arg(asked.call, "message"))
	first, err := asked.web.asksFirst(asked.ctx, asked.me, channel)
	if err != nil {
		return err
	}
	return asked.decided(channel, first != 0)
}

// decided says that administrators let whoever is invited in, where they look
// at an invitation before it is sent (first) or as it is taken.
func (asked *question) decided(channel store.Channel, first bool) error {
	set, err := sharingOf(asked.ctx, asked.me.data, channel)
	if err == nil && (first || set.ConnectApproval) {
		asked.tell(meant.MessengerAdministratorsDecide)
	}
	return err
}

// invitesByLink is a channel's link for other organizations, which lets in
// whoever has it.
func (asked *question) invitesByLink() error {
	channel, err := asked.web.conversation(asked.ctx, asked.me, asked.call)
	if err != nil {
		return err
	}
	days := int(shareLinkLife / (24 * time.Hour))
	asked.add("앞으로 %d일 동안, 이 링크를 가진 다른 조직의 사람은 누구나 이 채널에 들어올 수 있습니다.", "For %d days, anyone of another organization who has the link can come into the channel.", days)
	asked.opensOutside(channel, false)
	return asked.decided(channel, false)
}

func (asked *question) invitesToTalk() error {
	address, err := mail.ParseAddress(strings.TrimSpace(arg(asked.call, "email")))
	if err != nil {
		return slackapi.Refuse("invalid_email")
	}
	asked.on(meant.Whole(address.Address))
	asked.add("수락하면 회원님과의 다이렉트 메시지가 열리고, 그 사람이 거기에 쓰는 메시지를 읽습니다.", "Once they accept, direct messages with you open, and they read what is written there.")
	return nil
}

// takesInvite is an invitation of another organization's: one sent by name
// says of itself what it is to and by whom; a link only which server it is
// of, as that server isn't asked before the yes — it would be told who the
// agent's person is.
func (asked *question) takesInvite() error {
	if id := arg(asked.call, "invite_id"); id != "" && arg(asked.call, "link") == "" {
		invite, err := asked.me.data.IncomingInviteByID(asked.ctx, id)
		if err != nil {
			return found(err, "invite_not_found")
		}
		var told struct {
			Channel connectChannelWire `json:"channel"`
			Note    string             `json:"message"`
		}
		if err := json.Unmarshal([]byte(invite.About), &told); err != nil {
			return err
		}
		by := inviterOf(invite)
		asked.on(meant.Text("#"+told.Channel.Name, 81))
		asked.tell(meant.Field(meant.CardInvitedBy, meant.Text(withOrganization(short(by.Name, 80), by.Team), mostCalled)))
		asked.note(told.Note)
	} else {
		link, err := readInviteLink(arg(asked.call, "link"))
		if err != nil {
			return err
		}
		asked.on(meant.Whole(link.host))
		if known, err := asked.me.data.RemoteServerAt(asked.ctx, link.host); err == nil {
			teams, err := teamsOfServers(asked.ctx, asked.me.data)
			if err != nil {
				return err
			}
			if team := short(teams[known.ID].Name, 80); team != "" {
				asked.add("초대한 조직: %s", "The organization that invites: %s", team)
			}
		}
		if strings.HasPrefix(link.invite, dmInvitePrefix) {
			asked.add("다이렉트 메시지 초대입니다. 누가 보냈는지는 수락해야 알 수 있습니다.", "It is to direct messages. Whose it is isn’t known until it is accepted.")
		} else {
			asked.add("채널 초대입니다. 어느 채널인지는 수락해야 알 수 있습니다.", "It is to a channel. Which one isn’t known until it is accepted.")
		}
	}
	asked.add("그 조직은 회원님의 이름과 이메일 주소를 알게 되고, 거기에 쓰는 메시지를 읽습니다.", "That organization is told your name and email address, and reads what is written there.")
	return nil
}

// lettingInvite is letting the people of an organization a channel is shared
// with bring others into it; taking that back lets nobody in.
func (asked *question) lettingInvite() error {
	if arg(asked.call, "action") != "upgrade" {
		return errNothingToAsk
	}
	pk, err := asked.me.data.ConversationPK(asked.ctx, arg(asked.call, "channel"))
	if err != nil {
		return found(err, "channel_not_found")
	}
	channel, err := asked.me.data.ChannelByPK(asked.ctx, asked.me.user.PK, pk)
	if err != nil {
		return found(err, "channel_not_found")
	}
	team, err := asked.externalTeam()
	if err != nil {
		return err
	}
	shared, err := asked.me.data.SharedServers(asked.ctx, pk)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(shared, func(one store.RemoteServer) bool { return one.ID == team.Server }) {
		return slackapi.Refuse("invalid_target_team")
	}
	if limited, err := asked.me.data.Limited(asked.ctx, pk, team.Server); err != nil {
		return err
	} else if !limited {
		return errNothingToAsk
	}
	asked.add("조직: %s", "The organization: %s", short(team.Name, 80))
	asked.add("이 조직의 사람이 초대한 사람도 이 채널에 들어옵니다.", "Whom its people invite come into the channel too.")
	asked.opensOutside(channel, false)
	return nil
}

func (asked *question) partsWith() error {
	team, err := asked.externalTeam()
	if err != nil {
		return err
	}
	_, shared, err := asked.me.data.TeamChannels(asked.ctx, asked.me.workspace.Org, team.ID)
	if err != nil {
		return err
	}
	asked.to = quoted(team.Name)
	asked.add("함께 쓰던 대화: %d개", "Conversations shared with it: %d", len(shared))
	asked.add("모든 대화에서 서로 빠집니다. 다시 이으려면 새로 초대해야 합니다.", "Each side is out of all of them. Only a new invitation connects the two again.")
	return nil
}

// externalTeam is the organization a call names.
func (asked *question) externalTeam() (store.ExternalTeam, error) {
	teams, err := asked.me.data.ExternalTeams(asked.ctx)
	if err != nil {
		return store.ExternalTeam{}, err
	}
	at := slices.IndexFunc(teams, func(one store.ExternalTeam) bool { return one.ID == arg(asked.call, "target_team") })
	if at < 0 {
		return store.ExternalTeam{}, slackapi.Refuse("invalid_target_team")
	}
	return teams[at], nil
}

func withOrganization(name, team string) string {
	if team == "" {
		return name
	}
	return name + " (" + short(team, 80) + ")"
}

// note is what an invitation says to whom it is for.
func (asked *question) note(words string) {
	if words = strings.TrimSpace(words); words != "" {
		asked.tell(meant.Field(meant.PagesFieldInviteMessage, meant.Text(words, mostInviteNote)))
	}
}

// sharedInvite is what an agent asks before it approves an invitation to
// share a channel with another organization: whom it lets in, and where. One
// that waits no more is answered as the method answers it.
func (asked *question) sharedInvite() error {
	if _, err := asked.web.connectAdmin(asked.ctx, asked.call); err != nil {
		return err
	}
	invite, err := asked.me.data.ConnectInviteByID(asked.ctx, arg(asked.call, "invite_id"))
	if err != nil {
		return found(err, "invite_not_found")
	}
	channel, err := asked.me.data.ChannelByPK(asked.ctx, 0, invite.Conversation)
	if err != nil {
		return found(err, "invite_not_found")
	}
	if err := refuseDeciding(asked.ctx, asked.me, channel); err != nil {
		return err
	}
	if !invite.Waits() || (invite.Status == "accepted") != (asked.call.Method == conversationsApproveSharedInviteMethod) {
		return errNothingToAsk
	}
	people, err := asked.me.data.PeopleByPK(asked.ctx, asked.me.workspace, []int64{invite.InvitedBy})
	if err != nil {
		return err
	}
	by, err := asked.calledIn(people[invite.InvitedBy])
	if err != nil {
		return err
	}
	where := asked.web.channelSaid(asked.ctx, asked.me, invite, true)
	line, about := asked.web.shareSaid(asked.ctx, asked.me, invite, where, by[0])
	asked.on(where)
	asked.tell(line, about, meant.MessengerReadsEarlier)
	return asked.whither(invite)
}

// whither says where what an invitation opens goes, past the names whoever
// is there gives themselves: the address it was sent to, the organization of
// one met before, and the server of the one that took it.
func (asked *question) whither(invite store.ConnectInvite) error {
	if invite.Status == "accepted" {
		if invite.Email != "" {
			asked.tell(meant.Field(meant.MessengerLabelInvited, meant.Text(invite.Email, 320)))
		}
		server, err := asked.me.data.RemoteServerByID(asked.ctx, invite.Server)
		if err != nil {
			return found(err, "invite_not_found")
		}
		asked.add("그 조직의 서버: %s", "Their organization’s server: %s", server.Address)
		return nil
	}
	if invite.Invitee == 0 {
		return nil
	}
	people, err := asked.me.data.PeopleByPK(asked.ctx, asked.me.workspace, []int64{invite.Invitee})
	if err != nil {
		return err
	}
	who, err := asked.calledIn(people[invite.Invitee])
	if err != nil {
		return err
	}
	team, err := outsideTeamName(asked.ctx, asked.me.data, people[invite.Invitee].ID)
	if err == nil {
		asked.add("초대할 사람: %s", "Whom: %s", withOrganization(cmpOr(short(who[0].Name, 80), people[invite.Invitee].ID), team))
	}
	return err
}
