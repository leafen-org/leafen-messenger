package store

import (
	"database/sql"
	"encoding/json"
)

// What a private channel started over takes from the one whose place it takes:
// all that was set on that by who may set it — who may do what there, how long
// what is said there stays, the groups it is kept to, the legal holds it is in,
// the groups whose channel it is, and who manages it. Anyone in a channel may
// start it over, so what was left behind would be let go by whoever it is on.

// Carried is a group or a legal hold that came to a new channel.
type Carried struct{ ID, Name string }

// CarriedOver is what of it is recorded, or waits for the new channel's people.
type CarriedOver struct {
	Groups, Holds []Carried
	// Managers are the old one's, by their numbers.
	Managers []int64
}

// CarryOver has a channel (to) go by what another (from) goes by, before
// anyone but its maker is let in.
func (w *Writer) CarryOver(from, to int64) (over CarriedOver, err error) {
	rules, kept := ChannelRules{}, ""
	if err := w.row(`SELECT prefs FROM conversations WHERE pk = ?`, from).Scan(&kept); err != nil {
		return over, err
	}
	// Its rules alone: what else the prefs hold is the old one's own.
	if err := json.Unmarshal([]byte(kept), &rules); err != nil {
		return over, err
	}
	if err := w.SetChannelRules(to, ChannelRules{}, rules); err != nil {
		return over, err
	}
	for _, query := range []string{
		`UPDATE conversations SET (retention_messages_days, retention_files_days) =
			(SELECT retention_messages_days, retention_files_days FROM conversations WHERE pk = ?1) WHERE pk = ?2`,
		`INSERT INTO conversation_access_groups (conversation, usergroup) SELECT ?2, usergroup FROM conversation_access_groups WHERE conversation = ?1`,
		`INSERT INTO legal_hold_conversations (hold, conversation) SELECT k.hold, ?2 FROM legal_hold_conversations AS k
			JOIN legal_holds AS h ON h.id = k.hold WHERE k.conversation = ?1 AND h.released_at IS NULL`,
		`INSERT INTO usergroup_channels (usergroup, conversation) SELECT usergroup, ?2 FROM usergroup_channels WHERE conversation = ?1`,
		// Whom a company's group put in the old one once isn't put in the new one again.
		`INSERT INTO idp_group_placed (usergroup, place, account) SELECT p.usergroup, b.id, p.account FROM idp_group_placed AS p
			JOIN conversations AS a ON a.id = p.place JOIN conversations AS b ON b.pk = ?2 WHERE a.pk = ?1`,
	} {
		if _, err := w.exec(query, from, to); err != nil {
			return over, err
		}
	}
	if over.Groups, err = w.carried(`SELECT g.id, g.name FROM conversation_access_groups AS k JOIN usergroups AS g ON g.id = k.usergroup WHERE k.conversation = ? ORDER BY g.id`, to); err != nil {
		return over, err
	}
	if over.Holds, err = w.carried(`SELECT h.id, h.name FROM legal_hold_conversations AS k JOIN legal_holds AS h ON h.id = k.hold WHERE k.conversation = ? ORDER BY h.id`, to); err != nil {
		return over, err
	}
	over.Managers, err = w.numbers(`SELECT user FROM conversation_members WHERE conversation = ? AND channel_manager = 1 ORDER BY joined_at, user`, from)
	return over, err
}

func (w *Writer) carried(query string, conversation int64) ([]Carried, error) {
	return column(w, func(rows *sql.Rows, one *Carried) error { return rows.Scan(&one.ID, &one.Name) }, query, conversation)
}
