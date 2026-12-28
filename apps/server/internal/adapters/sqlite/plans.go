package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/plan"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
	"github.com/uptrace/bun"
)

func (s *Store) loadPlan(ctx context.Context, executor sqlExecutor, planID string) (*plan.Plan, error) {
	var id, name, failurePolicy string
	var timezone sql.NullString
	var createdAt, updatedAt int64
	err := executor.QueryRowContext(ctx,
		`SELECT id, name, failure_policy, timezone_profile_id, created_at_ms, updated_at_ms FROM plans WHERE id = ?`, planID).
		Scan(&id, &name, &failurePolicy, &timezone, &createdAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, usecase.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	item := &plan.Plan{
		ID: id, Name: name, FailurePolicy: plan.NormalizeFailurePolicy(failurePolicy),
		TimezoneProfileID: nullableString(timezone), CreatedAtMs: createdAt, UpdatedAtMs: updatedAt,
		ProfileIDs: []string{}}
	rows, err := executor.QueryContext(ctx,
		`SELECT profile_id FROM plan_profiles WHERE plan_id = ? ORDER BY position ASC`, planID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var profileID string
		if err := rows.Scan(&profileID); err != nil {
			rows.Close()
			return nil, err
		}
		item.ProfileIDs = append(item.ProfileIDs, profileID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	var enabled int
	var timesJSON, pausedJSON string
	var registeredAt sql.NullInt64
	var lastError sql.NullString
	err = executor.QueryRowContext(ctx,
		`SELECT enabled, times_json, paused_times_json, registered_at_ms, last_error FROM plan_schedules WHERE plan_id = ?`, planID).
		Scan(&enabled, &timesJSON, &pausedJSON, &registeredAt, &lastError)
	if err == nil {
		var times, paused []string
		if err := json.Unmarshal([]byte(timesJSON), &times); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(pausedJSON), &paused); err != nil {
			return nil, err
		}
		item.Schedule = plan.Schedule{
			Enabled: enabled == 1, Times: times, PausedTimes: paused,
			RegisteredAtMs: nullableInt64(registeredAt), LastError: nullableString(lastError),
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	return item, nil
}

func (s *Store) ListPlans(ctx context.Context) ([]plan.Plan, error) {
	rows, err := s.SQL.QueryContext(ctx, `SELECT id FROM plans ORDER BY created_at_ms ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	items := make([]plan.Plan, 0, len(ids))
	for _, id := range ids {
		item, err := s.loadPlan(ctx, s.SQL, id)
		if err != nil {
			return nil, err
		}
		items = append(items, *item)
	}
	return items, nil
}

func (s *Store) GetPlan(ctx context.Context, id string) (*plan.Plan, error) {
	return s.loadPlan(ctx, s.SQL, id)
}

func (s *Store) CreatePlan(ctx context.Context, item *plan.Plan) error {
	timesJSON, err := json.Marshal(item.Schedule.Times)
	if err != nil {
		return err
	}
	pausedJSON, err := json.Marshal(item.Schedule.PausedTimes)
	if err != nil {
		return err
	}
	return s.DB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO plans(id, name, failure_policy, timezone_profile_id, created_at_ms, updated_at_ms)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			item.ID, item.Name, item.FailurePolicy, nullablePointer(item.TimezoneProfileID),
			item.CreatedAtMs, item.UpdatedAtMs)
		if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
			return usecase.ErrConflict
		}
		if err != nil {
			return err
		}
		for position, profileID := range item.ProfileIDs {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO plan_profiles(plan_id, profile_id, position) VALUES (?, ?, ?)`,
				item.ID, profileID, position); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx,
			`INSERT INTO plan_schedules(plan_id, enabled, times_json, paused_times_json, registered_at_ms, last_error)
			 VALUES (?, ?, ?, ?, NULL, NULL)`,
			item.ID, boolInt(item.Schedule.Enabled), string(timesJSON), string(pausedJSON))
		return err
	})
}

func (s *Store) UpdatePlan(ctx context.Context, item *plan.Plan) error {
	return s.UpdatePlanWithSchedule(ctx, item, nil)
}

func (s *Store) UpdatePlanWithSchedule(ctx context.Context, item *plan.Plan, schedule *plan.Schedule) error {
	return s.DB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		result, err := tx.ExecContext(ctx,
			`UPDATE plans SET name = ?, failure_policy = ?, timezone_profile_id = ?, updated_at_ms = ? WHERE id = ?`,
			item.Name, item.FailurePolicy, nullablePointer(item.TimezoneProfileID), item.UpdatedAtMs, item.ID)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return usecase.ErrNotFound
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM plan_profiles WHERE plan_id = ?`, item.ID); err != nil {
			return err
		}
		for position, profileID := range item.ProfileIDs {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO plan_profiles(plan_id, profile_id, position) VALUES (?, ?, ?)`,
				item.ID, profileID, position); err != nil {
				return err
			}
		}
		if schedule != nil {
			return upsertPlanScheduleTx(ctx, tx, item.ID, *schedule)
		}
		return nil
	})
}

func (s *Store) DeletePlan(ctx context.Context, id string) error {
	result, err := s.SQL.ExecContext(ctx, `DELETE FROM plans WHERE id = ?`, id)
	if err != nil {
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

func (s *Store) HasActiveRunForPlan(ctx context.Context, id string) (bool, error) {
	var exists bool
	err := s.SQL.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM runs WHERE plan_id = ? AND state IN ('queued', 'running', 'paused', 'stopping'))`,
		id).Scan(&exists)
	return exists, err
}

func (s *Store) PutPlanSchedule(ctx context.Context, planID string, schedule plan.Schedule) error {
	return s.DB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM plans WHERE id = ?`, planID).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			return usecase.ErrNotFound
		}
		return upsertPlanScheduleTx(ctx, tx, planID, schedule)
	})
}

func upsertPlanScheduleTx(ctx context.Context, tx bun.Tx, planID string, schedule plan.Schedule) error {
	timesJSON, err := json.Marshal(schedule.Times)
	if err != nil {
		return err
	}
	pausedJSON, err := json.Marshal(schedule.PausedTimes)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO plan_schedules(plan_id, enabled, times_json, paused_times_json, registered_at_ms, last_error)
		 VALUES (?, ?, ?, ?, NULL, NULL)
		 ON CONFLICT(plan_id) DO UPDATE SET
		   enabled = excluded.enabled,
		   times_json = excluded.times_json,
		   paused_times_json = excluded.paused_times_json,
		   registered_at_ms = NULL,
		   last_error = NULL`,
		planID, boolInt(schedule.Enabled), string(timesJSON), string(pausedJSON))
	return err
}

func (s *Store) UpdatePlanScheduleRegistration(ctx context.Context, planID string, registeredAtMs *int64, lastError *string) error {
	result, err := s.SQL.ExecContext(ctx,
		`UPDATE plan_schedules SET registered_at_ms = ?, last_error = ? WHERE plan_id = ?`,
		nullableInt64Pointer(registeredAtMs), nullablePointer(lastError), planID)
	if err != nil {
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
