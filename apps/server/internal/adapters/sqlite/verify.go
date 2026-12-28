package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

var requiredSettingsNamespaces = []string{
	"notifications", "maintenance", "ui", "preview", "automation", "training", "daily_task_marks",
}

func verifyDatabase(ctx context.Context, sqlDB *sql.DB) error {
	rows, err := sqlDB.QueryContext(ctx, "PRAGMA integrity_check")
	if err != nil {
		return err
	}
	var messages []string
	for rows.Next() {
		var message string
		if err := rows.Scan(&message); err != nil {
			rows.Close()
			return err
		}
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if len(messages) != 1 || messages[0] != "ok" {
		return fmt.Errorf("sqlite integrity_check failed: %s", strings.Join(messages, "; "))
	}
	fkRows, err := sqlDB.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	defer fkRows.Close()
	var violations []string
	for fkRows.Next() {
		var table string
		var rowid sql.NullInt64
		var parent string
		var fkid int64
		if err := fkRows.Scan(&table, &rowid, &parent, &fkid); err != nil {
			return err
		}
		violations = append(violations, fmt.Sprintf("%s(rowid=%v)->%s#%d", table, rowid, parent, fkid))
	}
	if err := fkRows.Err(); err != nil {
		return err
	}
	if len(violations) > 0 {
		return fmt.Errorf("foreign_key_check failed: %s", strings.Join(violations, ", "))
	}
	for _, namespace := range requiredSettingsNamespaces {
		var revision int64
		err := sqlDB.QueryRowContext(ctx, `SELECT revision FROM settings WHERE namespace = ?`, namespace).Scan(&revision)
		if err == sql.ErrNoRows {
			return fmt.Errorf("required settings namespace missing: %s", namespace)
		}
		if err != nil {
			return err
		}
		if revision < 1 {
			return fmt.Errorf("settings namespace %s has invalid revision %d", namespace, revision)
		}
	}
	var profileCount, activeCount int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM profiles`).Scan(&profileCount); err != nil {
		return err
	}
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM profiles WHERE active = 1`).Scan(&activeCount); err != nil {
		return err
	}
	if profileCount > 0 && activeCount != 1 {
		return fmt.Errorf("profiles active invariant failed: %d profiles, %d active", profileCount, activeCount)
	}
	if profileCount == 0 && activeCount != 0 {
		return fmt.Errorf("active profiles exist without profiles")
	}
	return nil
}
