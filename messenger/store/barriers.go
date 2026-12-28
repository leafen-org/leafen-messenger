package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Barrier keeps a group's people from speaking with those of some others:
// in direct messages, group direct messages and huddles between them.
type Barrier struct {
	ID, Org, Primary string
	// Others are the groups it keeps them from, Subjects what is kept ("im",
	// "mpim", "call").
	Others, Subjects []string
	CreatedBy        int64
	UpdatedAt        int64
}

// KeepBarrier makes one or changes one.
func (w *Writer) KeepBarrier(one Barrier, at time.Time) error {
	subjects, err := json.Marshal(one.Subjects)
	if err != nil {
		return err
	}
	if _, err := w.exec(`INSERT INTO information_barriers (id, org, primary_usergroup, restricted_subjects, created_by, created_at, updated_at) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?6)
		ON CONFLICT (id) DO UPDATE SET primary_usergroup = ?3, restricted_subjects = ?4, updated_at = ?6`, one.ID, one.Org, one.Primary, string(subjects), one.CreatedBy, at.Unix()); err != nil {
		return err
	}
	if _, err := w.exec(`DELETE FROM information_barrier_groups WHERE barrier = ?`, one.ID); err != nil {
		return err
	}
	for _, group := range one.Others {
		if _, err := w.exec(`INSERT INTO information_barrier_groups (barrier, usergroup) VALUES (?, ?) ON CONFLICT DO NOTHING`, one.ID, group); err != nil {
			return err
		}
	}
	return nil
}

// DropBarrier takes one away.
func (w *Writer) DropBarrier(org, id string) error {
	result, err := w.exec(`DELETE FROM information_barriers WHERE org = ? AND id = ?`, org, id)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

// Barriers are an organization's.
func (store *Store) Barriers(ctx context.Context, org string) ([]Barrier, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT b.id, b.org, b.primary_usergroup, b.restricted_subjects, ifnull(b.created_by, 0), b.updated_at,
			(SELECT json_group_array(usergroup) FROM information_barrier_groups WHERE barrier = b.id)
		FROM information_barriers AS b WHERE b.org = ? ORDER BY b.created_at, b.id`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Barrier{}
	for rows.Next() {
		one, subjects, others := Barrier{}, "", ""
		if err := rows.Scan(&one.ID, &one.Org, &one.Primary, &subjects, &one.CreatedBy, &one.UpdatedAt, &others); err != nil {
			return nil, err
		}
		if err := errors.Join(json.Unmarshal([]byte(subjects), &one.Subjects), json.Unmarshal([]byte(others), &one.Others)); err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}

// Parted says whether a barrier keeps any two of some people from speaking
// in a kind of place.
func (store *Store) Parted(ctx context.Context, org, subject string, people []int64) (bool, error) {
	given, err := json.Marshal(people)
	if err != nil {
		return false, err
	}
	var parted bool
	err = store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM information_barriers AS b JOIN information_barrier_groups AS g ON g.barrier = b.id
		JOIN usergroup_users AS one ON one.usergroup = b.primary_usergroup JOIN usergroup_users AS other ON other.usergroup = g.usergroup AND other.user != one.user
		WHERE b.org = ?1 AND EXISTS (SELECT 1 FROM json_each(b.restricted_subjects) WHERE value = ?2)
			AND one.user IN (SELECT value FROM json_each(?3)) AND other.user IN (SELECT value FROM json_each(?3)))`, org, subject, string(given)).Scan(&parted)
	return parted, err
}

// PartedOver says whether a file, a canvas or a list only stays to be read by
// someone, as a direct message between people a barrier parts does: it stands
// in such a direct message of theirs, or someone they are parted from has it by
// name or owns it, and the parted have no channel it stands in together — where
// they may speak. One everybody of the organization opens by its link is read
// and written as in a channel.
func (store *Store) PartedOver(ctx context.Context, viewer, file int64) (bool, error) {
	var parted bool
	err := store.db.QueryRowContext(ctx, partedOver, file, viewer).Scan(&parted)
	return parted, err
}

const partedOver = `WITH stands AS (
		SELECT conversation AS pk FROM file_shares WHERE file = ?1 UNION SELECT conversation FROM file_access WHERE file = ?1 AND conversation IS NOT NULL
		UNION SELECT home FROM files WHERE pk = ?1 AND home IS NOT NULL),
	named AS (SELECT user FROM files WHERE pk = ?1 AND user IS NOT NULL UNION SELECT user FROM file_access WHERE file = ?1 AND user IS NOT NULL),
	kept AS (SELECT org, ifnull(everyone, '') = '' AS few FROM files WHERE pk = ?1),` + partedAmong

// partedAmong is the rule itself, for a reader (?2), of a file by the
// conversations it stands in (stands), whoever has it by name (named), and whose
// barriers part them, unless it is everybody's (kept).
const partedAmong = `
	talks AS (SELECT c.pk, c.kind FROM stands JOIN conversations AS c ON c.pk = stands.pk
		WHERE c.kind IN ('im', 'mpim') AND EXISTS (SELECT 1 FROM conversation_members WHERE conversation = c.pk AND user = ?2)),
	-- Whoever has it in a direct message of the reader's, and by name (talk 0).
	holders AS (SELECT m.user, t.pk AS talk, t.kind FROM talks AS t JOIN conversation_members AS m ON m.conversation = t.pk
		UNION SELECT user, 0, 'im' FROM named
		UNION SELECT ?2, 0, 'im')
	SELECT EXISTS (SELECT 1 FROM information_barriers WHERE org = (SELECT org FROM kept))
		AND (SELECT few FROM kept)
		AND EXISTS (SELECT 1 FROM holders AS one JOIN holders AS other ON other.talk = one.talk AND other.user != one.user
			JOIN usergroup_users AS mine ON mine.user = one.user JOIN information_barriers AS b ON b.primary_usergroup = mine.usergroup
			JOIN information_barrier_groups AS g ON g.barrier = b.id JOIN usergroup_users AS theirs ON theirs.usergroup = g.usergroup AND theirs.user = other.user
			WHERE b.org = (SELECT org FROM kept) AND EXISTS (SELECT 1 FROM json_each(b.restricted_subjects) WHERE value = one.kind)
				AND (one.talk != 0 OR one.user = ?2 OR other.user = ?2)
				AND NOT EXISTS (SELECT 1 FROM stands JOIN conversations AS c ON c.pk = stands.pk AND c.kind IN ('public', 'private')
					JOIN conversation_members AS here ON here.conversation = c.pk AND here.user = one.user
					JOIN conversation_members AS there ON there.conversation = c.pk AND there.user = other.user))`

// GivenElsewhere is whom a canvas or a list another server keeps is given to,
// as that server says: conversations, by the ID they have on both, and people,
// by the one they have here or there.
type GivenElsewhere struct {
	Server                string
	Conversations, People []string
}

// PartedOverGiven is PartedOver of a canvas or a list another server keeps, for
// a reader of an organization here, whose barriers that server isn't told of.
// What everybody of its organization may open isn't everybody's here.
func (store *Store) PartedOverGiven(ctx context.Context, org string, viewer int64, given GivenElsewhere) (bool, error) {
	stands, err := json.Marshal(given.Conversations)
	if err != nil {
		return false, err
	}
	named, err := json.Marshal(given.People)
	if err != nil {
		return false, err
	}
	var parted bool
	err = store.db.QueryRowContext(ctx, `WITH stands AS (SELECT pk FROM conversations WHERE id IN (SELECT value FROM json_each(?3))),
		named AS (SELECT pk AS user FROM users WHERE id IN (SELECT value FROM json_each(?4))
			UNION SELECT user FROM remote_users WHERE server = ?5 AND remote_id IN (SELECT value FROM json_each(?4))
			UNION SELECT user FROM remote_names WHERE server = ?5 AND remote_id IN (SELECT value FROM json_each(?4))),
		kept AS (SELECT ?1 AS org, 1 AS few),`+partedAmong, org, viewer, string(stands), string(named), given.Server).Scan(&parted)
	return parted, err
}

// MayBeParted says whether a barrier of an organization may have to do with
// what someone writes on another server: they are of a group one keeps from
// others, or in a group direct message, shared with a server, with someone who
// is. PartedOverGiven is false for anyone else, whatever they were given.
func (store *Store) MayBeParted(ctx context.Context, org string, user int64) (bool, error) {
	var may bool
	err := store.db.QueryRowContext(ctx, `WITH kept AS (SELECT b.primary_usergroup AS usergroup FROM information_barriers AS b WHERE b.org = ?1
			UNION SELECT g.usergroup FROM information_barriers AS b JOIN information_barrier_groups AS g ON g.barrier = b.id WHERE b.org = ?1)
		SELECT EXISTS (SELECT 1 FROM kept) AND (EXISTS (SELECT 1 FROM kept JOIN usergroup_users AS u ON u.usergroup = kept.usergroup AND u.user = ?2)
			OR EXISTS (SELECT 1 FROM conversation_members AS m JOIN conversations AS c ON c.pk = m.conversation AND c.kind = 'mpim'
				JOIN conversation_members AS other ON other.conversation = c.pk
				WHERE m.user = ?2 AND EXISTS (SELECT 1 FROM kept JOIN usergroup_users AS u ON u.usergroup = kept.usergroup AND u.user = other.user)
					AND (c.host_server IS NOT NULL OR EXISTS (SELECT 1 FROM connect_invites AS i WHERE i.conversation = c.pk AND i.status = 'approved' AND i.server IS NOT NULL))))`,
		org, user).Scan(&may)
	return may, err
}
