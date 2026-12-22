package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/adapters/sqlite/legacy"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/config"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/paths"
)

type backupInfo struct {
	Sources map[string]string
}

func takeBackup(ctx context.Context, sqlDB *sql.DB, dbExisted bool, p paths.Paths, cfg config.Config, backupDir string, report *legacy.Report) (*backupInfo, error) {
	info := &backupInfo{Sources: map[string]string{}}
	if err := os.MkdirAll(filepath.Join(backupDir, "legacy"), 0o755); err != nil {
		return nil, err
	}
	if dbExisted && fileSize(p.StateDB) > 0 {
		target := filepath.Join(backupDir, "state.db")
		escaped := strings.ReplaceAll(target, "'", "''")
		if _, err := sqlDB.ExecContext(ctx, "VACUUM INTO '"+escaped+"'"); err != nil {
			return nil, fmt.Errorf("backup state.db: %w", err)
		}
		rel, err := filepath.Rel(p.DataDir, target)
		if err != nil {
			rel = target
		}
		relSlash := filepath.ToSlash(rel)
		report.Backup.StateDB = &relSlash
	}
	add := func(label, source string) error {
		stat, err := os.Lstat(source)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if !stat.Mode().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(source)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		hexSum := hex.EncodeToString(sum[:])
		target := filepath.Join(backupDir, "legacy", label)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, data, 0o600); err != nil {
			return err
		}
		report.Backup.LegacyFiles = append(report.Backup.LegacyFiles, legacy.LegacyFileEntry{
			Path: label, Bytes: int64(len(data)), SHA256: hexSum,
		})
		report.Backup.Checksums[label] = hexSum
		info.Sources[label] = source
		return nil
	}
	skipTop := map[string]struct{}{
		"backups": {}, "quarantine": {}, "logs": {}, "maa-state": {},
		"state.db": {}, "state.db-wal": {}, "state.db-shm": {},
	}
	err := filepath.WalkDir(p.DataDir, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if os.IsNotExist(walkErr) {
				return nil
			}
			return walkErr
		}
		rel, err := filepath.Rel(p.DataDir, current)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		top := strings.SplitN(relSlash, "/", 2)[0]
		if _, skip := skipTop[top]; skip {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		return add("data/"+relSlash, current)
	})
	if err != nil {
		return nil, err
	}
	if cfg.MAAConfigDir != "" && dirExists(cfg.MAAConfigDir) {
		err := filepath.WalkDir(cfg.MAAConfigDir, func(current string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				if os.IsNotExist(walkErr) {
					return nil
				}
				return err
			}
			rel, err := filepath.Rel(cfg.MAAConfigDir, current)
			if err != nil || rel == "." {
				return err
			}
			if entry.Type()&os.ModeSymlink != 0 || entry.IsDir() || !entry.Type().IsRegular() {
				return nil
			}
			return add("maa-config/"+filepath.ToSlash(rel), current)
		})
		if err != nil {
			return nil, err
		}
	}
	if cfg.Legacy.AgentRunStore != "" && fileExists(cfg.Legacy.AgentRunStore) {
		if err := add("legacy-env/agent-runs.json", cfg.Legacy.AgentRunStore); err != nil {
			return nil, err
		}
	}
	if cfg.Legacy.DropRecordsDir != "" && dirExists(cfg.Legacy.DropRecordsDir) {
		if err := walkExternal(cfg.Legacy.DropRecordsDir, "legacy-env/drop-records", add); err != nil {
			return nil, err
		}
	}
	if cfg.MAAStateDir != "" {
		report.Warn("maa-state diagnostic data is not backed up and may be discarded")
	}
	sort.SliceStable(report.Backup.LegacyFiles, func(i, j int) bool {
		return report.Backup.LegacyFiles[i].Path < report.Backup.LegacyFiles[j].Path
	})
	return info, nil
}

func walkExternal(dir, label string, add func(label, source string) error) error {
	return filepath.WalkDir(dir, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if os.IsNotExist(walkErr) {
				return nil
			}
			return walkErr
		}
		if entry.Type()&os.ModeSymlink != 0 || entry.IsDir() || !entry.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(dir, current)
		if err != nil {
			return err
		}
		return add(label+"/"+filepath.ToSlash(rel), current)
	})
}

func verifyLegacyUnchanged(info *backupInfo, report *legacy.Report) error {
	labels := make([]string, 0, len(info.Sources))
	for label := range info.Sources {
		labels = append(labels, label)
	}
	sort.Strings(labels)
	for _, label := range labels {
		source := info.Sources[label]
		data, err := os.ReadFile(source)
		if err != nil {
			return fmt.Errorf("legacy file changed or missing after migration: %s (%w)", label, err)
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != report.Backup.Checksums[label] {
			return fmt.Errorf("legacy file checksum changed after migration: %s", label)
		}
	}
	return nil
}

func backupDirName(now time.Time) string {
	return "backups/pre-migration-" + now.UTC().Format("20060102T150405.000Z")
}

func dirExists(path string) bool {
	stat, err := os.Stat(path)
	return err == nil && stat.IsDir()
}

func fileExists(path string) bool {
	stat, err := os.Stat(path)
	return err == nil && !stat.IsDir()
}
