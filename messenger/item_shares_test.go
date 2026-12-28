package messenger

import (
	"fmt"
	"testing"
)

// Where one of a list's items was shared: the messages with the item's own
// link, at whichever of the server's addresses — not the list's or another
// item's —, of the conversations the one who asks reads.
func TestItemShares(t *testing.T) {
	about := newVersionedList(t, "Name\nmilk\nbread\n")
	items := about.items()
	milk, bread := items[0]["id"].(string), items[1]["id"].(string)
	open := about.ask(versionsAdmin, "conversations.create", map[string]string{"name": "open"})["channel"].(map[string]any)["id"].(string)
	closed := about.ask(versionsAdmin, "conversations.create", map[string]string{"name": "closed", "is_private": "true"})["channel"].(map[string]any)["id"].(string)
	say := func(channel, words string) string {
		return about.ask(versionsAdmin, "chat.postMessage", map[string]string{"channel": channel, "text": words})["ts"].(string)
	}
	link := "/messenger/lists/T1/" + about.list
	said := say(open, "see https://one.test"+link+"?record_id="+milk+" please")
	say(open, "all of it https://one.test"+link)
	say(open, "https://one.test"+link+"?record_id="+bread)
	hidden := say(closed, "https://two.test"+link+"?record_id="+milk)
	found := func(who string) string {
		shares := about.ask(who, "conversations.linkShares", map[string]string{"file": about.list, "item": milk})["shares"].([]any)
		times := []string{}
		for _, share := range shares {
			times = append(times, share.(map[string]any)["ts"].(string))
		}
		return fmt.Sprint(times)
	}
	if got := found(versionsAdmin); got != fmt.Sprint([]string{said, hidden}) {
		t.Errorf("the one who shared it finds %s, not %s and %s", got, said, hidden)
	}
	if got := found(versionsMember); got != fmt.Sprint([]string{said}) {
		t.Errorf("one outside the closed channel finds %s, not %s", got, said)
	}
}
