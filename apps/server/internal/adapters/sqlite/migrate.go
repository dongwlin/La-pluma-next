package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/adapters/sqlite/legacy"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/adapters/sqlite/migrations"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/config"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/paths"
	"github.com/pressly/goose/v3"
)

const latestSchemaVersion = 6

type MigrationError struct {
	Err           error
	FailedVersion int64
	ReportPath    string
	BackupPath    string
}

func (e *MigrationError) Error() string {
	return e.Err.Error()
}

func (e *MigrationError) Unwrap() error {
	return e.Err
}

type MigrateOptions struct {
	Config config.Config
	Paths  paths.Paths
	Clock  clock.Clock
	Logger *slog.Logger
}

func OpenAndMigrate(ctx context.Context, opts MigrateOptions) (*Store, error) {
	if opts.Clock == nil {
		opts.Clock = clock.System{}
	}
	if err := opts.Paths.EnsureDirs(); err != nil {
		return nil, err
	}
	dbExisted := fileExists(opts.Paths.StateDB) && fileSize(opts.Paths.StateDB) > 0
	sqlDB, err := openRaw(ctx, opts.Paths.StateDB)
	if err != nil {
		return nil, err
	}
	current, err := currentDBVersion(ctx, sqlDB)
	if err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	if current > latestSchemaVersion {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("database schema version %d is newer than supported %d", current, latestSchemaVersion)
	}
	if current == latestSchemaVersion {
		return wrapStore(sqlDB, opts.Paths.StateDB), nil
	}
	now := opts.Clock.Now()
	report := legacy.NewReport(now.UnixMilli())
	importer := legacy.NewImporter(opts.Config, opts.Paths, report, opts.Clock)
	backupDir := filepath.Join(opts.Paths.DataDir, backupDirName(now))
	backup, err := takeBackup(ctx, sqlDB, dbExisted, opts.Paths, opts.Config, backupDir, report)
	if err != nil {
		_ = sqlDB.Close()
		return nil, &MigrationError{Err: fmt.Errorf("pre-migration backup failed: %w", err), BackupPath: backupDir}
	}
	if opts.Logger != nil {
		opts.Logger.Info("starting database migration", "from", current, "to", latestSchemaVersion, "backup", backupDir)
	}
	provider, err := goose.NewProvider(
		goose.DialectSQLite3,
		sqlDB,
		migrations.FS,
		goose.WithGoMigrations(
			goose.NewGoMigration(2, &goose.GoFunc{RunTx: func(ctx context.Context, tx *sql.Tx) error {
				return importer.ImportSettings(ctx, tx)
			}}, nil),
			goose.NewGoMigration(3, &goose.GoFunc{RunTx: func(ctx context.Context, tx *sql.Tx) error {
				return importer.ImportProfilesPlans(ctx, tx)
			}}, nil),
			goose.NewGoMigration(4, &goose.GoFunc{RunTx: func(ctx context.Context, tx *sql.Tx) error {
				return importer.ImportDropRecords(ctx, tx)
			}}, nil),
			goose.NewGoMigration(5, &goose.GoFunc{RunTx: func(ctx context.Context, tx *sql.Tx) error {
				return importer.ImportSnapshots(ctx, tx)
			}}, nil),
			goose.NewGoMigration(6, &goose.GoFunc{RunTx: func(ctx context.Context, tx *sql.Tx) error {
				return importer.ImportRuns(ctx, tx)
			}}, nil),
		),
	)
	if err != nil {
		_ = sqlDB.Close()
		return nil, &MigrationError{Err: fmt.Errorf("create migration provider: %w", err), BackupPath: backupDir}
	}
	if _, err := provider.Up(ctx); err != nil {
		report.Warn("migration failed: " + err.Error())
		report.FinishedAtMs = opts.Clock.Now().UnixMilli()
		_ = report.Write(opts.Paths.MigrationReport)
		_ = sqlDB.Close()
		failedVersion := int64(latestSchemaVersion)
		var partial *goose.PartialError
		if errors.As(err, &partial) && partial.Failed != nil && partial.Failed.Source != nil {
			failedVersion = partial.Failed.Source.Version
		}
		restoreAfterFailure(dbExisted, backupDir, opts.Paths.StateDB)
		return nil, &MigrationError{
			Err: fmt.Errorf("database migration failed: %w", err), FailedVersion: failedVersion,
			ReportPath: opts.Paths.MigrationReport, BackupPath: backupDir,
		}
	}
	if err := verifyDatabase(ctx, sqlDB); err != nil {
		report.Warn("post-migration verification failed: " + err.Error())
		report.FinishedAtMs = opts.Clock.Now().UnixMilli()
		_ = report.Write(opts.Paths.MigrationReport)
		_ = sqlDB.Close()
		restoreAfterFailure(dbExisted, backupDir, opts.Paths.StateDB)
		return nil, &MigrationError{Err: err, FailedVersion: latestSchemaVersion, ReportPath: opts.Paths.MigrationReport, BackupPath: backupDir}
	}
	if err := verifyLegacyUnchanged(backup, report); err != nil {
		report.Warn("legacy checksum verification failed: " + err.Error())
		report.FinishedAtMs = opts.Clock.Now().UnixMilli()
		_ = report.Write(opts.Paths.MigrationReport)
		_ = sqlDB.Close()
		restoreAfterFailure(dbExisted, backupDir, opts.Paths.StateDB)
		return nil, &MigrationError{Err: err, FailedVersion: latestSchemaVersion, ReportPath: opts.Paths.MigrationReport, BackupPath: backupDir}
	}
	if importer.MarkerCleanupPath != "" {
		if err := os.Remove(importer.MarkerCleanupPath); err != nil && !os.IsNotExist(err) {
			report.Warn("failed to remove migration marker: " + err.Error())
		} else {
			report.Warn("in-flight migration marker replayed and removed")
		}
	}
	report.FinishedAtMs = opts.Clock.Now().UnixMilli()
	if err := report.Write(opts.Paths.MigrationReport); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	if opts.Logger != nil {
		opts.Logger.Info("database migration finished", "to", latestSchemaVersion, "report", opts.Paths.MigrationReport)
	}
	return wrapStore(sqlDB, opts.Paths.StateDB), nil
}

func currentDBVersion(ctx context.Context, sqlDB *sql.DB) (int64, error) {
	var count int
	if err := sqlDB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'goose_db_version'`).Scan(&count); err != nil {
		return 0, err
	}
	if count == 0 {
		return 0, nil
	}
	var version int64
	if err := sqlDB.QueryRowContext(ctx, `SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version`).Scan(&version); err != nil {
		return 0, err
	}
	return version, nil
}

func currentDBVersionWithClose(ctx context.Context, path string) (int64, error) {
	db, err := openRaw(ctx, path)
	if err != nil {
		return 0, err
	}
	defer db.Close()
	return currentDBVersion(ctx, db)
}

var _ = errors.Is
var _ = time.Now

func restoreAfterFailure(dbExisted bool, backupDir, statePath string) {
	_ = os.Remove(statePath + "-wal")
	_ = os.Remove(statePath + "-shm")
	if dbExisted {
		backupPath := filepath.Join(backupDir, "state.db")
		if data, err := os.ReadFile(backupPath); err == nil {
			_ = os.WriteFile(statePath, data, 0o600)
			return
		}
	}
	_ = os.Remove(statePath)
}
