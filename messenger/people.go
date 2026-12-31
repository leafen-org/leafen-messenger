package messenger

import (
	"cmp"
	"context"
	"errors"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// caller is who a Web API call is made as, in the messenger's terms: their
// user in its file and the workspace they are in — the first of those they
// are in (workspaces), where what a call doesn't place elsewhere goes; an
// app's token is of the one it is installed in.
type caller struct {
	data       *store.Store
	account    account.Identity
	user       store.User
	workspace  store.Workspace
	workspaces []store.Workspace
	// named is true where the call says which of their workspaces it is about.
	named bool
	// paused is true while the person's access to the organization is paused.
	paused bool
	// itself is true for a call the messenger makes, not its caller's screen or
	// app: nothing starts of it, and nothing says its caller was there.
	itself bool
	// step is, of a call made for a workflow's step, the workflow's bot: the
	// messenger makes it, and it does no more than whoever it is made as may do
	// by hand (unjudged). None for any other call.
	step store.User
	// remote is the server whose person this is, for a call a shared
	// channel's copy asks of its host (federation_canvases.go).
	remote string
	// within are, of a remote's call, the workspaces of the channel it is
	// about: what all of them let cross holds (connectLets).
	within []string
	// told is the server that told of what is done here, in a channel this one
	// keeps (connect_openings.go): it isn't told it back (toldByKey).
	told string
	// app, installation and bot are those of an app's token the call came
	// with: bot (B…) when it is its bot that calls.
	app, bot     string
	installation store.Installation
	// reached are the workspaces an app's token for a person reaches, of an app
	// installed over their whole organization (reachesFor); none otherwise.
	reached []store.Workspace
	// acting is the app a call of the person's is made by, one the organization's
	// primary owner lets administer it (app_admin_grants.go): theirs in all else,
	// as from the screens.
	acting string
	// function is the one step of a workflow the app's token is for.
	function string
	// behind is the agent a message goes for that was scheduled by it, as its
	// call was asked about (scheduled_by.go); nil for any other call.
	behind *agentBehind
	// outside is a person in none of the workspaces yet, who may only look
	// for one to join (workspaces.go); workspace is the first, for its
	// organization.
	outside bool
	// orgLogin is true for a Slack CLI logged in to the whole organization
	// (hosted_org.go).
	orgLogin bool
}

// unjudged says whether a call is the messenger's own doing, which nobody's
// rights hold back. A workflow's step isn't: whoever published it — an app's
// bot, for an app's — is judged for it as for their own call.
func (me caller) unjudged() bool { return me.itself && me.step.PK == 0 }

// people knows the callers it has met, so a call doesn't write to ask who
// its caller is; it forgets them when the server opens the file again.
type people struct {
	service *Service
	live    *realtime.Hub
	mu      sync.Mutex
	known   map[string]knownCaller
	now     func() time.Time
	// names are the people of a workspace as a search read them last, for
	// the letters typed right after it.
	names map[string]namesRead
	// joined hears of each channel a newcomer came into.
	joined func(ctx context.Context, me caller, channel store.Channel)
	// arrived hears of each newcomer to a workspace.
	arrived func(ctx context.Context, data *store.Store, workspace store.Workspace, user store.User)
	// arrives has someone whose account the server turned on again in all they
	// had here (accounts_off.go).
	arrives func(ctx context.Context, data *store.Store, accountID string, user store.User) error
	// secondFactor is the server's word on a person's second factor, nil
	// where it gives none; factored are those it said yes of lately.
	secondFactor func(ctx context.Context, userID string) (bool, error)
	factored     map[string]time.Time
	// joinsByItself says whether someone of the server comes into its first
	// workspace by themselves: its administrators; nil for nobody.
	joinsByItself func(ctx context.Context, userID string) (bool, error)
}

type namesRead struct {
	data *store.Store
	at   time.Time
	// members is the count of who came and went as they were read
	// (MembersVersion).
	members string
	people  []store.Person
	// called are they and the workspace's bots with what each is called, nil
	// until a search names someone (people_called.go).
	called []calledPerson
}

// namesKept is how long a search goes by the people read for the one before,
// where nobody came or went, or was renamed (renamed), meanwhile.
const namesKept = 10 * time.Second

// named are the people of the workspaces a caller meets people in whom they
// see, to look one up by name: each once, as one they are in still has them.
func (p *people) named(ctx context.Context, me caller) ([]store.Person, error) {
	everyone := []store.Person{}
	for _, place := range me.metFirst() {
		there := me.metIn(place)
		read, err := p.namesOf(ctx, there)
		if err != nil {
			return nil, err
		}
		seen, err := keptFor(ctx, there, read.people)
		if err != nil {
			return nil, err
		}
		everyone = append(everyone, seen...)
	}
	return onceEach(everyone), nil
}

// namesOf are the people of a caller's workspace, whoever of them they see.
func (p *people) namesOf(ctx context.Context, me caller) (namesRead, error) {
	p.mu.Lock()
	read := p.names[me.workspace.ID]
	p.mu.Unlock()
	members, err := me.data.MembersVersion(ctx)
	if err != nil {
		return namesRead{}, err
	}
	if read.data == me.data && read.members == members && p.now().Sub(read.at) < namesKept {
		return read, nil
	}
	people, err := me.data.People(ctx, me.workspace)
	if err != nil {
		return namesRead{}, err
	}
	read = namesRead{data: me.data, at: p.now(), members: members, people: people}
	p.mu.Lock()
	p.names[me.workspace.ID] = read
	p.mu.Unlock()
	return read, nil
}

type knownCaller struct {
	data        *store.Store
	name, email string
	user        store.User
	workspace   store.Workspace
	workspaces  []store.Workspace
	paused      bool
}

func newPeople(service *Service, live *realtime.Hub) *people {
	return &people{service: service, live: live, known: map[string]knownCaller{}, names: map[string]namesRead{}, factored: map[string]time.Time{}, now: time.Now}
}

var errNoWorkspace = errors.New("messenger: no workspace")

// caller is a call's caller. The first time a person of the server comes,
// they get a user in the messenger's file. One in no workspace is in none
// (errOutside) — an account alone puts nobody in a workspace: an invitation
// does, or a workspace their address or its openness lets them join —, but for
// the server's administrators, who join its first as a member, with its general
// channels. Their account's name is kept as their profile's real name each time
// it changes.
func (p *people) caller(ctx context.Context, call *slackapi.Call) (caller, error) {
	data := p.service.Data()
	if data == nil {
		return caller{}, slackapi.Refuse("service_unavailable")
	}
	person := call.Person
	p.mu.Lock()
	known, ok := p.known[person.UserID]
	p.mu.Unlock()
	if ok && known.data == data && known.name == person.Name && known.email == person.Email && known.workspace.ID != "" {
		return caller{data: data, account: person, user: known.user, workspace: known.workspace, workspaces: known.workspaces, paused: known.paused}, nil
	}
	now := p.now()
	found := caller{data: data, account: person}
	err := data.Write(ctx, func(w *store.Writer) error {
		user, err := w.Person(person.UserID, now)
		if err != nil {
			return err
		}
		found.user = user
		return nil
	})
	if err != nil {
		return caller{}, err
	}
	if p.arrives != nil {
		if err := p.arrives(ctx, data, person.UserID, found.user); err != nil {
			return caller{}, err
		}
	}
	workspaces, err := data.MemberOf(ctx, found.user.PK)
	if err != nil {
		return caller{}, err
	}
	if len(workspaces) == 0 {
		// Whoever was taken out comes in again only as an administrator has
		// them back.
		if away, err := data.TurnedAway(ctx, found.user.PK); err != nil {
			return caller{}, err
		} else if away {
			return caller{}, slackapi.Refuse("account_inactive")
		}
		all, err := data.Workspaces(ctx)
		if err != nil {
			return caller{}, err
		}
		if len(all) == 0 {
			return found, errNoWorkspace
		}
		if joins, err := p.joins(ctx, person.UserID); err != nil {
			return caller{}, err
		} else if !joins {
			found.workspace, found.outside = all[0], true
			return found, errOutside
		}
		workspace := all[0]
		joined := map[int64]int64{}
		shown, err := joinLinesShown(ctx, data, workspace.ID)
		if err != nil {
			return caller{}, err
		}
		err = data.Write(ctx, func(w *store.Writer) error {
			// Named before anyone hears they came: read then, a person with
			// no name yet is shown by their ID.
			if err := joinOrganization(w, workspace.Org, workspace.ID, found.user, "member", person.Name, person.Email, store.AuditedPerson{}, now); err != nil {
				return err
			}
			if err := w.JoinWorkspace(workspace.ID, found.user.PK, "member", now); err != nil {
				return err
			}
			general, err := w.JoinGeneral(workspace.ID, found.user.PK, now)
			if err != nil {
				return err
			}
			// Each channel they come into says so.
			return sayJoined(w, general, found.user.PK, 0, now, joined, shown)
		})
		if err != nil {
			return caller{}, err
		}
		workspaces = []store.Workspace{workspace}
		p.tellCame(ctx, data, found.user, workspace)
		p.announceJoins(ctx, data, found.user, workspace, joined)
	}
	found.workspace, found.workspaces = workspaces[0], workspaces
	if err := data.Write(ctx, func(w *store.Writer) error {
		return accountNamed(w, found.workspace.Org, found.user, person.Name, person.Email, now)
	}); err != nil {
		return caller{}, err
	}
	if found.paused, err = data.AccessPaused(ctx, found.workspace.Org, found.user.PK); err != nil {
		return caller{}, err
	}
	p.mu.Lock()
	p.known[person.UserID] = knownCaller{data: data, name: person.Name, email: person.Email, user: found.user, workspace: found.workspace, workspaces: found.workspaces, paused: found.paused}
	p.mu.Unlock()
	return found, nil
}

// forget drops what it knows of a person, so their next call asks again.
func (p *people) forget(accountID string) {
	p.mu.Lock()
	delete(p.known, accountID)
	p.mu.Unlock()
}

// forgetAll drops what it knows of everyone: their workspace changed.
func (p *people) forgetAll() {
	p.mu.Lock()
	clear(p.known)
	p.mu.Unlock()
}

// in is the workspace of an ID the caller is in (false when they aren't).
func (me caller) in(id string) (store.Workspace, bool) {
	for _, workspace := range me.places() {
		if workspace.ID == id {
			return workspace, true
		}
	}
	return store.Workspace{}, false
}

// places are the workspaces the caller is in: an app's token, a workflow's
// step and an old caller made without them have their one; one outside
// none.
func (me caller) places() []store.Workspace {
	if me.outside {
		return nil
	}
	if len(me.workspaces) == 0 || me.app != "" || me.bot != "" {
		return []store.Workspace{me.workspace}
	}
	return me.workspaces
}

// placeIDs are the IDs of the caller's places.
func (me caller) placeIDs() []string {
	ids := []string{}
	for _, workspace := range me.places() {
		ids = append(ids, workspace.ID)
	}
	return ids
}

// member answers a call with its caller in a workspace, refusing it when
// the server has none yet (the screens then offer to make one) or the
// person is in none (the screens then offer those they may join).
func (p *people) member(ctx context.Context, call *slackapi.Call) (caller, error) {
	// The messenger's own calls (do) say who they are made as.
	if me, ok := call.As.(caller); ok {
		return me, nil
	}
	found, err := p.caller(ctx, call)
	if errors.Is(err, errNoWorkspace) || errors.Is(err, errOutside) {
		return caller{}, p.refuseInNone(ctx, call, err)
	}
	if err == nil && call.Token == nil && found.account.UserID != "" {
		err = p.letIn(ctx, found)
	}
	// A person's call about one of their workspaces (team_id) is made in it, as
	// they sign in to the whole organization, not to one of its workspaces:
	// their role there, its rules, what it holds. One they aren't in is the
	// method's to answer.
	if team := arg(call, "team_id"); err == nil && team != "" {
		if place, in := found.in(team); in {
			found.workspace, found.named = place, true
		}
	}
	return found, err
}

// letIn refuses a person the organization or the workspace keeps out for
// now: one whose access is paused (frontline.go), and one with no second
// factor where everyone is asked for one.
func (p *people) letIn(ctx context.Context, me caller) error {
	if me.paused {
		return slackapi.Refuse("access_paused")
	}
	return p.secondFactorKept(ctx, me)
}

// secondFactorKept refuses a person of a workspace that asks a second
// factor of everyone while their sign-ins went through none: they set it up on
// their account and come back. Every workspace they are in asks, not the one a
// call is made in alone: what they read is their organization's, whichever of
// its workspaces the call names (team_id). A token's app is no person signing
// in, and isn't asked.
func (p *people) secondFactorKept(ctx context.Context, me caller) error {
	asked := false
	for _, place := range me.places() {
		set, err := rulesOf(ctx, me.data, place.ID)
		if err != nil {
			return err
		}
		if asked = set.SecondFactor; asked {
			break
		}
	}
	if !asked {
		return nil
	}
	has, err := p.hasSecondFactor(ctx, me.account.UserID)
	if err == nil && !has {
		err = slackapi.Refuse("two_factor_setup_required")
	}
	return err
}

// hasSecondFactor is whether a person's sign-ins went through a second
// factor, as the server reads it (account.Checks.SecondFactor); a yes is
// kept a minute, a no asked again each time so setting one up counts at once.
func (p *people) hasSecondFactor(ctx context.Context, userID string) (bool, error) {
	if p.secondFactor == nil {
		return true, nil
	}
	p.mu.Lock()
	until, known := p.factored[userID]
	p.mu.Unlock()
	if known && p.now().Before(until) {
		return true, nil
	}
	has, err := p.secondFactor(ctx, userID)
	if err != nil || !has {
		return false, err
	}
	p.mu.Lock()
	p.factored[userID] = p.now().Add(time.Minute)
	p.mu.Unlock()
	return true, nil
}

func (w *web) teamInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if refusal := (&slackapi.Error{}); errors.As(err, &refusal) && refusal.Code == "team_not_found" && w.checks.Administrator != nil {
		// No workspace yet: whether the caller is the one who makes it
		// (teamsCreate), for the screen that asks its name — named after
		// their own email domain, if they have one.
		admin, asked := w.checks.Administrator(ctx, call.Person.UserID)
		makes := asked == nil && admin
		domain := ""
		if makes {
			domain = account.OwnDomain(call.Person.Email)
		}
		return slackapi.Result{"can_create": makes, "email_domain": domain}, err
	} else if err != nil {
		return nil, err
	}
	// Another of the caller's workspaces, by the Web API's team argument.
	place := me.workspace
	if id := arg(call, "team"); id != "" && id != place.ID {
		if place, _ = me.in(id); place.ID == "" {
			return w.externalTeamInfo(ctx, me, id)
		}
	}
	// Its organization in the language a screen says it speaks (language, ours),
	// which it turns to before the account keeps the choice.
	org, err := w.orgName(ctx, me.data, place.Org, cmp.Or(arg(call, "language"), w.readerLanguage(ctx, me)))
	if err != nil {
		return nil, err
	}
	set, err := settingsOf(ctx, me.data, place.ID)
	if err != nil {
		return nil, err
	}
	// Those a newcomer comes into anyway, which the invite window leaves out of its suggestions.
	newcomers, err := me.data.NewcomerChannels(ctx, place.ID)
	if err != nil {
		return nil, err
	}
	// Whether the caller's invitations wait for an administrator, no administrator
	// themselves (the window says so): each member's, or a frontline member's.
	kept, err := rulesOf(ctx, me.data, place.ID)
	if err != nil {
		return nil, err
	}
	frontline, err := me.data.IsFrontline(ctx, place.Org, me.user.PK)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(teamInfoAnswer{Team: teamInfoWire{
		ID: place.ID, Name: place.Name, Domain: place.Domain, EmailDomain: set.emailDomain(), EnterpriseID: place.Org,
		EnterpriseName: org, Icon: teamIcon(place), NewcomerChannels: newcomers, InvitesNeedApproval: kept.Invites == "admins" || frontline,
	}}), nil
}

func (w *web) usersInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	id, _ := call.Args["user"].(string)
	person, err := me.person(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("user_not_found")
	}
	if err != nil {
		return nil, err
	}
	// A guest sees only the people of their conversations (guests_people.go).
	if seen, err := seesPerson(ctx, me, person.PK); err != nil {
		return nil, err
	} else if !seen {
		return nil, slackapi.Refuse("user_not_visible")
	}
	// Someone of another server: their profile as that server tells it.
	if person.Kind == "remote" {
		w.refreshRemoteProfile(ctx, me, person)
		if again, err := me.person(ctx, id); err == nil {
			person = again
		}
	}
	off, err := hiddenFrom(ctx, me, call, person.PK)
	if err != nil {
		return nil, err
	}
	objects := []userWire{userRecord(me.workspace, off(person.PK).from(person))}
	if person.Kind == "remote" {
		if teams, err := outsideTeams(ctx, me.data); err == nil {
			objects[0] = ofTeam(objects[0], teams[person.ID])
		}
	}
	if err := w.putLocales(ctx, me, call, []store.Person{person}, objects); err != nil {
		return nil, err
	}
	return slackapi.Answer(userAnswer{User: objects[0]}), nil
}
