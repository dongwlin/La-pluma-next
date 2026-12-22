package legacy

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
)

const resultInlineLimit = 1 << 20

var legacyOperationMap = map[string]string{
	"start_game":        "startup",
	"fight":             "fight",
	"run_task":          "run_task",
	"run_daily_flow":    "daily_flow",
	"run_copilot_set":   "copilot",
	"run_copilot_queue": "copilot",
	"update_core":       "maintenance",
	"update_cli":        "maintenance",
	"update_resources":  "maintenance",
	"run_daily_chain":   "run_daily_chain",
}

var oldStatusSet = map[string]struct{}{
	"succeeded": {}, "failed": {}, "stopped": {}, "interrupted": {},
	"accepted": {}, "waiting": {}, "running": {}, "stopping": {},
}

var oldActiveStatusSet = map[string]struct{}{
	"accepted": {}, "waiting": {}, "running": {}, "stopping": {},
}

var idempotencyPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._~:-]{0,127}$`)

type migratedRun struct {
	RunID          string
	OperationID    string
	OldOperationID string
	State          string
	DeviceKey      string
	ProfileID      *string
	PlanID         *string
	InputJSON      string
	InputHash      string
	ResultJSON     *string
	ResultRef      *string
	ErrorJSON      *string
	RecoveryJSON   *string
	TriggerJSON    *string
	OldSequence    int64
	NewSequence    int64
	OldTerminalSeq *int64
	NewTerminalSeq int64
	CreatedAtMs    int64
	StartedAtMs    *int64
	FinishedAtMs   int64
	UpdatedAtMs    int64
	IdempotencyKey string
	OldStatus      string
	OldTerminal    bool
	SourceIndex    int
}

type profileLookup struct {
	active    map[string]struct{}
	plans     map[string]struct{}
	addresses map[string]string
}

func (im *Importer) loadProfileLookup(ctx context.Context, tx *sql.Tx) (profileLookup, error) {
	lookup := profileLookup{active: map[string]struct{}{}, plans: map[string]struct{}{}, addresses: map[string]string{}}
	rows, err := tx.QueryContext(ctx, `SELECT id, connection_json FROM profiles`)
	if err != nil {
		return lookup, err
	}
	for rows.Next() {
		var id, connectionJSON string
		if err := rows.Scan(&id, &connectionJSON); err != nil {
			rows.Close()
			return lookup, err
		}
		lookup.active[id] = struct{}{}
		var connection map[string]any
		if err := json.Unmarshal([]byte(connectionJSON), &connection); err == nil {
			if address, ok := connection["address"].(string); ok {
				lookup.addresses[id] = strings.TrimSpace(address)
			}
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return lookup, err
	}
	rows.Close()
	planRows, err := tx.QueryContext(ctx, `SELECT id FROM plans`)
	if err != nil {
		return lookup, err
	}
	for planRows.Next() {
		var id string
		if err := planRows.Scan(&id); err != nil {
			planRows.Close()
			return lookup, err
		}
		lookup.plans[id] = struct{}{}
	}
	if err := planRows.Err(); err != nil {
		planRows.Close()
		return lookup, err
	}
	planRows.Close()
	return lookup, nil
}

func (im *Importer) ImportRuns(ctx context.Context, tx *sql.Tx) error {
	lookup, err := im.loadProfileLookup(ctx, tx)
	if err != nil {
		return err
	}
	path := im.legacyAgentRunStore()
	envOverride := im.Legacy.AgentRunStore != ""
	rel := relativePath(im.Paths.DataDir, path)
	if rel == path && envOverride {
		rel = filepath.ToSlash(path)
	}
	if !fileExists(path) {
		if envOverride {
			im.Report.Warn("configured legacy run store missing: " + path)
			im.Report.ZeroRow(path)
		} else {
			im.Report.Warn("agent-runs.json missing; no legacy runs imported")
		}
		return nil
	}
	sum, _, err := fileSHA256(path)
	if err != nil {
		return err
	}
	obj, err := readJSONObject(path)
	if err != nil {
		return errors.New("agent-runs.json is corrupt: " + err.Error())
	}
	version, ok := finiteInt(obj["version"])
	if !ok || version != 1 {
		return errors.New("agent-runs.json version invalid")
	}
	rawRuns, ok := obj["runs"].([]any)
	if !ok {
		return errors.New("agent-runs.json runs must be an array")
	}
	migrated := make([]migratedRun, 0, len(rawRuns))
	skipped := make([]string, 0)
	seenRunIDs := map[string]migratedRun{}
	for index, raw := range rawRuns {
		item, ok := raw.(map[string]any)
		if !ok {
			skipped = append(skipped, "runs["+itoaSmall(index)+"]: not object")
			continue
		}
		run, reason := im.parseLegacyRun(item, index, lookup)
		if reason != "" {
			skipped = append(skipped, "runs["+itoaSmall(index)+"]: "+reason)
			im.Report.Warn("legacy run skipped: " + reason)
			continue
		}
		if previous, exists := seenRunIDs[run.RunID]; exists {
			if equalLegacyRun(previous, run) {
				im.Report.Conflict(Conflict{Kind: "runId", Kept: previous.RunID, Dropped: run.RunID, Reason: "duplicate identical run deduped"})
			} else {
				im.Report.Conflict(Conflict{Kind: "runId", Kept: previous.RunID, Dropped: run.RunID, Reason: "duplicate runId with different content; first kept"})
			}
			continue
		}
		seenRunIDs[run.RunID] = run
		migrated = append(migrated, run)
	}
	if err := im.assignSequences(migrated); err != nil {
		return err
	}
	if err := im.assignTerminalSequences(migrated); err != nil {
		return err
	}
	insertedRuns := 0
	idempotency := map[string]migratedRun{}
	idempotencyOrder := make([]string, 0)
	for _, run := range migrated {
		profileValue := nullableString(run.ProfileID)
		planValue := nullableString(run.PlanID)
		terminalSeq := run.NewTerminalSeq
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO runs(id, operation_id, state, device_key, profile_id, plan_id, input_json, input_hash,
			   result_json, result_ref, error_json, progress_json, sequence, terminal_sequence,
			   created_at_ms, started_at_ms, updated_at_ms, finished_at_ms, revision, start_intent, stop_intent,
			   recovery_json, trigger_json)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, 0, NULL, ?, ?)`,
			run.RunID, run.OperationID, run.State, run.DeviceKey, profileValue, planValue,
			run.InputJSON, run.InputHash, nullableRawString(run.ResultJSON), nullableRawString(run.ResultRef),
			nullableRawString(run.ErrorJSON), nil, run.NewSequence, terminalSeq,
			run.CreatedAtMs, nullableInt(run.StartedAtMs), run.UpdatedAtMs, run.FinishedAtMs,
			nullableRawString(run.RecoveryJSON), nullableRawString(run.TriggerJSON)); err != nil {
			return err
		}
		insertedRuns++
		if run.IdempotencyKey != "" {
			scope := "legacy." + run.OldOperationID
			key := scope + "\x00" + run.IdempotencyKey
			if previous, exists := idempotency[key]; exists {
				if previous.RunID == run.RunID && previous.InputHash == run.InputHash {
					im.Report.Conflict(Conflict{Kind: "idempotency", Kept: previous.RunID, Dropped: run.RunID, Reason: "duplicate identical idempotency key deduped"})
				} else {
					im.Report.Conflict(Conflict{Kind: "idempotency", Kept: previous.RunID, Dropped: run.RunID, Reason: "idempotency key conflict; first kept"})
				}
				continue
			}
			idempotency[key] = run
			idempotencyOrder = append(idempotencyOrder, key)
		}
	}
	for _, key := range idempotencyOrder {
		run := idempotency[key]
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO idempotency(scope, key, run_id, input_hash, created_at_ms) VALUES (?, ?, ?, ?, ?)`,
			"legacy."+run.OldOperationID, run.IdempotencyKey, run.RunID, run.InputHash, run.CreatedAtMs); err != nil {
			return err
		}
	}
	fileReport := FileReport{
		Path: rel, SHA256: sum,
		Rows:    map[string]int{"runs": insertedRuns, "idempotency": len(idempotencyOrder)},
		Skipped: skipped,
	}
	im.Report.AddFile(6, fileReport)
	if insertedRuns == 0 {
		im.Report.ZeroRow(rel)
	}
	if len(skipped) > 0 {
		im.Report.Conflicts = append(im.Report.Conflicts, Conflict{
			Kind: "runSkipped", Kept: "", Dropped: rel, Reason: strings.Join(skipped, "; "),
		})
	}
	if insertedRuns > 0 {
		im.Report.Warn("legacy run progress and durationMs are derived/not persisted during migration")
	}
	return nil
}

func equalLegacyRun(a, b migratedRun) bool {
	return a.RunID == b.RunID && a.OperationID == b.OperationID && a.InputHash == b.InputHash &&
		a.State == b.State && a.CreatedAtMs == b.CreatedAtMs && a.DeviceKey == b.DeviceKey
}
