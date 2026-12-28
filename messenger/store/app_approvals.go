package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// stepAppCards keeps, with a member's request for an app, the lines that told
// of it (RequestCard).
const stepAppCards = `
ALTER TABLE app_policies ADD COLUMN cards TEXT NOT NULL DEFAULT '[]';
`

// AppPolicy is what the administrators of a workspace said of an app, or a
// member's asking them for it.
type AppPolicy struct {
	ID                  int64
	Org, Workspace, App string
	// Scopes are those the app was asked, or said yes to, with.
	Scopes []string
	// Status is "requested", "approved", "restricted" or "canceled".
	Status                 string
	RequestedBy, CreatedAt int64
	Reason                 string
	DecidedBy, DecidedAt   int64
	// Cards are the lines that told of a request.
	Cards []RequestCard
}

// AskApp keeps a member's request for an app, in place of one of theirs
// that waits, and answers its ID and the lines that told of the one before.
func (w *Writer) AskApp(one AppPolicy) (int64, []RequestCard, error) {
	scopes, err := json.Marshal(append([]string{}, one.Scopes...))
	if err != nil {
		return 0, nil, err
	}
	const theirs = `workspace = ? AND app = ? AND requested_by = ? AND status = 'requested'`
	before, err := w.appRequests(theirs, one.Workspace, one.App, one.RequestedBy)
	if err != nil {
		return 0, nil, err
	}
	if _, err := w.exec(`DELETE FROM app_policies WHERE `+theirs, one.Workspace, one.App, one.RequestedBy); err != nil {
		return 0, nil, err
	}
	asked, err := w.exec(`INSERT INTO app_policies (org, workspace, app, scopes, status, requested_by, request_reason, created_at) VALUES (?, ?, ?, ?, 'requested', ?, ?, ?)`,
		one.Org, one.Workspace, one.App, string(scopes), one.RequestedBy, one.Reason, one.CreatedAt)
	if err != nil {
		return 0, nil, err
	}
	id, err := asked.LastInsertId()
	return id, cardsOf(before), err
}

// KeepAppCards notes the lines that told of a request, ErrNotFound for one
// that waits no more.
func (w *Writer) KeepAppCards(id int64, cards []RequestCard) error {
	raw, err := json.Marshal(append([]RequestCard{}, cards...))
	if err != nil {
		return err
	}
	return w.one(`UPDATE app_policies SET cards = ? WHERE id = ? AND status = 'requested'`, string(raw), id)
}

// appRequests are the requests for apps that fit, the earliest first.
func (w *Writer) appRequests(where string, args ...any) ([]AppPolicy, error) {
	rows, err := w.tx.QueryContext(w.ctx, appPolicyColumns+` WHERE `+where+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []AppPolicy{}
	for rows.Next() {
		one, err := scanAppPolicy(rows.Scan)
		if err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}

// cardsOf are the lines that told of some requests.
func cardsOf(asked []AppPolicy) []RequestCard {
	cards := []RequestCard{}
	for _, one := range asked {
		cards = append(cards, one.Cards...)
	}
	return cards
}

// DecideApp notes what the administrators say of an app from now on, in
// place of what they said before; "" is nothing, as before they said any, and
// leaves whoever asked waiting. Otherwise the requests it answers are told.
func (w *Writer) DecideApp(one AppPolicy) ([]AppPolicy, error) {
	if one.Status == "" {
		_, err := w.exec(`DELETE FROM app_policies WHERE workspace = ? AND app = ? AND status IN ('approved', 'restricted')`, one.Workspace, one.App)
		return nil, err
	}
	answered, err := w.appRequests(`workspace = ? AND app = ? AND status = 'requested'`, one.Workspace, one.App)
	if err != nil {
		return nil, err
	}
	if _, err := w.exec(`DELETE FROM app_policies WHERE workspace = ? AND app = ? AND status != 'canceled'`, one.Workspace, one.App); err != nil {
		return nil, err
	}
	scopes, err := json.Marshal(append([]string{}, one.Scopes...))
	if err != nil {
		return nil, err
	}
	var asked any
	if one.RequestedBy != 0 {
		asked = one.RequestedBy
	}
	_, err = w.exec(`INSERT INTO app_policies (org, workspace, app, scopes, status, requested_by, request_reason, decided_by, decided_at, created_at) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?9)`,
		one.Org, one.Workspace, one.App, string(scopes), one.Status, asked, one.Reason, one.DecidedBy, one.DecidedAt)
	return answered, err
}

// CancelApp takes a request back, ErrNotFound for none that waits: the lines
// that told of it.
func (w *Writer) CancelApp(workspace string, id, by int64, at time.Time) ([]RequestCard, error) {
	cards, err := w.cancelApps(by, at, `workspace = ? AND id = ?`, workspace, id)
	if err == nil && cards == nil {
		err = ErrNotFound
	}
	return cards, err
}

// EndAppRequests takes back every request for an app that is no more, in
// whichever workspace: the lines that told of them.
func (w *Writer) EndAppRequests(app string, by int64, at time.Time) ([]RequestCard, error) {
	return w.cancelApps(by, at, `app = ?`, app)
}

// cancelApps takes back the requests that wait and fit, nil for none.
func (w *Writer) cancelApps(by int64, at time.Time, where string, args ...any) ([]RequestCard, error) {
	where += ` AND status = 'requested'`
	asked, err := w.appRequests(where, args...)
	if err != nil || len(asked) == 0 {
		return nil, err
	}
	_, err = w.exec(`UPDATE app_policies SET status = 'canceled', decided_by = ?, decided_at = ? WHERE `+where, append([]any{by, at.Unix()}, args...)...)
	return cardsOf(asked), err
}

const appPolicyColumns = `SELECT id, org, ifnull(workspace, ''), app, scopes, status, ifnull(requested_by, 0), created_at,
	request_reason, ifnull(decided_by, 0), ifnull(decided_at, 0), cards FROM app_policies`

func scanAppPolicy(scan func(...any) error) (AppPolicy, error) {
	one, scopes, cards := AppPolicy{}, "", ""
	if err := scan(&one.ID, &one.Org, &one.Workspace, &one.App, &scopes, &one.Status, &one.RequestedBy, &one.CreatedAt, &one.Reason, &one.DecidedBy, &one.DecidedAt, &cards); err != nil {
		return one, err
	}
	if err := json.Unmarshal([]byte(cards), &one.Cards); err != nil {
		return one, err
	}
	if scopes == "" {
		return one, nil
	}
	return one, json.Unmarshal([]byte(scopes), &one.Scopes)
}

// AppPolicyOf is what the administrators said of an app, its Status "" when
// they said nothing.
func (store *Store) AppPolicyOf(ctx context.Context, workspace, app string) (AppPolicy, error) {
	one, err := scanAppPolicy(store.db.QueryRowContext(ctx, appPolicyColumns+` WHERE workspace = ? AND app = ? AND status IN ('approved', 'restricted') ORDER BY id DESC LIMIT 1`, workspace, app).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return AppPolicy{}, nil
	}
	return one, err
}

// AppRequest is a request that waits, ErrNotFound for none.
func (store *Store) AppRequest(ctx context.Context, workspace string, id int64) (AppPolicy, error) {
	one, err := scanAppPolicy(store.db.QueryRowContext(ctx, appPolicyColumns+` WHERE workspace = ? AND id = ? AND status = 'requested'`, workspace, id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return one, err
}

// AppRequestPlace is the workspace a request that waits is to, "" for none.
func (store *Store) AppRequestPlace(ctx context.Context, id int64) (string, error) {
	place := ""
	err := store.db.QueryRowContext(ctx, `SELECT ifnull(workspace, '') FROM app_policies WHERE id = ? AND status = 'requested'`, id).Scan(&place)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return place, err
}

// AppRequestOf is whether someone's request for an app waits.
func (store *Store) AppRequestOf(ctx context.Context, workspace, app string, user int64) (bool, error) {
	var waits bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM app_policies WHERE workspace = ? AND app = ? AND requested_by = ? AND status = 'requested')`, workspace, app, user).Scan(&waits)
	return waits, err
}

// AppPolicies are a workspace's of one status, the latest first.
func (store *Store) AppPolicies(ctx context.Context, workspace, status string, after, limit int) ([]AppPolicy, error) {
	rows, err := store.db.QueryContext(ctx, appPolicyColumns+` WHERE workspace = ? AND status = ? ORDER BY id DESC LIMIT ? OFFSET ?`, workspace, status, limit, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []AppPolicy{}
	for rows.Next() {
		one, err := scanAppPolicy(rows.Scan)
		if err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}
