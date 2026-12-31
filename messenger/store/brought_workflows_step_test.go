package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// Of the bots brought over before this step one that signed what it wrote with
// a workflow's ID is a workflow's; an app's stays one, and so do a person and a
// workflow's bot here, which is told by itself.
func TestBroughtWorkflowsKnownByWhatTheySigned(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	at := time.Unix(1_800_000_000, 0)
	var place Workspace
	var flow, app, other, person User
	if err := store.Write(ctx, func(w *Writer) error {
		org, err := w.Organization("Synthetic", at)
		if err != nil {
			return err
		}
		if place.ID, err = w.Workspace(org, "Synthetic Team", "synthetic-team", at); err != nil {
			return err
		}
		place.Org = org
		if person, err = w.Person("viewer000000001", at); err != nil {
			return err
		}
		if err := w.JoinWorkspace(place.ID, person.PK, "member", at); err != nil {
			return err
		}
		if flow, err = w.ImportedUser(org, "U0FLOW", "Requests", "", "", true, at); err != nil {
			return err
		}
		if app, err = w.ImportedUser(org, "U0APP", "Build", "", "", true, at); err != nil {
			return err
		}
		if other, err = w.ImportedUser(org, "U0OTHER", "Other", "", "", true, at); err != nil {
			return err
		}
		open, err := w.Conversation(Conversation{Kind: "public", Org: org, Workspaces: []string{place.ID}, Name: "open", CreatedBy: person.PK, At: at, Members: []int64{person.PK}})
		if err != nil {
			return err
		}
		for bot, user := range map[string]User{"Wf0OURS": flow, "B01BUILD": app, "WF0OTHER": other} {
			if _, err := w.Post(Message{Conversation: open.PK, User: user.PK, Bot: bot, Subtype: "bot_message", Text: "said", At: at}); err != nil {
				return err
			}
		}
		if _, err := w.exec(`ALTER TABLE users DROP COLUMN workflow`); err != nil {
			return err
		}
		if _, err := w.exec(stepBroughtWorkflows); err != nil {
			return err
		}
		return w.BroughtWorkflow(person.PK)
	}); err != nil {
		t.Fatal(err)
	}
	for user, want := range map[string]bool{flow.ID: true, app.ID: false, other.ID: false, person.ID: false} {
		found, err := store.PersonByID(ctx, place, user)
		if err != nil {
			t.Fatal(err)
		}
		if found.IsWorkflow(place.Org) != want {
			t.Errorf("%s (%s) a workflow's: %v", user, found.RealName, !want)
		}
	}
}
