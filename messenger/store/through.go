package store

import (
	"database/sql"
	"encoding/json"
	"errors"
)

// Through is the app a call that writes was made by, by its token: which, and
// what that was granted.
type Through struct {
	App string
	// Place is the workspace it is installed in, or its organization.
	Place string
	// Scopes are what a token for a person was granted, and BotScopes its bot's.
	Scopes, BotScopes []string
}

// Through is the file as an app's call writes in it: whatever its writes leave
// in the audit log says which app did it.
func (store *Store) Through(app Through) *Store {
	view := *store
	view.through = &app
	return &view
}

// throughApp is that app as the audit log keeps it beside a record — as the
// Audit Logs API says one, by what it is called then —, "" for a write that is
// no app's.
func (w *Writer) throughApp() (string, error) {
	by := w.store.through
	if by == nil {
		return "", nil
	}
	var name, creator string
	err := w.row(`SELECT a.name, ifnull(u.id, '') FROM apps AS a LEFT JOIN users AS u ON u.pk = a.created_by WHERE a.id = ?`, by.App).Scan(&name, &creator)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	named := func(scopes []string) []string { return append([]string{}, scopes...) }
	said, err := json.Marshal(map[string]any{"id": by.App, "name": name, "scopes": named(by.Scopes), "scopes_bot": named(by.BotScopes), "creator": creator, "team": by.Place})
	return string(said), err
}
