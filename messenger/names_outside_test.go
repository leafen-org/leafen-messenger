package messenger

import "testing"

// Another organization knows someone by their real name, whatever they are
// called here, unless their workspace tells it what they are called.
func TestNamedOutsideAsTheirWorkspaceSays(t *testing.T) {
	s := newSharing(t, "names")
	s.share()
	real := s.onB("users.info", map[string]string{"user": s.onB("auth.test", nil)["user_id"].(string)})["user"].(map[string]any)["profile"].(map[string]any)["real_name"].(string)
	known := func() (string, string) {
		for _, one := range s.onA("users.list", map[string]string{"include_external": "true"})["members"].([]any) {
			if person := one.(map[string]any); person["is_external"] == true {
				profile := person["profile"].(map[string]any)
				called, _ := profile["display_name"].(string)
				return profile["real_name"].(string), called
			}
		}
		return "", ""
	}
	says := func(text string) {
		t.Helper()
		ts := s.onB("chat.postMessage", map[string]string{"channel": s.channel, "text": text})["ts"].(string)
		eventually(t, text, func() bool { return s.found(false, ts) != nil })
	}
	s.onB("users.profile.set", map[string]string{"name": "display_name", "value": "Called Mo"})
	says("Synthetic, once called something")
	if name, _ := known(); name != real {
		t.Fatalf("on A they are %q, not %q", name, real)
	}
	team := s.onB("team.info", nil)["team"].(map[string]any)["id"].(string)
	ok(t, s.onBAsAdmin("admin.settings.set", map[string]string{"team_id": team, "settings": `{"slack_connect_profile":"standard"}`}), "tell more")
	says("Synthetic, told more")
	eventually(t, "called so on A, their name as it was", func() bool {
		name, called := known()
		return name == real && called == "Called Mo"
	})
}
