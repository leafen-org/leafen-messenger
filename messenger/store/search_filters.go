package store

import (
	"context"
	"slices"
)

// What a search keeps to besides its words, and what it leaves out: from:me
// keeps to the searcher's messages, -from:me to all but them. Whatever a
// modifier keeps to is said once (keeping), and left out as said.

// filters are a query's conditions besides its words and its conversations,
// on a message at m.
func (query Query) filters() *clauses {
	where := &clauses{}
	where.add(`m.deleted_at IS NULL`)
	query.keeping(where)
	for _, one := range query.Except {
		one.viewer = query.viewer
		left := &clauses{}
		if one.keeping(left); len(left.parts) > 0 {
			// Unknown is not what it leaves out.
			where.add(`(`+left.all()+`) IS NOT TRUE`, left.args...)
		}
	}
	return where
}

// keeping adds what a query's modifiers keep to, but for conversations.
func (query Query) keeping(where *clauses) {
	if len(query.From) > 0 {
		where.add(`m.user IN (SELECT value FROM json_each(?))`, numberList(query.From))
	}
	for _, person := range query.To {
		where.add(`m.user != ? AND m.conversation IN (SELECT cm.conversation FROM conversation_members AS cm JOIN conversations AS c ON c.pk = cm.conversation
			WHERE cm.user = ? AND c.kind IN ('im', 'mpim'))`, person, person)
	}
	if query.After > 0 {
		where.add(`m.ts > ?`, query.After)
	}
	if query.Before > 0 {
		where.add(`m.ts < ?`, query.Before)
	}
	if query.Has != 0 {
		where.add(`m.marks != 0 AND m.marks & ? = ?`, query.Has, query.Has)
	}
	if query.With != 0 {
		where.add(`(instr(m.text, ?) > 0
			OR m.conversation IN (SELECT cm.conversation FROM conversation_members AS cm JOIN conversations AS c ON c.pk = cm.conversation
				WHERE cm.user = ? AND c.kind IN ('im', 'mpim'))
			OR (m.thread_ts IS NOT NULL AND EXISTS (SELECT 1 FROM messages AS r
				WHERE r.conversation = m.conversation AND r.thread_ts = m.thread_ts AND r.user = ?)))`, "<@"+query.WithID+">", query.With, query.With)
	}
	// A thread is its replies and the message they answer.
	if query.Threads {
		where.add(`m.thread_ts IS NOT NULL AND (m.thread_ts != m.ts OR m.reply_count > 0)`)
	}
	query.Kept.filter(where)
}

// placesExcept are the conversations left of those given without the ones a
// search leaves out: those named (-in:), and those of a kind (-is:dm).
func (store *Store) placesExcept(ctx context.Context, viewer int64, of []int64, except []Query) ([]int64, error) {
	for _, one := range except {
		left := one.In
		if one.narrowed() {
			narrowed, err := store.narrow(ctx, viewer, of, one.Kept)
			if err != nil {
				return nil, err
			}
			left = narrowed
		}
		if len(left) > 0 {
			of = slices.DeleteFunc(slices.Clone(of), func(place int64) bool { return slices.Contains(left, place) })
		}
	}
	return of, nil
}
