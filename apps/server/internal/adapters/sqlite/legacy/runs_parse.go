package legacy

import (
	"strings"
)

func (im *Importer) parseLegacyRun(item map[string]any, index int, lookup profileLookup) (migratedRun, string) {
	stored, ok := item["run"].(map[string]any)
	if !ok {
		return migratedRun{}, "missing run object"
	}
	runID, ok := stored["runId"].(string)
	if !ok || strings.TrimSpace(runID) == "" {
		return migratedRun{}, "missing runId"
	}
	runID = strings.TrimSpace(runID)
	if strings.ContainsAny(runID, `/\`) || runID == "." || runID == ".." || strings.Contains(runID, "..") {
		return migratedRun{}, "unsafe runId"
	}
	oldOpID, ok := stored["operationId"].(string)
	if !ok || strings.TrimSpace(oldOpID) == "" {
		return migratedRun{}, "missing operationId"
	}
	oldOpID = strings.TrimSpace(oldOpID)
	operationID, ok := legacyOperationMap[oldOpID]
	if !ok {
		return migratedRun{}, "unmapped operationId " + oldOpID
	}
	oldStatus, ok := stored["status"].(string)
	if !ok {
		return migratedRun{}, "missing status"
	}
	if _, ok := oldStatusSet[oldStatus]; !ok {
		return migratedRun{}, "invalid status " + oldStatus
	}
	if key, exists := stored["idempotencyKey"]; exists && key != nil {
		text, ok := key.(string)
		if !ok || !idempotencyPattern.MatchString(text) {
			return migratedRun{}, "invalid idempotencyKey"
		}
	}
	createdAt, ok := runCreatedAt(stored, item)
	if !ok {
		return migratedRun{}, "invalid createdAt"
	}
	startedAt, ok := runOptionalTimestamp(stored["startedAt"], item["startedAtMs"])
	if !ok {
		return migratedRun{}, "invalid startedAt"
	}
	oldTerminal := false
	if _, terminal := map[string]struct{}{"succeeded": {}, "failed": {}, "stopped": {}, "interrupted": {}}[oldStatus]; terminal {
		oldTerminal = true
	}
	finishedAt := im.StartMs
	if parsed, ok := runOptionalTimestamp(stored["finishedAt"], item["finishedAtMs"]); ok && parsed != nil {
		finishedAt = *parsed
	} else if oldTerminal {
		im.Report.Warn("legacy terminal run missing finishedAt; migration time used: " + runID)
	}
	updatedAt := finishedAt
	if parsed, ok := parseISOMs(stored["updatedAt"]); ok {
		updatedAt = parsed
	} else if createdAt > 0 {
		updatedAt = finishOrCreated(finishedAt, createdAt)
	}
	if startedAt != nil && *startedAt < createdAt {
		im.Report.Warn("legacy run startedAt earlier than createdAt: " + runID)
	}
	inputValue := stored["input"]
	if inputValue == nil {
		inputValue = map[string]any{}
	}
	inputJSON, err := canonicalBytes(inputValue)
	if err != nil {
		return migratedRun{}, "input not serializable"
	}
	inputHash := fingerprint(inputValue)
	if oldFingerprint, ok := stored["inputFingerprint"].(string); ok && oldFingerprint != "" && oldFingerprint != inputHash {
		im.Report.Warn("legacy run inputFingerprint mismatch recomputed: " + runID)
	}
	metadata := stored["metadata"]
	triggerRaw := ""
	if record, ok := metadata.(map[string]any); ok {
		payload, err := canonicalBytes(record)
		if err != nil {
			return migratedRun{}, "metadata not serializable"
		}
		triggerRaw = string(payload)
	} else if metadata != nil {
		return migratedRun{}, "metadata not object"
	}
	profileID, planID := extractLegacyRefs(stored, metadata, inputValue, operationID, lookup, runID, im)
	deviceKey := "unknown-device"
	refProfile := ""
	if profileID != nil {
		refProfile = *profileID
	} else if metadata != nil {
		if record, ok := metadata.(map[string]any); ok {
			if candidate, ok := record["profileId"].(string); ok {
				refProfile = strings.ToLower(strings.TrimSpace(candidate))
			}
		}
	}
	if refProfile != "" {
		if address, ok := lookup.addresses[refProfile]; ok && address != "" {
			if derived := normalizeLegacyDeviceKey(address); derived != "" {
				deviceKey = derived
			}
		}
	}
	if deviceKey == "unknown-device" {
		im.Report.Warn("legacy run device_key fallback unknown-device: " + runID)
	}
	state := oldStatus
	recoveryRaw := ""
	errorRaw := ""
	if oldError, exists := stored["error"]; exists && oldError != nil {
		if _, ok := oldError.(map[string]any); !ok {
			return migratedRun{}, "error not object"
		}
		payload, err := canonicalBytes(oldError)
		if err != nil {
			return migratedRun{}, "error not serializable"
		}
		errorRaw = string(payload)
	}
	if _, active := oldActiveStatusSet[oldStatus]; active {
		state = "interrupted"
		recoveryRaw = mustJSON(map[string]any{
			"source": "server_restart", "previousState": oldStatus, "deviceState": "unknown",
		})
		if errorRaw == "" {
			errorRaw = mustJSON(map[string]any{
				"code":      "execution.interrupted",
				"message":   "服务迁移时执行尚未结束，已标记为中断且不会自动续跑",
				"retryable": false,
			})
		}
	} else if oldStatus == "interrupted" {
		recovery := map[string]any{"source": "server_restart", "previousState": nil, "deviceState": "unknown"}
		if record, ok := stored["error"].(map[string]any); ok {
			if details, ok := record["details"].(map[string]any); ok {
				if reason, ok := details["reason"].(string); ok && reason != "" {
					recovery["source"] = reason
				} else {
					recovery["source"] = "unknown"
				}
				if previous, ok := details["previousState"].(string); ok {
					recovery["previousState"] = previous
				}
			}
		}
		recoveryRaw = mustJSON(recovery)
	}
	resultRaw := ""
	resultRefRaw := ""
	if result, exists := stored["result"]; exists && result != nil {
		payload, err := canonicalBytes(result)
		if err != nil {
			return migratedRun{}, "result not serializable"
		}
		if len(payload) <= resultInlineLimit {
			resultRaw = string(payload)
		} else {
			ref, err := im.writeExternalResult(runID, payload)
			if err != nil {
				return migratedRun{}, "result externalization failed: " + err.Error()
			}
			resultRefRaw = ref
		}
	}
	seqRaw, ok := finiteInt(item["sequence"])
	if !ok || seqRaw <= 0 {
		return migratedRun{}, "invalid sequence"
	}
	var oldTerminalSeq *int64
	if oldTerminal {
		if value, exists := item["terminalSequence"]; exists && value != nil {
			if parsed, ok := finiteInt(value); ok && parsed > 0 {
				n := parsed
				oldTerminalSeq = &n
			}
		}
	}
	idempotencyKey, _ := stored["idempotencyKey"].(string)
	run := migratedRun{
		RunID: runID, OperationID: operationID, OldOperationID: oldOpID, State: state,
		DeviceKey: deviceKey, ProfileID: profileID, PlanID: planID,
		InputJSON: string(inputJSON), InputHash: inputHash,
		ResultJSON: rawStringPtr(resultRaw), ResultRef: rawStringPtr(resultRefRaw),
		ErrorJSON: rawStringPtr(errorRaw), RecoveryJSON: rawStringPtr(recoveryRaw),
		TriggerJSON: rawStringPtr(triggerRaw),
		OldSequence: seqRaw, OldTerminalSeq: oldTerminalSeq, OldTerminal: oldTerminal,
		CreatedAtMs: createdAt, StartedAtMs: startedAt, FinishedAtMs: finishedAt, UpdatedAtMs: updatedAt,
		IdempotencyKey: idempotencyKey, OldStatus: oldStatus, SourceIndex: index,
	}
	if operationID != "run_daily_chain" && profileID == nil {
		im.Report.Warn("legacy run profile reference unresolved: " + runID)
	}
	return run, ""
}

func rawStringPtr(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func nullableRawString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func mustJSON(value any) string {
	data, err := canonicalBytes(value)
	if err != nil {
		return "{}"
	}
	return string(data)
}

func finishOrCreated(finished, created int64) int64 {
	if finished > 0 {
		return finished
	}
	return created
}

func runCreatedAt(stored, item map[string]any) (int64, bool) {
	if value, ok := nonNegativeMs(item["createdAtMs"]); ok {
		return value, true
	}
	if parsed, ok := parseISOMs(stored["createdAt"]); ok {
		return parsed, true
	}
	return 0, false
}

func runOptionalTimestamp(isoValue, msValue any) (*int64, bool) {
	if msValue != nil {
		if parsed, ok := nonNegativeMs(msValue); ok {
			return &parsed, true
		} else if isoValue == nil {
			return nil, false
		}
	}
	if isoValue == nil {
		return nil, true
	}
	text, ok := isoValue.(string)
	if !ok {
		return nil, false
	}
	if strings.TrimSpace(text) == "" {
		return nil, true
	}
	parsed, ok := parseISOMs(text)
	if !ok {
		return nil, false
	}
	return &parsed, true
}

func extractLegacyRefs(stored map[string]any, metadata, input any, operationID string, lookup profileLookup, runID string, im *Importer) (*string, *string) {
	var profileID *string
	var planID *string
	metaRecord, _ := metadata.(map[string]any)
	inputRecord, _ := input.(map[string]any)
	if metaRecord != nil {
		if value, ok := metaRecord["profileId"].(string); ok && strings.TrimSpace(value) != "" {
			profileID = &[]string{strings.ToLower(strings.TrimSpace(value))}[0]
		}
		if value, ok := metaRecord["planId"].(string); ok && strings.TrimSpace(value) != "" {
			planID = &[]string{strings.ToLower(strings.TrimSpace(value))}[0]
		}
	}
	if profileID == nil && inputRecord != nil {
		if profiles, ok := inputRecord["profiles"].([]any); ok && len(profiles) > 0 {
			if first, ok := profiles[0].(map[string]any); ok {
				if value, ok := first["profileId"].(string); ok && strings.TrimSpace(value) != "" {
					profileID = &[]string{strings.ToLower(strings.TrimSpace(value))}[0]
				}
			}
		}
	}
	if planID == nil && inputRecord != nil {
		if value, ok := inputRecord["planId"].(string); ok && strings.TrimSpace(value) != "" {
			planID = &[]string{strings.ToLower(strings.TrimSpace(value))}[0]
		}
	}
	if profileID != nil {
		if _, exists := lookup.active[*profileID]; !exists {
			im.Report.Warn("legacy run references missing profile: " + *profileID)
			profileID = nil
		}
	}
	if planID != nil {
		if _, exists := lookup.plans[*planID]; !exists {
			if operationID == "run_daily_chain" {
				im.Report.Warn("legacy chain run missing planId in migration result: " + runID)
			}
			planID = nil
		}
	}
	if operationID == "run_daily_chain" && planID == nil {
		im.Report.Warn("legacy chain run kept NULL plan_id: " + runID)
	}
	_ = stored
	return profileID, planID
}
