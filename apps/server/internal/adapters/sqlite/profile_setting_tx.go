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

func (s *Store) UpdateProfileAndSetting(ctx context.Context, item *profile.Profile, namespace string, document json.RawMessage, expectedRevision *int64, nowMs int64) error {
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
		result, err := tx.ExecContext(ctx,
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
		var current int64
		err = tx.QueryRowContext(ctx,
			`SELECT revision FROM settings WHERE namespace = ?`, namespace).Scan(&current)
		if errors.Is(err, sql.ErrNoRows) {
			if expectedRevision != nil && *expectedRevision != 0 {
				return usecase.ErrRevisionConflict
			}
			_, err = tx.ExecContext(ctx,
				`INSERT INTO settings(namespace, revision, document_json, updated_at_ms) VALUES (?, 1, ?, ?)`,
				namespace, string(document), nowMs)
			return err
		}
		if err != nil {
			return err
		}
		if expectedRevision != nil && *expectedRevision != current {
			return usecase.ErrRevisionConflict
		}
		_, err = tx.ExecContext(ctx,
			`UPDATE settings SET revision = ?, document_json = ?, updated_at_ms = ? WHERE namespace = ?`,
			current+1, string(document), nowMs, namespace)
		return err
	})
}
