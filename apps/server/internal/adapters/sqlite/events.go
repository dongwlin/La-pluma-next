package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/uptrace/bun"
)

const maxRunEvents = 5000

func trimRunEventsTx(ctx context.Context, tx bun.Tx, runID string, maxSeq int64, nowMs int64) (int64, error) {
	var count int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM run_events WHERE run_id = ?`, runID).Scan(&count); err != nil {
		return maxSeq, err
	}
	if count <= maxRunEvents {
		return maxSeq, nil
	}
	trimmed := int64(0)
	excess := count - maxRunEvents
	for _, eventType := range []string{run.EventProgress, run.EventStep} {
		if excess <= 0 {
			break
		}
		result, err := tx.ExecContext(ctx,
			`DELETE FROM run_events WHERE rowid IN (
			   SELECT rowid FROM run_events WHERE run_id = ? AND type = ? ORDER BY seq ASC LIMIT ?
			 )`, runID, eventType, excess)
		if err != nil {
			return maxSeq, err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return maxSeq, err
		}
		trimmed += affected
		excess -= affected
	}
	if trimmed == 0 {
		return maxSeq, nil
	}
	nextSeq := maxSeq + 1
	payload, _ := json.Marshal(map[string]any{"trimmed": trimmed})
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO run_events(run_id, seq, at_ms, type, payload_json) VALUES (?, ?, ?, ?, ?)`,
		runID, nextSeq, nowMs, run.EventEventsTruncated, string(payload)); err != nil {
		return maxSeq, err
	}
	return nextSeq, nil
}

func (s *Store) ListEvents(ctx context.Context, runID string, afterSeq int64, limit int) ([]run.Event, error) {
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}
	rows, err := s.SQL.QueryContext(ctx,
		`SELECT run_id, seq, at_ms, type, payload_json FROM run_events WHERE run_id = ? AND seq > ? ORDER BY seq ASC LIMIT ?`,
		runID, afterSeq, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := make([]run.Event, 0)
	for rows.Next() {
		var event run.Event
		var payload sql.NullString
		if err := rows.Scan(&event.RunID, &event.Seq, &event.AtMs, &event.Type, &payload); err != nil {
			return nil, err
		}
		event.PayloadJSON = rawJSON(payload)
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return events, nil
}
