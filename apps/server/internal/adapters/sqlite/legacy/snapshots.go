package legacy

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type snapshotRow struct {
	ProfileID    string
	Kind         string
	CapturedAtMs int64
	PayloadJSON  string
	SHA256       string
	SourceLabel  string
}

func (im *Importer) ImportSnapshots(ctx context.Context, tx *sql.Tx) error {
	activeID := im.activeProfileID(ctx, tx)
	snapshots := make([]snapshotRow, 0)
	for _, kind := range []string{"depot", "operbox"} {
		fileName := kind + ".json"
		var rootPath string
		if kind == "depot" {
			rootPath = im.rootDepotPath()
		} else {
			rootPath = im.rootOperBoxPath()
		}
		rows, err := im.collectSnapshot(kind, fileName, rootPath, activeID)
		if err != nil {
			return err
		}
		snapshots = append(snapshots, rows...)
	}
	sort.SliceStable(snapshots, func(i, j int) bool {
		if snapshots[i].ProfileID != snapshots[j].ProfileID {
			return snapshots[i].ProfileID < snapshots[j].ProfileID
		}
		return snapshots[i].Kind < snapshots[j].Kind
	})
	seen := map[string]snapshotRow{}
	inserted := 0
	for _, row := range snapshots {
		key := row.ProfileID + "\x00" + row.Kind
		if previous, ok := seen[key]; ok {
			kept, dropped := previous, row
			if row.CapturedAtMs > previous.CapturedAtMs {
				kept, dropped = row, previous
			}
			im.Report.Conflict(Conflict{
				Kind: "snapshot", Kept: kept.SourceLabel, Dropped: dropped.SourceLabel,
				Reason: "same profile/kind keeps newer captured_at_ms",
			})
			if kept == previous {
				continue
			}
		}
		seen[key] = row
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO recognition_snapshots(profile_id, kind, captured_at_ms, payload_json, sha256)
			 VALUES (?, ?, ?, ?, ?)
			 ON CONFLICT(profile_id, kind) DO UPDATE SET
			   captured_at_ms = excluded.captured_at_ms,
			   payload_json = excluded.payload_json,
			   sha256 = excluded.sha256
			 WHERE excluded.captured_at_ms > recognition_snapshots.captured_at_ms`,
			row.ProfileID, row.Kind, row.CapturedAtMs, row.PayloadJSON, row.SHA256); err != nil {
			return err
		}
		inserted++
	}
	if err := im.importCopilotProgress(ctx, tx, activeID); err != nil {
		return err
	}
	_ = inserted
	return nil
}

func (im *Importer) collectSnapshot(kind, fileName, rootPath, activeID string) ([]snapshotRow, error) {
	type candidate struct {
		Path      string
		ProfileID string
	}
	candidates := make([]candidate, 0)
	profileDir := im.profilesDataDir()
	if entries, err := os.ReadDir(profileDir); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			dirName := strings.ToLower(entry.Name())
			if !isUUIDv4(dirName) {
				continue
			}
			path := filepath.Join(profileDir, entry.Name(), fileName)
			if fileExists(path) {
				candidates = append(candidates, candidate{Path: path, ProfileID: dirName})
			}
		}
	}
	if activeID != "" && fileExists(rootPath) {
		profilePath := filepath.Join(profileDir, activeID, fileName)
		if fileExists(profilePath) {
			im.Report.AddFile(5, FileReport{
				Path: relativePath(im.Paths.DataDir, rootPath), Rows: map[string]int{},
				Skipped: []string{"per-profile snapshot takes precedence over root fallback"},
			})
		} else {
			candidates = append(candidates, candidate{Path: rootPath, ProfileID: activeID})
			im.Report.Warn("root " + fileName + " used as fallback for active profile")
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].Path < candidates[j].Path })
	rows := make([]snapshotRow, 0, len(candidates))
	for _, item := range candidates {
		rel := relativePath(im.Paths.DataDir, item.Path)
		sum, _, err := fileSHA256(item.Path)
		if err != nil {
			im.Report.Warn("snapshot unreadable: " + rel)
			continue
		}
		obj, err := readJSONObject(item.Path)
		if err != nil {
			if qerr := quarantineCopy(item.Path, im.Paths.DataDir, im.Report, "snapshot quarantined: "+rel+" ("+err.Error()+")"); qerr != nil {
				return nil, qerr
			}
			im.Report.AddFile(5, FileReport{
				Path: rel, SHA256: sum, Rows: map[string]int{}, Quarantined: []string{err.Error()},
			})
			continue
		}
		capturedAt := int64(0)
		if parsed, ok := parseISOMs(obj["timestamp"]); ok {
			capturedAt = parsed
		} else {
			capturedAt = fileMtimeMs(item.Path, im.StartMs)
			im.Report.Warn("snapshot timestamp missing/invalid; file mtime used: " + rel)
		}
		payload, err := canonicalBytes(obj)
		if err != nil {
			return nil, err
		}
		payloadSum := sha256Bytes(payload)
		rows = append(rows, snapshotRow{
			ProfileID: item.ProfileID, Kind: kind, CapturedAtMs: capturedAt,
			PayloadJSON: string(payload), SHA256: payloadSum, SourceLabel: rel,
		})
		for key := range obj {
			if kind == "depot" && (key == "timestamp" || key == "itemCount" || key == "items") {
				continue
			}
			if kind == "operbox" && (key == "timestamp" || key == "operCount" || key == "data" ||
				key == "allOpers" || key == "operTotal" || key == "recognition" || key == "operators") {
				continue
			}
			im.Report.Warn("snapshot unknown field preserved: " + rel + "." + key)
		}
		im.Report.AddFile(5, FileReport{
			Path: rel, SHA256: sum, Rows: map[string]int{"recognition_snapshots": 1},
		})
	}
	return rows, nil
}

type progressFile struct {
	Path      string
	ProfileID string
	Label     string
	Activity  bool
	Root      bool
}

func (im *Importer) importCopilotProgress(ctx context.Context, tx *sql.Tx, activeID string) error {
	files := []progressFile{}
	profileDir := im.profilesDataDir()
	names := []struct {
		fileName string
		activity bool
		rootPath string
	}{
		{"copilot-progress.json", false, im.legacyCopilotProgressPath()},
		{"activity-copilot-progress.json", true, im.legacyActivityCopilotProgressPath()},
	}
	for _, entry := range names {
		type candidate struct {
			Path      string
			ProfileID string
		}
		candidates := []candidate{}
		if dirs, err := os.ReadDir(profileDir); err == nil {
			for _, dir := range dirs {
				if !dir.IsDir() {
					continue
				}
				profileID := strings.ToLower(dir.Name())
				if !isUUIDv4(profileID) {
					continue
				}
				path := filepath.Join(profileDir, dir.Name(), entry.fileName)
				if fileExists(path) {
					candidates = append(candidates, candidate{Path: path, ProfileID: profileID})
				}
			}
		}
		if activeID != "" && fileExists(entry.rootPath) {
			profilePath := filepath.Join(profileDir, activeID, entry.fileName)
			if fileExists(profilePath) {
				im.Report.AddFile(5, FileReport{
					Path: relativePath(im.Paths.DataDir, entry.rootPath), Rows: map[string]int{},
					Skipped: []string{"per-profile progress takes precedence over root fallback"},
				})
			} else {
				candidates = append(candidates, candidate{Path: entry.rootPath, ProfileID: activeID})
			}
		}
		sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].Path < candidates[j].Path })
		for _, item := range candidates {
			files = append(files, progressFile{
				Path: item.Path, ProfileID: item.ProfileID, Label: relativePath(im.Paths.DataDir, item.Path),
				Activity: entry.activity,
			})
		}
	}
	for _, file := range files {
		obj, err := readJSONObject(file.Path)
		sum, _, _ := fileSHA256(file.Path)
		if err != nil {
			if qerr := quarantineCopy(file.Path, im.Paths.DataDir, im.Report, "copilot progress quarantined: "+file.Label); qerr != nil {
				return qerr
			}
			im.Report.AddFile(5, FileReport{
				Path: file.Label, SHA256: sum, Rows: map[string]int{}, Quarantined: []string{err.Error()},
			})
			continue
		}
		completedAt := fileMtimeMs(file.Path, im.StartMs)
		inserted := 0
		ignored := 0
		keys := make([]string, 0, len(obj))
		for key := range obj {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, rawSetID := range keys {
			value := obj[rawSetID]
			if file.Activity {
				setID := "activity:" + strings.ToUpper(strings.TrimSpace(rawSetID))
				if strings.TrimSpace(rawSetID) == "" {
					ignored++
					continue
				}
				record, ok := value.(map[string]any)
				if !ok {
					ignored++
					im.Report.Warn("activity copilot progress entry ignored: " + file.Label + "#" + rawSetID)
					continue
				}
				rawStages, ok := record["stages"].([]any)
				if !ok {
					ignored++
					im.Report.Warn("activity copilot progress stages ignored: " + file.Label + "#" + rawSetID)
					continue
				}
				seen := map[string]struct{}{}
				for _, stageRaw := range rawStages {
					stage, ok := stageRaw.(string)
					if !ok || strings.TrimSpace(stage) == "" {
						ignored++
						continue
					}
					key := strings.ToUpper(strings.TrimSpace(stage))
					if _, dup := seen[key]; dup {
						continue
					}
					seen[key] = struct{}{}
					result, err := tx.ExecContext(ctx,
						`INSERT INTO copilot_progress(profile_id, set_id, entry_key, completed_at_ms)
						 VALUES (?, ?, ?, ?) ON CONFLICT(profile_id, set_id, entry_key) DO NOTHING`,
						file.ProfileID, setID, key, completedAt)
					if err != nil {
						return err
					}
					if affected, _ := result.RowsAffected(); affected > 0 {
						inserted++
					}
				}
				continue
			}
			setID := strings.TrimSpace(rawSetID)
			if setID == "" {
				ignored++
				continue
			}
			rawList, ok := value.([]any)
			if !ok {
				ignored++
				im.Report.Warn("copilot progress entry ignored: " + file.Label + "#" + rawSetID)
				continue
			}
			seen := map[string]struct{}{}
			for _, entryRaw := range rawList {
				entryKey, ok := entryRaw.(string)
				if !ok || strings.TrimSpace(entryKey) == "" {
					ignored++
					continue
				}
				trimmed := strings.TrimSpace(entryKey)
				if _, dup := seen[trimmed]; dup {
					continue
				}
				seen[trimmed] = struct{}{}
				result, err := tx.ExecContext(ctx,
					`INSERT INTO copilot_progress(profile_id, set_id, entry_key, completed_at_ms)
					 VALUES (?, ?, ?, ?) ON CONFLICT(profile_id, set_id, entry_key) DO NOTHING`,
					file.ProfileID, setID, trimmed, completedAt)
				if err != nil {
					return err
				}
				if affected, _ := result.RowsAffected(); affected > 0 {
					inserted++
				}
			}
		}
		rows := map[string]int{"copilot_progress": inserted}
		if ignored > 0 {
			im.Report.Warn("copilot progress ignored entries in " + file.Label + ": " + itoaSimple(ignored))
		}
		im.Report.AddFile(5, FileReport{Path: file.Label, SHA256: sum, Rows: rows})
		if inserted == 0 && len(obj) > 0 {
			im.Report.ZeroRow(file.Label)
		}
	}
	return nil
}

func itoaSimple(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	var buf [20]byte
	i := len(buf)
	for value > 0 {
		i--
		buf[i] = byte('0' + value%10)
		value /= 10
	}
	if negative {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

var _ = json.Marshal
var _ = errors.New
