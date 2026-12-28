package messenger

import (
	"slices"
	"testing"
)

// strict is A with two workspaces: Ada owns the organization, Mo is a member
// of the first workspace, and Tess looks after the first alone.
type strict struct {
	*sharing
	first, workspace string
	tess             string
}

func newStrict(t *testing.T) *strict {
	t.Helper()
	s := &strict{sharing: newSharing(t, "met")}
	s.share()
	s.first = s.onA("team.info", nil)["team"].(map[string]any)["id"].(string)
	s.workspace = s.onA("admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"})["team"].(string)
	s.tess = s.asTess("auth.test", nil)["user_id"].(string)
	s.onA("admin.users.setAdmin", map[string]string{"team_id": s.first, "user_id": s.tess})
	return s
}

func (s *strict) asMo(method string, args map[string]string) map[string]any {
	s.t.Helper()
	return callAt(s.t, s.atA, lineMember, "mo@a.test", method, args)
}

func (s *strict) asTess(method string, args map[string]string) map[string]any {
	s.t.Helper()
	return callAt(s.t, s.atA, lineThird, "tess@a.test", method, args)
}

func (s *strict) set(first, second string) {
	s.t.Helper()
	const open = `"slack_connect_enabled":true,"slack_connect_invite_requests":false,"slack_connect_approval_required":false,"slack_connect_canvases":true`
	for team, set := range map[string]string{s.first: first, s.workspace: second} {
		if set != "" {
			set = "," + set
		}
		s.onA("admin.settings.set", map[string]string{"team_id": team, "settings": "{" + open + "}"})
		s.onA("admin.settings.set", map[string]string{"team_id": team, "settings": "{" + open + set + "}"})
	}
}

// wide is a new channel of the whole organization's, with the three in it.
func (s *strict) wide(name string) string {
	s.t.Helper()
	channel := s.onA("admin.conversations.create", map[string]string{"name": name, "is_private": "false", "org_wide": "true"})["channel_id"].(string)
	in := map[string]string{"channel": channel}
	s.onA("conversations.join", in)
	ok(s.t, s.asMo("conversations.join", in), "join")
	ok(s.t, s.asTess("conversations.join", in), "join")
	return channel
}

// refused checks a refusal's name in the Web API and this server's own.
func (s *strict) refused(what string, got map[string]any, code, own string) {
	s.t.Helper()
	detail, _ := got["detail"].(string)
	if got["error"] != code || detail != own {
		s.t.Fatalf("%s: %v, not %s (%s)", what, got, code, own)
	}
}

// waits are the ids of the invitations an administrator is asked of.
func (s *strict) waits(list map[string]any) (ids []string) {
	for _, one := range list["invite_requests"].([]any) {
		ids = append(ids, one.(map[string]any)["id"].(string))
	}
	return ids
}

const strictInvite = "conversations.inviteShared"

// A channel of the whole organization is shared with another one as every
// workspace of it lets: with nobody where one shares nothing, and once the
// organization's administrators approve where one asks it. An administrator
// of one workspace alone approves nothing for the others.
func TestOrganizationChannelSharedByItsStrictestWorkspace(t *testing.T) {
	s := newStrict(t)
	invite := func(channel string) map[string]string {
		return map[string]string{"channel": channel, "emails": "mo@b.test", "external_limited": "false"}
	}
	in := func(channel string) map[string]string { return map[string]string{"channel": channel} }
	goes := func(channel string) {
		t.Helper()
		eventually(t, "it is on B", func() bool {
			return s.refusedOnB("chat.postMessage", map[string]string{"channel": channel, "text": "Synthetic from B"}) == nil
		})
		eventually(t, "heard on A", func() bool {
			for _, one := range s.onA("conversations.history", in(channel))["messages"].([]any) {
				if one.(map[string]any)["text"] == "Synthetic from B" {
					return true
				}
			}
			return false
		})
	}

	// Both let it: it is shared at once.
	open := s.wide("both-open")
	link := ok(t, s.asMo(strictInvite, invite(open)), "invite")["url"].(string)
	if got := s.onB("conversations.acceptSharedInvite", map[string]string{"link": link}); got["implicit_approval"] != true {
		t.Fatalf("both let it: %v", got)
	}
	goes(open)

	// One of them has its administrators look first — or both do.
	for name, first := range map[string]string{"one-asks": "", "both-ask": `"slack_connect_invite_requests":true`} {
		s.set(first, `"slack_connect_invite_requests":true`)
		channel := s.wide(name)
		asked := ok(t, s.asMo(strictInvite, invite(channel)), "invite")
		id, _ := asked["invite_id"].(string)
		if asked["requested"] != true || asked["url"] != nil {
			t.Fatalf("%s: sent without approval: %v", name, asked)
		}
		if got := s.asMo("conversations.inviteSharedLink", in(channel)); got["error"] != "restricted_action" {
			t.Fatalf("%s: a link by a member: %v", name, got)
		}
		s.refused(name+": a link by one workspace's administrator", s.asTess("conversations.inviteSharedLink", in(channel)), "restricted_action", "every_workspace_admin_only")
		if theirs := s.waits(ok(t, s.asTess("conversations.requestSharedInvite.list", nil), "list")); slices.Contains(theirs, id) {
			t.Fatalf("%s: asked of one workspace's administrator: %v", name, theirs)
		}
		s.refused(name+": approved by one workspace's administrator", s.asTess("conversations.requestSharedInvite.approve", map[string]string{"invite_id": id}), "restricted_action", "every_workspace_admin_only")
		if waiting := s.waits(s.onA("conversations.requestSharedInvite.list", nil)); !slices.Contains(waiting, id) {
			t.Fatalf("%s: not asked of the organization's: %v", name, waiting)
		}
		s.onA("conversations.requestSharedInvite.approve", map[string]string{"invite_id": id})
		link := ""
		for _, one := range ok(t, s.asMo("conversations.listConnectInvites", nil), "mine")["invites"].([]any) {
			if sent := one.(map[string]any)["invite"].(map[string]any); sent["id"] == id {
				link, _ = sent["link"].(string)
			}
		}
		s.onB("conversations.acceptSharedInvite", map[string]string{"link": link})
		goes(channel)
	}

	// One of them approves each organization that takes one, by a link too.
	s.set("", `"slack_connect_approval_required":true`)
	approved := s.wide("one-approves")
	link = ok(t, s.asTess("conversations.inviteSharedLink", in(approved)), "link")["url"].(string)
	if got := s.onB("conversations.acceptSharedInvite", map[string]string{"link": link}); got["implicit_approval"] != false {
		t.Fatalf("shared without approval: %v", got)
	}
	taken := func(list map[string]any) (id string, may any) {
		for _, one := range list["invites"].([]any) {
			if item := one.(map[string]any); item["status"] == "accepted" && item["channel"].(map[string]any)["id"] == approved {
				return item["invite"].(map[string]any)["id"].(string), item["may_decide"]
			}
		}
		return "", nil
	}
	if _, may := taken(ok(t, s.asTess("conversations.listConnectInvites", nil), "list")); may != nil {
		t.Fatal("one workspace's administrator is told they may decide")
	}
	id, may := taken(s.onA("conversations.listConnectInvites", nil))
	if may != true {
		t.Fatal("the organization's administrator isn't told they may decide")
	}
	s.refused("approved by one workspace's administrator", s.asTess("conversations.approveSharedInvite", map[string]string{"invite_id": id}), "restricted_action", "every_workspace_admin_only")
	s.onA("conversations.approveSharedInvite", map[string]string{"invite_id": id})
	goes(approved)

	// One of them shares nothing — from the time it says so.
	s.set("", "")
	closed := s.wide("one-closed")
	link = ok(t, s.asMo(strictInvite, invite(closed)), "invite")["url"].(string)
	s.set("", `"slack_connect_enabled":false`)
	for who, call := range map[string]func(string, map[string]string) map[string]any{"a member": s.asMo, "an administrator": s.asTess,
		"an owner": func(method string, args map[string]string) map[string]any {
			return callAt(t, s.atA, lineAdmin, "ada@a.test", method, args)
		}} {
		s.refused(who+" invites", call(strictInvite, invite(closed)), "not_allowed_for_grid_workspace", "closed_in_a_workspace")
		s.refused(who+" makes a link", call("conversations.inviteSharedLink", in(closed)), "restricted_action", "closed_in_a_workspace")
	}
	if got := s.refusedOnB("conversations.acceptSharedInvite", map[string]string{"link": link}); got != "restricted_action" {
		t.Fatalf("an invitation from before was taken: %v", got)
	}

	// What people of the other organization do in it is as every one lets.
	s.set("", `"slack_connect_canvases":false`)
	if got := s.refusedOnB("conversations.canvases.create", map[string]string{"channel_id": open, "title": "Synthetic"}); got != "restricted_action" {
		t.Fatalf("a canvas put in from B: %v", got)
	}
	s.set("", "")
	s.onB("conversations.canvases.create", map[string]string{"channel_id": open, "title": "Synthetic"})
}

// The same holds for a channel in some of the workspaces, for one shared
// already as it is put into more of them, and for one of a workspace the
// administrator who decides doesn't look after.
func TestSharedChannelKeptToItsWorkspacesSettings(t *testing.T) {
	s := newStrict(t)
	create := func(name, team string) string {
		return s.onA("admin.conversations.create", map[string]string{"name": name, "is_private": "false", "team_id": team})["channel_id"].(string)
	}
	place := func(channel, teams string) map[string]string {
		return map[string]string{"channel_id": channel, "target_team_ids": teams}
	}
	both := s.first + "," + s.workspace

	// In both, one of which looks at invitations first.
	s.set("", `"slack_connect_invite_requests":true`)
	two := create("in-both", s.first)
	ok(t, s.asMo("conversations.join", map[string]string{"channel": two}), "join")
	s.onA("admin.conversations.setTeams", place(two, both))
	invite := map[string]string{"channel": two, "emails": "mo@b.test", "external_limited": "false"}
	asked := ok(t, s.asMo(strictInvite, invite), "invite")
	if asked["requested"] != true {
		t.Fatalf("sent without the second's approval: %v", asked)
	}
	id := map[string]string{"invite_id": asked["invite_id"].(string)}
	s.refused("approved by the first's administrator", s.asTess("conversations.requestSharedInvite.approve", id), "restricted_action", "every_workspace_admin_only")
	// One who looks after both decides.
	s.onA("admin.users.assign", map[string]string{"team_id": s.workspace, "user_id": s.tess})
	s.onA("admin.users.setAdmin", map[string]string{"team_id": s.workspace, "user_id": s.tess})
	ok(t, s.asTess("conversations.requestSharedInvite.approve", id), "approved by who looks after both")

	// One of the second alone isn't for the first's administrator.
	s.onA("admin.users.setRegular", map[string]string{"team_id": s.workspace, "user_id": s.tess})
	alone := create("in-second", s.workspace)
	s.onA("conversations.join", map[string]string{"channel": alone, "team_id": s.workspace})
	s.set("", `"slack_connect_approval_required":true`)
	link := s.onA(strictInvite, map[string]string{"channel": alone, "emails": "mo@b.test", "team_id": s.workspace})
	s.onB("conversations.acceptSharedInvite", map[string]string{"link": link["url"].(string)})
	s.refused("approved by another workspace's administrator", s.asTess("conversations.approveSharedInvite", map[string]string{"invite_id": link["invite_id"].(string)}), "restricted_action", "every_workspace_admin_only")
	s.onA("conversations.approveSharedInvite", map[string]string{"invite_id": link["invite_id"].(string)})

	// Shared already, it is put into none that would not have let it be.
	s.set("", `"slack_connect_enabled":false`)
	onlyAda := func(method string, args map[string]string) map[string]any {
		return callAt(t, s.atA, lineAdmin, "ada@a.test", method, args)
	}
	s.refused("put into one that shares nothing", onlyAda("admin.conversations.setTeams", place(s.channel, both)), "restricted_action", "closed_in_a_workspace")
	s.refused("given to the whole organization", onlyAda("admin.conversations.setTeams", map[string]string{"channel_id": s.channel, "org_channel": "true"}), "restricted_action", "closed_in_a_workspace")
	if got := s.onA("admin.conversations.bulkMove", map[string]string{"channel_ids": s.channel, "target_team_id": s.workspace})["not_moved_ids"]; got == nil {
		t.Fatal("moved into one that shares nothing")
	}
	s.set("", `"slack_connect_approval_required":true`)
	s.refused("put into one that approves, by who doesn't look after it", s.asTess("admin.conversations.setTeams", place(s.channel, both)), "restricted_action", "every_workspace_admin_only")
	s.onA("admin.conversations.setTeams", place(s.channel, both))
	s.onA("admin.conversations.setTeams", map[string]string{"channel_id": s.channel, "org_channel": "true"})
	if got := s.refusedOnB("chat.postMessage", map[string]string{"channel": s.channel, "text": "Synthetic still here"}); got != nil {
		t.Fatalf("shared no more as it was given to the whole organization: %v", got)
	}
	// What another organization may do in it is decided so too.
	team := s.onA("team.externalTeams.list", nil)["organizations"].([]any)[0].(map[string]any)["team_id"].(string)
	may := map[string]string{"channel": s.channel, "target_team": team, "action": "downgrade"}
	s.refused("its rights set by one workspace's administrator", s.asTess("conversations.externalInvitePermissions.set", may), "restricted_action", "every_workspace_admin_only")
	s.onA("conversations.externalInvitePermissions.set", may)
}
