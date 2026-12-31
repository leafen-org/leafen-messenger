package messenger

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Each server has one sender, which sends it what waits for it in order. A
// server that can't be reached, or says it can't take anything now, is
// tried again for as long as it takes; one that refuses something for what
// it is refuses it every time, so that alone is let go — and said in the
// server's log — and the rest goes on.

// anotherTime are the answers of a server that could take the same thing another
// time, whatever it is.
var anotherTime = map[string]bool{"invalid_signature": true, "ratelimited": true, "service_unavailable": true, "": true,
	// Either server's address read on the way, until it is an https one.
	plainHere: true, plainThere: true}

// mostTries is how often a server may fail inside itself over one thing
// (internal_error) before it is let go: a disk full for a while passes.
const mostTries = 20

// run starts the senders of what was waiting as the server started, and the
// copies whose history was still coming.
func (f *federation) run() {
	for f.web.unheld() {
		if data := f.web.service.Data(); data != nil {
			ctx := f.web.loops.ctx()
			targets, err := data.OutgoingTargets(ctx, serverTarget)
			filling, also := data.Filling(ctx)
			gave, too := data.AllComing(ctx)
			meets, still := data.OutgoingTargets(ctx, store.MeetTarget)
			if err == nil && also == nil && too == nil && still == nil {
				for _, target := range targets {
					f.send(strings.TrimPrefix(target, serverTarget))
				}
				for _, conversation := range filling {
					f.fill(conversation)
				}
				for _, one := range gave {
					f.comes(coming{one.Conversation, one.Server})
				}
				for _, target := range meets {
					f.meet(strings.TrimPrefix(target, store.MeetTarget))
				}
				f.web.loops.run("conversations no server keeps", f.mendAll)
				f.membersAsk(ctx, data)
				return
			}
		}
		if !f.rests(time.Second) {
			return
		}
	}
}

// rests waits before another try; false once there is to be none, as the
// messenger's file closes.
func (f *federation) rests(wait time.Duration) bool {
	select {
	case <-f.web.loops.over():
		return false
	case <-time.After(wait):
		return true
	}
}

// wakes are what cut short the rest of a sender whose server couldn't be sent to.
type wakes struct {
	// hurried says someone waits for what that server is to hear, and there that
	// it has just said it is on.
	hurried, there chan struct{}
}

// leastRest is how long a server that couldn't be sent to is let be, whoever waits
// for it: one that is off isn't knocked at over and over.
const leastRest = time.Second

// mostRest is the longest it is let be.
const mostRest = 5 * time.Minute

// resting is how a sender rests while its server can't be sent to: each rest is twice
// the one before it, until the server's turn comes. A try made before its turn, for
// someone who waits, moves no turn: it says nothing of how long the server is off.
type resting struct {
	next    time.Duration
	turn    time.Time
	hurried bool
}

// restsAfter rests once a server couldn't be sent to, until its turn or until
// something cuts the rest short; false once there is to be no other try.
func (f *federation) restsAfter(rest *resting, server string) bool {
	if !rest.hurried {
		rest.turn, rest.next = time.Now().Add(rest.next), min(2*rest.next, mostRest)
	}
	rest.hurried = false
	if !f.rests(leastRest) {
		return false
	}
	left := time.Until(rest.turn)
	if left <= 0 {
		return true
	}
	cut := f.wakesOf(server)
	select {
	case <-f.web.loops.over():
		return false
	case <-cut.there:
		// It is tried as one that went off just now is.
		rest.next = leastRest
	case <-cut.hurried:
		rest.hurried = true
	case <-time.After(left):
	}
	return true
}

// wakesOf are what cuts short the rest of a server's sender.
func (f *federation) wakesOf(server string) wakes {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, made := f.woken[server]; !made {
		f.woken[server] = wakes{hurried: make(chan struct{}, 1), there: make(chan struct{}, 1)}
	}
	return f.woken[server]
}

// wake gives a signal, which waits for whoever takes it next.
func wake(signal chan struct{}) {
	select {
	case signal <- struct{}{}:
	default:
	}
}

// isThere has what waits for a server go at once as it says it is on, or where it
// is now, however long it was off.
func (f *federation) isThere(server string) {
	if f != nil {
		wake(f.wakesOf(server).there)
		wake(f.wakesOf(store.MeetTarget + server).there)
	}
}

// leavesWait is how long someone waits, asking a server something, for it to hear
// that they went out of a channel it keeps.
const leavesWait = 5 * time.Second

// leavesFirst waits until the server at an address has heard of every channel it
// keeps that someone here went out of, before anything more is asked of it for
// them (job's user): it answers by who is in a channel there, and would open to them
// what they left, or, back in it, take them out again. One that can't be told can't
// be asked either.
func (f *federation) leavesFirst(ctx context.Context, data *store.Store, to string, job any) error {
	asked, _ := job.(map[string]any)
	who, _ := asked["user"].(map[string]any)
	user := cmpOr(mcpArg(who, "id"), mcpArg(asked, "for"))
	if user == "" {
		return nil
	}
	for until, pause := time.Now().Add(leavesWait), 2*time.Millisecond; ; pause = min(2*pause, 100*time.Millisecond) {
		waits, err := data.LeavesUntold(ctx, to, user)
		if err != nil || !waits {
			return err
		}
		if time.Now().After(until) {
			return slackapi.Refuse("remote_unreachable")
		}
		if known, err := data.RemoteServerAt(ctx, to); err == nil {
			f.send(known.ID)
			wake(f.wakesOf(known.ID).hurried)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pause):
		}
	}
}

// cutsFirst waits until a server has heard that an administrator here cut it off,
// before the two are connected again: told after it, that word would cut off the new
// connection there and leave this side of it open, everything said here refused there
// from then on. One that can't be told isn't connected again yet.
func (f *federation) cutsFirst(ctx context.Context, data *store.Store, server string) error {
	for until, pause := time.Now().Add(leavesWait), 2*time.Millisecond; ; pause = min(2*pause, 100*time.Millisecond) {
		waits, err := data.CutUntold(ctx, server)
		if err != nil || !waits {
			return err
		}
		if time.Now().After(until) {
			return slackapi.Refuse("remote_unreachable")
		}
		f.send(server)
		wake(f.wakesOf(server).hurried)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pause):
		}
	}
}

// serversWait says that a kept write left something to tell another server
// (store/leaves_told.go).
func (service *Service) serversWait() {
	service.mu.RLock()
	data, w := service.data, service.web
	service.mu.RUnlock()
	if data == nil || w == nil || w.federation == nil {
		return
	}
	guard.Go("servers told", func() {
		targets, err := data.OutgoingTargets(context.Background(), serverTarget)
		if err != nil {
			return
		}
		for _, target := range targets {
			w.federation.send(strings.TrimPrefix(target, serverTarget))
			wake(w.outbox.heard(target))
		}
	})
}

// send has a server's sender run, one a server.
func (f *federation) send(server string) {
	f.mu.Lock()
	running := f.senders[server]
	f.senders[server] = true
	f.mu.Unlock()
	if !running {
		f.web.loops.run("shared channel sender", func() { f.sender(server) })
	}
}

// done says a server's sender ends, unless something came for its target since:
// it is true when it may.
func (f *federation) done(ctx context.Context, data *store.Store, sender, target string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if waits, err := data.OutgoingTo(ctx, target, 1); err != nil || len(waits) > 0 {
		return false
	}
	delete(f.senders, sender)
	return true
}

// idleFor is how long a sender waits for more before it ends.
const idleFor = 10 * time.Minute

// sender sends a server what waits for it, in order, until nothing has for
// a while.
func (f *federation) sender(server string) {
	heard := f.web.outbox.heard(serverTarget + server)
	rest, idle := resting{next: leastRest}, f.web.now()
	for f.web.unheld() {
		data := f.web.service.Data()
		sent, err := 0, errNotOpen
		if data != nil {
			sent, err = f.sendWaiting(f.web.loops.ctx(), data, server, rest.hurried)
		}
		if err != nil {
			if refusal := (*slackapi.Error)(nil); asRefusal(err, &refusal) && (refusal.Code == plainHere || refusal.Code == plainThere) {
				rest.next = min(rest.next, plainRetry)
			}
			if data != nil && !rest.hurried {
				guard.Failed("conversations not told of yet", f.web.openingsLate(f.web.loops.ctx(), data, server))
			}
			if !f.restsAfter(&rest, server) {
				return
			}
			continue
		}
		rest = resting{next: leastRest}
		if sent > 0 {
			idle = f.web.now()
			continue
		}
		select {
		case <-f.web.loops.over():
			return
		case <-heard:
		case <-time.After(10 * time.Second):
			if f.web.now().Sub(idle) > idleFor && f.done(context.Background(), data, server, serverTarget+server) {
				return
			}
		}
	}
}

// sendWaiting sends a server the first of what waits for it, and says how
// much it is through with; an error is for trying again. Hurried, a server's
// failing isn't counted: nothing is let go sooner for someone waiting for it.
func (f *federation) sendWaiting(ctx context.Context, data *store.Store, server string, hurried bool) (int, error) {
	kept, err := data.OutgoingTo(ctx, serverTarget+server, 50)
	if err != nil || len(kept) == 0 {
		return 0, err
	}
	known, err := data.RemoteServerByID(ctx, server)
	if err != nil {
		return 0, err
	}
	// A server an administrator blocked is sent nothing, now or later.
	if known.Trust == "blocked" {
		return len(kept), data.Write(ctx, func(writer *store.Writer) error {
			return writer.SentOutgoingUpTo(serverTarget+server, kept[len(kept)-1].Seq)
		})
	}
	theirs, err := data.TheirIDs(ctx, server)
	if err != nil {
		return 0, err
	}
	own, err := data.OwnIDs(ctx, server)
	if err != nil {
		return 0, err
	}
	for at, one := range kept {
		op, job := asTheirs(one.Job, theirs, own)
		var err error
		if one.Unread != nil {
			// An invitation the server's key no longer opens holds back
			// nothing that comes after it: it waits here still, to be sent
			// by its link.
			guard.Failed("shared channel invitation", one.Unread)
			err = slackapi.Refuse(unreadable)
		} else {
			answer := map[string]any{}
			err = f.web.sendInto(ctx, data, known.Address, op, job, &answer)
			switch {
			case err != nil:
			case op == membersMissed:
				err = f.web.missedOut(ctx, data, server, mcpArg(job, "channel"), answer["out"])
			case job["again"] == true && answer["settles"] != true:
				err = f.web.wentOver(ctx, data, server, job)
			}
		}
		refusal := (*slackapi.Error)(nil)
		switch {
		case err == nil:
		case !asRefusal(err, &refusal) || anotherTime[refusal.Code]:
			return at, err
		case refusal.Code == "internal_error" && hurried:
			return at, err
		case refusal.Code == "internal_error" && one.Tries+1 < mostTries:
			_ = data.Write(ctx, func(writer *store.Writer) error { return writer.FailedOutgoing(one.Seq, refusal.Code) })
			return at, err
		case op == store.MemberJoined && job["asks"] == true && refusal.Code == "restricted_action":
			who, _ := job["user"].(map[string]any)
			if err := f.web.notLetIn(ctx, data, server, mcpArg(job, "channel"), mcpArg(who, "id")); err != nil {
				return at, err
			}
		default:
			waits, failed := f.web.refusedOpening(ctx, data, server, one.Seq, op, job, refusal.Code)
			if failed != nil {
				return at, failed
			}
			if waits {
				return at + 1, nil
			}
			guard.Failed("shared channel "+op+" refused by "+server, err)
		}
		if err := data.Write(ctx, func(writer *store.Writer) error { return writer.SentOutgoing(one.Seq) }); err != nil {
			return at, err
		}
	}
	return len(kept), nil
}

// asTheirs is something that waits for a server as it is sent: that
// server's people go by the IDs they have there, as do those of others it
// gave IDs to, and which are its own is told (hostSays.yours).
func asTheirs(kept string, theirs, own map[string]string) (string, map[string]any) {
	job := map[string]any{}
	_ = json.Unmarshal([]byte(kept), &job)
	if job["event"] != nil {
		job["yours"] = renamed(job["event"], own)
		job["event"] = theirIDs(job["event"], theirs)
	}
	if names, ok := job["names"].(map[string]any); ok {
		moved := map[string]any{}
		for id, name := range names {
			moved[cmpOr(theirs[id], id)] = name
		}
		job["names"] = moved
	}
	op, _ := job["op"].(string)
	delete(job, "op")
	return cmpOr(op, "channel.event"), job
}
