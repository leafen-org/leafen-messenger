package messenger

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// What someone is shown of their own profile as another organization sees it is what
// that one's server is told, whichever the workspace lets out.
func TestOwnProfileAsSeenOutsideIsWhatIsTold(t *testing.T) {
	s := newSharing(t, "seen-outside")
	s.share()
	s.onA("users.profile.set", map[string]string{"profile": `{"title":"Synthetic lead","pronouns":"they/them","name_pronunciation":"AY-duh","status_text":"Synthetic lunch","status_emoji":":bread:","phone":"555","display_name":"Ada","start_date":"2026-01-02"}`})
	s.onA("users.prefs.set", map[string]string{"name": "tz", "value": "Asia/Seoul"})
	// Both workspaces show all a profile has, so what isn't there wasn't told.
	for at, email := range map[string]string{s.atA: "ada@a.test", s.atB: "ada@b.test"} {
		ok(t, callAt(t, at, lineAdmin, email, "admin.settings.set",
			map[string]string{"settings": `{"display_email_addresses":"everyone","allow_display_pronouns":true,"display_phone_numbers":true}`}), "what is shown, on "+at)
	}
	hello := s.post("Synthetic hello")
	eventually(t, "A's administrator is known to B", func() bool { return s.found(true, hello) != nil })
	ada := s.found(true, hello)["user"].(string)
	for _, let := range []struct {
		out  string
		want bool
	}{{"", false}, {"standard", true}} {
		s.onA("admin.settings.set", map[string]string{"settings": `{"slack_connect_profile":"` + let.out + `"}`})
		seen := s.onA("users.profile.outside", nil)["profile"].(map[string]any)
		// Their server is asked, or has told it already.
		var told map[string]any
		fields := []string{"title", "pronouns", "name_pronunciation", "status_text", "status_emoji"}
		eventually(t, "what is let out as "+let.out+" is on B as it is seen here", func() bool {
			s.b.web.profiles.again(userPK(t, s.b, ada))
			told = s.onB("users.profile.get", map[string]string{"user": ada})["profile"].(map[string]any)
			return !slices.ContainsFunc(fields, func(field string) bool { return wordOfAny(seen[field]) != wordOfAny(told[field]) })
		})
		for _, field := range []string{"title", "name_pronunciation", "status_text"} {
			if (wordOfAny(seen[field]) != "") != let.want {
				t.Errorf("letting out %q, %s is seen as %q", let.out, field, seen[field])
			}
		}
		// And everything else: what one is shown of oneself is there, and what isn't, as an address
		// however the workspace shows it to its own, isn't.
		there := s.onB("users.info", map[string]string{"user": ada})["user"].(map[string]any)
		for _, field := range []string{"real_name", "display_name", "title", "pronouns", "name_pronunciation", "status_text", "status_text_canonical", "status_emoji", "tz", "email", "phone", "start_date"} {
			held := wordOfAny(told[field])
			if field == "tz" {
				held = wordOfAny(there[field])
			}
			if t.Logf("letting out %q: %s is seen as %q, and there is %q", let.out, field, wordOfAny(seen[field]), held); wordOfAny(seen[field]) != held {
				t.Errorf("letting out %q, %s is seen as %q and is %q there", let.out, field, wordOfAny(seen[field]), held)
			}
		}
		if wordOfAny(seen["real_name"]) == "" || seen["email"] != nil || seen["phone"] != nil {
			t.Errorf("letting out %q: %v", let.out, seen)
		}
	}
	// Whatever a server is told is said to the person too: a field told and not in the answer would be let out unseen.
	data := s.a.Data()
	workspace, _ := s.a.web.personWorkspace(t.Context(), data, s.onA("auth.test", nil)["user_id"].(string))
	person, err := data.PersonByID(t.Context(), workspace, s.onA("auth.test", nil)["user_id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	shown, err := outsideShown(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	answers := map[string]bool{"photo": true, contactPref: true}
	kind := reflect.TypeFor[profileOutsideWire]()
	for at := range kind.NumField() {
		answers[strings.Split(kind.Field(at).Tag.Get("json"), ",")[0]] = true
	}
	for field := range s.a.web.profileOutside(t.Context(), data, shown, person) {
		if !answers[field] {
			t.Errorf("another server is told %s, and the person isn't", field)
		}
	}
}

func wordOfAny(value any) string {
	said, _ := value.(string)
	return said
}

func userPK(t *testing.T, service *Service, id string) int64 {
	t.Helper()
	pk, _, err := service.Data().UserPK(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return pk
}
