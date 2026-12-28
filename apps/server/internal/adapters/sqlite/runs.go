package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
	"github.com/uptrace/bun"
)

type sqlExecutor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

const runColumns = `id, operation_id, state, device_key, profile_id, plan_id, input_json, input_hash,
	result_json, result_ref, error_json, progress_json, sequence, terminal_sequence,
	created_at_ms, started_at_ms, updated_at_ms, finished_at_ms, revision, start_intent, stop_intent,
	recovery_json, trigger_json`

func scanRun(scanner interface{ Scan(dest ...any) error }) (*run.Run, error) {
	var (
		id, operationID, state, deviceKey, inputJSON, inputHash           string
		profileID, planID, resultJSON, resultRef, errorJSON, progressJSON sql.NullString
		recoveryJSON, triggerJSON, stopIntent                             sql.NullString
		sequence, createdAtMs, revision                                   int64
		terminalSequence, startedAtMs, updatedAtMs, finishedAtMs          sql.NullInt64
		startIntent                                                       int
	)
	if err := scanner.Scan(
		&id, &operationID, &state, &deviceKey, &profileID, &planID, &inputJSON, &inputHash,
		&resultJSON, &resultRef, &errorJSON, &progressJSON, &sequence, &terminalSequence,
		&createdAtMs, &startedAtMs, &updatedAtMs, &finishedAtMs, &revision, &startIntent, &stopIntent,
		&recoveryJSON, &triggerJSON,
	); err != nil {
		return nil, err
	}
	item := &run.Run{
		ID: id, OperationID: operationID, State: run.State(state), DeviceKey: deviceKey,
		InputJSON: json.RawMessage(inputJSON), InputHash: inputHash,
		Sequence: sequence, CreatedAtMs: createdAtMs, Revision: revision, StartIntent: startIntent != 0,
	}
	item.ProfileID = nullableString(profileID)
	item.PlanID = nullableString(planID)
	item.ResultJSON = rawJSON(resultJSON)
	item.ResultRef = rawJSON(resultRef)
	item.ErrorJSON = rawJSON(errorJSON)
	item.ProgressJSON = rawJSON(progressJSON)
	item.RecoveryJSON = rawJSON(recoveryJSON)
	item.TriggerJSON = rawJSON(triggerJSON)
	item.StopIntent = nullableString(stopIntent)
	item.TerminalSequence = nullableInt64(terminalSequence)
	item.StartedAtMs = nullableInt64(startedAtMs)
	item.UpdatedAtMs = nullableInt64(updatedAtMs)
	item.FinishedAtMs = nullableInt64(finishedAtMs)
	return item, nil
}

func nullableString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	text := value.String
	return &text
}

func nullableInt64(value sql.NullInt64) *int64 {
	if !value.Valid {
		return nil
	}
	n := value.Int64
	return &n
}

func rawJSON(value sql.NullString) json.RawMessage {
	if !value.Valid || strings.TrimSpace(value.String) == "" {
		return nil
	}
	return json.RawMessage(value.String)
}

func (s *Store) FindIdempotency(ctx context.Context, scope, key string) (usecase.IdempotencyRecord, bool, error) {
	var record usecase.IdempotencyRecord
	record.Scope = scope
	record.Key = key
	err := s.SQL.QueryRowContext(ctx,
		`SELECT run_id, input_hash, created_at_ms FROM idempotency WHERE scope = ? AND key = ?`,
		scope, key).Scan(&record.RunID, &record.InputHash, &record.CreatedAtMs)
	if errors.Is(err, sql.ErrNoRows) {
		return record, false, nil
	}
	if err != nil {
		return record, false, err
	}
	return record, true, nil
}

func (s *Store) DeviceBusy(ctx context.Context, deviceKey string) (bool, error) {
	var exists bool
	err := s.SQL.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM runs WHERE device_key = ? AND state IN ('queued', 'running', 'paused', 'stopping'))`,
		deviceKey).Scan(&exists)
	return exists, err
}

func (s *Store) CreateRun(ctx context.Context, item *run.Run, idem *usecase.IdempotencyRecord, initialEvents []usecase.EventWrite) error {
	return s.DB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(sequence), 0) + 1 FROM runs`).Scan(&item.Sequence); err != nil {
			return err
		}
		startIntent := 0
		if item.StartIntent {
			startIntent = 1
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO runs(id, operation_id, state, device_key, profile_id, plan_id, input_json, input_hash,
			  result_json, result_ref, error_json, progress_json, sequence, terminal_sequence,
			  created_at_ms, started_at_ms, updated_at_ms, finished_at_ms, revision, start_intent, stop_intent,
			  recovery_json, trigger_json)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, ?, ?, ?, ?, 1, ?, NULL, ?, ?)`,
			item.ID, item.OperationID, string(item.State), item.DeviceKey,
			nullablePointer(item.ProfileID), nullablePointer(item.PlanID),
			string(item.InputJSON), item.InputHash,
			nullableRaw(item.ResultJSON), nullableRaw(item.ResultRef), nullableRaw(item.ErrorJSON),
			nullableRaw(item.ProgressJSON), item.Sequence, item.CreatedAtMs,
			nullableInt64Pointer(item.StartedAtMs), item.CreatedAtMs, nullableInt64Pointer(item.FinishedAtMs),
			startIntent, nullableRaw(item.RecoveryJSON), nullableRaw(item.TriggerJSON)); err != nil {
			return err
		}
		lastSeq := int64(0)
		for _, event := range initialEvents {
			lastSeq++
			at := event.AtMs
			if at == 0 {
				at = item.CreatedAtMs
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO run_events(run_id, seq, at_ms, type, payload_json) VALUES (?, ?, ?, ?, ?)`,
				item.ID, lastSeq, at, event.Type, nullableRaw(event.PayloadJSON)); err != nil {
				return err
			}
		}
		if lastSeq > 1 || (lastSeq == 1 && len(initialEvents) > 0) {
			if _, err := tx.ExecContext(ctx, `UPDATE runs SET revision = ? WHERE id = ?`, lastSeq, item.ID); err != nil {
				return err
			}
			item.Revision = lastSeq
		}
		if idem != nil {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO idempotency(scope, key, run_id, input_hash, created_at_ms) VALUES (?, ?, ?, ?, ?)`,
				idem.Scope, idem.Key, idem.RunID, idem.InputHash, idem.CreatedAtMs); err != nil {
				if strings.Contains(strings.ToLower(err.Error()), "unique") {
					return usecase.ErrConflict
				}
				return err
			}
		}
		return nil
	})
}

func nullablePointer(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullableInt64Pointer(value *int64) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullableRaw(value json.RawMessage) any {
	if len(value) == 0 {
		return nil
	}
	return string(value)
}

func (s *Store) GetRun(ctx context.Context, id string) (*run.Run, error) {
	row := s.SQL.QueryRowContext(ctx, `SELECT `+runColumns+` FROM runs WHERE id = ?`, id)
	item, err := scanRun(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, usecase.ErrNotFound
	}
	return item, err
}

func (s *Store) ListRuns(ctx context.Context, filter usecase.RunListFilter) ([]*run.Run, bool, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	where := []string{"1 = 1"}
	args := []any{}
	if filter.Active {
		where = append(where, "state IN ('queued', 'running', 'paused', 'stopping')")
	} else if filter.Terminal {
		where = append(where, "state IN ('succeeded', 'failed', 'stopped', 'interrupted')")
	}
	if filter.AfterSequence > 0 {
		where = append(where, "sequence < ?")
		args = append(args, filter.AfterSequence)
	}
	args = append(args, limit+1)
	rows, err := s.SQL.QueryContext(ctx,
		`SELECT `+runColumns+` FROM runs WHERE `+strings.Join(where, " AND ")+` ORDER BY sequence DESC LIMIT ?`, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	items := make([]*run.Run, 0, limit+1)
	for rows.Next() {
		item, err := scanRun(rows)
		if err != nil {
			return nil, false, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	return items, hasMore, nil
}

func (s *Store) UpdateRun(ctx context.Context, update usecase.RunUpdate) (int64, error) {
	var revision int64
	err := s.DB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var currentState string
		var currentRevision int64
		err := tx.QueryRowContext(ctx, `SELECT state, revision FROM runs WHERE id = ?`, update.RunID).Scan(&currentState, &currentRevision)
		if errors.Is(err, sql.ErrNoRows) {
			return usecase.ErrNotFound
		}
		if err != nil {
			return err
		}
		if update.FromState != "" && currentState != update.FromState {
			return usecase.ErrStateConflict
		}
		var maxSeq int64
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) FROM run_events WHERE run_id = ?`, update.RunID).Scan(&maxSeq); err != nil {
			return err
		}
		sets := []string{"state = ?"}
		args := []any{update.ToState}
		if update.StartedAtMs != nil {
			sets = append(sets, "started_at_ms = ?")
			args = append(args, *update.StartedAtMs)
		}
		if update.FinishedAtMs != nil {
			sets = append(sets, "finished_at_ms = ?")
			args = append(args, *update.FinishedAtMs)
		}
		if update.UpdatedAtMs > 0 {
			sets = append(sets, "updated_at_ms = ?")
			args = append(args, update.UpdatedAtMs)
		}
		if update.ResultJSON != nil {
			sets = append(sets, "result_json = ?")
			args = append(args, nullableRaw(*update.ResultJSON))
		}
		if update.ResultRef != nil {
			sets = append(sets, "result_json = NULL", "result_ref = ?")
			args = append(args, nullableRaw(*update.ResultRef))
		}
		if update.ErrorJSON != nil {
			sets = append(sets, "error_json = ?")
			args = append(args, nullableRaw(*update.ErrorJSON))
		}
		if update.RecoveryJSON != nil {
			sets = append(sets, "recovery_json = ?")
			args = append(args, nullableRaw(*update.RecoveryJSON))
		}
		if update.ProgressJSON != nil {
			sets = append(sets, "progress_json = ?")
			args = append(args, nullableRaw(*update.ProgressJSON))
		}
		if update.ClearStopIntent {
			sets = append(sets, "stop_intent = NULL")
		} else if update.StopIntent != nil {
			sets = append(sets, "stop_intent = ?")
			args = append(args, *update.StopIntent)
		}
		if update.StartIntent != nil {
			sets = append(sets, "start_intent = ?")
			if *update.StartIntent {
				args = append(args, 1)
			} else {
				args = append(args, 0)
			}
		}
		lastSeq := maxSeq + int64(len(update.Events))
		if len(update.Events) > 0 {
			sets = append(sets, "revision = ?")
			args = append(args, lastSeq)
		}
		if run.State(update.ToState).Terminal() {
			sets = append(sets, "terminal_sequence = COALESCE(terminal_sequence, (SELECT COALESCE(MAX(terminal_sequence), 0) + 1 FROM runs))")
		}
		args = append(args, update.RunID, currentState)
		result, err := tx.ExecContext(ctx,
			`UPDATE runs SET `+strings.Join(sets, ", ")+` WHERE id = ? AND state = ?`, args...)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return usecase.ErrStateConflict
		}
		seq := maxSeq
		for _, event := range update.Events {
			seq++
			at := event.AtMs
			if at == 0 {
				at = update.UpdatedAtMs
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO run_events(run_id, seq, at_ms, type, payload_json) VALUES (?, ?, ?, ?, ?)`,
				update.RunID, seq, at, event.Type, nullableRaw(event.PayloadJSON)); err != nil {
				return err
			}
		}
		if len(update.Events) > 0 {
			finalSeq, trimErr := trimRunEventsTx(ctx, tx, update.RunID, seq, update.UpdatedAtMs)
			if trimErr != nil {
				return trimErr
			}
			if finalSeq > lastSeq {
				if _, err := tx.ExecContext(ctx, `UPDATE runs SET revision = ? WHERE id = ?`, finalSeq, update.RunID); err != nil {
					return err
				}
			}
			revision = finalSeq
		} else {
			revision = currentRevision
		}
		return nil
	})
	return revision, err
}

func (s *Store) AppendEvents(ctx context.Context, runID string, events []usecase.EventWrite, progressJSON *json.RawMessage, updatedAtMs int64) (int64, error) {
	var revision int64
	err := s.DB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM runs WHERE id = ?`, runID).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			return usecase.ErrNotFound
		}
		var maxSeq int64
		currentRevision := int64(0)
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) FROM run_events WHERE run_id = ?`, runID).Scan(&maxSeq); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT revision FROM runs WHERE id = ?`, runID).Scan(&currentRevision); err != nil {
			return err
		}
		seq := maxSeq
		for _, event := range events {
			seq++
			at := event.AtMs
			if at == 0 {
				at = updatedAtMs
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO run_events(run_id, seq, at_ms, type, payload_json) VALUES (?, ?, ?, ?, ?)`,
				runID, seq, at, event.Type, nullableRaw(event.PayloadJSON)); err != nil {
				return err
			}
		}
		sets := []string{}
		args := []any{}
		if len(events) > 0 {
			finalSeq, trimErr := trimRunEventsTx(ctx, tx, runID, seq, updatedAtMs)
			if trimErr != nil {
				return trimErr
			}
			revision = finalSeq
			sets = append(sets, "revision = ?")
			args = append(args, revision)
		} else {
			revision = currentRevision
		}
		if progressJSON != nil {
			sets = append(sets, "progress_json = ?")
			args = append(args, nullableRaw(*progressJSON))
		}
		if updatedAtMs > 0 {
			sets = append(sets, "updated_at_ms = ?")
			args = append(args, updatedAtMs)
		}
		if len(sets) == 0 {
			return nil
		}
		args = append(args, runID)
		_, err := tx.ExecContext(ctx, `UPDATE runs SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...)
		return err
	})
	return revision, err
}

func (s *Store) RecoverInterrupted(ctx context.Context, nowMs int64) ([]usecase.RecoveredRun, error) {
	recovered := make([]usecase.RecoveredRun, 0)
	rows, err := s.SQL.QueryContext(ctx,
		`SELECT id, state, input_json, progress_json, started_at_ms FROM runs WHERE state IN ('queued', 'running', 'paused', 'stopping') ORDER BY sequence ASC`)
	if err != nil {
		return nil, err
	}
	type pending struct {
		id        string
		state     string
		inputJSON string
		progress  sql.NullString
		startedAt sql.NullInt64
	}
	pendingRuns := make([]pending, 0)
	for rows.Next() {
		var item pending
		if err := rows.Scan(&item.id, &item.state, &item.inputJSON, &item.progress, &item.startedAt); err != nil {
			rows.Close()
			return nil, err
		}
		pendingRuns = append(pendingRuns, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for _, item := range pendingRuns {
		recovery, _ := json.Marshal(map[string]any{
			"source": "server_restart", "previousState": item.state, "deviceState": "unknown",
		})
		errorInfo := &run.ErrorInfo{
			Code: "execution.interrupted", Message: "服务重启前执行尚未结束，已标记为中断且不会自动续跑", Retryable: false,
		}
		errorPayload, _ := json.Marshal(errorInfo)
		stateEvent, _ := json.Marshal(map[string]any{"state": "interrupted", "previousState": item.state})
		terminalEvent, _ := json.Marshal(map[string]any{"state": "interrupted", "reason": "server_restart"})
		resultRaw, resultRef := usecase.StoredTerminalResultPayload(
			filepath.Dir(s.Path), item.id, json.RawMessage(item.inputJSON), rawJSON(item.progress),
			run.StateInterrupted, errorInfo, nullableInt64(item.startedAt), nowMs,
		)
		update := usecase.RunUpdate{
			RunID: item.id, FromState: item.state, ToState: string(run.StateInterrupted),
			FinishedAtMs: &nowMs, UpdatedAtMs: nowMs,
			ResultJSON: resultRaw, ResultRef: resultRef,
			ErrorJSON: ptrRaw(errorPayload), RecoveryJSON: ptrRaw(recovery),
			StartIntent: boolPtr(false), ClearStopIntent: true,
			Events: []usecase.EventWrite{
				{Type: run.EventState, PayloadJSON: stateEvent, AtMs: nowMs},
				{Type: run.EventTerminal, PayloadJSON: terminalEvent, AtMs: nowMs},
			},
		}
		if _, err := s.UpdateRun(ctx, update); err != nil {
			return recovered, fmt.Errorf("recover run %s: %w", item.id, err)
		}
		recovered = append(recovered, usecase.RecoveredRun{ID: item.id, PreviousState: item.state})
	}
	return recovered, nil
}

func ptrRaw(value json.RawMessage) *json.RawMessage {
	return &value
}

func boolPtr(value bool) *bool {
	return &value
}
