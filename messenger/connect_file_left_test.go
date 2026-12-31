package messenger

import (
	"strings"
	"testing"
)

// A canvas and a list given to a channel of one workspace cross to the other
// organization as that workspace lets, a tab of the channel or not, whatever
// the other workspaces let.
func TestCanvasGoesByItsChannelsWorkspace(t *testing.T) {
	s := newStrict(t)
	second := s.onA("admin.conversations.create", map[string]string{"name": "in-second", "is_private": "false", "team_id": s.workspace})["channel_id"].(string)
	s.onA("conversations.join", map[string]string{"channel": second, "team_id": s.workspace})
	link := s.onA(strictInvite, map[string]string{"channel": second, "emails": "mo@b.test", "team_id": s.workspace, "external_limited": "false"})
	s.onB("conversations.acceptSharedInvite", map[string]string{"link": link["url"].(string)})
	eventually(t, "the channel is on B", func() bool {
		return s.refusedOnB("chat.postMessage", map[string]string{"channel": second, "text": "Synthetic from B"}) == nil
	})
	canvas := s.onA("canvases.create", map[string]string{"title": "Synthetic plan", "document_content": `{"type":"markdown","markdown":"Synthetic words"}`})["canvas_id"].(string)
	s.onA("canvases.access.set", map[string]string{"canvas_id": canvas, "access_level": "read", "channel_ids": `["` + second + `"]`})
	list := s.onA("slackLists.create", map[string]string{"name": "Synthetic tasks"})["list_id"].(string)
	s.onA("slackLists.access.set", map[string]string{"list_id": list, "access_level": "read", "channel_ids": `["` + second + `"]`})
	// By its link, as the first time it is met there.
	opened := func(method, arg, id string) any {
		return callAt(t, s.atB, lineMember, "mo@b.test", method, map[string]string{arg: id, "origin": strings.TrimSuffix(s.atA, "/messenger")})["error"]
	}
	reads := func(what string, canvases, lists any) {
		t.Helper()
		if got := opened("canvases.getContent", "canvas_id", canvas); got != canvases {
			t.Errorf("%s, the canvas answers B %v, not %v", what, got, canvases)
		}
		if got := opened("slackLists.info", "list_id", list); got != lists {
			t.Errorf("%s, the list answers B %v, not %v", what, got, lists)
		}
	}
	reads("as it comes", nil, nil)
	s.set("", `"slack_connect_canvases":false`)
	reads("with canvases kept in by their channel's workspace", "restricted_action", nil)
	s.set("", `"slack_connect_lists":false`)
	reads("with lists kept in by it", nil, "restricted_action")
	s.set(`"slack_connect_canvases":false,"slack_connect_lists":false`, `"slack_connect_lists":true`)
	reads("with both kept in by another workspace alone", nil, nil)
}
