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

// Someone in two workspaces is known to other organizations one way, whichever
// channel they meet them in: as both of theirs let them be, not as the first.
func TestKnownOutsideAsEachOfTheirWorkspacesLets(t *testing.T) {
	for name, narrow := range map[string]int{"the first lets less": 0, "the second lets less": 1} {
		t.Run(name, func(t *testing.T) {
			s := newSharing(t, "names")
			s.share()
			who := s.onB("auth.test", nil)
			teams := []string{who["team_id"].(string), ok(t, s.onBAsAdmin("admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"}), "a second")["team"].(string)}
			ok(t, s.onBAsAdmin("admin.users.assign", map[string]string{"team_id": teams[1], "user_id": who["user_id"].(string)}), "in the second")
			s.onB("users.profile.set", map[string]string{"profile": `{"display_name":"Called Mo","title":"Planner","pronouns":"they"}`})
			set := func(team int, settings string) {
				t.Helper()
				ok(t, s.onBAsAdmin("admin.settings.set", map[string]string{"team_id": teams[team], "settings": settings}), "settings")
			}
			seen := func(what, called, title, pronouns string) {
				t.Helper()
				told := s.onB("users.profile.outside", nil)["profile"].(map[string]any)
				for field, wanted := range map[string]string{"display_name": called, "title": title, "pronouns": pronouns} {
					if got, _ := told[field].(string); got != wanted {
						t.Errorf("%s: %s is said to be %q, not %q", what, field, got, wanted)
					}
				}
				eventually(t, what+", there", func() bool {
					for _, one := range s.onA("users.list", map[string]string{"include_external": "true"})["members"].([]any) {
						if person := one.(map[string]any); person["is_external"] == true {
							profile := person["profile"].(map[string]any)
							there, _ := profile["display_name"].(string)
							work, _ := profile["title"].(string)
							return there == called && work == title
						}
					}
					return false
				})
			}
			set(1-narrow, `{"slack_connect_profile":"standard","allow_display_pronouns":true}`)
			seen("where one of theirs lets their work details out", "", "", "")
			set(narrow, `{"slack_connect_profile":"standard","allow_display_pronouns":false}`)
			seen("where both do, and one shows no pronouns", "Called Mo", "Planner", "")
			set(narrow, `{"allow_display_pronouns":true}`)
			seen("where both show them", "Called Mo", "Planner", "they")
			set(narrow, `{"slack_connect_profile":""}`)
			seen("where one lets them out no more", "", "", "")
		})
	}
}
