package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
	"github.com/uptrace/bun"
)

func (s *Store) GetSetting(ctx context.Context, namespace string) (usecase.SettingRecord, bool, error) {
	var record usecase.SettingRecord
	var document string
	err := s.SQL.QueryRowContext(ctx,
		`SELECT revision, document_json, updated_at_ms FROM settings WHERE namespace = ?`, namespace).
		Scan(&record.Revision, &document, &record.UpdatedAtMs)
	if errors.Is(err, sql.ErrNoRows) {
		return record, false, nil
	}
	if err != nil {
		return record, false, err
	}
	record.Namespace = namespace
	record.DocumentJSON = json.RawMessage(document)
	return record, true, nil
}

func (s *Store) PutSetting(ctx context.Context, namespace string, document json.RawMessage, expectedRevision *int64, nowMs int64) (usecase.SettingRecord, error) {
	record := usecase.SettingRecord{
		Namespace: namespace, DocumentJSON: document, UpdatedAtMs: nowMs,
	}
	err := s.DB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var current int64
		var documentText string
		var updatedAt int64
		err := tx.QueryRowContext(ctx,
			`SELECT revision, document_json, updated_at_ms FROM settings WHERE namespace = ?`, namespace).
			Scan(&current, &documentText, &updatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			if expectedRevision != nil && *expectedRevision != 0 {
				return usecase.ErrRevisionConflict
			}
			record.Revision = 1
			_, err = tx.ExecContext(ctx,
				`INSERT INTO settings(namespace, revision, document_json, updated_at_ms) VALUES (?, ?, ?, ?)`,
				namespace, record.Revision, string(document), nowMs)
			return err
		}
		if err != nil {
			return err
		}
		if expectedRevision != nil && *expectedRevision != current {
			return usecase.ErrRevisionConflict
		}
		record.Revision = current + 1
		_, err = tx.ExecContext(ctx,
			`UPDATE settings SET revision = ?, document_json = ?, updated_at_ms = ? WHERE namespace = ?`,
			record.Revision, string(document), nowMs, namespace)
		return err
	})
	if err != nil {
		return record, err
	}
	return record, nil
}

func (s *Store) GetSnapshot(ctx context.Context, profileID, kind string) (*usecase.SnapshotRecord, bool, error) {
	var record usecase.SnapshotRecord
	var payload string
	err := s.SQL.QueryRowContext(ctx,
		`SELECT profile_id, kind, captured_at_ms, payload_json, sha256 FROM recognition_snapshots WHERE profile_id = ? AND kind = ?`,
		profileID, kind).Scan(&record.ProfileID, &record.Kind, &record.CapturedAtMs, &payload, &record.SHA256)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	record.PayloadJSON = json.RawMessage(payload)
	return &record, true, nil
}

func (s *Store) PutSnapshot(ctx context.Context, record usecase.SnapshotRecord) error {
	_, err := s.SQL.ExecContext(ctx,
		`INSERT INTO recognition_snapshots(profile_id, kind, captured_at_ms, payload_json, sha256)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(profile_id, kind) DO UPDATE SET
		   captured_at_ms = excluded.captured_at_ms,
		   payload_json = excluded.payload_json,
		   sha256 = excluded.sha256
		 WHERE excluded.captured_at_ms >= recognition_snapshots.captured_at_ms`,
		record.ProfileID, record.Kind, record.CapturedAtMs, string(record.PayloadJSON), record.SHA256)
	return err
}
