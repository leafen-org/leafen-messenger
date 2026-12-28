package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// What waits on the administrators here before a channel is shared: a
// member's invitation not sent yet (requested), or one another
// organization's person took whose organization is let in once it is approved
// (accepted). While one waits, the lines of the messenger's bot that told of
// it are kept with it, beside who took it.

// connectWaits is whether an invitation (i) waits so.
const connectWaits = `i.direction = 'outgoing' AND (i.requested = 1 AND i.status = 'pending' OR i.status = 'accepted')`

// copyWaits is whether a conversation (c) is a copy of another server's
// channel whose host has let nobody here in yet: taken, not approved.
const copyWaits = `c.host_server IS NOT NULL AND EXISTS (SELECT 1 FROM connect_invites WHERE conversation = c.pk AND direction = 'incoming' AND status = 'accepted')
		AND NOT EXISTS (SELECT 1 FROM connect_invites WHERE conversation = c.pk AND direction = 'incoming' AND status = 'approved')`

// Waits says whether an invitation waits on the administrators here.
func (one ConnectInvite) Waits() bool {
	return one.Direction == "outgoing" && (one.Requested == 1 && one.Status == "pending" || one.Status == "accepted")
}

// cardsKey holds the lines that told of an invitation in what is kept of who
// took it (accepting).
const cardsKey = "cards"

// KeepConnectCards notes the lines that told of an invitation that waits;
// one decided meanwhile keeps none (ErrMoved).
func (w *Writer) KeepConnectCards(id string, cards []RequestCard) error {
	return w.changeAccepting(id, true, func(kept map[string]json.RawMessage) error {
		raw, err := json.Marshal(append([]RequestCard{}, cards...))
		kept[cardsKey] = raw
		return err
	})
}

// TakeConnectCards takes the lines that told of an invitation off it, as it
// waits no more.
func (w *Writer) TakeConnectCards(id string) ([]RequestCard, error) {
	cards := []RequestCard{}
	return cards, w.changeAccepting(id, false, func(kept map[string]json.RawMessage) error {
		raw := kept[cardsKey]
		delete(kept, cardsKey)
		if raw == nil {
			return nil
		}
		return json.Unmarshal(raw, &cards)
	})
}

// changeAccepting changes what is kept of who took an invitation; waiting,
// only while it waits (ErrMoved).
func (w *Writer) changeAccepting(id string, waiting bool, change func(map[string]json.RawMessage) error) error {
	var said string
	var waits bool
	if err := w.tx.QueryRowContext(w.ctx, `SELECT i.accepting, `+connectWaits+` FROM connect_invites AS i WHERE i.id = ?`, id).Scan(&said, &waits); err != nil {
		return err
	}
	if waiting && !waits {
		return ErrMoved
	}
	kept := map[string]json.RawMessage{}
	if said != "" {
		if err := json.Unmarshal([]byte(said), &kept); err != nil {
			return err
		}
	}
	if err := change(kept); err != nil {
		return err
	}
	raw, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	if len(kept) == 0 {
		raw = nil
	}
	_, err = w.exec(`UPDATE connect_invites SET accepting = ? WHERE id = ?`, string(raw), id)
	return err
}

// ConnectCardsLeft takes off the lines that told of invitations that wait no
// more, decided by nobody: revoked with their link, or as their organization
// was cut off.
func (w *Writer) ConnectCardsLeft() ([]RequestCard, error) {
	rows, err := w.tx.QueryContext(w.ctx, `SELECT i.id FROM connect_invites AS i WHERE i.accepting LIKE '%"`+cardsKey+`"%' AND NOT (`+connectWaits+`)`)
	if err != nil {
		return nil, err
	}
	ended := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		ended = append(ended, id)
	}
	if err := errors.Join(rows.Close(), rows.Err()); err != nil {
		return nil, err
	}
	left := []RequestCard{}
	for _, id := range ended {
		cards, err := w.TakeConnectCards(id)
		if err != nil {
			return nil, err
		}
		left = append(left, cards...)
	}
	return left, nil
}

// ConnectWaiting are the invitations another server's people took that wait
// here, of a server ("" for any) or a conversation (0 for any).
func (store *Store) ConnectWaiting(ctx context.Context, server string, conversation int64) ([]ConnectInvite, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+connectInviteColumns+` FROM connect_invites WHERE direction = 'outgoing' AND status = 'accepted' AND server IS NOT NULL
		AND (?1 = '' OR server = ?1) AND (?2 = 0 OR conversation = ?2) ORDER BY created_at, id`, server, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []ConnectInvite{}
	for rows.Next() {
		one, err := scanConnectInvite(rows)
		if err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// CopiesLeft are the copies of a server's channels that stand here though no
// invitation they were taken by does: they waited on an approval as their
// organization was cut off.
func (store *Store) CopiesLeft(ctx context.Context, server string) ([]int64, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT c.pk FROM conversations AS c WHERE c.host_server = ? AND c.kind IN ('public', 'private') AND c.archived_at IS NULL
		AND NOT EXISTS (SELECT 1 FROM connect_invites WHERE conversation = c.pk AND direction = 'incoming' AND status IN ('accepted', 'approved'))`, server)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []int64{}
	for rows.Next() {
		var pk int64
		if err := rows.Scan(&pk); err != nil {
			return nil, err
		}
		found = append(found, pk)
	}
	return found, rows.Err()
}

// EndConnectWaiting ends an invitation that waits, its channel gone.
func (w *Writer) EndConnectWaiting(id string, at time.Time) error {
	return moved(w.exec(`UPDATE connect_invites AS i SET accepting = `+keptShared+`, status = 'revoked', decided_at = ? WHERE i.id = ? AND `+connectWaits, at.Unix(), id))
}
