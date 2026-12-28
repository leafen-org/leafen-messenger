package store

import (
	"context"
	"database/sql"
	"sync"
)

// often are the questions the file is asked again and again — for each picture
// a screen draws —, kept compiled: SQLite takes longer to read the text of who
// reads a file (fileReadable) than to answer it.
type often struct {
	sync.RWMutex
	compiled map[string]*sql.Stmt
}

// oftenRow asks for one row as QueryRowContext does, by the question kept from
// the time before. Only for a text that is one of a few: every one is kept
// until the file closes, which ends them with its connections. One of a call
// made within some workspaces, whose text names them, is asked as any other.
func (store *Store) oftenRow(ctx context.Context, query string, args ...any) *sql.Row {
	if store.within != "" {
		return store.db.QueryRowContext(ctx, query, args...)
	}
	store.often.RLock()
	kept := store.often.compiled[query]
	store.often.RUnlock()
	if kept != nil {
		return kept.QueryRowContext(ctx, args...)
	}
	fresh, err := store.db.PrepareContext(ctx, query)
	if err != nil {
		// One that doesn't compile fails the same way on its row.
		return store.db.QueryRowContext(ctx, query, args...)
	}
	store.often.Lock()
	if kept = store.often.compiled[query]; kept == nil {
		store.often.compiled[query], kept = fresh, fresh
	}
	store.often.Unlock()
	if kept != fresh {
		_ = fresh.Close()
	}
	return kept.QueryRowContext(ctx, args...)
}
