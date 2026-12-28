package store

import (
	"context"
	"time"
)

// The files people here put in a conversation another server keeps are kept
// there, and theirs here all the same: their bytes are kept here too, by the
// file's address there (files.external_url), so that they open once the
// sharing ends or that server is gone. Those of another organization's people
// open no more once it ends, on either side (cutOff).

// stepOwnFiles makes the place for them: stored_key is by what key the bytes
// are kept here, NULL while they are to be asked for again no sooner than at,
// after tries that didn't bring them. One let go of there, or here, is let go
// of here with it.
var stepOwnFiles = `
CREATE TABLE own_files (
	url TEXT PRIMARY KEY,
	stored_key TEXT,
	size INTEGER NOT NULL DEFAULT 0,
	tries INTEGER NOT NULL DEFAULT 0,
	at INTEGER NOT NULL
) STRICT;
CREATE INDEX own_files_stored ON own_files(stored_key) WHERE stored_key IS NOT NULL;
CREATE INDEX files_external_url ON files(external_url) WHERE external_url IS NOT NULL;
CREATE TRIGGER own_files_let_go AFTER UPDATE OF external_url, deleted_at ON files
	WHEN OLD.external_url IS NOT NULL AND (NEW.external_url IS NOT OLD.external_url OR NEW.deleted_at IS NOT NULL)
	BEGIN DELETE FROM own_files WHERE url = OLD.external_url; END;
CREATE TRIGGER own_files_gone AFTER DELETE ON files WHEN OLD.external_url IS NOT NULL
	BEGIN DELETE FROM own_files WHERE url = OLD.external_url; END;` + releaseTriggersSQL(ownFilePlace) + "\n"

var ownFilePlace = [][2]string{{"own_files", "stored_key"}}

// uploaderHome is the server the person who put up the file at f is of, NULL
// for one of this one's.
const uploaderHome = `coalesce((SELECT server FROM remote_names WHERE user = f.user AND home = 1), (SELECT server FROM remote_users WHERE user = f.user))`

// onShared says the file at f is on a message of a conversation shared
// between two servers still: of another's copied here, or of one kept here,
// with the server of whoever put the file there.
const onShared = `EXISTS (SELECT 1 FROM file_shares AS fs JOIN conversations AS c ON c.pk = fs.conversation WHERE fs.file = f.pk AND iif(c.host_server IS NULL,
	EXISTS (SELECT 1 FROM connect_invites WHERE conversation = c.pk AND direction = 'outgoing' AND status = 'approved' AND server = ` + uploaderHome + `),
	NOT (` + copyFrozen + `)))`

// onEnded says it is on one of such a conversation whose sharing ended.
const onEnded = `EXISTS (SELECT 1 FROM file_shares AS fs JOIN conversations AS c ON c.pk = fs.conversation WHERE fs.file = f.pk AND iif(c.host_server IS NULL,
	EXISTS (SELECT 1 FROM connect_invites WHERE conversation = c.pk AND direction = 'outgoing' AND status = 'revoked' AND server = ` + uploaderHome + `),
	` + copyFrozen + `))`

// cutOff says the file at f is another organization's that shares with this
// one no conversation the file is in any more: it opens for nobody here,
// until one is shared again. Its record and any bytes kept here stay. One
// that stands in a canvas, a list or a comment goes as those do.
const cutOff = `(EXISTS (SELECT 1 FROM remote_users WHERE user = f.user) AND f.filetype NOT IN ` + givenKinds + ` AND ` + onEnded + ` AND NOT ` + onShared + `
	AND NOT EXISTS (SELECT 1 FROM canvas_files WHERE file = f.pk) AND NOT EXISTS (SELECT 1 FROM list_files WHERE file = f.pk)
	AND NOT EXISTS (SELECT 1 FROM comment_files WHERE file = f.pk))`

// ownColumns are what a file (at f) says of its bytes kept here too: their
// key, and whether the server that keeps the file isn't asked for them first
// any more; and whether it is cut off.
const ownColumns = `ifnull((SELECT stored_key FROM own_files WHERE url = f.external_url), ''),
	EXISTS (SELECT 1 FROM own_files WHERE url = f.external_url AND stored_key IS NOT NULL) AND NOT ` + onShared + `, ` + cutOff

// KeepOwn keeps by what key the bytes of a file at an address of another
// server's are kept here; those kept already stay.
func (w *Writer) KeepOwn(address, key string, size int64, at time.Time) error {
	_, err := w.exec(`INSERT INTO own_files (url, stored_key, size, at) VALUES (?, ?, ?, ?)
		ON CONFLICT (url) DO UPDATE SET stored_key = excluded.stored_key, size = excluded.size, at = excluded.at WHERE stored_key IS NULL`, address, key, size, at.Unix())
	return err
}

// OwnNotCome notes that such a file's bytes didn't come: they are asked for
// again in a day, then in two, and so on to a month.
func (w *Writer) OwnNotCome(address string, at time.Time) error {
	_, err := w.exec(`INSERT INTO own_files (url, tries, at) VALUES (?1, 1, ?2 + 86400)
		ON CONFLICT (url) DO UPDATE SET tries = tries + 1, at = ?2 + 86400 * min(1 << min(tries, 5), 30) WHERE stored_key IS NULL`, address, at.Unix())
	return err
}

// ofOurs says the file at f is one someone here put at another server, whose
// bytes aren't kept here.
const ofOurs = `f.deleted_at IS NULL AND f.user IS NOT NULL AND f.filetype NOT IN ` + givenKinds + ` AND NOT EXISTS (SELECT 1 FROM remote_users WHERE user = f.user)
	AND NOT EXISTS (SELECT 1 FROM own_files WHERE url = f.external_url AND stored_key IS NOT NULL)`

// OwnMissing are the files people here put at other servers — at addresses
// that begin so — whose bytes aren't kept here and are to be asked for by
// now, some at a time, after one.
func (store *Store) OwnMissing(ctx context.Context, from string, now time.Time, after int64, most int) ([]File, error) {
	return readFiles(ctx, store.db, `SELECT `+fileColumns+` FROM files AS f WHERE f.external_url >= ?1 AND f.external_url < ?1 || char(0x10ffff) AND `+ofOurs+`
		AND NOT EXISTS (SELECT 1 FROM own_files WHERE url = f.external_url AND at > ?2) AND +f.pk > ?3 ORDER BY +f.pk LIMIT ?4`, from, now.Unix(), after, most)
}

// OwnWanted says whether a file at an address is one of those.
func (w *Writer) OwnWanted(address string) (bool, error) {
	var wanted bool
	err := w.row(`SELECT EXISTS (SELECT 1 FROM files AS f WHERE f.external_url = ? AND `+ofOurs+`)`, address).Scan(&wanted)
	return wanted, err
}

// ForgetOwn lets go of the bytes kept before a time for a file that never
// came to be there, or is gone.
func (w *Writer) ForgetOwn(before time.Time) error {
	_, err := w.exec(`DELETE FROM own_files WHERE at < ? AND NOT EXISTS (SELECT 1 FROM files WHERE external_url = own_files.url AND deleted_at IS NULL)`, before.Unix())
	return err
}

// PutUpFrom says whether whoever put a file up here is of a server.
func (store *Store) PutUpFrom(ctx context.Context, file int64, server string) (bool, error) {
	var from bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files AS f WHERE f.pk = ? AND `+uploaderHome+` = ?)`, file, server).Scan(&from)
	return from, err
}
