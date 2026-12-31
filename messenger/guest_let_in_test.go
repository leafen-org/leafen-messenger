package messenger

import (
	"slices"
	"strings"
	"testing"
)

// letIn is a company whose member is in channels of its two workspaces, and what is
// asked of who they are in and what is shown of it.
type letIn struct {
	*company
	made map[string]string
}

// channel makes one of the first workspace, shared with the second, the
// organization's ("everyones"), or neither ("own"), with nobody but its maker in it.
func (one letIn) channel(name string) string {
	one.t.Helper()
	channel := one.does(theBoss, "conversations.create", "team_id", one.first, "name", "x-"+name, "is_private", "true")["channel"].(map[string]any)["id"].(string)
	if !strings.HasPrefix(name, "own") {
		one.does(theBoss, "admin.conversations.setTeams", "channel_id", channel, "target_team_ids", one.first+","+one.second)
		one.does(theBoss, "conversations.invite", "team_id", one.first, "channel", channel, "users", one.ids[placeOwner])
	}
	one.made[name] = channel
	return channel
}

// reads are those of the channels made someone reads.
func (one letIn) reads(who string) string {
	one.t.Helper()
	names := []string{}
	for name, channel := range one.made {
		if one.call(who, "conversations.history", "channel", channel)["ok"] == true {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return strings.Join(names, " ")
}

// window is what an administrator is shown of a guest's channels in a workspace.
func (one letIn) window(who, team, guest string) string {
	one.t.Helper()
	names := []string{}
	for _, raw := range one.does(who, "admin.users.channels", "team_id", team, "user_id", one.ids[guest])["channels"].([]any) {
		if name, made := strings.CutPrefix(raw.(map[string]any)["name"].(string), "x-"); made {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return strings.Join(names, " ")
}

func (one letIn) guest(who, team, guest string, names ...string) {
	one.t.Helper()
	channels := []string{}
	for _, name := range names {
		channels = append(channels, one.made[name])
	}
	one.does(who, "admin.users.setGuest", "team_id", team, "user_id", one.ids[guest], "channel_ids", strings.Join(channels, ","))
}

// Someone who leaves a workspace stays, as a guest of another, in what that one let
// them into: chosen for them, or as its people had them come in. What it let them
// into nobody else did, and what they were in as a member, they leave.
func TestAGuestKeepsWhatTheirWorkspaceGaveThem(t *testing.T) {
	one := letIn{companyOf(t), map[string]string{}}
	for _, name := range []string{"own", "chosen", "asked", "member", "taken"} {
		one.channel(name)
	}
	// In these as a member of the second, whatever the first says after.
	for _, name := range []string{"chosen", "member", "taken"} {
		one.does(placeOwner, "conversations.invite", "team_id", one.second, "channel", one.made[name], "users", one.ids[anyone])
	}
	one.guest(theBoss, one.first, anyone, "own", "chosen", "taken")
	one.does(theBoss, "conversations.invite", "team_id", one.first, "channel", one.made["asked"], "users", one.ids[anyone])
	// The first is shown all it gave, though the second has them there as well.
	if got := one.window(theBoss, one.first, anyone); got != "asked chosen own taken" {
		t.Errorf("what the first is shown: %s", got)
	}
	// Taken back by the first, it is theirs by the second alone.
	one.guest(theBoss, one.first, anyone, "own", "chosen", "asked")
	if got, shown := one.reads(anyone), one.window(theBoss, one.first, anyone); got != "asked chosen member own taken" || shown != "asked chosen own" {
		t.Errorf("one the first took back: they read %s, and the first is shown %s", got, shown)
	}
	one.does(placeOwner, "admin.users.remove", "team_id", one.second, "user_id", one.ids[anyone])
	if got := one.reads(anyone); got != "asked chosen own" {
		t.Errorf("a guest of the first, taken out of the second: %s", got)
	}
	// Back in the second, and out by themselves.
	one.does(placeOwner, "admin.users.restore", "team_id", one.second, "user_id", one.ids[anyone])
	if got := one.reads(anyone); got != "asked chosen member own taken" {
		t.Errorf("had back: %s", got)
	}
	one.does(anyone, "workspaces.leave", "team_id", one.second)
	if got := one.reads(anyone); got != "asked chosen own" {
		t.Errorf("a guest of the first who left the second: %s", got)
	}
}

// A guest of two workspaces leaves with each what it gave them, and keeps what the
// other did, or both.
func TestAGuestOfTwoLeavesWhatEachGave(t *testing.T) {
	one := letIn{companyOf(t), map[string]string{}}
	for _, name := range []string{"first", "second", "both", "over"} {
		one.channel(name)
	}
	one.guest(theBoss, one.first, anyone, "first", "both", "over")
	one.guest(placeOwner, one.second, anyone, "second", "both")
	if got := one.reads(anyone); got != "both first over second" {
		t.Fatalf("a guest of both: %s", got)
	}
	if got, other := one.window(theBoss, one.first, anyone), one.window(placeOwner, one.second, anyone); got != "both first over" || other != "both second" {
		t.Errorf("each is shown what it gave: %s, and %s", got, other)
	}
	// Started over, a channel is theirs by whoever gave them the old one.
	over := one.does(theBoss, "conversations.startOver", "channel", one.made["over"])["channel"].(map[string]any)["id"].(string)
	one.made["over"] = over
	one.does(placeOwner, "admin.users.remove", "team_id", one.second, "user_id", one.ids[anyone])
	if got := one.reads(anyone); got != "both first over" {
		t.Errorf("taken out of the second: %s", got)
	}
	// Put in the second again, of one channel: that is all it gives.
	one.does(placeOwner, "admin.users.assign", "team_id", one.second, "user_id", one.ids[anyone], "is_restricted", "true", "channel_ids", one.made["second"])
	one.does(theBoss, "admin.users.remove", "team_id", one.first, "user_id", one.ids[anyone])
	if got := one.reads(anyone); got != "second" {
		t.Errorf("taken out of the first: %s", got)
	}
}

// Someone who comes as a guest by an invitation is let in by the workspace that sent
// it, into what it says and what they are a member of elsewhere alike.
func TestAnInvitedGuestIsLetInByWhoInvitedThem(t *testing.T) {
	one := letIn{grown(t), map[string]string{}}
	const newcomer = "newcomer00000009"
	for _, name := range []string{"own", "told", "member"} {
		one.channel(name)
	}
	one.arrives(newcomer, one.second, "type", "member", "channel_ids", one.made["told"]+","+one.made["member"])
	one.arrives(newcomer, one.first, "type", "multi_channel_guest", "channel_ids", one.made["own"]+","+one.made["told"])
	one.ids[newcomer] = one.does(newcomer, "auth.test")["user_id"].(string)
	if got := one.reads(newcomer); got != "member own told" {
		t.Fatalf("invited to both: %s", got)
	}
	one.does(placeOwner, "admin.users.remove", "team_id", one.second, "user_id", one.ids[newcomer])
	if got := one.reads(newcomer); got != "own told" {
		t.Errorf("a guest of the first, taken out of the second: %s", got)
	}
}

// Of who was let into a channel before it was noted by which workspace, a guest of
// both keeps it as they leave either, though one of the two said since that it is
// theirs; each is shown it, and takes them out of it, as before.
func TestAGuestLetInByNobodyKnowsWhich(t *testing.T) {
	one := letIn{companyOf(t), map[string]string{}}
	for _, name := range []string{"kept", "dropped"} {
		one.channel(name)
	}
	one.guest(theBoss, one.first, anyone, "kept", "dropped")
	one.guest(placeOwner, one.second, anyone, "kept", "dropped")
	if _, err := theFile(t).Exec(`UPDATE conversation_members SET let_in = '?' WHERE let_in != ''`); err != nil {
		t.Fatal(err)
	}
	if got, other := one.window(theBoss, one.first, anyone), one.window(placeOwner, one.second, anyone); got != "dropped kept" || other != got {
		t.Errorf("each is shown both: %s, and %s", got, other)
	}
	one.guest(theBoss, one.first, anyone, "kept")
	if got := one.reads(anyone); got != "kept" {
		t.Errorf("the first took one back: %s", got)
	}
	one.does(theBoss, "admin.users.remove", "team_id", one.first, "user_id", one.ids[anyone])
	if got := one.reads(anyone); got != "kept" {
		t.Errorf("taken out of the first: %s", got)
	}
}
