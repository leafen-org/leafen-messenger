package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// heldThere are the workflows of a channel that came in, on the server it came
// to, and who does what to them.
type heldThere struct {
	shared
	brought bringin.Brought
	ref     broughtRef
	// ids are the workflows' by their titles, and people the messenger's own IDs
	// of accounts.
	ids, people map[string]string
}

const heldFrom = "bringing-9"

// What every service says to who may not turn something that came in on or off.
const heldNotTheirsCode = "LEAFEN_BRING_IN_NOT_ALLOWED"

// Whoever looks after the server, and nothing of the messenger.
const keepsServer = "server0000000009"

// workflowsCameIn brings the channel in as someone, and has two of its workflows run.
func workflowsCameIn(t *testing.T, as string) heldThere {
	t.Helper()
	one := heldThere{shared: channelToShare(t), ids: map[string]string{}, people: map[string]string{}}
	part, _ := one.pack(false)
	one.brought = one.bringAs(as, heldFrom, part, map[string]string{"r1": sharesMember}, nil)
	if err := json.Unmarshal(one.brought.Ref, &one.ref); err != nil {
		t.Fatal(err)
	}
	for _, who := range []string{sharesAdmin, sharesMember, sharesThird} {
		one.people[who] = one.there(who, "auth.test", nil)["user_id"].(string)
	}
	for _, line := range one.held(as) {
		one.ids[line.Name] = line.ID
	}
	one.openAs(as, "Welcome", "Ask for beans")
	// From here on the server is looked after by someone who never came into the
	// messenger, and sharesAdmin only owns its workspace.
	one.to.web.checks.Administrator = func(_ context.Context, id string) (bool, error) { return id == keepsServer, nil }
	return one
}

func (one heldThere) held(who string) []bringin.Held {
	one.t.Helper()
	held, err := one.to.BringIn().Held(context.Background(), account.Identity{UserID: who}, heldFrom, one.brought)
	if err != nil && refusedCode(err) == "" {
		one.t.Fatal(err)
	}
	return held
}

func (one heldThere) named(titles ...string) []string {
	ids := []string{}
	for _, title := range titles {
		ids = append(ids, one.ids[title])
	}
	return ids
}

func (one heldThere) open(titles ...string) {
	one.t.Helper()
	one.openAs(sharesAdmin, titles...)
}

func (one heldThere) openAs(who string, titles ...string) {
	one.t.Helper()
	if err := one.to.BringIn().Open(context.Background(), account.Identity{UserID: who}, heldFrom, one.brought, one.named(titles...)); err != nil {
		one.t.Fatal(err)
	}
}

func (one heldThere) shut(who string, titles ...string) error {
	return one.to.BringIn().Close(context.Background(), account.Identity{UserID: who, Name: "By " + who}, heldFrom, one.brought, one.named(titles...))
}

// running are the titles of those that run.
func (one heldThere) running() []string {
	one.t.Helper()
	titles := []string{}
	for title, id := range one.ids {
		if workflow, err := one.to.Data().WorkflowByID(context.Background(), id); err == nil && workflow.Published != "" {
			titles = append(titles, title)
		}
	}
	slices.Sort(titles)
	return titles
}

func (one heldThere) mustRun(when string, titles ...string) {
	one.t.Helper()
	if now := one.running(); !slices.Equal(now, titles) {
		one.t.Fatalf("%s, %v run, not %v", when, now, titles)
	}
}

func (one heldThere) org() string {
	one.t.Helper()
	places, err := one.to.Data().Workspaces(context.Background())
	if err != nil {
		one.t.Fatal(err)
	}
	return places[0].Org
}

// lastTurnedOff is who the audit log says turned a workflow off last.
func (one heldThere) lastTurnedOff() string {
	one.t.Helper()
	last, _, err := one.to.Data().AuditedLike(context.Background(), one.org(), store.AuditAsk{Actions: []string{"workflow_unpublished"}, Limit: 1})
	if err != nil || len(last) != 1 {
		one.t.Fatalf("the audit log: %v %v", last, err)
	}
	actor := struct{ User struct{ ID, Name string } }{}
	if err := json.Unmarshal([]byte(last[0].Actor), &actor); err != nil {
		one.t.Fatal(err)
	}
	return actor.User.ID + " " + actor.User.Name
}

// What came in and runs is turned off by who looks after it here, each by their
// own right, and nobody else; and it is told only to them.
func TestWorkflowsThatCameInAreTurnedOffByTheirOwn(t *testing.T) {
	one := workflowsCameIn(t, sharesAdmin)
	all := []string{"Ask for beans", "Welcome"}

	// Someone of the workspace, in the channel or not, and someone who isn't.
	one.there(sharesThird, "conversations.join", map[string]string{"channel": one.ref.Channel})
	for _, who := range []string{sharesMember, sharesThird, "stranger00000004"} {
		if held := one.held(who); len(held) != 0 {
			t.Errorf("%s is told of %v", who, held)
		}
		if err := one.shut(who, all...); refusedCode(err) != heldNotTheirsCode {
			t.Errorf("%s turns them off: %v", who, err)
		}
		one.mustRun("asked by "+who, all...)
	}

	// Who manages one of them: that one, and none where another is among them.
	one.there(sharesAdmin, "admin.workflows.collaborators.add", map[string]string{"workflow_ids": one.ids["Welcome"], "collaborator_ids": one.people[sharesThird]})
	if held := one.held(sharesThird); len(held) != 1 || held[0].Name != "Welcome" || held[0].State != bringin.HeldOpen {
		t.Errorf("who manages one is told of %v", held)
	}
	if err := one.shut(sharesThird, all...); refusedCode(err) != heldNotTheirsCode {
		t.Errorf("who manages one turns both off: %v", err)
	}
	one.mustRun("one of them not theirs", all...)
	if err := one.shut(sharesThird, "Welcome"); err != nil {
		t.Error(err)
	}
	one.mustRun("turned off by who manages it", "Ask for beans")
	if by := one.lastTurnedOff(); by != one.people[sharesThird]+" By "+sharesThird {
		t.Errorf("the log says %q turned it off", by)
	}
	one.open("Welcome")

	// Who manages the channel.
	one.there(sharesMember, "conversations.join", map[string]string{"channel": one.ref.Channel})
	manager := map[string]string{"role_id": channelManagerRole, "entity_ids": one.ref.Channel, "user_ids": one.people[sharesMember]}
	one.there(sharesAdmin, "admin.roles.addAssignments", manager)
	if held := one.held(sharesMember); len(held) != 3 {
		t.Errorf("the channel's manager is told of %v", held)
	}
	if err := one.shut(sharesMember, all...); err != nil {
		t.Error(err)
	}
	one.mustRun("turned off by the channel's manager")
	one.there(sharesAdmin, "admin.roles.removeAssignments", manager)
	one.open(all...)

	// An administrator of the workspace.
	one.there(sharesAdmin, "admin.users.setAdmin", map[string]string{"user_id": one.people[sharesMember]})
	if err := one.shut(sharesMember, all...); err != nil {
		t.Error(err)
	}
	one.mustRun("turned off by the workspace's administrator")
	one.there(sharesAdmin, "admin.users.setRegular", map[string]string{"user_id": one.people[sharesMember]})
	one.open(all...)

	// The server's administrator, who isn't in the messenger: what runs and that
	// it does, and no name of the workspace's.
	held := one.held(keepsServer)
	on := []string{}
	for _, line := range held {
		if line.Name != "" || line.Where != "" || line.At != "" || len(line.Sends) != 0 {
			t.Errorf("who isn't in the workspace reads %+v", line)
		}
		if line.State == bringin.HeldOpen {
			on = append(on, line.ID)
		}
	}
	slices.Sort(on)
	want := one.named(all...)
	if slices.Sort(want); len(held) != 3 || !slices.Equal(on, want) {
		t.Errorf("the server's administrator is told of %v", held)
	}
	if err := one.shut(keepsServer, all...); err != nil {
		t.Error(err)
	}
	one.mustRun("turned off by the server's administrator")
	if by := one.lastTurnedOff(); by != " By "+keepsServer {
		t.Errorf("the log says %q turned it off", by)
	}
	// In the workspace as anyone is, they are told the names they see there.
	one.open("Welcome")
	one.to.web.checks.Administrator = func(_ context.Context, id string) (bool, error) { return id == sharesThird, nil }
	one.there(sharesAdmin, "admin.workflows.collaborators.remove", map[string]string{"workflow_ids": one.ids["Welcome"], "collaborator_ids": one.people[sharesThird]})
	for _, line := range one.held(sharesThird) {
		if seen := line.ID == one.ids["Welcome"]; seen != (line.Name == "Welcome") || seen != (len(line.Sends) != 0) || line.Name != "" && !seen {
			t.Errorf("the server's administrator, a member there, reads %+v", line)
		}
	}
	one.to.web.checks.Administrator = func(_ context.Context, id string) (bool, error) { return id == keepsServer, nil }
	if err := one.shut(keepsServer, "Welcome"); err != nil {
		t.Error(err)
	}
	// And doesn't turn them on: they run as whoever does.
	if err := one.to.BringIn().Open(context.Background(), account.Identity{UserID: keepsServer}, heldFrom, one.brought, want); refusedCode(err) != heldNotTheirsCode {
		t.Errorf("the server's administrator turns them on: %v", err)
	}
	one.mustRun("asked to be on by the server's administrator")
}

// Turning on is its managers' alone, all that is asked for or none of it; one
// that is gone since keeps none of the others off, nor on.
func TestWorkflowsThatCameInAreTurnedOnByTheirOwn(t *testing.T) {
	one := workflowsCameIn(t, sharesAdmin)
	all := []string{"Ask for beans", "Welcome"}
	turnOn := func(who string) error {
		return one.to.BringIn().Open(context.Background(), account.Identity{UserID: who}, heldFrom, one.brought, one.named(all...))
	}
	if err := one.shut(sharesAdmin, all...); err != nil {
		t.Fatal(err)
	}
	for _, title := range all {
		person := map[string]string{"workflow_ids": one.ids[title], "collaborator_ids": one.people[sharesThird]}
		one.there(sharesAdmin, "admin.workflows.collaborators.add", person)
		if err := turnOn(sharesThird); refusedCode(err) != heldNotTheirsCode {
			t.Errorf("who manages %s alone turns both on: %v", title, err)
		}
		one.mustRun("one of them not theirs to turn on")
		one.there(sharesAdmin, "admin.workflows.collaborators.remove", person)
	}
	// Who manages the channel, and turns them off, doesn't turn them on.
	one.there(sharesMember, "conversations.join", map[string]string{"channel": one.ref.Channel})
	one.there(sharesAdmin, "admin.roles.addAssignments", map[string]string{"role_id": channelManagerRole, "entity_ids": one.ref.Channel, "user_ids": one.people[sharesMember]})
	if err := turnOn(sharesMember); refusedCode(err) != heldNotTheirsCode {
		t.Errorf("the channel's manager turns them on: %v", err)
	}
	one.mustRun("asked to be on by the channel's manager")
	one.there(sharesAdmin, "workflows.delete", map[string]string{"workflow_id": one.ids["Ask for beans"]})
	if err := turnOn(sharesAdmin); err != nil {
		t.Errorf("one of them gone, the other isn't turned on: %v", err)
	}
	one.mustRun("one of them gone", "Welcome")
	one.there(sharesAdmin, "admin.workflows.collaborators.add", map[string]string{"workflow_ids": one.ids["Welcome"], "collaborator_ids": one.people[sharesThird]})
	if err := one.shut(sharesThird, all...); err != nil {
		t.Errorf("one of them gone, the other isn't turned off: %v", err)
	}
	one.mustRun("one of them gone, and the other off")
}

// A workflow that writes where another messenger reads is told to go outside to
// whoever turns it off, by the channel's name only to who may read it.
func TestWorkflowThatWritesOutsideIsToldSo(t *testing.T) {
	one := workflowsCameIn(t, sharesAdmin)
	data, ctx := one.to.Data(), context.Background()
	channel, err := data.AnyChannel(ctx, 0, one.org(), one.ref.Channel)
	if err != nil {
		t.Fatal(err)
	}
	by, err := data.UserOfAccount(ctx, sharesAdmin)
	if err != nil {
		t.Fatal(err)
	}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		return writer.AddBridge(store.Bridge{ID: "Br0000001", Conversation: channel.PK, Team: "T0ELSEWHERE", Channel: "C0ELSEWHERE", Name: "there", CreatedAt: 1}, "", by.PK)
	}); err != nil {
		t.Fatal(err)
	}
	for who, want := range map[string]string{sharesAdmin: "#" + channel.Name, keepsServer: "#…"} {
		to := map[string][]string{}
		for _, line := range one.held(who) {
			to[line.ID] = line.To
		}
		if to := to[one.ids["Welcome"]]; !slices.Equal(to, []string{want}) {
			t.Errorf("%s is told it goes to %v, not %s", who, to, want)
		}
		if to := to[one.ids["Ask for beans"]]; len(to) != 0 {
			t.Errorf("%s is told one that writes nowhere outside goes to %v", who, to)
		}
	}
}

// One made of a workflow that came in runs on once that is off, or deleted: it
// is told of and turned off with it.
func TestWorkflowMadeOfOneThatCameIn(t *testing.T) {
	one := workflowsCameIn(t, sharesAdmin)
	data := one.to.Data()
	state := func(who string) bringin.HeldState {
		t.Helper()
		held := one.held(who)
		at := slices.IndexFunc(held, func(line bringin.Held) bool { return line.ID == one.ids["Welcome"] })
		if at < 0 {
			t.Fatalf("%s isn't told of it: %v", who, held)
		}
		return held[at].State
	}
	runs := func(id string) bool {
		t.Helper()
		workflow, err := data.WorkflowByID(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		return workflow.Published != ""
	}
	copied := one.there(sharesThird, "workflows.duplicate", map[string]string{"workflow_id": one.ids["Welcome"], "title": "Mine"})["workflow_id"].(string)
	one.there(sharesThird, "workflows.publish", map[string]string{"workflow_id": copied})
	one.there(sharesAdmin, "workflows.unpublish", map[string]string{"workflow_id": one.ids["Welcome"]})
	for _, who := range []string{sharesAdmin, keepsServer} {
		if now := state(who); now != bringin.HeldOpen {
			t.Errorf("one made of it runs, and %s is told %q", who, now)
		}
	}
	one.there(sharesAdmin, "workflows.delete", map[string]string{"workflow_id": one.ids["Welcome"]})
	if now := state(keepsServer); now != bringin.HeldOpen {
		t.Errorf("deleted, one made of it runs, and it is told %q", now)
	}
	if held := one.held(sharesThird); len(held) != 0 {
		t.Errorf("who made one of it is told of %v", held)
	}
	if err := one.shut(keepsServer, "Welcome"); err != nil {
		t.Fatal(err)
	}
	if runs(copied) {
		t.Error("turned off, the one made of it runs")
	}
	if now := state(keepsServer); now != bringin.HeldGone {
		t.Errorf("deleted and nothing of it running, it is told %q", now)
	}
}

// Undoing is by what is theirs now who brought it in: a workflow someone else
// manages since stays, and a channel they may archive no more stays whole.
func TestUndoneByWhatIsTheirsNow(t *testing.T) {
	one := workflowsCameIn(t, sharesMember)
	data, ctx := one.to.Data(), context.Background()
	undo := func() (bringin.Turn, error) {
		return one.to.BringIn().Undo(ctx, sharesMember, heldFrom, one.brought, nil)
	}
	archived := func() bool {
		t.Helper()
		channel, err := data.AnyChannel(ctx, 0, one.org(), one.ref.Channel)
		if err != nil {
			t.Fatal(err)
		}
		return channel.Archived
	}
	archives := func(enabled string) map[string]string {
		return map[string]string{"channel_id": one.ref.Channel, "prefs": `{"can_archive":{"enabled":` + enabled + `}}`}
	}
	hands := func(whose, from, to string) {
		t.Helper()
		handed := map[string]string{"workflow_ids": whose, "collaborator_ids": one.people[to]}
		one.there(sharesAdmin, "admin.workflows.collaborators.add", handed)
		handed["collaborator_ids"] = one.people[from]
		one.there(sharesAdmin, "admin.workflows.collaborators.remove", handed)
	}
	// Those who manage the channel alone archive it now, and they are one no more.
	one.there(sharesAdmin, "admin.conversations.setConversationPrefs", archives("false"))
	one.there(sharesAdmin, "admin.roles.removeAssignments", map[string]string{"role_id": channelManagerRole, "entity_ids": one.ref.Channel, "user_ids": one.people[sharesMember]})
	if turn, err := undo(); refusedCode(err) == "" {
		t.Fatalf("undone where the channel is another's: %v %v", turn, err)
	}
	one.mustRun("undoing refused", "Ask for beans", "Welcome")
	if archived() {
		t.Fatal("undoing refused, the channel is archived")
	}
	for _, id := range one.ref.Files {
		if file, err := data.FileByID(ctx, id); err != nil || file.Deleted {
			t.Fatalf("undoing refused, %s is deleted (%v)", id, err)
		}
	}

	// Theirs to archive again, with one of its workflows another's.
	one.there(sharesAdmin, "admin.conversations.setConversationPrefs", archives("true"))
	hands(one.ids["Welcome"], sharesMember, sharesThird)
	turn, err := undo()
	if err != nil || turn.End == nil || len(turn.End.LeftOut) != 1 || turn.End.LeftOut[0].What != "workflow" {
		t.Fatalf("undone: %+v %v", turn, err)
	}
	one.mustRun("undone but for what is another's", "Welcome")
	if !archived() {
		t.Fatal("undone, the channel isn't archived")
	}
}
