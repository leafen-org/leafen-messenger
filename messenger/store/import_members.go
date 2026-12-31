package store

import (
	"errors"
	"time"
)

// Whom an import has in the channels it brings. A channel it makes has those
// of the export who are here. One that was here already takes those it hadn't,
// but for whoever isn't to be let in by a list from elsewhere: someone who
// left it here or was taken out of it (by the line that says so; whoever an
// earlier import had there is known by it, importChannel's Listed), whom it doesn't let in (Join's rules),
// and a guest, who is where people here let them into. Someone of the export
// who is a name alone is in no channel anyone reads: their place is kept aside
// for whoever they turn out to be (Claim), as one taken out of the workspace
// has theirs kept.

// BroughtMembers are those an export says a channel has, for one here.
type BroughtMembers struct {
	Conversation int64
	Workspace    string
	// Job is the import, and By whoever opened it: a private channel here
	// takes those of the export only from someone who is in it.
	Job string
	By  int64
	// Here are people of the workspace, Names those with no account here.
	Here, Names []User
	At          time.Time
}

// HaveBrought has a channel that was here take the members an export says it
// has, and says who came in, and whether it takes any.
func (w *Writer) HaveBrought(from BroughtMembers) (came []string, takes bool, err error) {
	if err := w.row(`SELECT EXISTS (SELECT 1 FROM conversations AS c WHERE c.pk = ?1 AND (c.kind = 'public' OR c.import_job = ?2
			OR EXISTS (SELECT 1 FROM conversation_members WHERE conversation = ?1 AND user = ?3)))`, from.Conversation, from.Job, from.By).Scan(&takes); err != nil || !takes {
		return nil, false, err
	}
	for _, user := range from.Here {
		if in, err := w.IsMember(from.Conversation, user.PK); err != nil {
			return came, true, err
		} else if in {
			continue
		}
		if lets, err := w.letsBrought(from.Conversation, user.PK, true); err != nil {
			return came, true, err
		} else if !lets {
			continue
		}
		if err := w.comesBrought(from.Conversation, user.PK, from.At); err != nil {
			return came, true, err
		}
		if err := w.LetIn(from.Workspace, user.PK, from.Conversation); err != nil {
			return came, true, err
		}
		came = append(came, user.ID)
	}
	return came, true, w.KeepPlaces(from)
}

// KeepPlaces keeps the places of an export's people who are names alone aside.
func (w *Writer) KeepPlaces(from BroughtMembers) error {
	for _, user := range from.Names {
		if in, err := w.IsMember(from.Conversation, user.PK); err != nil {
			return err
		} else if in {
			continue
		}
		if err := w.Join(from.Conversation, user.PK, from.At); errors.Is(err, ErrRestricted) {
			continue
		} else if err != nil {
			return err
		}
		if _, err := w.SetAside(from.Conversation, user.PK, from.Workspace); err != nil {
			return err
		}
	}
	return nil
}

// letsBrought says whether someone here may come into a channel by what was
// brought: it lets them in, they neither left it here nor were taken out, and
// a guest of one channel is in no other; into one people made here (made), no
// guest comes so.
func (w *Writer) letsBrought(conversation, user int64, made bool) (bool, error) {
	if err := w.letsIn(conversation, user); errors.Is(err, ErrNotInPlaces) || errors.Is(err, ErrRestricted) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	var lets bool
	err := w.row(`SELECT NOT EXISTS (SELECT 1 FROM messages WHERE conversation = c.pk AND user = ?2 AND subtype = 'channel_leave' AND import_job IS NULL)
			AND NOT (`+onlyGuest("?2", "c.org")+` AND (?3 AND c.import_job IS NULL
				OR EXISTS (SELECT 1 FROM workspace_members WHERE user = ?2 AND left_at IS NULL AND role = 'single_channel_guest')
					AND EXISTS (SELECT 1 FROM conversation_members AS cm JOIN conversations AS o ON o.pk = cm.conversation
						WHERE cm.user = ?2 AND cm.conversation != c.pk AND o.kind IN ('public', 'private'))))
		FROM conversations AS c WHERE c.pk = ?1`, conversation, user, made).Scan(&lets)
	return lets, err
}

// comesBrought has someone in a channel by what was brought: no line says so,
// and a server that keeps the channel is told.
func (w *Writer) comesBrought(conversation, user int64, at time.Time) error {
	if err := w.Join(conversation, user, at); err != nil {
		return err
	}
	w.noticeTo(user)
	return w.CameInto(conversation, user)
}

// MakerManages has whoever made a channel that was brought here manage it, as
// whoever makes one here does, and says whether that changed what they are:
// someone of its organization who is in it, and no guest — nor where a manager
// of it was taken out here since it came.
func (w *Writer) MakerManages(conversation, maker int64, at time.Time) (bool, error) {
	result, err := w.exec(`UPDATE conversation_members SET channel_manager = 1, manager_since = ?3 WHERE conversation = ?1 AND user = ?2 AND NOT channel_manager
		AND EXISTS (SELECT 1 FROM conversations AS c JOIN users AS u ON u.pk = ?2 WHERE c.pk = ?1 AND c.kind IN ('public', 'private')
			AND u.account_id IS NOT NULL AND u.deactivated_at IS NULL
			AND EXISTS (SELECT 1 FROM workspace_members AS wm JOIN workspaces AS ws ON ws.id = wm.workspace AND ws.org = c.org
				WHERE wm.user = ?2 AND wm.left_at IS NULL AND wm.role NOT IN `+guestRoles+`)
			AND NOT EXISTS (SELECT 1 FROM audit_events AS a WHERE a.org = c.org AND a.action = 'role_removed' AND json_extract(a.details, '$.channel.id') = c.id
				AND a.created_at >= ifnull((SELECT created_at FROM import_jobs WHERE id = c.import_job), 0)))`, conversation, maker, at.Unix())
	if err != nil {
		return false, err
	}
	made, err := result.RowsAffected()
	return made > 0, err
}

// PlacesOfMaker are the channels someone an import brought made and is in, or
// has their place kept in: whoever they are here manages those (MakerManages).
func (w *Writer) PlacesOfMaker(imported int64) ([]int64, error) {
	return w.numbers(`SELECT c.pk FROM conversations AS c JOIN users AS u ON u.pk = c.created_by WHERE c.created_by = ?1 AND u.kind = 'imported' AND c.kind IN ('public', 'private')
		AND (EXISTS (SELECT 1 FROM conversation_members WHERE conversation = c.pk AND user = ?1) OR EXISTS (SELECT 1 FROM conversation_members_aside WHERE conversation = c.pk AND user = ?1))
		ORDER BY c.pk`, imported)
}

// claimPlaces gives a person the places of someone an import brought whom they
// are, in the channels that let them in: those they were in, and those kept
// aside, read up to now.
func (w *Writer) claimPlaces(imported, person int64) error {
	for _, from := range []struct {
		table string
		made  bool
	}{{"conversation_members", false}, {"conversation_members_aside", true}} {
		channels, err := w.numbers(`SELECT cm.conversation FROM `+from.table+` AS cm JOIN conversations AS c ON c.pk = cm.conversation JOIN users AS u ON u.pk = cm.user
			WHERE cm.user = ? AND c.kind IN ('public', 'private') AND u.kind = 'imported' ORDER BY cm.joined_at, cm.conversation`, imported)
		if err != nil {
			return err
		}
		for _, channel := range channels {
			in, err := w.IsMember(channel, person)
			if err != nil {
				return err
			}
			if !in {
				lets, err := w.letsBrought(channel, person, from.made)
				if err == nil && lets {
					err = w.comesBrought(channel, person, time.Now())
				}
				if err != nil {
					return err
				}
			}
			if err := w.claimLetIn(from.table, channel, imported, person); err != nil {
				return err
			}
			if err := w.goesFrom(imported, `cm.conversation = ?2`, channel); err != nil {
				return err
			}
			if _, err := w.exec(`DELETE FROM `+from.table+` WHERE conversation = ? AND user = ?`, channel, imported); err != nil {
				return err
			}
		}
	}
	return nil
}

// TakeOutBrought takes back who an import had in a channel that was here
// before it: those it put there, but for whoever has written there since, and
// the places it kept.
func (w *Writer) TakeOutBrought(conversation int64, job string, put []string) ([]int64, error) {
	if _, err := w.exec(`DELETE FROM conversation_members_aside WHERE conversation = ? AND user IN (SELECT pk FROM users WHERE kind = 'imported' AND account_id IS NULL)
		AND NOT EXISTS (SELECT 1 FROM conversations WHERE pk = conversation AND import_job IS NOT NULL AND import_job != ?)`, conversation, job); err != nil {
		return nil, err
	}
	out := []int64{}
	for _, id := range put {
		var user int64
		var wrote bool
		if err := w.row(`SELECT pk, EXISTS (SELECT 1 FROM messages WHERE conversation = ?1 AND user = u.pk AND import_job IS NULL AND deleted_at IS NULL)
			FROM users AS u WHERE id = ?2`, conversation, id).Scan(&user, &wrote); err != nil {
			return out, err
		}
		if wrote {
			continue
		}
		if err := w.goesFrom(user, `cm.conversation = ?2`, conversation); err != nil {
			return out, err
		}
		if left, err := w.Leave(conversation, user); err != nil {
			return out, err
		} else if left {
			out = append(out, user)
		}
	}
	return out, nil
}
