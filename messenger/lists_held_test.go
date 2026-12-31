package messenger

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// heldPlace is a workspace whose channel a legal hold covers, with a clock the
// tests of what it keeps move.
type heldPlace struct {
	t       *testing.T
	routes  http.Handler
	service *Service
	ids     map[string]string
	channel string
	hold    string
	at      time.Time
}

func newHeldPlace(t *testing.T) *heldPlace {
	t.Helper()
	place := &heldPlace{t: t, at: time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)}
	place.routes, place.service, place.ids = listServer(t)
	place.service.web.now = func() time.Time { return place.at }
	place.channel = place.ask(versionsAdmin, "conversations.create", map[string]string{"name": "case"})["channel"].(map[string]any)["id"].(string)
	place.ask(versionsAdmin, "conversations.invite", map[string]string{"channel": place.channel, "users": place.ids[versionsMember]})
	place.hold = place.ask(versionsAdmin, "admin.legalHolds.create", map[string]string{"name": "Case", "channels": place.channel})["hold_id"].(string)
	return place
}

func (place *heldPlace) ask(who, method string, args map[string]string) map[string]any {
	place.t.Helper()
	return ok(place.t, call(place.t, place.routes, who, method, args), method)
}

func (place *heldPlace) count(query string, args ...any) (many int) {
	place.t.Helper()
	if err := place.service.Data().DB().QueryRowContext(place.t.Context(), query, args...).Scan(&many); err != nil {
		place.t.Fatal(err)
	}
	return many
}

// gathered is a file of the export of everything the admin has.
func (place *heldPlace) gathered(name string, into any) {
	place.t.Helper()
	link := place.ask(versionsAdmin, "admin.discovery.create", map[string]string{"users": place.ids[versionsAdmin]})["export"].(map[string]any)["download_url"].(string)
	response := httptest.NewRecorder()
	place.routes.ServeHTTP(response, httptest.NewRequest(http.MethodGet, link, nil))
	body := response.Body.String()
	archive, err := zip.NewReader(strings.NewReader(body), int64(len(body)))
	if err != nil {
		place.t.Fatal(response.Code, err)
	}
	file, err := archive.Open(name)
	if err != nil {
		place.t.Fatal(err)
	}
	defer file.Close()
	raw, err := io.ReadAll(file)
	if err == nil {
		err = json.Unmarshal(raw, into)
	}
	if err != nil {
		place.t.Fatal(err)
	}
}

// told writes a time as the minutes since a list was made, and a person as who they are.
func (place *heldPlace) told(begun time.Time, at int64, by string) string {
	for who, id := range place.ids {
		if id == by {
			by = strings.TrimRight(who, "0123456789")
		}
	}
	return fmt.Sprintf("%s by %s", time.Unix(at, 0).Sub(begun), by)
}

type gatheredList struct {
	ID     string `json:"id"`
	Before []struct {
		Title  string `json:"title"`
		Schema []struct {
			Name string `json:"name"`
		} `json:"schema"`
		Until int64  `json:"until"`
		By    string `json:"by"`
	} `json:"said_before"`
	Items []struct {
		Fields []gatheredField `json:"fields"`
		Before []struct {
			Fields []gatheredField `json:"fields"`
			Until  int64           `json:"until"`
			By     string          `json:"by"`
		} `json:"said_before"`
		Deleted   bool   `json:"is_deleted"`
		DeletedAt int64  `json:"date_deleted"`
		DeletedBy string `json:"deleted_by"`
	} `json:"items"`
}

type gatheredField struct {
	Text  *string `json:"text"`
	Value any     `json:"value"`
}

// lines is a list of an export told in a few words, an item a line.
func (place *heldPlace) lines(begun time.Time, list string) string {
	place.t.Helper()
	lists, told := []gatheredList{}, strings.Builder{}
	place.gathered("lists.json", &lists)
	words := func(fields []gatheredField) string {
		said := []string{}
		for _, field := range fields {
			if field.Text != nil {
				said = append(said, *field.Text)
			} else {
				said = append(said, fmt.Sprint(field.Value))
			}
		}
		return strings.Join(said, " ")
	}
	for _, one := range lists {
		if one.ID != list {
			continue
		}
		for _, was := range one.Before {
			names := []string{}
			for _, column := range was.Schema {
				names = append(names, column.Name)
			}
			fmt.Fprintf(&told, "list < %s%s until %s\n", was.Title, strings.Join(names, ","), place.told(begun, was.Until, was.By))
		}
		for _, item := range one.Items {
			told.WriteString(words(item.Fields))
			for _, was := range item.Before {
				fmt.Fprintf(&told, " < %s until %s", words(was.Fields), place.told(begun, was.Until, was.By))
			}
			if item.Deleted {
				fmt.Fprintf(&told, ", deleted %s", place.told(begun, item.DeletedAt, item.DeletedBy))
			}
			told.WriteString("\n")
		}
	}
	return told.String()
}

// What is changed in a list and deleted from it while a legal hold covers it is
// in the export of the case, with who did it and when — past the day it can be
// put back in, the account of whoever deleted it gone and the list deleted —,
// for that export alone; what no hold covers goes, and all of it once the hold
// is released.
func TestAHeldListKeepsWhatIsTakenFromIt(t *testing.T) {
	place := newHeldPlace(t)
	begun, lists, items := place.at, map[string]string{}, map[string][]string{}
	column := func(list, name string) string {
		for _, column := range place.ask(versionsAdmin, "slackLists.info", map[string]string{"list_id": list})["list"].(map[string]any)["list_metadata"].(map[string]any)["schema"].([]any) {
			if column.(map[string]any)["name"] == name {
				return column.(map[string]any)["id"].(string)
			}
		}
		return ""
	}
	for _, name := range []string{"held", "free"} {
		list := place.ask(versionsAdmin, "slackLists.import", map[string]string{"name": name, "csv": "Task,Count,Note\nWrite,1,a\nRead,2,b\nRest,3,c\n"})["list_id"].(string)
		lists[name] = list
		place.ask(versionsAdmin, "slackLists.access.set", map[string]string{"list_id": list, "access_level": "write", "user_ids": place.ids[versionsMember]})
		if name == "held" {
			place.ask(versionsAdmin, "slackLists.access.set", map[string]string{"list_id": list, "access_level": "write", "channel_ids": place.channel})
		}
		for _, item := range place.ask(versionsAdmin, "slackLists.items.list", map[string]string{"list_id": list, "bare": "true"})["items"].([]any) {
			items[name] = append(items[name], item.(map[string]any)["id"].(string))
		}
	}
	// each does the same to both lists.
	each := func(after time.Duration, does func(name, list string)) {
		place.at = begun.Add(after)
		for name, list := range lists {
			does(name, list)
		}
	}
	set := func(who string, item, value int) func(string, string) {
		return func(name, list string) {
			place.ask(who, "slackLists.items.update", map[string]string{"list_id": list, "cells": asJSON(t, []map[string]any{{"row_id": items[name][item], "column_id": column(list, "Count"), "number": []int{value}}})})
		}
	}
	remove := func(who string, item int) func(string, string) {
		return func(name, list string) {
			place.ask(who, "slackLists.items.delete", map[string]string{"list_id": list, "id": items[name][item]})
		}
	}
	each(1*time.Minute, set(versionsMember, 0, 10))
	each(1*time.Minute+5*time.Second, set(versionsAdmin, 0, 11))
	each(1*time.Minute+9*time.Second, set(versionsAdmin, 0, 12))
	each(2*time.Minute, remove(versionsAdmin, 1))
	each(3*time.Minute, set(versionsMember, 2, 30))
	each(3*time.Minute+5*time.Second, remove(versionsMember, 2))
	each(4*time.Minute, func(name, list string) {
		// One that came and went within a minute.
		made := place.ask(versionsAdmin, "slackLists.items.create", map[string]string{"list_id": list, "initial_fields": asJSON(t, []map[string]any{{"column_id": column(list, "Count"), "number": []int{7}}})})["item"].(map[string]any)["id"].(string)
		items[name] = append(items[name], made)
		set(versionsAdmin, 3, 8)(name, list)
		remove(versionsAdmin, 3)(name, list)
	})
	each(5*time.Minute, func(name, list string) {
		place.ask(versionsAdmin, "slackLists.columns.edit", map[string]string{"list_id": list, "operation": "delete", "column": asJSON(t, map[string]any{"id": column(list, "Note")})})
	})
	each(6*time.Minute, func(name, list string) {
		place.ask(versionsAdmin, "slackLists.update", map[string]string{"id": list, "name": "Renamed"})
	})
	want := func(name string) string {
		return "list < Task,Count,Note until 5m0s by admin\nlist < " + name + " until 6m0s by admin\n" +
			"Write 12 < 1 until 1m0s by member < 10 until 1m5s by admin < 11 until 1m9s by admin < a until 5m0s by admin\n" +
			"Read 2 b, deleted 2m0s by admin\n" +
			"Rest 30 c < 3 until 3m0s by member, deleted 3m5s by member\n" +
			"8 < 7 until 4m0s by admin, deleted 4m0s by admin\n"
	}
	for name, list := range lists {
		if got := place.lines(begun, list); got != want(name) {
			t.Errorf("%s, that day:\n%swant\n%s", name, got, want(name))
		}
	}

	// Past the day: nobody puts back what they deleted, in either.
	gone := func(name string) int {
		return place.count(`SELECT count(*) FROM list_items_gone WHERE list = (SELECT pk FROM files WHERE id = ?)`, lists[name])
	}
	each(25*time.Hour, func(name, list string) {
		if said := call(t, place.routes, versionsMember, "slackLists.items.restore", map[string]string{"list_id": list, "ids": items[name][2]}); said["error"] != "row_not_found" {
			t.Errorf("%s: put back past the day: %v", name, said)
		}
	})
	place.service.web.forgetSent(t.Context())
	if held, free := gone("held"), gone("free"); held != 3 || free != 0 {
		t.Fatalf("past the day %d deleted items of the held list are kept and %d of the other, want 3 and 0", held, free)
	}
	if got := place.lines(begun, lists["held"]); got != want("held") {
		t.Errorf("past the day:\n%swant\n%s", got, want("held"))
	}

	// Back to the first version, which has what was deleted; and deleted again.
	each(26*time.Hour, func(name, list string) {
		versions := place.ask(versionsMember, "slackLists.versions.list", map[string]string{"list_id": list})["versions"].([]any)
		place.ask(versionsMember, "slackLists.versions.restore", map[string]string{"list_id": list, "version": fmt.Sprint(versions[len(versions)-1].(map[string]any)["version"])})
	})
	for name, list := range lists {
		if many := len(place.ask(versionsMember, "slackLists.items.list", map[string]string{"list_id": list, "bare": "true"})["items"].([]any)); many != 3 {
			t.Errorf("%s: %d items back, want 3", name, many)
		}
	}
	each(27*time.Hour, remove(versionsMember, 2))
	if held, free := gone("held"), gone("free"); held != 4 || free != 1 {
		t.Errorf("deleted again, %d are kept of the held list and %d of the other, want 4 and 1", held, free)
	}
	rest := func() string {
		for _, line := range strings.Split(place.lines(begun, lists["held"]), "\n") {
			if strings.HasPrefix(line, "Rest ") {
				return line
			}
		}
		return ""
	}
	if got := rest(); !strings.HasPrefix(got, "Rest 3 c < 3 until 3m0s by member") || !strings.HasSuffix(got, "deleted 27h0m0s by member") {
		t.Errorf("deleted again: %s", got)
	}

	// The account of whoever deleted it gone, and the list deleted.
	if err := place.service.Data().Depart(t.Context(), versionsMember, "Someone", "", place.at); err != nil {
		t.Fatal(err)
	}
	if held, free := gone("held"), gone("free"); held != 4 || free != 0 {
		t.Errorf("their account gone, %d are kept of the held list and %d of the other, want 4 and 0", held, free)
	}
	for _, list := range lists {
		place.ask(versionsAdmin, "slackLists.delete", map[string]string{"list_id": list})
	}
	place.at = begun.Add(60 * time.Hour)
	place.service.web.forgetSent(t.Context())
	place.service.web.keepRules(t.Context())
	if got := rest(); gone("held") != 4 || !strings.HasSuffix(got, "deleted 27h0m0s by member") {
		t.Errorf("the list deleted: %d, %s", gone("held"), got)
	}

	place.ask(versionsAdmin, "admin.legalHolds.release", map[string]string{"hold_id": place.hold})
	place.service.web.keepRules(t.Context())
	place.service.web.forgetSent(t.Context())
	if left := place.count(`SELECT (SELECT count(*) FROM list_items_gone) + (SELECT count(*) FROM list_versions) + (SELECT count(*) FROM lists)`); left != 0 {
		t.Errorf("released, %d are kept still", left)
	}
}

// An item of a held list deleted, back with a version and deleted again is kept
// from both times, the first out of reach of whoever deleted it: the ID it is
// kept under puts nothing back, though it is told.
func TestWhatAHoldPutAsideIsPutBackByNoID(t *testing.T) {
	place := newHeldPlace(t)
	list := place.ask(versionsAdmin, "slackLists.import", map[string]string{"name": "held", "csv": "Task\nWrite\nRead\n"})["list_id"].(string)
	place.ask(versionsAdmin, "slackLists.access.set", map[string]string{"list_id": list, "access_level": "write", "channel_ids": place.channel})
	item := place.ask(versionsAdmin, "slackLists.items.list", map[string]string{"list_id": list, "bare": "true"})["items"].([]any)[0].(map[string]any)["id"].(string)
	then := func(who, method string, args map[string]string) map[string]any {
		place.at = place.at.Add(time.Minute)
		args["list_id"] = list
		return place.ask(who, method, args)
	}
	then(versionsMember, "slackLists.items.delete", map[string]string{"id": item})
	versions := then(versionsAdmin, "slackLists.versions.list", map[string]string{})["versions"].([]any)
	then(versionsAdmin, "slackLists.versions.restore", map[string]string{"version": fmt.Sprint(versions[len(versions)-1].(map[string]any)["version"])})
	then(versionsMember, "slackLists.items.delete", map[string]string{"id": item})
	var aside string
	if err := place.service.Data().DB().QueryRowContext(t.Context(), `SELECT id FROM list_items_gone WHERE id != ?`, item).Scan(&aside); err != nil {
		t.Fatal(err)
	}
	if said := call(t, place.routes, versionsMember, "slackLists.items.restore", map[string]string{"list_id": list, "ids": aside}); said["error"] != "row_not_found" {
		t.Errorf("%s was put back: %v", aside, said)
	}
	if kept := place.count(`SELECT count(*) FROM list_items_gone`); kept != 2 {
		t.Errorf("%d are kept, want 2", kept)
	}
	then(versionsMember, "slackLists.items.restore", map[string]string{"ids": item})
}

// A list a legal hold covers keeps every version, for the export alone: its
// history has as many as one no hold covers, and reads the same ones. Once the
// hold is released it keeps no more than that.
// What is changed within one second is told once, in the order it was: a version
// of the list made between two changes is of neither's before.
func TestChangesOfOneSecondAreToldAsTheyCame(t *testing.T) {
	place := newHeldPlace(t)
	list := place.ask(versionsAdmin, "slackLists.create", map[string]string{"name": "Sums", "schema": `[{"key":"name","name":"Name","type":"text","is_primary_column":true}]`})["list_id"].(string)
	place.ask(versionsAdmin, "slackLists.access.set", map[string]string{"list_id": list, "access_level": "write", "channel_ids": place.channel})
	column := place.ask(versionsAdmin, "slackLists.info", map[string]string{"list_id": list})["list"].(map[string]any)["list_metadata"].(map[string]any)["schema"].([]any)[0].(map[string]any)["id"].(string)
	cell := func(row, words string) string {
		one := map[string]any{"column_id": column, "rich_text": []any{map[string]any{"type": "rich_text", "elements": []any{map[string]any{"type": "rich_text_section", "elements": []any{map[string]any{"type": "text", "text": words}}}}}}}
		if row != "" {
			one["row_id"] = row
		}
		return asJSON(t, []any{one})
	}
	item := func(words string) string {
		return place.ask(versionsAdmin, "slackLists.items.create", map[string]string{"list_id": list, "initial_fields": cell("", words)})["item"].(map[string]any)["id"].(string)
	}
	set := func(who, row, words string) {
		place.ask(who, "slackLists.items.update", map[string]string{"list_id": list, "cells": cell(row, words)})
	}
	begun := place.at
	sum, other := item("first"), item("other")
	place.ask(versionsMember, "slackLists.items.delete", map[string]string{"list_id": list, "id": other})
	set(versionsAdmin, sum, "second")
	place.at = begun.Add(time.Minute)
	set(versionsMember, sum, "third")
	set(versionsAdmin, sum, "second")
	set(versionsMember, sum, "last")
	want := "last < first until 0s by admin < second until 1m0s by member < third until 1m0s by admin < second until 1m0s by member\nother, deleted 0s by member\n"
	if got := place.lines(begun, list); got != want {
		t.Errorf("got\n%swant\n%s", got, want)
	}
}

func TestAHeldListsHistoryReadsAsAnyOther(t *testing.T) {
	place := newHeldPlace(t)
	begun := place.at
	history := map[string]string{}
	for _, name := range []string{"held", "free"} {
		list := place.ask(versionsAdmin, "slackLists.import", map[string]string{"name": name, "csv": "Task,Count\nWrite,1\n"})["list_id"].(string)
		if name == "held" {
			place.ask(versionsAdmin, "slackLists.access.set", map[string]string{"list_id": list, "access_level": "read", "channel_ids": place.channel})
		}
		about := place.ask(versionsAdmin, "slackLists.info", map[string]string{"list_id": list})["list"].(map[string]any)["list_metadata"].(map[string]any)["schema"].([]any)
		item := place.ask(versionsAdmin, "slackLists.items.list", map[string]string{"list_id": list, "bare": "true"})["items"].([]any)[0].(map[string]any)["id"].(string)
		set := func(value int) {
			place.ask(versionsAdmin, "slackLists.items.update", map[string]string{"list_id": list, "cells": asJSON(t, []map[string]any{{"row_id": item, "column_id": about[1].(map[string]any)["id"], "number": []int{value}}})})
		}
		place.at = begun.Add(time.Minute)
		set(2)
		// A version a minute since: 2,998 as the first is, then one more edit.
		if _, err := place.service.Data().DB().ExecContext(t.Context(), `WITH RECURSIVE n(v) AS (SELECT 2 UNION ALL SELECT v + 1 FROM n WHERE v < 2999)
			INSERT INTO list_versions (list, version, state, title, edited_by, began_at, edited_at)
			SELECT o.list, v, o.state, o.title, o.edited_by, o.began_at + 60 * v, o.edited_at + 60 * v FROM n, list_versions AS o
				WHERE o.version = 1 AND o.list = (SELECT pk FROM files WHERE id = ?)`, list); err != nil {
			t.Fatal(err)
		}
		if _, err := place.service.Data().DB().ExecContext(t.Context(), `UPDATE lists SET whole = 2999, edited_at = edited_at + 60 * 2999 WHERE file = (SELECT pk FROM files WHERE id = ?)`, list); err != nil {
			t.Fatal(err)
		}
		place.at = begun.Add(3001 * time.Minute)
		set(3)
		cursor, seen := "", []string{}
		for {
			page := place.ask(versionsAdmin, "slackLists.versions.list", map[string]string{"list_id": list, "limit": "200", "cursor": cursor})
			for _, version := range page["versions"].([]any) {
				seen = append(seen, fmt.Sprint(version.(map[string]any)["version"]))
			}
			if cursor = page["response_metadata"].(map[string]any)["next_cursor"].(string); cursor == "" {
				break
			}
		}
		history[name] = strings.Join(seen, " ")
		if len(seen) > 2050 {
			t.Errorf("%s: its history has %d versions", name, len(seen))
		}
		for _, version := range []string{"2", "700"} {
			if said := call(t, place.routes, versionsAdmin, "slackLists.versions.get", map[string]string{"list_id": list, "version": version}); said["error"] != "version_not_found" {
				t.Errorf("%s: version %s, out of its history: %v", name, version, said["ok"])
			}
			if said := call(t, place.routes, versionsAdmin, "slackLists.versions.restore", map[string]string{"list_id": list, "version": version}); said["error"] != "version_not_found" {
				t.Errorf("%s: version %s, out of its history, restored: %v", name, version, said["ok"])
			}
		}
		place.at = begun
	}
	if history["held"] != history["free"] {
		t.Errorf("the held list's history reads otherwise than the other's:\n%s\n%s", history["held"], history["free"])
	}
	versions := func(name string) int {
		return place.count(`SELECT count(*) FROM list_versions WHERE list = (SELECT pk FROM files WHERE title = ? AND filetype = 'list')`, name)
	}
	if held, free := versions("held"), versions("free"); held < 3000 || free > 2050 {
		t.Errorf("%d versions of the held list are kept and %d of the other", held, free)
	}
	place.at = begun.Add(3002 * time.Minute)
	place.ask(versionsAdmin, "admin.legalHolds.release", map[string]string{"hold_id": place.hold})
	place.service.web.keepRules(t.Context())
	if held, free := versions("held"), versions("free"); held != free {
		t.Errorf("released, %d versions of it are kept and %d of the other", held, free)
	}
}

// What a canvas said before it was changed is in the export of a case, with
// who changed it and when: its words and its title.
func TestTheExportSaysWhatACanvasSaidBefore(t *testing.T) {
	place := newHeldPlace(t)
	begun := place.at
	canvas := place.ask(versionsAdmin, "canvases.create", map[string]string{"title": "Refund", "channel_id": place.channel, "document_content": asJSON(t, map[string]any{"type": "markdown", "markdown": "No refund is owed."})})["canvas_id"].(string)
	say := func(who string, after time.Duration, change map[string]any) {
		place.at = begun.Add(after)
		place.ask(who, "canvases.edit", map[string]string{"canvas_id": canvas, "changes": asJSON(t, []any{change})})
	}
	replacing := func(said string) map[string]any {
		return map[string]any{"operation": "replace", "document_content": map[string]any{"type": "markdown", "markdown": said}}
	}
	say(versionsMember, 1*time.Minute, replacing("A refund is owed."))
	say(versionsAdmin, 2*time.Minute, replacing("Ask the lawyers."))
	say(versionsAdmin, 3*time.Minute, map[string]any{"operation": "rename", "title_content": map[string]any{"type": "markdown", "markdown": "Closed"}})
	type words struct {
		Markdown string `json:"markdown"`
	}
	var canvases []struct {
		Title   string `json:"title"`
		Content words  `json:"document_content"`
		Before  []struct {
			Title   string `json:"title"`
			Content *words `json:"document_content"`
			Until   int64  `json:"until"`
			By      string `json:"by"`
		} `json:"said_before"`
	}
	place.gathered("canvases.json", &canvases)
	told := ""
	for _, one := range canvases {
		told += one.Title + ": " + strings.TrimSpace(one.Content.Markdown) + "\n"
		for _, was := range one.Before {
			said := was.Title
			if was.Content != nil {
				said += strings.TrimSpace(was.Content.Markdown)
			}
			told += said + " until " + place.told(begun, was.Until, was.By) + "\n"
		}
	}
	if want := "Closed: Ask the lawyers.\nNo refund is owed. until 1m0s by member\nA refund is owed. until 2m0s by admin\nRefund until 3m0s by admin\n"; told != want {
		t.Errorf("the export says\n%swant\n%s", told, want)
	}
}
