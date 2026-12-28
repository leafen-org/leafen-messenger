package store

import "context"

// Usage is what the server's page of services shows of the messenger: how
// many people use it (in a workspace of it, their account on) and the
// bytes it keeps — its file, the files people share in it and those they put in
// other servers' conversations, each once — and how many those files are.
func (store *Store) Usage(ctx context.Context) (people, bytes, files int64, err error) {
	if err = store.db.QueryRowContext(ctx, `SELECT count(DISTINCT u.pk) FROM users AS u
		JOIN workspace_members AS wm ON wm.user = u.pk AND wm.left_at IS NULL
		WHERE u.kind = 'person' AND u.deactivated_at IS NULL`).Scan(&people); err != nil {
		return 0, 0, 0, err
	}
	var file, shared int64
	if err = store.db.QueryRowContext(ctx, `SELECT page_count * page_size FROM pragma_page_count(), pragma_page_size()`).Scan(&file); err != nil {
		return 0, 0, 0, err
	}
	// What is kept of the files people here put elsewhere counts once with them.
	if err = store.db.QueryRowContext(ctx, `SELECT ifnull(sum(size), 0), count(*) FROM (
		SELECT size FROM files WHERE deleted_at IS NULL AND stored_key IS NOT NULL
		UNION ALL
		SELECT max(size) AS size FROM own_files
		WHERE stored_key IS NOT NULL AND stored_key NOT IN (SELECT stored_key FROM files WHERE stored_key IS NOT NULL)
		GROUP BY stored_key)`).Scan(&shared, &files); err != nil {
		return 0, 0, 0, err
	}
	return people, file + shared, files, nil
}
