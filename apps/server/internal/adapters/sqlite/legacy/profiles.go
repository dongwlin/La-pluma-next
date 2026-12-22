package legacy

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

func (im *Importer) ImportProfilesPlans(ctx context.Context, tx *sql.Tx) error {
	doc, err := im.loadLegacyDocument()
	if err != nil {
		return err
	}
	profileRows := 0
	planRows := 0
	for _, profile := range doc.Profiles {
		parsedConnection := im.parseProfileTOML(profile.ID, doc.Synthesized)
		taskFlow := im.normalizeTaskFlow(profile.TaskFlow, profile.ID, parsedConnection.ClientType)
		taskFlowBytes, err := json.Marshal(taskFlow)
		if err != nil {
			return err
		}
		connectionBytes, err := canonicalBytes(parsedConnection.Connection)
		if err != nil {
			return err
		}
		optionsBytes, err := canonicalBytes(parsedConnection.InstanceOptions)
		if err != nil {
			return err
		}
		active := 0
		if profile.ID == doc.ActiveID {
			active = 1
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO profiles(id, name, connection_json, instance_options_json, task_flow_json, active, created_at_ms, updated_at_ms)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			profile.ID, profile.Name, string(connectionBytes), string(optionsBytes), string(taskFlowBytes),
			active, doc.ProfileMtime, doc.ProfileMtime); err != nil {
			return err
		}
		profileRows++
	}
	for _, plan := range doc.Plans {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO plans(id, name, failure_policy, timezone_profile_id, created_at_ms, updated_at_ms)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			plan.ID, plan.Name, plan.FailurePolicy, nullableString(plan.TimezoneProfileID),
			doc.ProfileMtime, doc.ProfileMtime); err != nil {
			return err
		}
		for position, profileID := range plan.ProfileIDs {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO plan_profiles(plan_id, profile_id, position) VALUES (?, ?, ?)`,
				plan.ID, profileID, position); err != nil {
				return err
			}
		}
		times, _ := plan.Schedule["times"].([]string)
		paused, _ := plan.Schedule["pausedTimes"].([]string)
		enabled := 0
		if value, _ := plan.Schedule["enabled"].(bool); value {
			enabled = 1
		}
		timesBytes, err := json.Marshal(times)
		if err != nil {
			return err
		}
		pausedBytes, err := json.Marshal(paused)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO plan_schedules(plan_id, enabled, times_json, paused_times_json, registered_at_ms, last_error)
			 VALUES (?, ?, ?, ?, NULL, NULL)`,
			plan.ID, enabled, string(timesBytes), string(pausedBytes)); err != nil {
			return err
		}
		planRows++
	}

	sum, _, err := fileSHA256(doc.SourcePath)
	if err == nil && doc.SourcePath != "" {
		im.Report.AddFile(3, FileReport{
			Path: doc.SourceLabel, SHA256: sum,
			Rows: map[string]int{"profiles": profileRows, "plans": planRows},
		})
	} else if doc.SourcePath != "" {
		im.Report.AddFile(3, FileReport{
			Path: doc.SourceLabel,
			Rows: map[string]int{"profiles": profileRows, "plans": planRows},
		})
	}
	if doc.AutomationSkipped {
		im.Report.AddFile(3, FileReport{
			Path: "user-configs/automation-tasks.json", Rows: map[string]int{},
			Skipped: []string{"execution-profiles.json exists; automation-tasks.json not imported"},
		})
	}
	if doc.MarkerPresent {
		im.MarkerCleanupPath = doc.MarkerPath
	}
	if doc.HasRevision {
		revision := doc.Revision
		im.Report.SourceRevision = &revision
	}
	if doc.SourcePath != "" && profileRows == 0 && planRows == 0 && !doc.AutomationSkipped {
		im.Report.ZeroRow(doc.SourceLabel)
	}
	if len(doc.Profiles) == 0 {
		im.Report.Warn("legacy document has no profiles")
	}
	if err := validateForeignKeysAfterProfiles(ctx, tx); err != nil {
		return err
	}
	return nil
}

func validateForeignKeysAfterProfiles(ctx context.Context, tx *sql.Tx) error {
	var activeCount int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM profiles WHERE active = 1`).Scan(&activeCount); err != nil {
		return err
	}
	var profileCount int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM profiles`).Scan(&profileCount); err != nil {
		return err
	}
	if profileCount > 0 && activeCount != 1 {
		return errors.New("profiles active invariant violated: expected exactly one active profile")
	}
	return nil
}

func nullableString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}
