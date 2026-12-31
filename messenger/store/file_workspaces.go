package store

import (
	"context"
)

// EveryWorkspace is a workspace's ID for all of an organization's.
const EveryWorkspace = "*"

// The conversations a file (?1, by its ID) is in a message of, at the top of,
// the own canvas of or given to; and, of a file in a canvas, a list or a comment
// on one, those that stands in.
const fileStands = `WITH file(pk) AS (SELECT pk FROM files WHERE id = ?1),
	held(file) AS (
		SELECT pk FROM file
		UNION SELECT h.canvas FROM file JOIN canvas_files AS h ON h.file = file.pk
		UNION SELECT i.list FROM file JOIN list_files AS h ON h.file = file.pk JOIN list_items AS i ON i.pk = h.item
		UNION SELECT c.file FROM file JOIN comment_files AS h ON h.file = file.pk JOIN file_comments AS c ON c.id = h.comment),
	stands(conversation) AS (
		SELECT s.conversation FROM held JOIN file_shares AS s ON s.file = held.file JOIN messages AS m ON m.conversation = s.conversation AND m.ts = s.ts
			WHERE m.deleted_at IS NULL
		UNION SELECT conversation FROM conversation_tabs WHERE target = ?1
		UNION SELECT t.conversation FROM held JOIN files AS f ON f.pk = held.file JOIN conversation_tabs AS t ON t.target = f.id
		UNION SELECT a.conversation FROM held JOIN file_access AS a ON a.file = held.file WHERE a.conversation IS NOT NULL
		UNION SELECT f.home FROM held JOIN files AS f ON f.pk = held.file WHERE f.home IS NOT NULL)`

// Those shared with the server that keeps a canvas or a list (?1).
const keptStands = `WITH kept(server) AS (SELECT server FROM remote_canvases WHERE file = ?1),
	stands(conversation) AS (
		SELECT c.pk FROM kept JOIN conversations AS c ON c.host_server = kept.server
		UNION SELECT i.conversation FROM kept JOIN connect_invites AS i ON i.server = kept.server WHERE i.status = 'approved' AND i.direction = 'outgoing')`

// FileWorkspaces are the workspaces a file stands in, each once, by its ID here
// or, of a canvas or a list, at the server that keeps it: those of the
// conversations it is in — for one that server alone knows the place of, of those
// shared with it. A channel of the whole organization's says EveryWorkspace, and a
// direct message none.
func (store *Store) FileWorkspaces(ctx context.Context, id string) ([]string, error) {
	places := []string{}
	for _, stands := range []string{fileStands, keptStands} {
		rows, err := store.db.QueryContext(ctx, stands+`
			SELECT DISTINCT iif(c.org_wide = 1, '`+EveryWorkspace+`', ifnull(w.workspace, '`+EveryWorkspace+`')) FROM stands JOIN conversations AS c ON c.pk = stands.conversation
				LEFT JOIN conversation_workspaces AS w ON w.conversation = c.pk
			WHERE c.kind IN ('public', 'private') ORDER BY 1`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			place := ""
			if err := rows.Scan(&place); err != nil {
				rows.Close()
				return nil, err
			}
			places = append(places, place)
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		if err := rows.Err(); err != nil || len(places) > 0 {
			return places, err
		}
	}
	return places, nil
}
