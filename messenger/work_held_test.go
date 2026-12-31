package messenger

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"leafen.org/leafen/internal/account"
)

// TestWorkHeld: a server whose data another goes on with does nothing of its
// own as its times come — no reminder, scheduled message, status, workflow or
// export, and no app is told — and does each once where it may again.
func TestWorkHeld(t *testing.T) {
	was, looks := scheduleEvery, heldLook
	scheduleEvery, heldLook = 40*time.Millisecond, 40*time.Millisecond
	t.Cleanup(func() { scheduleEvery, heldLook = was, looks })
	held, ahead := atomic.Bool{}, atomic.Int64{}
	routes, service := serverChecked(t, func(checks *account.Checks) { checks.WorkHeld = held.Load })
	service.web.now = func() time.Time { return time.Now().Add(time.Duration(ahead.Load())) }
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "team")
	ok(t, call(t, routes, member, "team.info", nil), "come")
	channel := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "channel")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": channel}), "join")
	_, bot, own := installedBot(t, routes, admin)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": channel, "users": ok(t, asToken(t, routes, bot, "auth.test", nil), "the bot")["user_id"].(string)}), "the bot in")
	listening := connect(t, routes, own, func(map[string]any) any { return nil })

	soon := strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)
	ok(t, call(t, routes, admin, "chat.scheduleMessage", map[string]string{"channel": channel, "text": "Synthetic scheduled", "post_at": soon}), "scheduled")
	ok(t, call(t, routes, admin, "reminders.add", map[string]string{"channel": channel, "text": "Synthetic channel reminder", "time": "in 1 hour"}), "channel's reminder")
	ok(t, call(t, routes, member, "reminders.add", map[string]string{"text": "Synthetic own reminder", "time": "in 1 hour"}), "own reminder")
	ok(t, call(t, routes, member, "users.scheduledStatus.set", map[string]string{"status_text": "Synthetic trip", "status_emoji": ":palm_tree:", "start_ts": soon, "end_ts": strconv.FormatInt(time.Now().Add(9*time.Hour).Unix(), 10)}), "status")
	does := fmt.Sprintf(`{"trigger": {"type": "schedule", "every": "once", "start": %q, "tz": "UTC"}, "steps": [{"id": "s1", "type": "send_channel", "inputs": {"channel": %q,
		"message": [{"type": "rich_text", "elements": [{"type": "rich_text_section", "elements": [{"type": "text", "text": "Synthetic workflow"}]}]}]}}]}`, time.Now().Add(time.Hour).UTC().Format("2006-01-02T15:04"), channel)
	workflow := ok(t, call(t, routes, admin, "workflows.create", map[string]string{"title": "Synthetic", "description": "", "definition": does}), "workflow")["workflow_id"].(string)
	ok(t, call(t, routes, admin, "workflows.publish", map[string]string{"workflow_id": workflow}), "publish")

	said := func() []string {
		words := []string{}
		for _, one := range ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": channel, "limit": "200"}), "history")["messages"].([]any) {
			raw, _ := json.Marshal(one)
			for _, what := range []string{"Synthetic scheduled", "Synthetic channel reminder", "Synthetic workflow"} {
				if message := one.(map[string]any); strings.Contains(string(raw), what) && message["subtype"] != "reminder_add" {
					words = append(words, what)
				}
			}
		}
		status := ok(t, call(t, routes, member, "users.profile.get", nil), "profile")["profile"].(map[string]any)["status_text"]
		if status == "Synthetic trip" {
			words = append(words, "status")
		}
		slices.Sort(words)
		return words
	}
	toldOf := func(within time.Duration) int {
		count := 0
		for after := time.After(within); ; {
			select {
			case told := <-listening.told:
				if strings.Contains(fmt.Sprint(told), "Synthetic said") {
					count++
				}
			case <-after:
				return count
			}
		}
	}
	due := func() int {
		waits, err := service.Data().DueInstallations(context.Background(), service.web.now())
		if err != nil {
			t.Fatal(err)
		}
		kept, err := service.Data().OutgoingTo(context.Background(), appsHear, 200)
		if err != nil {
			t.Fatal(err)
		}
		return len(waits) + len(kept)
	}

	held.Store(true)
	time.Sleep(200 * time.Millisecond)
	ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": channel, "text": "Synthetic said"}), "said")
	ahead.Store(int64(2 * time.Hour))
	if told := toldOf(time.Second); told != 0 {
		t.Errorf("held, an app was told %d times", told)
	}
	if words := said(); len(words) != 0 {
		t.Errorf("held, it did %v", words)
	}
	if due() == 0 {
		t.Error("held, what the apps are to hear is gone")
	}

	held.Store(false)
	want := []string{"Synthetic channel reminder", "Synthetic scheduled", "Synthetic workflow", "status"}
	for until := time.Now().Add(10 * time.Second); !slices.Equal(said(), want) && time.Now().Before(until); {
		time.Sleep(50 * time.Millisecond)
	}
	if told := toldOf(time.Second); told != 1 {
		t.Errorf("going on, an app was told %d times", told)
	}
	if words := said(); !slices.Equal(words, want) {
		t.Errorf("going on, it did %v", words)
	}
}

// TestWorkHeldBetweenServers: held, a server tells none it shares a channel with
// what was said there, and once it may again, tells each once and in order.
func TestWorkHeldBetweenServers(t *testing.T) {
	looks := heldLook
	heldLook = 40 * time.Millisecond
	t.Cleanup(func() { heldLook = looks })
	held := atomic.Bool{}
	s := newSharingChecked(t, "plans", func(checks *account.Checks) { checks.WorkHeld = held.Load })
	s.share()
	before := s.post("Synthetic before")
	eventually(t, "what was said before", func() bool { return s.found(true, before) != nil })
	held.Store(true)
	first, second := s.post("Synthetic first"), s.post("Synthetic second")
	time.Sleep(1500 * time.Millisecond)
	if s.found(true, first) != nil || s.found(true, second) != nil {
		t.Error("held, it told the other server")
	}
	if s.waiting() == 0 {
		t.Error("held, what was to be told is gone")
	}
	held.Store(false)
	eventually(t, "what was said meanwhile", func() bool { return s.found(true, first) != nil && s.found(true, second) != nil })
	count := 0
	for _, one := range s.onB("conversations.history", map[string]string{"channel": s.channel})["messages"].([]any) {
		if text, _ := one.(map[string]any)["text"].(string); strings.HasPrefix(text, "Synthetic") {
			count++
		}
	}
	if count != 3 {
		t.Errorf("the other server has %d of 3", count)
	}
}

// TestWorkHeldLinesClosed: held, it keeps no bridge's line, where the server
// that does the work has its own, and opens them again once it may.
func TestWorkHeldLinesClosed(t *testing.T) {
	there, slack, _ := listServer(t)
	filesFor(slack)
	held := atomic.Bool{}
	here, service, _ := listServerChecked(t, func(checks *account.Checks) { checks.WorkHeld = held.Load })
	filesFor(service)
	line := httptest.NewServer(there)
	t.Cleanup(line.Close)
	service.web.bridges.base = line.URL + "/messenger/api/"
	const admin = "admin00000000001"
	app := ok(t, call(t, there, admin, "apps.manifest.create", map[string]string{"manifest": manifestText(bridgeApp)}), "make the app")["app_id"].(string)
	bot := ok(t, call(t, there, admin, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	own := ok(t, call(t, there, admin, "apps.tokens.create", map[string]string{"app_id": app}), "its own token")["app_token"].(string)
	plans := channelOf(t, there, admin, "plans")
	ok(t, call(t, here, admin, "bridges.connect", map[string]string{"bot_token": bot, "app_token": own}), "connect")
	channel := ok(t, call(t, here, admin, "bridges.add", map[string]string{"slack_channel": plans}), "add")["bridges"].([]any)[0].(map[string]any)["channel"].(string)
	lines := func() int {
		service.web.bridges.mu.Lock()
		defer service.web.bridges.mu.Unlock()
		return len(service.web.bridges.lines)
	}
	says := func(routes http.Handler, channel, text string) bool {
		return strings.Contains(fmt.Sprint(ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": channel}), "history")["messages"]), text)
	}
	until(t, "the line", func() bool { return lines() == 1 })
	time.Sleep(500 * time.Millisecond)
	ok(t, call(t, there, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "Synthetic before"}), "said there")
	until(t, "what was said there", func() bool { return says(here, channel, "Synthetic before") })
	held.Store(true)
	until(t, "the line closed", func() bool { return lines() == 0 })
	time.Sleep(300 * time.Millisecond)
	ok(t, call(t, there, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "Synthetic meanwhile"}), "said there")
	time.Sleep(time.Second)
	if says(here, channel, "Synthetic meanwhile") {
		t.Error("held, it hears Slack")
	}
	held.Store(false)
	until(t, "the line open again", func() bool { return lines() == 1 })
	until(t, "what was missed", func() bool { return says(here, channel, "Synthetic meanwhile") })
}
