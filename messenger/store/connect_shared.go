package store

import (
	"context"
	"database/sql"
	"errors"
)

// SharedBesides says whether a conversation kept here is shared with a
// server by an invitation other than one: another of its people took theirs
// before.
func (store *Store) SharedBesides(ctx context.Context, conversation int64, server, invite string) (bool, error) {
	var shared bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM connect_invites WHERE conversation = ? AND server = ? AND id != ?
		AND direction = 'outgoing' AND status = 'approved')`, conversation, server, invite).Scan(&shared)
	return shared, err
}

// TeamSharing is the organization of a server's that a conversation kept here
// is shared with, "" where none is known.
func (store *Store) TeamSharing(ctx context.Context, conversation int64, server string) (string, error) {
	var team string
	err := store.db.QueryRowContext(ctx, `SELECT coalesce((SELECT external_team FROM connect_invites WHERE conversation = ?1 AND server = ?2 AND direction = 'outgoing'
			AND external_team IS NOT NULL ORDER BY status = 'approved' DESC, created_at DESC LIMIT 1),
		(SELECT id FROM external_teams WHERE server = ?2 ORDER BY disconnected_at IS NOT NULL, connected_at LIMIT 1), '')`, conversation, server).Scan(&team)
	return team, err
}

// CopyShared is the organization that shares a copy here — its host's, ""
// where it isn't known —, and whether it is shared now: an invitation to it
// taken here stands approved, not one that waits on its host's
// administrators alone.
func (store *Store) CopyShared(ctx context.Context, conversation int64) (team string, shared bool, err error) {
	err = store.db.QueryRowContext(ctx, `SELECT coalesce(i.external_team, (SELECT t.id FROM external_teams AS t WHERE t.server = i.server
			ORDER BY t.disconnected_at IS NOT NULL, t.connected_at LIMIT 1), ''), i.status = 'approved'
		FROM connect_invites AS i WHERE i.conversation = ? AND i.direction = 'incoming'
		ORDER BY i.status = 'approved' DESC, i.created_at DESC LIMIT 1`, conversation).Scan(&team, &shared)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return team, shared, err
}

// TeamsOn are the organizations of other servers connected in a
// conversation, kept here or there, by name.
func (store *Store) TeamsOn(ctx context.Context, conversation int64) ([]ExternalTeam, error) {
	servers, err := store.ServersOf(ctx, []int64{conversation})
	if err != nil || len(servers[conversation]) == 0 {
		return nil, err
	}
	teams, err := store.ExternalTeams(ctx)
	if err != nil {
		return nil, err
	}
	on := []ExternalTeam{}
	for _, team := range teams {
		for _, server := range servers[conversation] {
			if team.Server == server && team.Ended == 0 && !team.Waits {
				on = append(on, team)
			}
		}
	}
	return on, nil
}

// ProfileChanged is when someone's profile in an organization last changed,
// in Unix seconds, 0 for one who has none kept.
func (store *Store) ProfileChanged(ctx context.Context, org string, user int64) (int64, error) {
	var at int64
	err := store.db.QueryRowContext(ctx, `SELECT updated_at FROM profiles WHERE user = ? AND org = ?`, user, org).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return at, err
}

// WorkspaceMade is when a workspace was made, in Unix seconds.
func (store *Store) WorkspaceMade(ctx context.Context, id string) (int64, error) {
	var at int64
	err := store.db.QueryRowContext(ctx, `SELECT created_at FROM workspaces WHERE id = ?`, id).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return at, err
}
