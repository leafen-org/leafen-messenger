package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What another organization sees of someone here (관리 › 설정, members'
// profiles): their name and photo by default, or the standard work details too
// — title, status, local time, pronouns, the name's pronunciation and their Do
// Not Disturb —, and whether its people may share their contact. A server
// opening the profile of someone of another kept here asks their own server
// (people.profile), which answers only for those in a conversation shared with
// it or with its people, as far as their workspace lets; and it is told as
// they change (connect_profiles_told.go). What isn't let out isn't known here,
// and is never made up: no local time (user_object.go), no Do Not Disturb
// (dndShown), and whether they are active no server says at all.

// profileFresh is how long a profile asked of another server is taken as
// it is.
const profileFresh = 10 * time.Minute

type profilesAsked struct {
	mu   sync.Mutex
	when map[int64]time.Time
}

// due says whether someone's profile wasn't asked a while, and counts it
// asked now.
func (asked *profilesAsked) due(person int64) bool {
	asked.mu.Lock()
	defer asked.mu.Unlock()
	if asked.when == nil {
		asked.when = map[int64]time.Time{}
	}
	if at, ok := asked.when[person]; ok && time.Since(at) < profileFresh {
		return false
	}
	asked.when[person] = time.Now()
	return true
}

// again has someone asked about at the next need, asked lately or not.
func (asked *profilesAsked) again(person int64) bool {
	asked.mu.Lock()
	defer asked.mu.Unlock()
	delete(asked.when, person)
	return true
}

// refreshRemoteProfile asks a person's own server for their profile, when
// it wasn't asked a while.
func (w *web) refreshRemoteProfile(ctx context.Context, me caller, person store.Person) {
	if person.Kind != "remote" || w.outsideRefused() != nil {
		return
	}
	server, theirs, err := me.data.HomeOf(ctx, person.PK)
	if err != nil {
		return
	}
	known, err := me.data.RemoteServerByID(ctx, server)
	if err != nil || !known.Connected() || !w.profiles.due(person.PK) {
		return
	}
	asking, cancel := context.WithTimeout(ctx, lookupWait)
	defer cancel()
	_, _ = w.askProfile(asking, me, person, known, theirs)
}

// contactSharingNow is who may share the contact of someone of another
// server, as their own server says when they are shared: a preference
// changed there stops it at once, and one whose server can't be asked is
// shared by no one until it can.
func (w *web) contactSharingNow(ctx context.Context, me caller, person store.Person) (string, error) {
	known, theirs, err := w.reachHome(ctx, me, person.PK)
	if err != nil {
		return "", err
	}
	_ = w.profiles.due(person.PK)
	told, err := w.askProfile(ctx, me, person, known, theirs)
	var refusal *slackapi.Error
	switch {
	case asRefusal(err, &refusal):
		return "", refusal
	case err != nil:
		return "", slackapi.Refuse("user_server_unreachable")
	case !told:
		return "", slackapi.Refuse("user_not_found")
	}
	prefs, err := me.data.Prefs(ctx, person.PK)
	if err != nil {
		return "", err
	}
	return prefs[contactPref], nil
}

// askProfile asks a person's server for their profile and keeps what it
// tells: false when it tells nothing of them, someone none of this server's
// people are in a conversation with.
func (w *web) askProfile(ctx context.Context, me caller, person store.Person, known store.RemoteServer, theirs string) (bool, error) {
	answer, err := w.federate(ctx, me.data, known.Address, "people.profile", map[string]any{"user": theirs})
	if err != nil {
		return false, err
	}
	profile, _ := answer["profile"].(map[string]any)
	if profile == nil {
		return false, nil
	}
	return true, w.keepProfile(ctx, me, person, known.Address, profile)
}

// takeProfile answers a connected server's asking for the profile of
// someone here it shares a conversation with.
func (w *web) takeProfile(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		User string `json:"user"`
	}
	if err := json.Unmarshal(body, &asked); err != nil || asked.User == "" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	server := "S" + strings.ToUpper(fingerprint(key))
	if known, err := data.RemoteServerByID(ctx, server); err != nil || !known.Connected() {
		return nil, slackapi.Refuse("not_connected")
	}
	workspace, ok := w.personWorkspace(ctx, data, asked.User)
	if !ok {
		return map[string]any{}, nil
	}
	person, err := data.PersonByID(ctx, workspace, asked.User)
	if err != nil {
		return map[string]any{}, nil
	}
	// One in a conversation shared with that server, or with its people met
	// in a channel a third keeps.
	shares, err := data.SharesWith(ctx, server, person.PK)
	if err == nil && !shares {
		shares, err = data.MeetsPeopleOf(ctx, server, person.PK)
	}
	if err != nil || !shares {
		return map[string]any{}, nil
	}
	shown, err := outsideShown(ctx, data)
	if err != nil {
		return nil, err
	}
	return map[string]any{"profile": w.profileOutside(ctx, data, shown, person)}, nil
}
