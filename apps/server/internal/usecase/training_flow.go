package usecase

import (
	"context"
	"errors"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

func hiddenScheduleSync() TrainingScheduleSync {
	return TrainingScheduleSync{Attempted: false, Success: true}
}

func flowFailureSync(profileName string, target *trainingFlowTarget, message string) TrainingFlowSync {
	sync := TrainingFlowSync{
		Status: "failed", FlowName: flowNameFor(profileName), TaskName: "理智作战", Mode: "current",
		Error: &message,
	}
	if target != nil {
		if target.FlowName != "" {
			sync.FlowName = target.FlowName
		}
		if target.TaskName != "" {
			sync.TaskName = target.TaskName
		}
		if target.Mode != "" {
			sync.Mode = target.Mode
		}
		if target.SyncedRevision != "" {
			revision := target.SyncedRevision
			sync.SyncedRevision = &revision
		}
	}
	return sync
}

func (s *TrainingService) recordFlowSyncFailureLocked(ctx context.Context, profileName, profileID string, target *trainingFlowTarget, revision, message string) TrainingSyncResult {
	_ = s.updateTrainingDoc(ctx, profileID, func(doc map[string]any) *fault.Error {
		doc["flowSyncError"] = message
		if flow, ok := doc["trainingFlow"].(map[string]any); ok {
			flow["status"] = "failed"
			doc["trainingFlow"] = flow
		}
		return nil
	})
	sync := flowFailureSync(profileName, target, message)
	return TrainingSyncResult{
		QueueUpdated: false, QueueRevision: revision, FlowSync: sync,
		FlowName: sync.FlowName, TaskName: sync.TaskName, ScheduleSync: hiddenScheduleSync(),
	}
}

func (s *TrainingService) SyncTrainingFlow(ctx context.Context, profileID string) (TrainingSyncResult, *fault.Error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	profileItem, profileErr := lookupProfile(ctx, s.profiles, profileID)
	if profileErr != nil {
		return TrainingSyncResult{}, profileErr
	}
	return s.syncTrainingFlowLocked(ctx, profileItem)
}

func (s *TrainingService) syncTrainingFlowLocked(ctx context.Context, profileItem *profile.Profile) (TrainingSyncResult, *fault.Error) {
	now := s.clock.Now()
	nowISO := isoMillis(now.UnixMilli())
	root, _, _, err := s.loadTrainingRoot(ctx)
	if err != nil {
		return TrainingSyncResult{}, fault.Internal("读取训练队列失败")
	}
	doc := trainingProfileDoc(root, profileItem.ID, nowISO)
	queue := trainingDocQueue(doc)
	revision := trainingQueueRevision(queue)
	entries, parseErr := parseFlowEntries(profileItem.TaskFlow)
	if parseErr != nil {
		return s.recordFlowSyncFailureLocked(ctx, profileItem.Name, profileItem.ID, nil, revision, faultMessage(parseErr)), nil
	}
	collapsed := collapseSplitFightEntries(entries)
	target := resolveTrainingFlowTarget(profileItem.Name, collapsed, doc)
	if !target.Applied {
		if _, hasError := stringField(doc, "flowSyncError"); hasError {
			delete(doc, "flowSyncError")
			if cleanupErr := s.updateTrainingDoc(ctx, profileItem.ID, func(targetDoc map[string]any) *fault.Error {
				delete(targetDoc, "flowSyncError")
				return nil
			}); cleanupErr != nil {
				return TrainingSyncResult{}, cleanupErr
			}
		}
		sync := flowSyncFromTarget(doc, target)
		return TrainingSyncResult{
			QueueUpdated: false, QueueRevision: revision, FlowSync: sync,
			FlowName: sync.FlowName, TaskName: sync.TaskName, ScheduleSync: hiddenScheduleSync(),
		}, nil
	}
	if target.EntryIndex < 0 {
		return s.recordFlowSyncFailureLocked(
			ctx, profileItem.Name, profileItem.ID, &target, revision, "已应用的作战任务已被移除，请重新应用计划",
		), nil
	}
	var plan TrainingPlan
	if len(queue) > 0 {
		generated, planErr := s.GeneratePlan(ctx, profileItem.ID, target.Mode, "")
		if planErr != nil {
			return s.recordFlowSyncFailureLocked(
				ctx, profileItem.Name, profileItem.ID, &target, revision, faultMessage(planErr),
			), nil
		}
		plan = generated
	} else {
		plan = TrainingPlan{
			ProfileID: profileItem.ID, QueueRevision: revision, Mode: target.Mode,
			Operators: []TrainingPlanOperator{}, MaterialHierarchy: []TrainingMaterialHierarchyEntry{},
			Stages: []TrainingPlanStage{}, OpenStages: []TrainingPlanStage{}, ClosedStages: []TrainingPlanStage{},
			Warnings: []string{},
		}
	}
	settings := trainingDocSettings(doc)
	smartStages := smartStagesFromPlan(plan)
	hasFallback := false
	if len(queue) > 0 {
		if fallback, ok := fallbackSmartStage(settings, planOperatorNamesFromTyped(plan.Operators)); ok {
			smartStages = append(smartStages, fallback)
			hasFallback = true
		}
	}
	targetEntry := &collapsed[target.EntryIndex]
	dropLegacy := target.FromSplit && target.BindingPresent && !target.HasSmartStages
	stageCount, totalStages := applyFightStages(targetEntry.Data, smartStages, settings, dropLegacy)
	taskFlow, encodeErr := encodeFlowEntries(collapsed)
	if encodeErr != nil {
		return s.recordFlowSyncFailureLocked(ctx, profileItem.Name, profileItem.ID, &target, revision, faultMessage(encodeErr)), nil
	}
	updatedProfile := *profileItem
	updatedProfile.TaskFlow = taskFlow
	updatedProfile.UpdatedAtMs = now.UnixMilli()
	flowTaskName := target.TaskName
	if name := entryName(targetEntry.Data); name != "" {
		flowTaskName = name
	}
	flowName := flowNameFor(profileItem.Name)
	commitErr := s.commitProfileAndTrainingDoc(ctx, &updatedProfile, func(targetDoc map[string]any) *fault.Error {
		targetDoc["settings"] = settings
		targetDoc["trainingFlow"] = map[string]any{
			"taskId": target.TaskID, "taskName": flowTaskName, "flowName": flowName,
			"mode": target.Mode, "status": "synced", "syncedRevision": revision,
		}
		delete(targetDoc, "flowSyncError")
		return nil
	})
	if commitErr != nil {
		return s.recordFlowSyncFailureLocked(ctx, profileItem.Name, profileItem.ID, &target, revision, faultMessage(commitErr)), nil
	}
	target.Status = "synced"
	target.SyncedRevision = revision
	target.BindingError = ""
	target.TaskName = flowTaskName
	sync := flowSyncFromTarget(nil, target)
	return TrainingSyncResult{
		Success: true, StageCount: stageCount, TotalStages: totalStages, HasFallback: hasFallback,
		QueueUpdated: false, QueueRevision: revision, FlowName: flowName, TaskName: flowTaskName,
		FlowSync: sync, ScheduleSync: hiddenScheduleSync(),
	}, nil
}

func (s *TrainingService) RefreshSmartTrainingStages(ctx context.Context, profileID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	profileItem, profileErr := lookupProfile(ctx, s.profiles, profileID)
	if profileErr != nil {
		return profileErr
	}
	now := s.clock.Now()
	entries, parseErr := parseFlowEntries(profileItem.TaskFlow)
	if parseErr != nil {
		return parseErr
	}
	collapsed := collapseSplitFightEntries(entries)
	smartIndex := -1
	for index, entry := range collapsed {
		if isFightEntry(entry.Data) && entryHasSmartStages(entry.Data) {
			smartIndex = index
			break
		}
	}
	if smartIndex < 0 {
		return nil
	}
	root, _, _, err := s.loadTrainingRoot(ctx)
	if err != nil {
		return fault.Internal("读取训练队列失败")
	}
	doc := trainingProfileDoc(root, profileItem.ID, isoMillis(now.UnixMilli()))
	queue := trainingDocQueue(doc)
	settings := trainingDocSettings(doc)
	targetEntry := &collapsed[smartIndex]
	if len(queue) == 0 {
		clearSmartStages(targetEntry.Data, settings)
		return s.saveProfileTaskFlow(ctx, profileItem, collapsed, now.UnixMilli())
	}
	plan, planErr := s.GeneratePlan(ctx, profileItem.ID, "current", "")
	if planErr != nil {
		return planErr
	}
	if len(plan.Stages) == 0 {
		return s.refreshCompletedTrainingLocked(
			ctx, profileItem, doc, queue, settings, targetEntry, collapsed, now.UnixMilli(),
		)
	}
	openSmart := smartStagesFromPlan(plan)
	if len(openSmart) == 0 {
		clearSmartStages(targetEntry.Data, settings)
	} else {
		replaceSmartStages(targetEntry.Data, openSmart, settings)
	}
	return s.saveProfileTaskFlow(ctx, profileItem, collapsed, now.UnixMilli())
}

func (s *TrainingService) refreshCompletedTrainingLocked(
	ctx context.Context,
	profileItem *profile.Profile,
	doc map[string]any,
	queue []map[string]any,
	settings map[string]any,
	targetEntry *flowEntry,
	collapsed []flowEntry,
	nowMs int64,
) error {
	materialsData := s.loadOperatorMaterials(ctx)
	depotCounts := s.depotCounts(ctx, profileItem.ID)
	completion, complete := resolveTrainingCompletionTarget(queue[0], materialsData, depotCounts)
	if !complete {
		clearSmartStages(targetEntry.Data, settings)
		return s.saveProfileTaskFlow(ctx, profileItem, collapsed, nowMs)
	}
	shouldAutoSwitch, ok := settings["autoSwitch"].(bool)
	if !ok {
		shouldAutoSwitch = true
	}
	advanced := false
	var nextItem map[string]any
	if shouldAutoSwitch && len(queue) > 1 {
		nextItem = queue[1]
		remaining := make([]any, 0, len(queue)-1)
		for _, item := range queue[1:] {
			remaining = append(remaining, item)
		}
		if docErr := s.updateTrainingDoc(ctx, profileItem.ID, func(targetDoc map[string]any) *fault.Error {
			targetDoc["queue"] = remaining
			targetDoc["settings"] = settings
			delete(targetDoc, trainingCompletedNotificationKeyField)
			return nil
		}); docErr != nil {
			return docErr
		}
		advanced = true
		newPlan, newPlanErr := s.GeneratePlan(ctx, profileItem.ID, "current", "")
		if newPlanErr != nil {
			return newPlanErr
		}
		newSmart := smartStagesFromPlan(newPlan)
		if len(newPlan.Stages) > 0 && len(newSmart) > 0 {
			replaceSmartStages(targetEntry.Data, newSmart, settings)
		} else {
			clearSmartStages(targetEntry.Data, settings)
		}
	} else {
		clearSmartStages(targetEntry.Data, settings)
	}
	if saveErr := s.saveProfileTaskFlow(ctx, profileItem, collapsed, nowMs); saveErr != nil {
		return saveErr
	}
	return s.notifyTrainingCompletion(ctx, profileItem, doc, queue, settings, completion, advanced, nextItem, materialsData)
}

func (s *TrainingService) saveProfileTaskFlow(ctx context.Context, profileItem *profile.Profile, entries []flowEntry, nowMs int64) error {
	taskFlow, encodeErr := encodeFlowEntries(entries)
	if encodeErr != nil {
		return encodeErr
	}
	updated := *profileItem
	updated.TaskFlow = taskFlow
	updated.UpdatedAtMs = nowMs
	if err := s.profiles.UpdateProfile(ctx, &updated); err != nil {
		switch {
		case err == ErrNotFound:
			return fault.NotFound("profile.not_found", "配置不存在", "未找到指定执行配置")
		case err == ErrConflict:
			return fault.Conflict("profile.name_conflict", "配置名称已存在", "配置名称必须唯一")
		default:
			return fault.Internal("更新任务流程失败")
		}
	}
	return nil
}

func (s *TrainingService) HandleRunCompletion(ctx context.Context, snapshot RunInputSnapshot, steps []run.Step, state run.State) error {
	if state != run.StateSucceeded && state != run.StateFailed {
		return nil
	}
	profileIDs := make([]string, 0, len(snapshot.Profiles)+1)
	seen := map[string]struct{}{}
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if _, exists := seen[id]; exists {
			return
		}
		seen[id] = struct{}{}
		profileIDs = append(profileIDs, id)
	}
	if len(snapshot.Profiles) > 0 {
		for _, profileItem := range snapshot.Profiles {
			if state == run.StateFailed {
				profileSteps := stepsForProfile(snapshot, steps, profileItem.ProfileID)
				status, _ := chainProfileStatus(profileSteps, state)
				if status != "succeeded" {
					continue
				}
			}
			add(profileItem.ProfileID)
		}
	} else if state == run.StateSucceeded {
		add(snapshot.ProfileID)
	}
	var failures []string
	for _, profileID := range profileIDs {
		if refreshErr := s.RefreshSmartTrainingStages(ctx, profileID); refreshErr != nil {
			failures = append(failures, refreshErr.Error())
		}
	}
	if len(failures) > 0 {
		return errors.New(strings.Join(failures, "; "))
	}
	return nil
}
