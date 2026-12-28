package store

import (
	"testing"
	"time"
)

// TestRecordsFromBeforePlaces reads an audit log written before a record said
// which workspace it is of: what was done while the organization had one
// workspace is that one's, and what was done since is no single workspace's.
func TestRecordsFromBeforePlaces(t *testing.T) {
	store, first, _, _, at := talk(t)
	ctx := t.Context()
	second := ""
	if err := store.Write(ctx, func(w *Writer) error {
		var err error
		if second, err = w.Workspace(first.Org, "Second", "second", at.Add(time.Hour)); err != nil {
			return err
		}
		for id, when := range map[string]time.Time{"alone": at.Add(time.Minute), "beside": at.Add(2 * time.Hour)} {
			if _, err := w.exec(`INSERT INTO audit_events (org, event_id, action, created_at) VALUES (?, ?, 'channel_created', ?)`, first.Org, id, when.Unix()); err != nil {
				return err
			}
		}
		return w.Audit(first.Org, Audited{ID: "said", Action: "channel_created", Actor: "{}", Entity: "{}", Details: "{}", Place: second, At: at.Add(3 * time.Hour).Unix()})
	}); err != nil {
		t.Fatal(err)
	}
	for _, ask := range []struct{ place, want string }{{"", "said beside alone "}, {first.ID, "alone "}, {second, "said "}} {
		list, _, err := store.AuditedLike(ctx, first.Org, AuditAsk{Place: ask.place, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, one := range list {
			got += one.ID + " "
		}
		if got != ask.want {
			t.Errorf("of %q: %q, not %q", ask.place, got, ask.want)
		}
	}
}
