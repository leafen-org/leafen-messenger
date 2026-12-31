package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"leafen.org/leafen/internal/searchengine"
)

// What was said and kept before this step is found by the words a search reads
// otherwise than the index did, and a canvas by its words; what was said, and
// what has nothing more to keep, stays as it was.
func TestSearchFindsWhatWasKeptBefore(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	at := time.Unix(1_800_000_000, 0)
	texts := map[string]string{"404호": "제404호 자리", "abc": "ＡＢＣ 자리", "мой": "мой стол", "plain": "a plain line"}
	var viewer User
	var canvas File
	if err := store.Write(ctx, func(w *Writer) error {
		org, err := w.Organization("Synthetic", at)
		if err != nil {
			return err
		}
		workspace, err := w.Workspace(org, "Synthetic Team", "synthetic-team", at)
		if err != nil {
			return err
		}
		if viewer, err = w.Person("viewer000000001", at); err != nil {
			return err
		}
		if err := w.JoinWorkspace(workspace, viewer.PK, "member", at); err != nil {
			return err
		}
		open, err := w.Conversation(Conversation{Kind: "public", Org: org, Workspaces: []string{workspace}, Name: "open", CreatedBy: viewer.PK, At: at, Members: []int64{viewer.PK}})
		if err != nil {
			return err
		}
		for _, text := range texts {
			if _, err := w.Post(Message{Conversation: open.PK, User: viewer.PK, Text: text, At: at}); err != nil {
				return err
			}
			if _, err := w.exec(`UPDATE messages SET search_terms = ? WHERE text = ?`, searchengine.Grams(searchengine.Fold(text)), text); err != nil {
				return err
			}
		}
		if canvas, err = w.NewCanvas("F0CANVAS0001", viewer.PK, org, "Notes", 0, []byte{0}, "spring budget", at); err != nil {
			return err
		}
		_, err = w.exec(`UPDATE files SET search_terms = '' WHERE pk = ?`, canvas.PK)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	found := func() (messages, canvases int) {
		for word, text := range texts {
			page, err := store.SearchPage(ctx, viewer.PK, Query{Words: []string{word}, Limit: 10, Order: SearchRecent})
			if err != nil {
				t.Fatal(err)
			}
			if len(page.Messages) == 1 && page.Messages[0].Text == text {
				messages++
			}
		}
		page, err := store.Files(ctx, FileQuery{Viewer: viewer.PK, Org: canvas.Org, Words: []string{"budget"}})
		if err != nil {
			t.Fatal(err)
		}
		return messages, len(page.Files)
	}
	if messages, canvases := found(); messages != 1 || canvases != 0 {
		t.Fatalf("before: %d messages and %d canvases are found", messages, canvases)
	}
	if err := store.Write(ctx, func(w *Writer) error {
		_, err := w.exec(stepSearchFolded)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if messages, canvases := found(); messages != len(texts) || canvases != 1 {
		t.Errorf("after: %d of %d messages and %d canvases are found", messages, len(texts), canvases)
	}
}
