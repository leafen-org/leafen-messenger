package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
)

// Who and what a record of something done names (Audit), as they are at the
// write that does it: whoever writes one often has no more than their numbers.

// AuditedPerson is someone as a record names them in an organization, and
// whether they are in it as a guest.
type AuditedPerson struct {
	ID, Name, Email string
	Guest           bool
}

// auditedName is what someone is called in an organization (its profiles p of the users u), "" where nothing says.
const auditedName = `coalesce(nullif(p.display_name, ''), nullif(p.real_name, ''), u.tomb_name, '')`

// AuditedPerson finds someone for a record.
func (w *Writer) AuditedPerson(org string, user int64) (AuditedPerson, error) {
	person := AuditedPerson{}
	err := w.row(`SELECT u.id, `+auditedName+`, ifnull(p.email, ''),
			EXISTS (SELECT 1 FROM workspace_members AS wm JOIN workspaces AS ws ON ws.id = wm.workspace
				WHERE wm.user = u.pk AND ws.org = ?1 AND wm.left_at IS NULL AND wm.role IN ('multi_channel_guest', 'single_channel_guest'))
		FROM users AS u LEFT JOIN profiles AS p ON p.user = u.pk AND p.org = ?1 WHERE u.pk = ?2`, org, user).
		Scan(&person.ID, &person.Name, &person.Email, &person.Guest)
	return person, err
}

// AuditedPeople finds those records name by their IDs alone, by those IDs.
func (store *Store) AuditedPeople(ctx context.Context, org string, ids []string) (map[string]AuditedPerson, error) {
	asked, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT u.id, `+auditedName+`, ifnull(p.email, '')
		FROM users AS u LEFT JOIN profiles AS p ON p.user = u.pk AND p.org = ? WHERE u.id IN (SELECT value FROM json_each(?))`, org, string(asked))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	people := map[string]AuditedPerson{}
	for rows.Next() {
		one := AuditedPerson{}
		if err := rows.Scan(&one.ID, &one.Name, &one.Email); err != nil {
			return nil, err
		}
		people[one.ID] = one
	}
	return people, rows.Err()
}

// AuditedChannel is a conversation as a record names it.
type AuditedChannel struct{ ID, Org, Kind, Name string }

// AuditedChannel finds a conversation for a record.
func (w *Writer) AuditedChannel(conversation int64) (AuditedChannel, error) {
	channel := AuditedChannel{}
	err := w.row(`SELECT id, org, kind, ifnull(name, '') FROM conversations WHERE pk = ?`, conversation).Scan(&channel.ID, &channel.Org, &channel.Kind, &channel.Name)
	return channel, err
}

// AuditedThing is what a record names that may be in one workspace: a channel, or
// a file by the channels it is in.
type AuditedThing struct{ Channel, File string }

// AuditedPlace is the workspace a record of something is of: the only one the
// thing it names is in. Of a thing in several it is where it was done (from), if
// the thing is there, and of one in none where it was done; "", the
// organization's, where that isn't known either.
func (w *Writer) AuditedPlace(org, from string, thing AuditedThing) (string, error) {
	places, err := w.texts(`SELECT DISTINCT CASE WHEN c.org_wide THEN '' ELSE cw.workspace END FROM conversations AS c
		JOIN conversation_workspaces AS cw ON cw.conversation = c.pk JOIN workspaces AS ws ON ws.id = cw.workspace AND ws.org = ?1
		WHERE c.pk IN (SELECT pk FROM conversations WHERE id = ?2
			UNION SELECT s.conversation FROM file_shares AS s JOIN files AS f ON f.pk = s.file WHERE f.id = ?3
			UNION SELECT a.conversation FROM file_access AS a JOIN files AS f ON f.pk = a.file WHERE f.id = ?3 AND a.conversation IS NOT NULL)`,
		org, thing.Channel, thing.File)
	switch {
	case err != nil:
		return "", err
	case len(places) == 1 && places[0] != "":
		return places[0], nil
	case len(places) == 0 || slices.Contains(places, from) || slices.Contains(places, ""):
		return from, nil
	}
	return "", nil
}

// OnlyPlace is the workspace of an organization someone is in, "" for one in
// several or in none.
func (w *Writer) OnlyPlace(org string, user int64) (string, error) {
	var place string
	err := w.row(`SELECT CASE count(*) WHEN 1 THEN max(ws.id) ELSE '' END FROM workspace_members AS wm JOIN workspaces AS ws ON ws.id = wm.workspace
		WHERE wm.user = ? AND ws.org = ? AND wm.left_at IS NULL AND ws.deleted_at IS NULL`, user, org).Scan(&place)
	return place, err
}

// FileReach is who may open a canvas or a list, and as what: whose it is, what
// its link gives everyone, and what each person and conversation were given —
// the channel it is the own one of, to write, until anything else is said.
type FileReach struct {
	Owner    int64
	Everyone string
	Given    map[FileWhom]string
}

// FileWhom is a person or a conversation a file is given to.
type FileWhom struct{ User, Conversation int64 }

// Whom are those either of two reaches gives a file to, in one order.
func (reach FileReach) Whom(other FileReach) []FileWhom {
	all := map[FileWhom]bool{}
	for whom := range reach.Given {
		all[whom] = true
	}
	for whom := range other.Given {
		all[whom] = true
	}
	return slices.SortedFunc(maps.Keys(all), func(a, b FileWhom) int {
		return cmp.Or(cmp.Compare(a.Conversation, b.Conversation), cmp.Compare(a.User, b.User))
	})
}

// FileReach is a file's reach as it is at this write.
func (w *Writer) FileReach(file int64) (FileReach, error) {
	reach, everyone := FileReach{Given: map[FileWhom]string{}}, FileGrant{}
	if err := w.row(`SELECT ifnull(user, 0), everyone, everyone_comments FROM files WHERE pk = ?`, file).
		Scan(&reach.Owner, &everyone.Access, &everyone.Comments); err != nil {
		return reach, err
	}
	reach.Everyone = everyone.Level()
	type given struct {
		whom FileWhom
		as   FileGrant
	}
	list, err := column(w, func(rows *sql.Rows, one *given) error {
		return rows.Scan(&one.whom.User, &one.whom.Conversation, &one.as.Access, &one.as.Comments)
	}, `SELECT ifnull(user, 0), ifnull(conversation, 0), access, comments FROM file_access WHERE file = ?1
		UNION ALL SELECT 0, k.home, 'write', 0 FROM files AS k WHERE k.pk = ?1 AND k.home IS NOT NULL AND `+homeWrites, file)
	for _, one := range list {
		reach.Given[one.whom] = one.as.Level()
	}
	return reach, err
}

// GroupKept is a user group as a record tells how it changed: what it says of
// itself, whether it is on, its people and its channels (by their IDs).
type GroupKept struct {
	There, On                 bool
	Name, Handle, Description string
	Users                     []int64
	Channels                  []string
}

// GroupAsKept is a user group as it is at this write; one that isn't there yet
// is an empty one.
func (w *Writer) GroupAsKept(id string) (GroupKept, error) {
	kept := GroupKept{There: true}
	err := w.row(`SELECT name, handle, description, disabled_at IS NULL FROM usergroups WHERE id = ?`, id).Scan(&kept.Name, &kept.Handle, &kept.Description, &kept.On)
	if errors.Is(err, sql.ErrNoRows) {
		return GroupKept{}, nil
	}
	if err == nil {
		kept.Users, err = w.numbers(`SELECT user FROM usergroup_users WHERE usergroup = ? ORDER BY user`, id)
	}
	if err == nil {
		kept.Channels, err = w.texts(`SELECT v.id FROM usergroup_channels AS gc JOIN conversations AS v ON v.pk = gc.conversation WHERE gc.usergroup = ? ORDER BY v.id`, id)
	}
	return kept, err
}

// TabAt is one of a conversation's tabs, with the title of what it holds: a
// link's, what it is called there, or its address.
func (w *Writer) TabAt(conversation int64, id string) (Tab, error) {
	tab := Tab{ID: id}
	err := w.row(`SELECT t.kind, ifnull(t.target, ''), t.label, ifnull(f.title, ifnull(b.title, '')) FROM conversation_tabs AS t
		LEFT JOIN files AS f ON f.id = t.target LEFT JOIN bookmarks AS b ON t.kind = 'bookmarks' AND b.id = t.target
		WHERE t.conversation = ? AND t.id = ?`, conversation, id).Scan(&tab.Kind, &tab.Target, &tab.Label, &tab.Title)
	if errors.Is(err, sql.ErrNoRows) {
		return tab, ErrNotFound
	}
	if tab.Link() != "" {
		tab.Title = cmp.Or(tab.Label, tab.Link())
	}
	return tab, err
}

// WorkflowPeople are a workflow's managers and those chosen to start it, as
// they are at this write.
func (w *Writer) WorkflowPeople(workflow string) (managers, chosen []int64, err error) {
	if managers, err = w.numbers(`SELECT user FROM workflow_people WHERE workflow = ? AND manages ORDER BY user`, workflow); err == nil {
		chosen, err = w.numbers(`SELECT user FROM workflow_people WHERE workflow = ? AND NOT manages ORDER BY user`, workflow)
	}
	return managers, chosen, err
}

// KnownIn says whether someone is or was one of an organization's people.
func (w *Writer) KnownIn(org string, user int64) (bool, error) {
	known := false
	err := w.row(`SELECT EXISTS (SELECT 1 FROM org_members WHERE org = ? AND user = ?)`, org, user).Scan(&known)
	return known, err
}

// IsManager says whether someone looks after a channel, at this write.
func (w *Writer) IsManager(conversation, user int64) (bool, error) {
	manages := false
	err := w.row(`SELECT EXISTS (SELECT 1 FROM conversation_members WHERE conversation = ? AND user = ? AND channel_manager)`, conversation, user).Scan(&manages)
	return manages, err
}

// ServerName is what another organization's server is called, "" for one not
// known.
func (w *Writer) ServerName(id string) (string, error) {
	name := ""
	err := w.row(`SELECT name FROM remote_servers WHERE id = ?`, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return name, err
}

// AppAsked is the app a request that waits asks for.
func (w *Writer) AppAsked(workspace string, id int64) (App, error) {
	app := App{}
	err := w.row(`SELECT p.app, ifnull(a.name, '') FROM app_policies AS p LEFT JOIN apps AS a ON a.id = p.app
		WHERE p.workspace = ? AND p.id = ? AND p.status = 'requested'`, workspace, id).Scan(&app.ID, &app.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return app, ErrNotFound
	}
	return app, err
}

// NameOf is what a channel, a person, a user group or an app of an organization
// is called, by its ID; "" for one there isn't.
func (w *Writer) NameOf(org, id string) (string, error) {
	name := ""
	err := w.row(`SELECT ifnull(name, '') FROM conversations WHERE id = ?2 AND org = ?1
		UNION ALL SELECT name FROM usergroups WHERE id = ?2 AND org = ?1
		UNION ALL SELECT a.name FROM apps AS a WHERE a.id = ?2 AND (a.org = ?1 OR EXISTS (SELECT 1 FROM app_installations WHERE app = a.id AND org = ?1))
		UNION ALL SELECT coalesce(nullif(p.display_name, ''), nullif(p.real_name, ''), u.tomb_name, '') FROM users AS u
			LEFT JOIN profiles AS p ON p.user = u.pk AND p.org = ?1 WHERE u.id = ?2 LIMIT 1`, org, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return name, err
}
