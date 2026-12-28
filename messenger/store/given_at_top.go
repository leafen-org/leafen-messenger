package store

import "context"

// What standing at a conversation's top gives its people of a canvas or a list:
// a tab, a line of a folder, an agent's tab. It opens the file to those who
// couldn't open it, and changes nothing for those who could — what someone may
// do with it was said where it was shared with them, and is said anew there
// alone (GrantFile).

// stepGivenAtTop keeps which conversations have a canvas or a list by its
// standing at their top alone, for whoever takes it down to be asked about its
// people's access only then. Of one given before, a tab that stands there still
// is taken for what gave it; nobody's access changes.
const stepGivenAtTop = `
ALTER TABLE file_access ADD COLUMN at_top INTEGER NOT NULL DEFAULT 0;
UPDATE file_access SET at_top = 1 WHERE conversation IS NOT NULL AND EXISTS (
	SELECT 1 FROM conversation_tabs AS t JOIN files AS f ON f.id = t.target WHERE f.pk = file_access.file AND t.conversation = file_access.conversation);
`

// GiveAtTop gives a conversation's people a canvas or a list put at its top:
// nothing where the conversation has it already, its own or shared with it. To
// one that hasn't, what grant says; where it says nothing (an Access of ""), no
// more than everyone with its link may do, nothing in a direct message whose
// people may all open it, and else to edit it.
func (w *Writer) GiveAtTop(file int64, grant FileGrant) error {
	var has, talk bool
	everyone := FileGrant{}
	if err := w.row(`SELECT EXISTS (SELECT 1 FROM file_access WHERE file = f.pk AND conversation = c.pk) OR ifnull(f.home, 0) = c.pk, c.kind IN ('im', 'mpim'), f.everyone, f.everyone_comments
		FROM files AS f, conversations AS c WHERE f.pk = ? AND c.pk = ?`, file, grant.Conversation).Scan(&has, &talk, &everyone.Access, &everyone.Comments); err != nil || has {
		return err
	}
	if grant.Access == "" {
		grant.Access, grant.Comments = "write", false
		if everyone.Access != "" {
			grant.Access, grant.Comments = everyone.Access, everyone.Comments
		} else if talk {
			if all, err := w.openToAll(file, grant.Conversation); err != nil || all {
				return err
			}
		}
	}
	grant.AtTop = true
	return w.GrantFile(file, grant)
}

// openToAll says whether everybody in a conversation may open a file.
func (w *Writer) openToAll(file, conversation int64) (bool, error) {
	members, err := w.numbers(`SELECT user FROM conversation_members WHERE conversation = ?`, conversation)
	if err != nil {
		return false, err
	}
	for _, member := range members {
		if opens, err := w.OpensFile(member, file); err != nil || !opens {
			return false, err
		}
	}
	return true, nil
}

// StandsAtTop says a conversation has a canvas or a list by its standing at its
// top, as one brought with a tab there has it: nothing else of it is known.
func (w *Writer) StandsAtTop(file string, conversation int64) error {
	_, err := w.exec(`UPDATE file_access SET at_top = 1 WHERE file = (SELECT pk FROM files WHERE id = ?) AND conversation = ?`, file, conversation)
	return err
}

// StandsIn says whether a file, by its ID, stands at a conversation's top: a
// tab, or a line of a folder.
func (store *Store) StandsIn(ctx context.Context, file string, conversation int64) (bool, error) {
	var stands bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM conversation_tabs WHERE conversation = ?1 AND target = ?2)
		OR EXISTS (SELECT 1 FROM bookmarks WHERE conversation = ?1 AND entity = ?2)`, conversation, file).Scan(&stands)
	return stands, err
}
