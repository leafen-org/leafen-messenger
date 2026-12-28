package messenger

import (
	"database/sql"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"
)

// versionedList is a list of tasks for the tests of its history: a clock they
// move, and what they ask of it as someone.
type versionedList struct {
	t    *testing.T
	list string
	at   time.Time
	db   *sql.DB
	ask  func(who, method string, args map[string]string) map[string]any
	// refused is what a call that must not go through is refused as.
	refused func(who, method string, args map[string]string) string
}

const (
	versionsAdmin  = "admin00000000001"
	versionsMember = "member0000000002"
)

func newVersionedList(t *testing.T, csv string) *versionedList {
	t.Helper()
	routes, service, ids := listServer(t)
	kept := &versionedList{t: t, db: service.Data().DB(), at: time.Date(2026, 12, 26, 21, 29, 10, 0, time.UTC)}
	service.web.now = func() time.Time { return kept.at }
	kept.ask = func(who, method string, args map[string]string) map[string]any {
		t.Helper()
		if kept.list != "" {
			args["list_id"] = kept.list
		}
		return ok(t, call(t, routes, who, method, args), method)
	}
	kept.refused = func(who, method string, args map[string]string) string {
		args["list_id"] = kept.list
		said, _ := call(t, routes, who, method, args)["error"].(string)
		return said
	}
	kept.list = kept.ask(versionsAdmin, "slackLists.import", map[string]string{"name": "Plan", "csv": csv})["list_id"].(string)
	kept.ask(versionsAdmin, "slackLists.access.set", map[string]string{"access_level": "write", "user_ids": ids[versionsMember]})
	return kept
}

func (kept *versionedList) items() []map[string]any {
	kept.t.Helper()
	items := []map[string]any{}
	for _, item := range kept.ask(versionsAdmin, "slackLists.items.list", map[string]string{"bare": "true", "limit": "1000"})["items"].([]any) {
		items = append(items, item.(map[string]any))
	}
	return items
}

func (kept *versionedList) versions() []map[string]any {
	kept.t.Helper()
	versions, cursor := []map[string]any{}, ""
	for {
		page := kept.ask(versionsAdmin, "slackLists.versions.list", map[string]string{"cursor": cursor, "limit": "7"})
		for _, version := range page["versions"].([]any) {
			versions = append(versions, version.(map[string]any))
		}
		if cursor = page["response_metadata"].(map[string]any)["next_cursor"].(string); cursor == "" {
			return versions
		}
	}
}

func (kept *versionedList) column(name string) string {
	kept.t.Helper()
	list := kept.ask(versionsAdmin, "slackLists.info", map[string]string{})["list"].(map[string]any)["list_metadata"].(map[string]any)
	for _, column := range list["schema"].([]any) {
		if column.(map[string]any)["name"] == name {
			return column.(map[string]any)["id"].(string)
		}
	}
	return ""
}

func (kept *versionedList) set(who, item, column string, value int) {
	kept.t.Helper()
	kept.ask(who, "slackLists.items.update", map[string]string{"cells": asJSON(kept.t, []map[string]any{{"row_id": item, "column_id": column, "number": []int{value}}})})
}

// said is each item's name and number as items read say them.
func (kept *versionedList) said(items any, count string) string {
	said := ""
	list, ok := items.([]map[string]any)
	if !ok {
		for _, item := range items.([]any) {
			list = append(list, item.(map[string]any))
		}
	}
	for _, item := range list {
		said += fmt.Sprint(item["id"], item["cells"].(map[string]any)[count], " ")
	}
	return said
}

func (kept *versionedList) stood(version any, count string) string {
	kept.t.Helper()
	return kept.said(kept.ask(versionsAdmin, "slackLists.versions.get", map[string]string{"version": fmt.Sprint(version)})["items"], count)
}

// TestListVersionsByMinuteAndPerson keeps a version of each minute a list is
// edited in and of each person who edits it then, none with another's in it, and
// goes back to one a minute old.
func TestListVersionsByMinuteAndPerson(t *testing.T) {
	kept := newVersionedList(t, "Task,Count\nWrite,1\nRead,2\n")
	count, first, second := kept.column("Count"), kept.items()[0]["id"].(string), kept.items()[1]["id"].(string)
	begun := kept.said(kept.items(), count)
	kept.at = kept.at.Add(time.Minute)
	kept.set(versionsAdmin, first, count, 10)
	kept.at = kept.at.Add(5 * time.Second)
	kept.set(versionsAdmin, second, count, 20)
	mine := kept.said(kept.items(), count)
	kept.at = kept.at.Add(5 * time.Second)
	kept.set(versionsMember, first, count, 11)
	theirs := kept.said(kept.items(), count)
	kept.at = kept.at.Add(time.Minute)
	kept.ask(versionsAdmin, "slackLists.items.delete", map[string]string{"id": first})

	versions := kept.versions()
	if len(versions) != 4 {
		t.Fatalf("versions: %v", versions)
	}
	if versions[1]["user"] == versions[2]["user"] {
		t.Errorf("two people's edits in a minute are one's: %v", versions)
	}
	for at, want := range map[int]string{3: begun, 2: mine, 1: theirs} {
		if got := kept.stood(versions[at]["version"], count); got != want {
			t.Errorf("version %v: %s, want %s", versions[at]["version"], got, want)
		}
	}
	// Back to the first minute, in the minute of the last edit: what stood is kept too.
	stood := kept.said(kept.items(), count)
	kept.ask(versionsAdmin, "slackLists.versions.restore", map[string]string{"version": fmt.Sprint(versions[2]["version"])})
	if got := kept.said(kept.items(), count); got != mine {
		t.Fatalf("restored: %s, want %s", got, mine)
	}
	versions = kept.versions()
	if got := kept.stood(versions[1]["version"], count); len(versions) != 5 || got != stood {
		t.Errorf("before it was put back: %d versions, %s, want %s", len(versions), got, stood)
	}
}

// TestListPutBackKeepsItsItems puts back a list whose field was deleted: the
// field and its cells come back, and an item that was there all along keeps
// what was changed in it.
func TestListPutBackKeepsItsItems(t *testing.T) {
	kept := newVersionedList(t, "Task,Count\nWrite,1\nRead,2\n")
	count, first := kept.column("Count"), kept.items()[0]["id"].(string)
	kept.at = kept.at.Add(time.Minute)
	kept.set(versionsMember, first, count, 5)
	before := kept.said(kept.items(), count)
	kept.at = kept.at.Add(time.Minute)
	kept.ask(versionsAdmin, "slackLists.items.create", map[string]string{"initial_fields": "[]"})
	kept.ask(versionsAdmin, "slackLists.columns.edit", map[string]string{"operation": "delete", "column": asJSON(t, map[string]any{"id": count})})
	if kept.column("Count") != "" {
		t.Fatal("the field is there still")
	}
	kept.ask(versionsAdmin, "slackLists.versions.restore", map[string]string{"version": fmt.Sprint(kept.versions()[1]["version"])})
	if got := kept.said(kept.items(), count); got != before || kept.column("Count") != count {
		t.Fatalf("restored: %s, want %s", got, before)
	}
	changes := kept.ask(versionsAdmin, "slackLists.items.history", map[string]string{"id": first})["changes"].([]any)
	if len(changes) < 2 {
		t.Errorf("what was changed in the item is forgotten: %v", changes)
	}
}

// TestListVersionsRead has each of a long history's versions read as the list
// stood then, whether it was kept whole or by what it changed.
func TestListVersionsRead(t *testing.T) {
	csv := "Task,Count\n"
	for at := range 40 {
		csv += fmt.Sprintf("Task %d,%d\n", at, at)
	}
	kept := newVersionedList(t, csv)
	count, random := kept.column("Count"), rand.New(rand.NewPCG(1, 2))
	stood := []string{kept.said(kept.items(), count)}
	for at := range 60 {
		kept.at = kept.at.Add(time.Minute)
		items := kept.items()
		one := items[random.IntN(len(items))]["id"].(string)
		switch at % 5 {
		case 0:
			kept.ask(versionsAdmin, "slackLists.items.create", map[string]string{"initial_fields": asJSON(t, []map[string]any{{"column_id": count, "number": []int{at}}})})
		case 1:
			kept.ask(versionsAdmin, "slackLists.items.delete", map[string]string{"id": one})
		case 2:
			kept.ask(versionsAdmin, "slackLists.items.move", map[string]string{"id": one, "after": items[0]["id"].(string)})
		default:
			kept.set(versionsAdmin, one, count, 1000+at)
		}
		stood = append(stood, kept.said(kept.items(), count))
	}
	versions := kept.versions()
	if len(versions) != len(stood) {
		t.Fatalf("%d versions, want %d", len(versions), len(stood))
	}
	for at, want := range stood {
		if got := kept.stood(versions[len(versions)-1-at]["version"], count); got != want {
			t.Errorf("version %d: %s\nwant %s", at+1, got, want)
		}
	}
}
