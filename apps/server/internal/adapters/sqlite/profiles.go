package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
	"github.com/uptrace/bun"
)

const profileColumns = `id, name, connection_json, instance_options_json, task_flow_json, active, created_at_ms, updated_at_ms`

func scanProfile(scanner interface{ Scan(dest ...any) error }) (*profile.Profile, error) {
	var (
		id, name, connectionJSON, instanceOptionsJSON, taskFlowJSON string
		active                                                      int
		createdAt, updatedAt                                        int64
	)
	if err := scanner.Scan(&id, &name, &connectionJSON, &instanceOptionsJSON, &taskFlowJSON, &active, &createdAt, &updatedAt); err != nil {
		return nil, err
	}
	item := &profile.Profile{
		ID: id, Name: name, TaskFlow: json.RawMessage(taskFlowJSON),
		Active: active == 1, CreatedAtMs: createdAt, UpdatedAtMs: updatedAt,
	}
	if err := json.Unmarshal([]byte(connectionJSON), &item.Connection); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(instanceOptionsJSON), &item.InstanceOptions); err != nil {
		return nil, err
	}
	if item.InstanceOptions == nil {
		item.InstanceOptions = map[string]any{}
	}
	return item, nil
}

func (s *Store) ListProfiles(ctx context.Context) ([]profile.Profile, error) {
	rows, err := s.SQL.QueryContext(ctx, `SELECT `+profileColumns+` FROM profiles ORDER BY created_at_ms ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]profile.Profile, 0)
	for rows.Next() {
		item, err := scanProfile(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Store) GetProfile(ctx context.Context, id string) (*profile.Profile, error) {
	row := s.SQL.QueryRowContext(ctx, `SELECT `+profileColumns+` FROM profiles WHERE id = ?`, id)
	item, err := scanProfile(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, usecase.ErrNotFound
	}
	return item, err
}

func (s *Store) ActiveProfile(ctx context.Context) (*profile.Profile, error) {
	row := s.SQL.QueryRowContext(ctx, `SELECT `+profileColumns+` FROM profiles WHERE active = 1 LIMIT 1`)
	item, err := scanProfile(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, usecase.ErrNotFound
	}
	return item, err
}

func (s *Store) CreateProfile(ctx context.Context, item *profile.Profile) error {
	connectionJSON, err := json.Marshal(item.Connection)
	if err != nil {
		return err
	}
	optionsJSON, err := json.Marshal(item.InstanceOptions)
	if err != nil {
		return err
	}
	taskFlow := item.TaskFlow
	if len(taskFlow) == 0 {
		taskFlow = json.RawMessage("[]")
	}
	return s.DB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if item.Active {
			if _, err := tx.ExecContext(ctx, `UPDATE profiles SET active = 0 WHERE active = 1`); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO profiles(id, name, connection_json, instance_options_json, task_flow_json, active, created_at_ms, updated_at_ms)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			item.ID, item.Name, string(connectionJSON), string(optionsJSON), string(taskFlow),
			boolInt(item.Active), item.CreatedAtMs, item.UpdatedAtMs)
		if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
			return usecase.ErrConflict
		}
		return err
	})
}

func (s *Store) UpdateProfile(ctx context.Context, item *profile.Profile) error {
	connectionJSON, err := json.Marshal(item.Connection)
	if err != nil {
		return err
	}
	optionsJSON, err := json.Marshal(item.InstanceOptions)
	if err != nil {
		return err
	}
	taskFlow := item.TaskFlow
	if len(taskFlow) == 0 {
		taskFlow = json.RawMessage("[]")
	}
	result, err := s.SQL.ExecContext(ctx,
		`UPDATE profiles SET name = ?, connection_json = ?, instance_options_json = ?, task_flow_json = ?, updated_at_ms = ?
		 WHERE id = ?`,
		item.Name, string(connectionJSON), string(optionsJSON), string(taskFlow), item.UpdatedAtMs, item.ID)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return usecase.ErrConflict
		}
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return usecase.ErrNotFound
	}
	return nil
}

func (s *Store) DeleteProfile(ctx context.Context, id string, deleteData bool) ([]string, error) {
	removedPlans := make([]string, 0)
	err := s.DB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var active int
		err := tx.QueryRowContext(ctx, `SELECT active FROM profiles WHERE id = ?`, id).Scan(&active)
		if errors.Is(err, sql.ErrNoRows) {
			return usecase.ErrNotFound
		}
		if err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT DISTINCT plan_id FROM plan_profiles WHERE profile_id = ? ORDER BY plan_id`, id)
		if err != nil {
			return err
		}
		for rows.Next() {
			var planID string
			if err := rows.Scan(&planID); err != nil {
				rows.Close()
				return err
			}
			removedPlans = append(removedPlans, planID)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		for _, planID := range removedPlans {
			if _, err := tx.ExecContext(ctx, `DELETE FROM plans WHERE id = ?`, planID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE plans SET timezone_profile_id = NULL WHERE timezone_profile_id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM profiles WHERE id = ?`, id); err != nil {
			return err
		}
		if deleteData {
			for _, query := range []string{
				`DELETE FROM drop_records WHERE profile_id = ?`,
				`DELETE FROM recognition_snapshots WHERE profile_id = ?`,
				`DELETE FROM copilot_progress WHERE profile_id = ?`,
			} {
				if _, err := tx.ExecContext(ctx, query, id); err != nil {
					return err
				}
			}
		}
		if active == 1 {
			var fallback string
			err := tx.QueryRowContext(ctx, `SELECT id FROM profiles ORDER BY created_at_ms ASC, id ASC LIMIT 1`).Scan(&fallback)
			if err == nil {
				if _, err := tx.ExecContext(ctx, `UPDATE profiles SET active = 1 WHERE id = ?`, fallback); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return removedPlans, nil
}

func (s *Store) SetActiveProfile(ctx context.Context, id string, nowMs int64) error {
	return s.DB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM profiles WHERE id = ?`, id).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			return usecase.ErrNotFound
		}
		if _, err := tx.ExecContext(ctx, `UPDATE profiles SET active = 0 WHERE active = 1`); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE profiles SET active = 1, updated_at_ms = ? WHERE id = ?`, nowMs, id)
		return err
	})
}

func (s *Store) ProfileNameExists(ctx context.Context, name, excludeID string) (bool, error) {
	var exists bool
	err := s.SQL.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM profiles WHERE name = ? COLLATE NOCASE AND id != ?)`, name, excludeID).Scan(&exists)
	return exists, err
}

func (s *Store) HasActiveRunForProfile(ctx context.Context, id string) (bool, error) {
	var exists bool
	err := s.SQL.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM runs WHERE profile_id = ? AND state IN ('queued', 'running', 'paused', 'stopping'))`,
		id).Scan(&exists)
	return exists, err
}

func (s *Store) CountProfiles(ctx context.Context) (int, error) {
	var count int
	err := s.SQL.QueryRowContext(ctx, `SELECT COUNT(*) FROM profiles`).Scan(&count)
	return count, err
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
