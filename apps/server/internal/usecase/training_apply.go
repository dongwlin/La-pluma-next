package usecase

import (
	"context"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

type trainingApplyStage struct {
	Stage      string
	TotalTimes int
}

type TrainingApplyInput struct {
	ProfileID   string
	Plan        map[string]any
	Settings    map[string]any
	HasSettings bool
}

func planSummaryStrings(plan map[string]any) (planGameDate, planClientType string, summary map[string]any) {
	summary, _ = plan["summary"].(map[string]any)
	if summary == nil {
		return "", "", nil
	}
	rawDate, _ := stringField(summary, "gameDate")
	rawClient, _ := stringField(summary, "clientType")
	return strings.TrimSpace(rawDate), strings.TrimSpace(rawClient), summary
}

func summaryOpenStageSet(summary map[string]any) map[string]struct{} {
	out := map[string]struct{}{}
	if summary == nil {
		return out
	}
	entries, _ := summary["todayOpenResourceStages"].([]any)
	for _, raw := range entries {
		record, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		stage, _ := stringField(record, "stage")
		stage = strings.ToUpper(strings.TrimSpace(stage))
		if stage != "" {
			out[stage] = struct{}{}
		}
	}
	return out
}

func buildApplySmartStages(stages []trainingApplyStage, operatorNames []string) []any {
	names := cleanFlowOperatorNames(operatorNames)
	out := make([]any, 0, len(stages))
	for _, stage := range stages {
		out = append(out, map[string]any{
			"stage": stage.Stage, "times": itoa(stage.TotalTimes),
			"smart": true, "trainingOperators": names,
		})
	}
	return out
}

func applyStaleDetails(reason, gameDate, planGameDate, clientType, planClientType string, closedStages []string) map[string]any {
	details := map[string]any{
		"reason": reason, "gameDate": gameDate, "clientType": clientType,
		"closedStages": closedStages,
	}
	if planGameDate != "" {
		details["planGameDate"] = planGameDate
	} else {
		details["planGameDate"] = nil
	}
	if planClientType != "" {
		details["planClientType"] = planClientType
	} else {
		details["planClientType"] = nil
	}
	return details
}

func stalePlanError(detail string, details map[string]any) *fault.Error {
	err := fault.Conflict("training.plan_stale", "养成计划已过期", detail)
	err.WithDetails(details)
	return err
}

func (s *TrainingService) validateApplyPlan(ctx context.Context, profileItem *profile.Profile, plan map[string]any, now time.Time) ([]trainingApplyStage, *fault.Error) {
	clientType := normalizeActivityClient(profileClientType(profileItem, s.defaultType))
	gameDate, _ := gameDay(now, clientType)
	planGameDate, rawPlanClientType, summary := planSummaryStrings(plan)
	planClientType := ""
	if rawPlanClientType != "" {
		planClientType = normalizeActivityClient(rawPlanClientType)
	}
	stages := applicablePlanStages(plan)
	allOpen := false
	activityUnreadable := s.data == nil
	if s.data != nil {
		activity, activityErr := s.data.activityForClient(ctx, clientType)
		if activityErr != nil || activity.Failure != nil {
			activityUnreadable = true
		} else {
			allOpen = activity.ResourceCollection.Open
		}
	}
	exemptOpen := map[string]struct{}{}
	if activityUnreadable && planGameDate != "" && planGameDate == gameDate && planClientType == clientType {
		exemptOpen = summaryOpenStageSet(summary)
	}
	closedStages := make([]string, 0)
	for _, stage := range stages {
		if stageOpenForClient(stage.Stage, now, clientType, allOpen) {
			continue
		}
		if _, exempt := exemptOpen[strings.ToUpper(strings.TrimSpace(stage.Stage))]; exempt {
			continue
		}
		closedStages = append(closedStages, stage.Stage)
	}
	reason := ""
	switch {
	case planGameDate != "" && planGameDate != gameDate:
		reason = "game_day"
	case planClientType != "" && planClientType != clientType:
		reason = "client_type"
	case len(closedStages) > 0:
		reason = "stage_closed"
	}
	if reason != "" {
		details := applyStaleDetails(reason, gameDate, planGameDate, clientType, planClientType, closedStages)
		return nil, stalePlanError("养成计划已过期，请重新生成计划后应用", details)
	}
	return stages, nil
}

func (s *TrainingService) ApplyPlan(ctx context.Context, input TrainingApplyInput) (TrainingApplyResult, *fault.Error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	profileItem, profileErr := lookupProfile(ctx, s.profiles, input.ProfileID)
	if profileErr != nil {
		return TrainingApplyResult{}, profileErr
	}
	if input.Plan == nil {
		return TrainingApplyResult{}, fault.Validation("/plan", "validation.invalid_argument", "plan 必须是对象")
	}
	queueRevision, _ := stringField(input.Plan, "queueRevision")
	if strings.TrimSpace(queueRevision) == "" {
		return TrainingApplyResult{}, fault.Validation("/plan/queueRevision", "validation.invalid_argument", "plan.queueRevision 缺失")
	}
	now := s.clock.Now()
	nowMs := now.UnixMilli()
	nowISO := isoMillis(nowMs)
	root, _, _, err := s.loadTrainingRoot(ctx)
	if err != nil {
		return TrainingApplyResult{}, fault.Internal("读取训练队列失败")
	}
	doc := trainingProfileDoc(root, profileItem.ID, nowISO)
	queue := trainingDocQueue(doc)
	currentRevision := trainingQueueRevision(queue)
	if queueRevision != currentRevision {
		details := map[string]any{"reason": "queue_revision"}
		return TrainingApplyResult{}, stalePlanError("养成队列已变化，请重新生成计划后应用", details)
	}
	stages, staleErr := s.validateApplyPlan(ctx, profileItem, input.Plan, now)
	if staleErr != nil {
		return TrainingApplyResult{}, staleErr
	}
	effectiveSettings := trainingDocSettings(doc)
	if input.Settings != nil {
		merged, settingsErr := mergeTrainingSettings(effectiveSettings, input.Settings)
		if settingsErr != nil {
			return TrainingApplyResult{}, settingsErr
		}
		effectiveSettings = merged
	}
	entries, parseErr := parseFlowEntries(profileItem.TaskFlow)
	if parseErr != nil {
		return TrainingApplyResult{}, parseErr
	}
	cleaned := removeLegacyTrainingEntries(collapseSplitFightEntries(entries))
	target := resolveTrainingFlowTarget(profileItem.Name, cleaned, doc)
	operatorNames := planOperatorNames(input.Plan)
	smartStages := buildApplySmartStages(stages, operatorNames)
	hasFallback := false
	if len(queue) > 0 {
		if fallback, ok := fallbackSmartStage(effectiveSettings, operatorNames); ok {
			smartStages = append(smartStages, fallback)
			hasFallback = true
		}
	}
	usedIDs := map[string]struct{}{}
	for _, entry := range cleaned {
		if id := entryID(entry.Data); id != "" {
			usedIDs[id] = struct{}{}
		}
	}
	mode := "current"
	if rawMode, _ := stringField(input.Plan, "mode"); rawMode == "all" {
		mode = "all"
	}
	var stageCount, totalStages int
	var targetTaskID, taskName string
	if target.EntryIndex >= 0 {
		entry := &cleaned[target.EntryIndex]
		dropLegacy := target.FromSplit && target.BindingPresent && !target.HasSmartStages
		stageCount, totalStages = applyFightStages(entry.Data, smartStages, effectiveSettings, dropLegacy)
		targetTaskID = entryID(entry.Data)
		taskName = target.TaskName
		if name := entryName(entry.Data); name != "" {
			taskName = name
		}
	} else {
		targetTaskID = uniqueFlowTaskID("fight-"+formatInt(int(nowMs)), usedIDs)
		taskName = target.TaskName
		params := map[string]any{}
		entry := map[string]any{
			"id": targetTaskID, "name": taskName, "type": "Fight", "params": params,
			"enabled": true, "required": true,
		}
		stageCount, totalStages = applyFightStages(entry, smartStages, effectiveSettings, false)
		cleaned = append(cleaned, flowEntry{Data: entry})
	}
	taskFlow, encodeErr := encodeFlowEntries(cleaned)
	if encodeErr != nil {
		return TrainingApplyResult{}, encodeErr
	}
	flowName := flowNameFor(profileItem.Name)
	updatedProfile := *profileItem
	updatedProfile.TaskFlow = taskFlow
	updatedProfile.UpdatedAtMs = nowMs
	commitErr := s.commitProfileAndTrainingDoc(ctx, &updatedProfile, func(targetDoc map[string]any) *fault.Error {
		targetDoc["settings"] = effectiveSettings
		targetDoc["trainingFlow"] = map[string]any{
			"taskId": targetTaskID, "taskName": taskName, "flowName": flowName,
			"mode": mode, "status": "synced", "syncedRevision": currentRevision,
		}
		delete(targetDoc, "flowSyncError")
		return nil
	})
	if commitErr != nil {
		return TrainingApplyResult{}, commitErr
	}
	scheduleSync := s.reconcileApplySchedules(ctx, profileItem.ID)
	updatedTarget := trainingFlowTarget{
		Applied: true, TaskID: targetTaskID, TaskName: taskName, FlowName: flowName,
		Mode: mode, Status: "synced", SyncedRevision: currentRevision,
	}
	result := TrainingApplyResult{
		Success: true, ProfileID: profileItem.ID,
		StageCount: stageCount, TotalStages: totalStages, HasFallback: hasFallback,
		QueueUpdated: true, QueueRevision: currentRevision,
		FlowName: flowName, TaskName: taskName,
		FlowSync: flowSyncFromTarget(nil, updatedTarget), ScheduleSync: scheduleSync,
		Warnings: []string{},
	}
	reloaded, reloadErr := s.profiles.GetProfile(ctx, profileItem.ID)
	if reloadErr == nil && reloaded != nil {
		view := ProfileViewFrom(*reloaded)
		result.Profile = &view
	} else {
		view := ProfileViewFrom(updatedProfile)
		result.Profile = &view
	}
	return result, nil
}

func (s *TrainingService) reconcileApplySchedules(ctx context.Context, profileID string) TrainingScheduleSync {
	if s.scheduler == nil {
		return hiddenScheduleSync()
	}
	reconciler, ok := s.scheduler.(ProfileScheduleSyncer)
	if !ok {
		return hiddenScheduleSync()
	}
	attempted, success, message := reconciler.ReconcileProfile(ctx, profileID)
	var messagePtr *string
	if strings.TrimSpace(message) != "" {
		messagePtr = &message
	}
	if !attempted {
		return hiddenScheduleSync()
	}
	return TrainingScheduleSync{Attempted: true, Success: success, Message: messagePtr}
}
