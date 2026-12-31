package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// People of two servers may open the same direct message, or group of them,
// before either server hears of the other's: each then has it by an ID of its
// own, kept by itself. Every server that shares it goes by the same one of the
// two, the one that comes first (comesBefore), however often and in whichever
// order it hears of them. The other IDs lead to it too.

// stepOpenings keeps every ID a conversation was opened by, once another
// server opened it too, or alone: which server did (NULL for this one), and
// whether that server settles such a conversation by the same rule. The one it
// goes by is the conversation's own ID. openings_coming are the servers that
// opened it and gave way to this one, whose messages of before are still to
// come: those older than before (0 for none yet), newest first, came of which
// this one didn't have.
const stepOpenings = `
CREATE TABLE conversation_openings (
	id TEXT PRIMARY KEY,
	conversation INTEGER NOT NULL REFERENCES conversations(pk) ON DELETE CASCADE,
	server TEXT,
	settles INTEGER NOT NULL DEFAULT 0
) STRICT, WITHOUT ROWID;
CREATE INDEX conversation_openings_conversation ON conversation_openings(conversation);

CREATE TABLE openings_coming (
	conversation INTEGER NOT NULL REFERENCES conversations(pk) ON DELETE CASCADE,
	server TEXT NOT NULL,
	before INTEGER NOT NULL DEFAULT 0,
	came INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (conversation, server)
) STRICT, WITHOUT ROWID;
`

// Opening is a conversation as a server opened it: by which ID, on which
// server ("" for this one), and whether that server settles one opened twice
// as this one does.
type Opening struct {
	ID, Server string
	Settles    bool
}

// comesBefore is the order every server that settles them puts openings in:
// one of a server that settles them before one of a server that doesn't, which
// would go over to any other told it; then by their IDs, then by their servers.
// self is this server's ID.
func (one Opening) comesBefore(other Opening, self string) bool {
	if one.Settles != other.Settles {
		return one.Settles
	}
	if one.ID != other.ID {
		return one.ID < other.ID
	}
	named := func(server string) string {
		if server == "" {
			return self
		}
		return server
	}
	return named(one.Server) < named(other.Server)
}

// Settled is a conversation once another server's opening of it was heard.
type Settled struct {
	Made
	// Before is what it went by here, none where it wasn't here; Now is what it
	// goes by.
	Before, Now Opening
}

// Moved says the conversation was here, and goes by another opening now.
func (settled Settled) Moved() bool {
	return settled.There && (settled.Before.ID != settled.Now.ID || settled.Before.Server != settled.Now.Server)
}

// ErrAnotherConversation is an opening told by an ID that is another
// conversation's here.
var ErrAnotherConversation = errors.New("messenger store: the ID is another conversation's")

// openingNow is the opening a conversation goes by.
func (w *Writer) openingNow(conversation int64) (Opening, error) {
	var now Opening
	err := w.row(`SELECT c.id, ifnull(c.host_server, ''), ifnull(o.settles, c.host_server IS NULL) FROM conversations AS c
		LEFT JOIN conversation_openings AS o ON o.id = c.id AND o.conversation = c.pk AND ifnull(o.server, '') = ifnull(c.host_server, '')
		WHERE c.pk = ?`, conversation).Scan(&now.ID, &now.Server, &now.Settles)
	return now, err
}

func (w *Writer) keepOpening(conversation int64, one Opening) error {
	_, err := w.exec(`INSERT INTO conversation_openings (id, conversation, server, settles) VALUES (?, ?, nullif(?, ''), ?)
		ON CONFLICT (id) DO UPDATE SET conversation = excluded.conversation, server = excluded.server, settles = excluded.settles`,
		one.ID, conversation, one.Server, one.Settles)
	return err
}

// OpenedElsewhere hears that another server opened a direct message or a group
// of some people: made here as that server's where they have none, else going
// by whichever opening comes first. A server that says it opened another since
// goes by that one, and what it said before no more.
func (w *Writer) OpenedElsewhere(told Opening, self string, conversation Conversation) (Settled, error) {
	settled := Settled{Now: told}
	owner, err := w.ConversationNumber(told.ID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return settled, err
	}
	there, err := w.Between(conversation.Org, conversation.Kind, conversation.Members)
	if err != nil {
		return settled, err
	}
	if there == "" && owner != 0 {
		return settled, ErrAnotherConversation
	}
	if settled.Made, err = w.Conversation(conversation); err != nil {
		return settled, err
	}
	if owner != 0 && owner != settled.PK {
		return settled, ErrAnotherConversation
	}
	settled.Before = Opening{ID: settled.ID}
	if settled.There {
		if settled.Before, err = w.openingNow(settled.PK); err != nil {
			return settled, err
		}
		goes := told.comesBefore(settled.Before, self)
		if told.Server == settled.Before.Server && told.ID != settled.Before.ID {
			heard := false
			if err := w.row(`SELECT EXISTS (SELECT 1 FROM conversation_openings WHERE id = ? AND conversation = ? AND server = ?)`,
				told.ID, settled.PK, told.Server).Scan(&heard); err != nil {
				return settled, err
			}
			goes = !heard
		}
		if !goes {
			settled.Now = settled.Before
			if told.ID == settled.Before.ID {
				return settled, nil
			}
			return settled, w.keepOpening(settled.PK, told)
		}
		if err := w.keepOpening(settled.PK, settled.Before); err != nil {
			return settled, err
		}
	}
	if err := w.keepOpening(settled.PK, told); err != nil {
		return settled, err
	}
	settled.ID = told.ID
	if _, err := w.exec(`UPDATE conversations SET id = ?, host_server = ? WHERE pk = ?`, told.ID, told.Server, settled.PK); err != nil {
		return settled, err
	}
	// A server that kept it before shares it as anyone in it does.
	_, err = w.exec(`UPDATE connect_invites SET status = 'revoked', decided_at = ? WHERE conversation = ? AND direction = 'incoming' AND status = 'approved' AND server != ?`,
		conversation.At.Unix(), settled.PK, told.Server)
	return settled, err
}

// SharesAlso keeps a conversation shared with a server, in the direction its
// keeper is in, where no invitation says so yet.
func (w *Writer) SharesAlso(one ConnectInvite) error {
	var shared bool
	if err := w.row(`SELECT EXISTS (SELECT 1 FROM connect_invites WHERE conversation = ? AND server = ? AND direction = ? AND status = 'approved')`,
		one.Conversation, one.Server, one.Direction).Scan(&shared); err != nil || shared {
		return err
	}
	return w.AddConnectInvite(one)
}

// goesBy is the ID a conversation goes by, by another it was opened by;
// ErrNotFound for none.
func (store *Store) goesBy(ctx context.Context, id string) (pk int64, now string, err error) {
	err = store.db.QueryRowContext(ctx, `SELECT c.pk, c.id FROM conversation_openings AS o JOIN conversations AS c ON c.pk = o.conversation AND c.id != o.id
		WHERE o.id = ?`, id).Scan(&pk, &now)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return pk, now, err
}

// OpenedBy says whether a server opened a conversation by an ID, which it
// may go by no more.
func (store *Store) OpenedBy(ctx context.Context, conversation int64, id, server string) (bool, error) {
	var did bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM conversation_openings WHERE id = ? AND conversation = ? AND server = ?)`,
		id, conversation, server).Scan(&did)
	return did, err
}

// unkept says a conversation (c) was opened here, and since given to another
// server without either having settled which of the two keeps it: both servers
// opened it at once, before one settled that, and each has it as the other's.
const unkept = `c.host_server IS NOT NULL AND c.kind IN ('im', 'mpim') AND c.archived_at IS NULL
	AND EXISTS (SELECT 1 FROM connect_invites WHERE conversation = c.pk AND direction = 'outgoing' AND status = 'approved')
	AND NOT EXISTS (SELECT 1 FROM conversation_openings WHERE conversation = c.pk)`

// Unkept are the conversations here that no server may keep.
func (store *Store) Unkept(ctx context.Context) ([]int64, error) {
	return store.numbers(ctx, `SELECT c.pk FROM conversations AS c WHERE `+unkept)
}

// MayBeUnkept says whether a conversation is one of them.
func (store *Store) MayBeUnkept(ctx context.Context, conversation int64) (bool, error) {
	var may bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM conversations AS c WHERE c.pk = ? AND `+unkept+`)`, conversation).Scan(&may)
	return may, err
}

// KeepHere has this server keep a conversation the one that was to keeps not;
// false where it is that one's no more.
func (w *Writer) KeepHere(conversation int64, server string, at time.Time) (bool, error) {
	changed, err := w.exec(`UPDATE conversations SET host_server = NULL WHERE pk = ? AND host_server = ? AND NOT EXISTS (SELECT 1 FROM conversation_openings WHERE conversation = pk)`,
		conversation, server)
	if err != nil {
		return false, err
	}
	if count, err := changed.RowsAffected(); err != nil || count == 0 {
		return false, err
	}
	if _, err := w.exec(`UPDATE connect_invites SET status = 'revoked', decided_at = ? WHERE conversation = ? AND direction = 'incoming' AND status = 'approved'`,
		at.Unix(), conversation); err != nil {
		return false, err
	}
	return true, w.KeptThere(conversation)
}

// KeptThere notes that a conversation is kept by the server it is kept by here.
func (w *Writer) KeptThere(conversation int64) error {
	now, err := w.openingNow(conversation)
	if err != nil {
		return err
	}
	return w.keepOpening(conversation, now)
}

// OpenedAmong are whom a direct message or a group was opened among, whoever
// has gone out of it since, and by whom.
func (store *Store) OpenedAmong(ctx context.Context, conversation int64) (people []int64, by int64, err error) {
	var set string
	err = store.db.QueryRowContext(ctx, `SELECT coalesce((SELECT json_array(low, high) FROM dm_pairs WHERE conversation = c.pk),
		(SELECT fingerprint FROM mpim_sets WHERE conversation = c.pk), '[]'), ifnull(c.created_by, 0) FROM conversations AS c WHERE c.pk = ?`, conversation).Scan(&set, &by)
	if err != nil {
		return nil, 0, err
	}
	return people, by, json.Unmarshal([]byte(set), &people)
}

// ComesFrom has what a server that gave way kept of a conversation come, from
// its newest, as Fill does.
func (w *Writer) ComesFrom(conversation int64, server string) error {
	_, err := w.exec(`INSERT INTO openings_coming (conversation, server) VALUES (?, ?) ON CONFLICT DO UPDATE SET before = `+comingAnew+`, came = 0`, conversation, server)
	return err
}

// CameTo says how far a server's messages of a conversation came from where
// they were, as Filled does, and how many of them this one didn't have.
func (w *Writer) CameTo(conversation int64, server string, was, before int64, came int) error {
	if before == 0 {
		_, err := w.exec(`DELETE FROM openings_coming WHERE conversation = ? AND server = ? AND before = ?`, conversation, server, was)
		return err
	}
	_, err := w.exec(`UPDATE openings_coming SET before = ?, came = came + ? WHERE conversation = ? AND server = ? AND before = ?`, before, came, conversation, server, was)
	return err
}

// Coming is what of a conversation is still to come from a server that gave
// way, as FilledTo says it, and how many this one didn't have came so far.
func (store *Store) Coming(ctx context.Context, conversation int64, server string) (before int64, came int, coming bool, err error) {
	err = store.db.QueryRowContext(ctx, `SELECT before, came FROM openings_coming WHERE conversation = ? AND server = ?`, conversation, server).Scan(&before, &came)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, false, nil
	}
	return before, came, err == nil, err
}

// GaveWay is a server that gave way in a conversation.
type GaveWay struct {
	Conversation int64
	Server       string
}

// AllComing are the servers whose messages are still to come.
func (store *Store) AllComing(ctx context.Context) ([]GaveWay, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT conversation, server FROM openings_coming`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []GaveWay{}
	for rows.Next() {
		var one GaveWay
		if err := rows.Scan(&one.Conversation, &one.Server); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}
