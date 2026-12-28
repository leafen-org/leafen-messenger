package messenger

import (
	"encoding/json"
	"strings"
	"testing"
)

// The buttons of a workflow's message in a channel shared with another
// server, pressed there: one that stays gives each of its people a form of
// their own, and one that goes once pressed is still there for whoever may
// press it after someone who may not tried.
func TestWorkflowButtonsAcrossServers(t *testing.T) {
	atA, atB, _ := sharedPair(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	asA := func(method string, args map[string]string) map[string]any {
		return callAt(t, atA, admin, "ada@a.test", method, args)
	}
	mo := func(method string, args map[string]string) map[string]any {
		return callAt(t, atB, member, "mo@b.test", method, args)
	}
	tess := func(method string, args map[string]string) map[string]any {
		return callAt(t, atB, third, "tess@b.test", method, args)
	}
	// A channel whose other side brings in its own people.
	channel := ok(t, asA("conversations.create", map[string]string{"name": "helpers"}), "create")["channel"].(map[string]any)["id"].(string)
	link := ok(t, asA("conversations.inviteShared", map[string]string{"channel": channel, "emails": "mo@b.test", "external_limited": "false"}), "invite")["url"].(string)
	ok(t, mo("conversations.acceptSharedInvite", map[string]string{"link": link}), "accept")
	ok(t, tess("team.info", nil), "tess comes")
	ok(t, tess("conversations.join", map[string]string{"channel": channel}), "tess joins")
	ok(t, mo("chat.postMessage", map[string]string{"channel": channel, "text": "Synthetic from Mo"}), "mo says")
	ok(t, tess("chat.postMessage", map[string]string{"channel": channel, "text": "Synthetic from Tess"}), "tess says")
	moOnA := ""
	eventually(t, "both known on A", func() bool {
		wrote := map[string]string{}
		for _, one := range ok(t, asA("conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any) {
			message := one.(map[string]any)
			text, _ := message["text"].(string)
			wrote[text], _ = message["user"].(string)
		}
		moOnA = wrote["Synthetic from Mo"]
		return moOnA != "" && wrote["Synthetic from Tess"] != ""
	})

	words := func(text string) string {
		raw, _ := json.Marshal([]any{map[string]any{"type": "rich_text", "elements": []any{map[string]any{"type": "rich_text_section",
			"elements": []any{map[string]any{"type": "text", "text": text}}}}}})
		return string(raw)
	}
	// A workflow's message with a button, then a form: the press of that button.
	started := func(title, button string) map[string]string {
		definition := `{"trigger":{"type":"link"},"steps":[{"id":"say","type":"send_channel","inputs":{"channel":"` + channel + `","message":` + words(title) + `,"buttons":[` + button + `]}},
			{"id":"ask","type":"form","inputs":{"title":"` + title + `","questions":[{"id":"what","label":"What?","type":"short","required":true}]}}]}`
		id := ok(t, asA("workflows.create", map[string]string{"title": title, "definition": definition}), "create")["workflow_id"].(string)
		ok(t, asA("workflows.update", map[string]string{"workflow_id": id, "outside": "true"}), "open to other organizations")
		link := ok(t, asA("workflows.publish", map[string]string{"workflow_id": id}), "publish")["link"].(string)
		ok(t, asA("workflows.triggers.trip", map[string]string{"link": link[strings.LastIndex(link, "/")+1:], "channel": channel}), "start")
		press := map[string]string{"channel": channel}
		eventually(t, title+" on B", func() bool {
			for _, one := range ok(t, mo("conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any) {
				message := one.(map[string]any)
				if blocks, _ := message["blocks"].([]any); message["text"] == title && len(blocks) > 1 {
					button := blocks[len(blocks)-1].(map[string]any)["elements"].([]any)[0].(map[string]any)
					press["ts"], press["value"] = message["ts"].(string), button["value"].(string)
				}
			}
			return press["ts"] != ""
		})
		return press
	}
	forms := func(who func(string, map[string]string) map[string]any, title string) int {
		waiting := 0
		for _, one := range ok(t, who("workflows.runs.waiting", nil), "waiting")["runs"].([]any) {
			if form, _ := one.(map[string]any)["form"].(map[string]any); form != nil && form["title"] == title {
				waiting++
			}
		}
		return waiting
	}

	stays := started("Stays", `{"id":"go","label":"Go on","once":false}`)
	for range 2 {
		ok(t, mo("workflows.steps.press", stays), "mo presses")
	}
	ok(t, tess("workflows.steps.press", stays), "tess presses")
	eventually(t, "each one's own forms", func() bool { return forms(mo, "Stays") == 2 && forms(tess, "Stays") == 1 })

	once := started("Once", `{"id":"go","label":"Go on","once":true,"only":["`+moOnA+`"]}`)
	if got := tess("workflows.steps.press", once); got["error"] != "button_not_yours" {
		t.Fatalf("someone it isn't for: %v", got)
	}
	ok(t, mo("workflows.steps.press", once), "whom it is for, after someone else tried")
	eventually(t, "their form", func() bool { return forms(mo, "Once") == 1 && forms(tess, "Once") == 0 })
}
