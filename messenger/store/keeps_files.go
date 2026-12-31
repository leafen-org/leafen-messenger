package store

import (
	"context"
	"encoding/json"
)

// KeepsFiles is a workspace that keeps its files from being downloaded: to its
// people's computers, but for those at some addresses and ranges (From), and to
// their phones.
type KeepsFiles struct {
	Workspace, Org string
	Computers      bool     `json:"file_downloads_off"`
	Phones         bool     `json:"file_downloads_off_mobile"`
	From           []string `json:"file_downloads_ips"`
}

// KeepingFiles are the workspaces that do, none on most servers. Every file
// answered asks: their settings are read only where they say so somewhere.
func (store *Store) KeepingFiles(ctx context.Context) ([]KeepsFiles, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT w.id, w.org, s.value FROM workspaces AS w
		JOIN workspace_settings AS s ON s.workspace = w.id AND s.key = 'settings' AND (instr(s.value, '"file_downloads_off":true') OR instr(s.value, '"file_downloads_off_mobile":true'))
		WHERE w.deleted_at IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keeping := []KeepsFiles{}
	for rows.Next() {
		one, said := KeepsFiles{}, ""
		if err := rows.Scan(&one.Workspace, &one.Org, &said); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(said), &one); err != nil {
			return nil, err
		}
		if one.Computers || one.Phones {
			keeping = append(keeping, one)
		}
	}
	return keeping, rows.Err()
}
