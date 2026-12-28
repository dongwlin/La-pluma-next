package sqlite

import (
	"context"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

func (s *Store) ListCopilotProgress(ctx context.Context, profileID, setID string) (map[string]int64, error) {
	rows, err := s.SQL.QueryContext(ctx,
		`SELECT entry_key, completed_at_ms FROM copilot_progress WHERE profile_id = ? AND set_id = ?`,
		profileID, setID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]int64{}
	for rows.Next() {
		var key string
		var completedAt int64
		if err := rows.Scan(&key, &completedAt); err != nil {
			return nil, err
		}
		result[key] = completedAt
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Store) SaveCopilotProgress(ctx context.Context, profileID, setID, entryKey string, completedAtMs int64) error {
	_, err := s.SQL.ExecContext(ctx,
		`INSERT INTO copilot_progress(profile_id, set_id, entry_key, completed_at_ms)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(profile_id, set_id, entry_key) DO UPDATE SET completed_at_ms = excluded.completed_at_ms`,
		profileID, setID, entryKey, completedAtMs)
	return err
}

func (s *Store) ResetCopilotProgress(ctx context.Context, profileID, setID string) error {
	_, err := s.SQL.ExecContext(ctx,
		`DELETE FROM copilot_progress WHERE profile_id = ? AND set_id = ?`, profileID, setID)
	return err
}

var _ usecase.CopilotProgressRepository = (*Store)(nil)
