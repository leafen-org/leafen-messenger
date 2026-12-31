package messenger

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// TestDirectoryFields has the fields the company's directory fills say what
// it sends of a person where they are on, off at first, and nothing of
// someone who was never one of the organization's; and a workspace may have
// as many fields of its own as before there were more to start with.
func TestDirectoryFields(t *testing.T) {
	const admin, member = "admin00000000001", "member0000000002"
	place := account.Place{Department: "Sales", UserType: "Contractor", WorkPhone: "02-000-0001", MobilePhone: "010-0000-0002", AlternateEmail: "member@private.test"}
	routes, service, ids := listServerChecked(t, func(checks *account.Checks) {
		checks.Accounts = func(_ context.Context, wanted account.AccountsWanted) ([]account.Account, error) {
			found := []account.Account{}
			for _, id := range wanted.IDs {
				if id == member {
					found = append(found, account.Account{UserID: id, Place: place})
				}
			}
			return found, nil
		}
	})
	fields := func() []any {
		return ok(t, call(t, routes, admin, "team.profile.get", nil), "the fields")["profile"].(map[string]any)["fields"].([]any)
	}
	said := func() map[string]string {
		t.Helper()
		values, _ := ok(t, call(t, routes, admin, "users.profile.get", map[string]string{"user": ids[member]}), "a profile")["profile"].(map[string]any)["fields"].(map[string]any)
		read := map[string]string{}
		for _, one := range fields() {
			field := one.(map[string]any)
			if value, has := values[field["id"].(string)].(map[string]any); has {
				read[field["standard"].(string)] = value["value"].(string)
			}
		}
		return read
	}
	if got := said(); len(got) != 0 {
		t.Fatalf("said while off: %v", got)
	}
	wanted := map[string]string{"employee_type": "Contractor", "alternate_email": "member@private.test", "work_phone": "02-000-0001", "mobile_phone": "010-0000-0002"}
	asked := []map[string]any{}
	for _, one := range fields() {
		field := one.(map[string]any)
		if wanted[field["standard"].(string)] != "" {
			field["is_hidden"] = false
		}
		asked = append(asked, field)
	}
	for at := range mostProfileFields {
		asked = append(asked, map[string]any{"label": fmt.Sprintf("Own %d", at), "type": "text"})
	}
	written, _ := json.Marshal(asked)
	ok(t, call(t, routes, admin, "team.profile.set", map[string]string{"fields": string(written)}), "the four on, and fifty of its own")
	if got := said(); fmt.Sprint(got) != fmt.Sprint(wanted) {
		t.Fatalf("said %v, want %v", got, wanted)
	}
	one, _ := json.Marshal(append(asked, map[string]any{"label": "One more", "type": "text"}))
	if got := call(t, routes, admin, "team.profile.set", map[string]string{"fields": string(one)}); got["error"] != "invalid_fields" {
		t.Fatalf("one more than fifty: %v", got["error"])
	}

	// An organization of someone else's on the server, its fields on.
	var other string
	if err := service.Data().Write(t.Context(), func(w *store.Writer) (err error) {
		other, err = w.Organization("Other", time.Now())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	theirs, err := service.Data().ProfileFields(t.Context(), other)
	if err != nil {
		t.Fatal(err)
	}
	for at := range theirs {
		theirs[at].Hidden = false
	}
	if err := service.Data().Write(t.Context(), func(w *store.Writer) error { return w.SetProfileFields(other, theirs, time.Now()) }); err != nil {
		t.Fatal(err)
	}
	me := caller{data: service.Data(), workspace: store.Workspace{Org: other}}
	person, err := service.Data().PersonByID(t.Context(), me.workspace, ids[member])
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]store.ProfileValue{}
	if err := service.web.directoryValues(t.Context(), me, person, values); err != nil || len(values) != 0 {
		t.Fatalf("told to an organization they are not of: %v (%v)", values, err)
	}
}
