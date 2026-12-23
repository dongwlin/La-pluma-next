package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/task"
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

func extractApplyStages(plan map[string]any) []trainingApplyStage {
	var rawCandidates []any
	if rawOpen, exists := plan["openStages"]; exists {
		if list, ok := rawOpen.([]any); ok {
			rawCandidates = list
		}
	}
	if rawCandidates == nil {
		if rawStages, ok := plan["stages"].([]any); ok {
			rawCandidates = rawStages
		}
	}
	stages := make([]trainingApplyStage, 0, len(rawCandidates))
	seen := map[string]struct{}{}
	for _, raw := range rawCandidates {
		record, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if isOpen, exists := record["isOpen"]; exists {
			if flag, ok := isOpen.(bool); ok && !flag {
				continue
			}
		}
		stage, _ := stringField(record, "stage")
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

func trainingFightTaskID(stage string, used map[string]struct{}) string {
	base := "training-fight-" + strings.ToLower(strings.TrimSpace(stage))
	var builder strings.Builder
	for _, ch := range base {
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' {
			builder.WriteRune(ch)
		} else {
			builder.WriteByte('-')
		}
	}
	id := builder.String()
	if id == "" || id == "training-fight-" {
		id = "training-fight"
	}
	candidate := id
	for suffix := 2; ; suffix++ {
		if _, exists := used[candidate]; !exists {
			used[candidate] = struct{}{}
			return candidate
		}
		candidate = fmt.Sprintf("%s-%d", id, suffix)
	}
}

func parseTaskFlowEntries(raw json.RawMessage) ([]map[string]any, *fault.Error) {
	if len(strings.TrimSpace(string(raw))) == 0 || strings.TrimSpace(string(raw)) == "null" {
		return []map[string]any{}, nil
	}
	var entries []map[string]any
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, fault.Validation("/profile/taskFlow", "validation.invalid_argument", "现有任务流程格式无效")
	}
	if entries == nil {
		entries = []map[string]any{}
	}
	return entries, nil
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
	if queueRevision == "" {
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
		return TrainingApplyResult{}, fault.Conflict("training.plan_stale", "养成计划已过期", "养成队列已变化，请重新生成计划后应用")
	}
	clientType := profileClientType(profileItem, s.defaultType)
	mode, _ := stringField(input.Plan, "mode")
	if mode == "" {
		mode = "current"
	}
	if summary, ok := input.Plan["summary"].(map[string]any); ok {
		if planClient, ok := stringField(summary, "clientType"); ok && normalizeActivityClient(planClient) != normalizeActivityClient(clientType) {
			return TrainingApplyResult{}, fault.Conflict("training.plan_stale", "养成计划已过期", "客户端类型已变化，请重新生成计划后应用")
		}
		if planDate, ok := stringField(summary, "gameDate"); ok {
			gameDate, _ := gameDay(now, clientType)
			if planDate != gameDate {
				return TrainingApplyResult{}, fault.Conflict("training.plan_stale", "养成计划已过期", "游戏日已变化，请重新生成计划后应用")
			}
		}
	}
	stages := extractApplyStages(input.Plan)
	entries, flowErr := parseTaskFlowEntries(profileItem.TaskFlow)
	if flowErr != nil {
		return TrainingApplyResult{}, flowErr
	}
	bindingTaskID := ""
	if flow, ok := doc["trainingFlow"].(map[string]any); ok {
		bindingTaskID, _ = stringField(flow, "taskId")
	}
	kept := make([]map[string]any, 0, len(entries)+len(stages))
	usedIDs := map[string]struct{}{}
	for _, entry := range entries {
		id, _ := stringField(entry, "id")
		if (id != "" && strings.HasPrefix(id, "training-")) || (bindingTaskID != "" && id == bindingTaskID) {
			continue
		}
		if id != "" {
			usedIDs[id] = struct{}{}
		}
		kept = append(kept, entry)
	}
	newEntries := make([]map[string]any, 0, len(stages))
	firstTaskID := ""
	firstTaskName := ""
	for _, stage := range stages {
		id := trainingFightTaskID(stage.Stage, usedIDs)
		name := "养成刷取 " + stage.Stage
		params, normalizeErr := task.NormalizeParams("Fight", map[string]any{
			"stage": stage.Stage, "times": stage.TotalTimes,
		}, clientType)
		if normalizeErr != nil {
			return TrainingApplyResult{}, fault.Validation("/plan/stages", "validation.invalid_argument", normalizeErr.Message)
		}
		encodedParams, err := json.Marshal(params)
		if err != nil {
			return TrainingApplyResult{}, fault.Internal("序列化训练任务参数失败")
		}
		entry := map[string]any{
			"id": id, "name": name, "type": "Fight", "params": json.RawMessage(encodedParams),
			"enabled": true, "required": true,
		}
		newEntries = append(newEntries, entry)
		if firstTaskID == "" {
			firstTaskID = id
			firstTaskName = name
		}
	}
	updatedEntries := append(kept, newEntries...)
	taskFlowJSON, err := json.Marshal(updatedEntries)
	if err != nil {
		return TrainingApplyResult{}, fault.Internal("序列化任务流程失败")
	}
	updatedProfile := *profileItem
	updatedProfile.TaskFlow = taskFlowJSON
	updatedProfile.UpdatedAtMs = nowMs
	flowName := updatedProfile.Name
	taskName := "理智作战"
	if firstTaskName != "" {
		taskName = firstTaskName
	}
	flowStatus := "synced"
	flowError := ""
	if updateErr := s.profiles.UpdateProfile(ctx, &updatedProfile); updateErr != nil {
		flowStatus = "failed"
		flowError = "更新任务流程失败"
	}
	var settingsPatch map[string]any
	if input.HasSettings {
		settingsPatch = input.Settings
	}
	var applyErr *fault.Error
	docErr := s.updateTrainingDoc(ctx, profileItem.ID, func(target map[string]any) *fault.Error {
		if settingsPatch != nil {
			settings := trainingDocSettings(target)
			for key, value := range settingsPatch {
				if key == "autoSwitch" || key == "notifyOnComplete" {
					flag, ok := value.(bool)
					if !ok {
						return fault.Validation("/settings/"+key, "validation.invalid_argument", key+" 必须是布尔值")
					}
					settings[key] = flag
				} else if key == "useMedicine" || key == "useStone" {
					number, ok := intValue(value)
					if !ok {
						return fault.Validation("/settings/"+key, "validation.invalid_argument", key+" 必须是整数")
					}
					settings[key] = number
				} else if key != "notify" {
					settings[key] = value
				}
			}
			target["settings"] = settings
		}
		flow := map[string]any{
			"taskId": firstTaskID, "taskName": taskName, "flowName": flowName,
			"mode": mode, "status": flowStatus, "syncedRevision": currentRevision,
		}
		if flowError != "" {
			target["flowSyncError"] = flowError
		} else {
			delete(target, "flowSyncError")
		}
		target["trainingFlow"] = flow
		return nil
	})
	if docErr != nil {
		applyErr = docErr
	}
	result := TrainingApplyResult{
		Success: flowStatus == "synced" && applyErr == nil, ProfileID: profileItem.ID,
		StageCount: len(stages), TotalStages: len(stages), QueueUpdated: applyErr == nil,
		QueueRevision: currentRevision, FlowName: flowName, TaskName: taskName,
		FlowSync: trainingDocFlowSyncWith(flowStatus, flowName, taskName, mode, currentRevision, flowError),
		Warnings: []string{},
	}
	if applyErr != nil {
		return result, applyErr
	}
	reloaded, reloadErr := s.profiles.GetProfile(ctx, profileItem.ID)
	if reloadErr == nil && reloaded != nil {
		view := ProfileViewFrom(*reloaded)
		result.Profile = &view
	} else {
		view := ProfileViewFrom(updatedProfile)
		result.Profile = &view
	}
	if flowStatus == "failed" {
		result.Warnings = append(result.Warnings, flowError)
	}
	return result, nil
}

func trainingDocFlowSyncWith(status, flowName, taskName, mode, revision, errorText string) TrainingFlowSync {
	sync := TrainingFlowSync{
		Status: status, FlowName: flowName, TaskName: taskName, Mode: mode,
	}
	if revision != "" {
		sync.SyncedRevision = &revision
	}
	if errorText != "" {
		sync.Error = &errorText
	}
	return sync
}
