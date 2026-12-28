package usecase

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
)

func resolveTrainingFlowTarget(profileName string, entries []flowEntry, doc map[string]any) trainingFlowTarget {
	target := trainingFlowTarget{EntryIndex: -1, Mode: "current"}
	target.FlowName = strings.TrimSpace(profileName)
	if target.FlowName == "" {
		target.FlowName = "自动任务"
	}
	binding, bindingPresent := doc["trainingFlow"].(map[string]any)
	if bindingPresent && binding != nil {
		target.Binding = binding
		target.BindingPresent = true
		target.Mode, _ = stringField(binding, "mode")
		target.Status, _ = stringField(binding, "status")
		target.SyncedRevision, _ = stringField(binding, "syncedRevision")
		target.BindingError, _ = stringField(binding, "error")
		target.TaskID, _ = stringField(binding, "taskId")
		target.TaskName, _ = stringField(binding, "taskName")
	}
	if target.Mode != "current" && target.Mode != "all" {
		target.Mode = "current"
	}
	findByID := func(id string) int {
		if id == "" {
			return -1
		}
		for index, entry := range entries {
			if isFightEntry(entry.Data) && entryID(entry.Data) == id {
				return index
			}
		}
		return -1
	}
	smartIndex := -1
	firstFightIndex := -1
	for index, entry := range entries {
		if !isFightEntry(entry.Data) {
			continue
		}
		if firstFightIndex < 0 {
			firstFightIndex = index
		}
		if smartIndex < 0 && entryHasSmartStages(entry.Data) {
			smartIndex = index
		}
	}
	selected := -1
	if target.BindingPresent {
		target.Applied = true
		selected = findByID(target.TaskID)
	} else if smartIndex >= 0 {
		target.Applied = true
		selected = smartIndex
	} else {
		selected = firstFightIndex
	}
	if selected >= 0 {
		target.EntryIndex = selected
		entry := entries[selected]
		target.TaskID = entryID(entry.Data)
		target.HasSmartStages = entryHasSmartStages(entry.Data)
		if name := entryName(entry.Data); name != "" {
			target.TaskName = name
		}
		target.FromSplit = entry.FromSplit
	}
	if target.TaskName == "" {
		target.TaskName = "理智作战"
	}
	return target
}

func flowSyncFromTarget(_ map[string]any, target trainingFlowTarget) TrainingFlowSync {
	sync := TrainingFlowSync{
		Status: "not_applied", FlowName: target.FlowName, TaskName: target.TaskName, Mode: target.Mode,
	}
	if target.Mode == "" {
		sync.Mode = "current"
	}
	if !target.Applied {
		return sync
	}
	status := target.Status
	if status == "" {
		status = "synced"
	}
	sync.Status = status
	if target.SyncedRevision != "" {
		revision := target.SyncedRevision
		sync.SyncedRevision = &revision
	}
	if target.BindingError != "" {
		errorText := target.BindingError
		sync.Error = &errorText
	}
	return sync
}

func (s *TrainingService) computeQueueFlowSync(ctx context.Context, profileItemName, profileTaskFlow string, doc map[string]any) TrainingFlowSync {
	_ = ctx
	entries, parseErr := parseFlowEntries(json.RawMessage(profileTaskFlow))
	if parseErr != nil {
		errorText := "读取任务流程失败"
		return TrainingFlowSync{
			Status: "failed", FlowName: flowNameFor(profileItemName), TaskName: "理智作战",
			Mode: "current", Error: &errorText,
		}
	}
	collapsed := collapseSplitFightEntries(entries)
	target := resolveTrainingFlowTarget(profileItemName, collapsed, doc)
	sync := flowSyncFromTarget(doc, target)
	if target.Applied && target.EntryIndex < 0 {
		errorText := "已应用的作战任务已被移除，请重新应用计划"
		sync.Status = "failed"
		sync.Error = &errorText
		return sync
	}
	if errorText, ok := stringField(doc, "flowSyncError"); ok && strings.TrimSpace(errorText) != "" {
		sync.Status = "failed"
		sync.Error = &errorText
	}
	return sync
}

func flowNameFor(profileName string) string {
	name := strings.TrimSpace(profileName)
	if name == "" {
		return "自动任务"
	}
	return name
}

func buildSmartStages(openStages []TrainingPlanStage, operatorNames []string) []any {
	names := make([]string, 0, len(operatorNames))
	for _, name := range operatorNames {
		trimmed := strings.TrimSpace(name)
		if trimmed != "" {
			names = append(names, trimmed)
		}
	}
	stages := make([]any, 0, len(openStages))
	for _, stage := range openStages {
		if strings.TrimSpace(stage.Stage) == "" || stage.TotalTimes <= 0 {
			continue
		}
		stages = append(stages, map[string]any{
			"stage": stage.Stage, "times": strconv.Itoa(stage.TotalTimes),
			"smart": true, "trainingOperators": names,
		})
	}
	return stages
}

func applicablePlanStages(plan map[string]any) []trainingApplyStage {
	var rawCandidates []any
	if rawOpen, exists := plan["openStages"]; exists {
		if list, ok := rawOpen.([]any); ok {
			rawCandidates = list
		}
	}
	if rawCandidates == nil {
		if rawStages, ok := plan["stages"].([]any); ok {
			filtered := make([]any, 0, len(rawStages))
			for _, raw := range rawStages {
				if record, ok := raw.(map[string]any); ok {
					if isOpen, exists := record["isOpen"]; exists {
						if flag, ok := isOpen.(bool); ok && !flag {
							continue
						}
					}
				}
				filtered = append(filtered, raw)
			}
			rawCandidates = filtered
		}
	}
	stages := make([]trainingApplyStage, 0, len(rawCandidates))
	seen := map[string]struct{}{}
	for _, raw := range rawCandidates {
		record, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		stage, _ := stringField(record, "stage")
		stage = strings.TrimSpace(stage)
		if stage == "" {
			continue
		}
		totalTimes := 0
		if value, ok := intField(record, "totalTimes"); ok {
			totalTimes = value
		} else if value, exists := record["times"]; exists {
			if number, ok := intValue(value); ok {
				totalTimes = number
			}
		}
		if totalTimes <= 0 {
			continue
		}
		key := strings.ToUpper(stage)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		stages = append(stages, trainingApplyStage{Stage: stage, TotalTimes: totalTimes})
	}
	return stages
}

func planOperatorNames(plan map[string]any) []string {
	rawList, _ := plan["operators"].([]any)
	names := make([]string, 0, len(rawList))
	for _, raw := range rawList {
		record, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		name, _ := stringField(record, "name")
		name = strings.TrimSpace(name)
		if name != "" {
			names = append(names, name)
		}
	}
	return names
}

func planOperatorNamesFromTyped(operators []TrainingPlanOperator) []string {
	names := make([]string, 0, len(operators))
	for _, operator := range operators {
		name := strings.TrimSpace(operator.Name)
		if name != "" {
			names = append(names, name)
		}
	}
	return names
}

func openStagesFromPlan(plan TrainingPlan) []TrainingPlanStage {
	if plan.OpenStages != nil {
		return plan.OpenStages
	}
	out := make([]TrainingPlanStage, 0, len(plan.Stages))
	for _, stage := range plan.Stages {
		if stage.IsOpen {
			out = append(out, stage)
		}
	}
	return out
}

func smartStagesFromPlan(plan TrainingPlan) []any {
	return buildSmartStages(openStagesFromPlan(plan), planOperatorNamesFromTyped(plan.Operators))
}

func applyFightStages(entry map[string]any, smartStages []any, settings map[string]any, dropLegacyStages bool) (int, int) {
	params := cloneJSONMap(entryParams(entry))
	existing := []any{}
	if !dropLegacyStages {
		if stages, exists := paramsStages(params); exists {
			existing = stages
		} else if stage := stageFromScalarParams(params); stage != nil {
			existing = []any{stage}
		}
	}
	pinned := make([]any, 0)
	normal := make([]any, 0)
	for _, stage := range existing {
		switch {
		case isPinnedStageValue(stage) && stageText(stage) != "":
			pinned = append(pinned, stage)
		case isNormalStageValue(stage):
			normal = append(normal, stage)
		}
	}
	combined := make([]any, 0, len(pinned)+len(smartStages)+len(normal))
	combined = append(combined, pinned...)
	combined = append(combined, smartStages...)
	combined = append(combined, normal...)
	delete(params, "stage")
	delete(params, "times")
	delete(params, "smart")
	delete(params, "pinned")
	delete(params, "trainingOperators")
	params["stages"] = combined
	applyFightResourceSettings(params, settings)
	setEntryParams(entry, params)
	return len(smartStages), len(combined)
}

func applyFightResourceSettings(params map[string]any, settings map[string]any) {
	medicine, _ := intValue(settings["useMedicine"])
	stone, _ := intValue(settings["useStone"])
	params["medicine"] = medicine
	params["stone"] = stone
	params["medicine_expire_days"] = 0
	delete(params, "medicineExpireDays")
	delete(params, "expiringMedicine")
	if _, exists := params["series"]; !exists {
		params["series"] = 0
	}
}

func existingEntryStages(params map[string]any) []any {
	if stages, exists := paramsStages(params); exists {
		return stages
	}
	if stage := stageFromScalarParams(params); stage != nil {
		return []any{stage}
	}
	return nil
}

func clearSmartStages(entry map[string]any, settings map[string]any) {
	params := cloneJSONMap(entryParams(entry))
	stages := existingEntryStages(params)
	if stages == nil {
		return
	}
	remaining := make([]any, 0, len(stages))
	for _, stage := range stages {
		if isSmartStageValue(stage) {
			continue
		}
		remaining = append(remaining, stage)
	}
	if len(remaining) == 0 {
		remaining = []any{map[string]any{"stage": "", "times": ""}}
	}
	params["stages"] = remaining
	delete(params, "stage")
	delete(params, "times")
	applyFightResourceSettings(params, settings)
	setEntryParams(entry, params)
}

func replaceSmartStages(entry map[string]any, smartStages []any, settings map[string]any) {
	params := cloneJSONMap(entryParams(entry))
	existing := existingEntryStages(params)
	pinned := make([]any, 0)
	normal := make([]any, 0)
	for _, stage := range existing {
		switch {
		case isPinnedStageValue(stage) && stageText(stage) != "":
			pinned = append(pinned, stage)
		case isNormalStageValue(stage):
			normal = append(normal, stage)
		}
	}
	combined := make([]any, 0, len(pinned)+len(smartStages)+len(normal))
	combined = append(combined, pinned...)
	combined = append(combined, smartStages...)
	combined = append(combined, normal...)
	params["stages"] = combined
	delete(params, "stage")
	delete(params, "times")
	applyFightResourceSettings(params, settings)
	setEntryParams(entry, params)
}

func fallbackSmartStage(settings map[string]any, operatorNames []string) (any, bool) {
	stage, _ := stringField(settings, "fallbackStage")
	stage = strings.TrimSpace(stage)
	if stage == "" {
		return nil, false
	}
	times := 999
	if value, ok := intValue(settings["fallbackTimes"]); ok && value > 0 {
		times = value
	}
	names := cleanFlowOperatorNames(operatorNames)
	return map[string]any{
		"stage": stage, "times": strconv.Itoa(times),
		"smart": true, "trainingOperators": names,
	}, true
}

func cleanFlowOperatorNames(names []string) []string {
	out := make([]string, 0, len(names))
	for _, name := range names {
		trimmed := strings.TrimSpace(name)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func uniqueFlowTaskID(base string, used map[string]struct{}) string {
	if base == "" {
		base = "fight"
	}
	if _, exists := used[base]; !exists {
		used[base] = struct{}{}
		return base
	}
	for suffix := 2; ; suffix++ {
		candidate := base + "-" + strconv.Itoa(suffix)
		if _, exists := used[candidate]; !exists {
			used[candidate] = struct{}{}
			return candidate
		}
	}
}
