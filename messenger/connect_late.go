package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Direct messages, groups and invitations by name that are opened while the
// server that would introduce someone in them can't be reached
// (connect_homes.go) go to that server, as far as is known here the person's
// own: on again, it takes those of its own people and refuses the others'. One
// refused is not let go. It waits for that server to say where they are at home
// (store/introductions.go), however long, beside all else that goes there; then
// it goes to their own servers, which ask for what was said in it meanwhile. A
// server that says of what is said in one that it has no such conversation —
// its opening was let go once — has it told anew the same way.
//
// Nobody writes to no one for long: whoever opened it is told, in their own
// direct messages, whom it hasn't reached an hour later, and whom it won't reach
// at all, refused by their own server or by none introduced.

// tellsLate is after how long an opener is told whom it hasn't reached yet.
const tellsLate = time.Hour

// waitsToMeet is something opened here, a conversation or an invitation to a
// channel by name, that waits for people to be introduced.
type waitsToMeet struct {
	Channel string `json:"channel,omitempty"`
	Invite  string `json:"invite,omitempty"`
	// Was is the channel its people's group before was made (openRemoteGroup).
	Was   string `json:"was,omitempty"`
	Since int64  `json:"since"`
}

// refusedOpening goes on with an opening a server refused, or with what was said
// in a conversation it says it has none of: true where that waits now for the
// server to introduce who is in it, and nothing more of it goes there meanwhile.
func (w *web) refusedOpening(ctx context.Context, data *store.Store, server string, seq int64, op string, job map[string]any, code string) (bool, error) {
	if op == "invite.direct" {
		return w.refusedInvite(ctx, data, server, seq, job)
	}
	opening := op == "dm.open" || op == "group.open"
	if !opening && (op != "channel.event" || code != "channel_not_found") {
		return false, nil
	}
	channel, kept, err := w.openedHere(ctx, data, mcpArg(job, "channel"))
	if err != nil || !kept {
		return false, err
	}
	if opening {
		// Asked already, or all of them its own: the server's word is the last.
		unmet, err := w.unmetIn(ctx, data, channel.PK, server)
		if err != nil {
			return false, err
		}
		if job["asked"] == true || len(unmet) == 0 {
			return false, w.tellUnreached(ctx, data, channel, server, false)
		}
	} else if word := wordOf(channel.PK, 0, "missing", server); w.sentWords.was(word, w.now()) {
		return false, nil
	} else {
		w.sentWords.note(word, w.now())
	}
	raw, err := json.Marshal(waitsToMeet{Channel: channel.ID, Was: mcpArg(job, "was"), Since: w.now().Unix()})
	if err != nil {
		return false, err
	}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		return writer.WaitsToMeet(serverTarget+server, server, channel.ID, seq, string(raw), w.now())
	}); err != nil {
		return false, err
	}
	w.federation.forget()
	w.federation.meet(server)
	return true, nil
}

// refusedInvite is refusedOpening of an invitation by name.
func (w *web) refusedInvite(ctx context.Context, data *store.Store, server string, seq int64, job map[string]any) (bool, error) {
	invite, err := data.ConnectInviteByID(ctx, mcpArg(job, "invite_id"))
	if errors.Is(err, store.ErrNotFound) || err == nil && (invite.Status != "pending" || invite.Invitee == 0) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if _, unmet, err := data.Unmet(ctx, invite.Invitee, server); err != nil {
		return false, err
	} else if !unmet || job["asked"] == true {
		return false, w.tellUninvited(ctx, data, invite)
	}
	raw, err := json.Marshal(waitsToMeet{Invite: invite.ID, Since: w.now().Unix()})
	if err != nil {
		return false, err
	}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		return errors.Join(writer.SentOutgoing(seq), writer.AddOutgoing([]store.Outgoing{{Target: store.MeetTarget + server, Job: string(raw)}}, w.now()))
	}); err != nil {
		return false, err
	}
	w.federation.meet(server)
	return true, nil
}

// openedHere is a direct message or a group, still open, that this server keeps.
func (w *web) openedHere(ctx context.Context, data *store.Store, id string) (store.Channel, bool, error) {
	pk, err := data.ConversationPK(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return store.Channel{}, false, nil
	} else if err != nil {
		return store.Channel{}, false, err
	}
	channel, err := data.ChannelByPK(ctx, 0, pk)
	if err != nil {
		return channel, false, err
	}
	keeper, err := data.HostOf(ctx, pk)
	return channel, err == nil && keeper == "" && !channel.Archived && (channel.Kind == "im" || channel.Kind == "mpim"), err
}

// unmetIn are those a conversation was opened among whom a server is known to
// have, and didn't say of whether they are its own: by their IDs there.
func (w *web) unmetIn(ctx context.Context, data *store.Store, conversation int64, server string) ([]string, error) {
	members, _, err := data.OpenedAmong(ctx, conversation)
	if err != nil {
		return nil, err
	}
	unmet := []string{}
	for _, pk := range members {
		if id, there, err := data.Unmet(ctx, pk, server); err != nil {
			return nil, err
		} else if there {
			unmet = append(unmet, id)
		}
	}
	return unmet, nil
}

// meet has what waits for a server to introduce people go on, one asking for
// it, until none of it waits.
func (f *federation) meet(server string) {
	key := store.MeetTarget + server
	f.mu.Lock()
	running := f.senders[key]
	f.senders[key] = true
	f.mu.Unlock()
	if running {
		wake(f.wakesOf(key).there)
		return
	}
	f.web.loops.run("people introduced late", func() {
		for rest := (resting{next: leastRest}); f.web.unheld(); {
			data := f.web.service.Data()
			if data != nil {
				guard.Failed("people introduced by "+server, f.web.meetWaiting(f.web.loops.ctx(), data, server))
				if f.done(f.web.loops.ctx(), data, key, key) {
					return
				}
			}
			if !f.restsAfter(&rest, key) {
				return
			}
		}
	})
}

// errMeetLater is a server that can't introduce someone now: it, or theirs, can't
// be reached.
var errMeetLater = errors.New("messenger: people can't be introduced now")

// meetWaiting asks a server for those that what waits for it takes, each by
// itself: one of a server that can't be reached now holds up no other.
func (w *web) meetWaiting(ctx context.Context, data *store.Store, server string) error {
	kept, err := data.OutgoingTo(ctx, store.MeetTarget+server, 200)
	if err != nil {
		return err
	}
	via, err := data.RemoteServerByID(ctx, server)
	if err != nil {
		return err
	}
	failed := []error{}
	for _, one := range kept {
		waits := waitsToMeet{}
		if err := json.Unmarshal([]byte(one.Job), &waits); err != nil {
			failed = append(failed, err)
		}
		var err error
		if waits.Invite != "" {
			err = w.meetInvited(ctx, data, via, one.Seq, waits)
		} else {
			err = w.meetOpened(ctx, data, via, one.Seq, waits)
		}
		if !errors.Is(err, errMeetLater) {
			failed = append(failed, err)
			continue
		}
		if waits.Channel != "" && one.LastError != store.OpeningLate && w.now().Sub(time.Unix(waits.Since, 0)) >= tellsLate {
			failed = append(failed, w.tellLate(ctx, data, server, store.LateOpening{Seq: one.Seq, Channel: waits.Channel}))
		}
	}
	return errors.Join(failed...)
}

// meetOpened has a conversation go to the own servers of those in it, as via says
// who they are at home; its opener is told where it doesn't.
func (w *web) meetOpened(ctx context.Context, data *store.Store, via store.RemoteServer, seq int64, waits waitsToMeet) error {
	letGo := func() error {
		err := data.Write(ctx, func(writer *store.Writer) error { return writer.SentOutgoing(seq) })
		w.federation.forget()
		return err
	}
	channel, kept, err := w.openedHere(ctx, data, waits.Channel)
	if err != nil {
		return err
	} else if !kept {
		return letGo()
	}
	members, by, err := data.OpenedAmong(ctx, channel.PK)
	if err != nil {
		return err
	}
	from, workspace, _, err := w.openerNow(ctx, data, channel, members, by)
	if err != nil {
		return err
	} else if from.ID == "" {
		return letGo()
	}
	unmet, err := w.unmetIn(ctx, data, channel.PK, via.ID)
	if err != nil {
		return err
	}
	opener := caller{data: data, itself: true, user: store.User{PK: from.PK, ID: from.ID}, workspace: workspace}
	if err := w.introducedBy(ctx, opener, via, unmet); isRefusal(err) {
		return errors.Join(w.tellUnreached(ctx, data, channel, via.ID, false), letGo())
	} else if err != nil {
		return err
	}
	servers, _, err := w.homesIn(ctx, data, channel.PK)
	if err != nil {
		return err
	}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		for server := range servers {
			if err := writer.SharesAlso(store.ConnectInvite{ID: newSecret("I", 8), Conversation: channel.PK, Server: server, InvitedBy: from.PK, Status: "approved",
				CreatedAt: w.now().Unix(), Direction: "outgoing"}); err != nil {
				return err
			}
		}
		if servers[via.ID] == nil {
			// It only introduces them, and carries nothing of theirs.
			if err := writer.Unshare(channel.PK, via.ID, w.now()); err != nil {
				return err
			}
		}
		return writer.SentOutgoing(seq)
	}); err != nil {
		return err
	}
	w.federation.forget()
	more := map[string]any{"asked": true, "since": waits.Since}
	if waits.Was != "" {
		more["was"] = waits.Was
	}
	return w.tellOpening(ctx, data, channel.PK, "", more)
}

// meetInvited has an invitation by name go to the own server of whom it is for,
// as via says who they are at home; its inviter is told where it doesn't.
func (w *web) meetInvited(ctx context.Context, data *store.Store, via store.RemoteServer, seq int64, waits waitsToMeet) error {
	letGo := func() error {
		return data.Write(ctx, func(writer *store.Writer) error { return writer.SentOutgoing(seq) })
	}
	invite, err := data.ConnectInviteByID(ctx, waits.Invite)
	if errors.Is(err, store.ErrNotFound) || err == nil && invite.Status != "pending" {
		return letGo()
	} else if err != nil {
		return err
	}
	// One whose inviter is here no more lets nobody in (readyToSend).
	by, err := w.callerOfConversation(ctx, data, invite)
	if isRefusal(err) {
		return letGo()
	} else if err != nil {
		return err
	}
	if id, unmet, err := data.Unmet(ctx, invite.Invitee, via.ID); err != nil {
		return err
	} else if unmet {
		if err := w.introducedBy(ctx, by, via, []string{id}); isRefusal(err) {
			return errors.Join(w.tellUninvited(ctx, data, invite), letGo())
		} else if err != nil {
			return err
		}
	}
	home, theirs, err := data.HomeOf(ctx, invite.Invitee)
	if err != nil {
		return err
	}
	// One of its own it refused already.
	if home == via.ID {
		return errors.Join(w.tellUninvited(ctx, data, invite), letGo())
	}
	channel, err := data.ChannelByPK(ctx, 0, invite.Conversation)
	if err != nil {
		return err
	}
	job, err := w.directJob(ctx, by, channel, invite, theirs)
	if err != nil {
		return err
	}
	job["asked"] = true
	if err := data.Write(ctx, func(writer *store.Writer) error {
		return errors.Join(writer.InvitesAt(invite.ID, home), writer.SentOutgoing(seq))
	}); errors.Is(err, store.ErrMoved) {
		return letGo()
	} else if err != nil {
		return err
	}
	w.sendDirect(data, home, job)
	return nil
}

// introducedBy has a server say who some people met through it are at home:
// errMeetLater while it can't, a refusal where it doesn't.
func (w *web) introducedBy(ctx context.Context, me caller, via store.RemoteServer, people []string) error {
	if len(people) == 0 {
		return nil
	}
	if !via.Connected() {
		return slackapi.Refuse("not_connected")
	}
	own, err := w.meetThrough(ctx, me, via, people, "")
	refusal := (*slackapi.Error)(nil)
	switch {
	case err == nil:
	case asRefusal(err, &refusal) && !anotherTime[refusal.Code] && refusal.Code != "remote_unreachable" && refusal.Code != "internal_error":
		return refusal
	default:
		return errMeetLater
	}
	for _, id := range own {
		if user, err := me.data.RemoteRowOf(ctx, via.ID, id); err == nil {
			w.sentWords.note(wordOf(user.PK, 0, "own"), w.now())
		}
	}
	return nil
}

// openingsLate tells the openers of what was to go to a server long ago, and
// didn't yet, whom it hasn't reached.
func (w *web) openingsLate(ctx context.Context, data *store.Store, server string) error {
	late, err := data.LateOpenings(ctx, serverTarget+server, w.now().Add(-tellsLate))
	if err != nil {
		return err
	}
	failed := []error{}
	for _, one := range late {
		failed = append(failed, w.tellLate(ctx, data, server, one))
	}
	return errors.Join(failed...)
}

// tellLate tells the opener of one of them, once.
func (w *web) tellLate(ctx context.Context, data *store.Store, server string, one store.LateOpening) error {
	if channel, kept, err := w.openedHere(ctx, data, one.Channel); err != nil {
		return err
	} else if kept {
		if err := w.tellUnreached(ctx, data, channel, server, true); err != nil {
			return err
		}
	}
	return data.Write(ctx, func(writer *store.Writer) error { return writer.SaidLate(one.Seq) })
}

// unreachedWords are said to someone, in their language, of what they opened
// and whom it didn't reach: the people's names, and an invitation's channel's.
var unreachedWords = map[string]map[string]string{
	delivery.Korean: {
		"late":   "%[1]s님에게 아직 대화가 전해지지 않았습니다. 상대 조직의 서버와 연결되면 그동안 쓴 메시지까지 모두 전해집니다.",
		"never":  "%[1]s님에게 대화가 전해지지 않았습니다. 상대 조직에서 받지 않아, 그 대화에 쓴 메시지를 %[1]s님은 볼 수 없습니다.",
		"invite": "%[1]s님에게 %[2]s 채널 초대가 전해지지 않았습니다. 상대 조직에서 받지 않았습니다.",
		"open":   "대화 열기", "channel": "채널 열기", "between": "님, "},
	delivery.English: {
		"late":   "A conversation you opened hasn’t reached %[1]s yet. It will, with everything written meanwhile, once their organization’s server can be reached.",
		"never":  "A conversation you opened didn’t reach %[1]s. Their organization didn’t take it, so they can’t see what you write there.",
		"invite": "The invitation to %[2]s didn’t reach %[1]s. Their organization didn’t take it.",
		"open":   "Open conversation", "channel": "Open channel", "between": ", "},
}

// tellUnreached tells whoever opened a conversation whom of a server it hasn't
// reached, yet (late) or at all, unless a line of that waits to be read.
func (w *web) tellUnreached(ctx context.Context, data *store.Store, channel store.Channel, server string, late bool) error {
	members, by, err := data.OpenedAmong(ctx, channel.PK)
	if err != nil {
		return err
	}
	from, workspace, people, err := w.openerNow(ctx, data, channel, members, by)
	if err != nil || from.ID == "" {
		return err
	}
	names := []string{}
	for _, pk := range members {
		if home, _, err := data.HomeOf(ctx, pk); err == nil && home == server {
			names = append(names, people[pk].Name())
		}
	}
	kind := map[bool]string{true: "late", false: "never"}[late]
	words := unreachedWords[w.writtenFor(ctx, from.AccountID)]
	return w.tellOnce(ctx, caller{data: data, user: store.User{PK: from.PK, ID: from.ID}, workspace: workspace}, kind+" "+server+" "+channel.ID,
		fmt.Sprintf(words[kind], strings.Join(slices.Compact(names), words["between"])), channel.ID, words["open"])
}

// tellUninvited tells whoever invited someone by name that it didn't reach them.
func (w *web) tellUninvited(ctx context.Context, data *store.Store, invite store.ConnectInvite) error {
	by, err := w.callerOfConversation(ctx, data, invite)
	if isRefusal(err) {
		return nil
	} else if err != nil {
		return err
	}
	channel, err := data.ChannelByPK(ctx, by.user.PK, invite.Conversation)
	if err != nil {
		return err
	}
	people, err := data.PeopleByPK(ctx, by.workspace, []int64{invite.Invitee})
	if err != nil {
		return err
	}
	words := unreachedWords[w.writtenFor(ctx, by.account.UserID)]
	return w.tellOnce(ctx, by, "uninvited "+invite.ID, fmt.Sprintf(words["invite"], people[invite.Invitee].Name(), "#"+channel.Name), channel.ID, words["channel"])
}

// tellOnce says a line in someone's own direct messages with a link to a
// conversation, unless the same one waits there unread.
func (w *web) tellOnce(ctx context.Context, me caller, told, line, channel, label string) error {
	own, err := w.directBetween(ctx, me, me.user.PK)
	if err != nil {
		return err
	}
	if waits, err := me.data.ToldUnread(ctx, own.PK, me.user.PK, told); err != nil || waits {
		return err
	}
	w.tellOwnAs(ctx, me, told, line, w.origin()+"/messenger/client/"+url.PathEscape(me.workspace.ID)+"/"+url.PathEscape(channel), label)
	return nil
}
