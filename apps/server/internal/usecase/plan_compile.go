package usecase

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/plan"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/task"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

func (s *PlanService) compilePlan(ctx context.Context, item plan.Plan, profileItems []profile.Profile) (RunInputSnapshot, *fault.Error) {
	timezoneProfile := profileItems[0]
	if item.TimezoneProfileID != nil && *item.TimezoneProfileID != "" {
		found := false
		for _, candidate := range profileItems {
			if candidate.ID == *item.TimezoneProfileID {
				timezoneProfile = candidate
				found = true
				break
			}
		}
		if !found {
			candidate, err := s.profiles.GetProfile(ctx, *item.TimezoneProfileID)
			if err != nil {
				return RunInputSnapshot{}, fault.Validation("/timezoneProfileId", "validation.invalid_argument", "timezoneProfileId 引用了不存在的配置")
			}
			timezoneProfile = *candidate
		}
	}
	timezoneClientType := timezoneProfile.Connection.ClientTypeOrDefault(s.defaultClientType)
	now := s.clock.Now()
	marks, marksErr := s.loadMarks(ctx)
	if marksErr != nil {
		return RunInputSnapshot{}, fault.Internal("读取每日任务标记失败")
	}
	connectionSnapshot := profileItems[0].Connection
	snapshot := RunInputSnapshot{
		PlanID: item.ID, PlanName: item.Name, PlanRevision: item.Revision,
		Profiles:           make([]RunProfileSnapshot, 0, len(profileItems)),
		OnFailure:          plan.NormalizeFailurePolicy(item.FailurePolicy),
		TimezoneClientType: timezoneClientType,
		Connection:         &connectionSnapshot,
		InstanceOptions:    profileItems[0].InstanceOptions,
	}
	for _, profileItem := range profileItems {
		connectionValue := profileItem.Connection
		snapshot.Profiles = append(snapshot.Profiles, RunProfileSnapshot{
			ProfileID: profileItem.ID, ProfileName: profileItem.Name,
			Connection:      &connectionValue,
			InstanceOptions: profileItem.InstanceOptions,
		})
	}
	for _, profileItem := range profileItems {
		compiled, compileErr := s.compileProfileTaskFlow(ctx, profileItem, now, marks)
		if compileErr != nil {
			return RunInputSnapshot{}, compileErr
		}
		snapshot.Steps = append(snapshot.Steps, compiled...)
	}
	for index := range snapshot.Steps {
		snapshot.Steps[index].Index = index
	}
	return snapshot, nil
}

func (s *PlanService) compileProfileTaskFlow(ctx context.Context, profileItem profile.Profile, now time.Time, marks map[string]map[string]map[string]bool) ([]RunStepSnapshot, *fault.Error) {
	scheduleClientType := profileItem.Connection.ClientTypeOrDefault(s.defaultClientType)
	day, weekday := gameDay(now, scheduleClientType)
	local := now.In(fixedZoneForClientType(scheduleClientType)).Add(-4 * time.Hour)
	year, isoWeek := local.ISOWeek()
	weekToken := formatYearWeek(year, isoWeek)
	entries, parseErr := profileItem.ParseTaskFlow()
	if parseErr != nil {
		return nil, fault.Validation("/taskFlow", "validation.invalid_argument", parseErr.Error())
	}
	flowClientType := resolveTaskFlowClientType(entries)
	if flowClientType == "" {
		flowClientType = scheduleClientType
	}
	var steps []RunStepSnapshot
	for _, entry := range entries {
		if !entry.IsEnabled() {
			continue
		}
		skipReason := daySkipReason(entry, weekday)
		if skipReason == "" && entry.DailyOnce {
			key := entry.ID
			if markExists(marks, profileItem.ID, key, day) {
				skipReason = "daily_once_completed"
			}
		}
		compiled, compileErr := s.compileEntry(ctx, profileItem, flowClientType, entry, day, weekToken, marks, skipReason)
		if compileErr != nil {
			return nil, compileErr
		}
		steps = append(steps, compiled...)
	}
	return steps, nil
}

func explicitTaskFlowClientType(raw json.RawMessage) string {
	params, ok := decodeParamsMap(raw)
	if !ok {
		return ""
	}
	for _, key := range []string{"client_type", "clientType"} {
		value, ok := params[key].(string)
		if ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func resolveTaskFlowClientType(entries []profile.TaskFlowEntry) string {
	closeDownClientType := ""
	for _, entry := range entries {
		if !entry.IsEnabled() {
			continue
		}
		entryType := task.Type(entry.Type)
		if entryType != task.TypeStartUp && entryType != task.TypeCloseDown {
			continue
		}
		clientType := explicitTaskFlowClientType(entry.Params)
		if clientType == "" {
			continue
		}
		if entryType == task.TypeStartUp {
			return clientType
		}
		if closeDownClientType == "" {
			closeDownClientType = clientType
		}
	}
	return closeDownClientType
}

func daySkipReason(entry profile.TaskFlowEntry, weekday int) string {
	if len(entry.DaysOfWeek) == 0 {
		return ""
	}
	for _, day := range entry.DaysOfWeek {
		if day == weekday {
			return ""
		}
	}
	return "day_of_week"
}

func (s *PlanService) compileEntry(ctx context.Context, profileItem profile.Profile, clientType string, entry profile.TaskFlowEntry, day, weekToken string, marks map[string]map[string]map[string]bool, skipReason string) ([]RunStepSnapshot, *fault.Error) {
	switch task.Type(entry.Type) {
	case task.PseudoUserDataUpdate:
		return s.expandUserDataUpdate(profileItem, entry, day, weekToken, marks, skipReason)
	case task.PseudoDepotMaintain:
		return s.expandDepotMaintain(ctx, profileItem, entry, clientType, skipReason)
	}
	if err := task.ValidateType(entry.Type); err != nil {
		return nil, fault.Validation("/taskFlow/"+entry.ID+"/type", "validation.invalid_argument", "taskFlow 条目类型不受支持")
	}
	params := entry.Params
	if len(strings.TrimSpace(string(params))) == 0 {
		params = json.RawMessage("{}")
	}
	compiledSteps, parseErr := CompileTaskSteps(entry.Type, params, clientType)
	if parseErr != nil {
		return nil, prefixParamError(parseErr, "/taskFlow/"+entry.ID)
	}
	steps := make([]RunStepSnapshot, 0, len(compiledSteps))
	for _, compiled := range compiledSteps {
		step := RunStepSnapshot{
			Name: entry.Name, Type: entry.Type, Params: compiled.Params, Required: entry.IsRequired(),
			SourceTaskKey: entry.ID, ProfileID: profileItem.ID, SkipReason: skipReason,
			Smart: compiled.Smart, Pinned: compiled.Pinned, TrainingOperators: compiled.TrainingOperators,
		}
		if entry.DailyOnce {
			step.MarkKey = entry.ID
			step.MarkPeriod = "daily"
			step.MarkToken = day
			step.DailyOnce = true
		}
		steps = append(steps, step)
	}
	return steps, nil
}

func (s *PlanService) loadMarks(ctx context.Context) (map[string]map[string]map[string]bool, error) {
	result := map[string]map[string]map[string]bool{}
	if s.settings == nil {
		return result, nil
	}
	record, found, err := s.settings.GetSetting(ctx, "daily_task_marks")
	if err != nil {
		return nil, err
	}
	if !found {
		return result, nil
	}
	var document map[string]any
	if err := json.Unmarshal(record.DocumentJSON, &document); err != nil {
		return nil, err
	}
	profilesMap, _ := document["profiles"].(map[string]any)
	for profileID, rawProfile := range profilesMap {
		profileMap, _ := rawProfile.(map[string]any)
		targetProfile := map[string]map[string]bool{}
		for taskKey, rawTask := range profileMap {
			taskMap, _ := rawTask.(map[string]any)
			targetTask := map[string]bool{}
			for token, value := range taskMap {
				if b, ok := value.(bool); ok && b {
					targetTask[token] = true
				}
			}
			targetProfile[taskKey] = targetTask
		}
		result[profileID] = targetProfile
	}
	return result, nil
}

func markExists(marks map[string]map[string]map[string]bool, profileID, taskKey, token string) bool {
	profileMarks, ok := marks[profileID]
	if !ok {
		return false
	}
	taskMarks, ok := profileMarks[taskKey]
	if !ok {
		return false
	}
	return taskMarks[token]
}

func pseudoParamError(entryID, field, message string) *fault.Error {
	pointer := "/taskFlow/" + entryID + "/params"
	if field != "" {
		pointer += "/" + field
	}
	return fault.Validation(pointer, "validation.invalid_argument", message)
}

func decodeParamsMap(raw json.RawMessage) (map[string]any, bool) {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return map[string]any{}, true
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, false
	}
	if parsed == nil {
		parsed = map[string]any{}
	}
	return parsed, true
}

func boolParam(params map[string]any, key string, defaultValue bool, entryID string, errOut **fault.Error) bool {
	value, exists := params[key]
	if !exists || value == nil {
		return defaultValue
	}
	b, ok := value.(bool)
	if !ok {
		*errOut = pseudoParamError(entryID, key, key+" 必须是布尔值")
		return defaultValue
	}
	return b
}

func (s *PlanService) expandUserDataUpdate(profileItem profile.Profile, entry profile.TaskFlowEntry, day, weekToken string, marks map[string]map[string]map[string]bool, skipReason string) ([]RunStepSnapshot, *fault.Error) {
	params, ok := decodeParamsMap(entry.Params)
	if !ok {
		return nil, pseudoParamError(entry.ID, "", "参数必须是对象")
	}
	allowed := map[string]struct{}{"updateOperBox": {}, "updateDepot": {}, "triggerInterval": {}}
	for key := range params {
		if _, known := allowed[key]; !known {
			return nil, pseudoParamError(entry.ID, key, "UserDataUpdate 不支持字段 "+key)
		}
	}
	var paramErr *fault.Error
	updateOperBox := boolParam(params, "updateOperBox", true, entry.ID, &paramErr)
	if paramErr != nil {
		return nil, paramErr
	}
	updateDepot := boolParam(params, "updateDepot", true, entry.ID, &paramErr)
	if paramErr != nil {
		return nil, paramErr
	}
	interval := "everyTime"
	if value, exists := params["triggerInterval"]; exists && value != nil {
		text, ok := value.(string)
		if !ok || (text != "everyTime" && text != "daily" && text != "weekly") {
			return nil, pseudoParamError(entry.ID, "triggerInterval", "triggerInterval 必须是 everyTime、daily 或 weekly")
		}
		interval = text
	}
	normalizedParams, _ := json.Marshal(params)
	if skipReason != "" {
		return []RunStepSnapshot{{
			Name: entry.Name, Type: entry.Type, Params: normalizedParams,
			Required: entry.IsRequired(), SourceTaskKey: entry.ID, ProfileID: profileItem.ID,
			SkipReason: skipReason,
		}}, nil
	}
	token := day
	if interval == "weekly" {
		token = weekToken
	}
	type pending struct {
		typ     string
		markKey string
		enabled bool
	}
	pendingSteps := []pending{
		{typ: string(task.TypeOperBox), markKey: entry.ID + "#operbox", enabled: updateOperBox},
		{typ: string(task.TypeDepot), markKey: entry.ID + "#depot", enabled: updateDepot},
	}
	steps := make([]RunStepSnapshot, 0, 2)
	for _, candidate := range pendingSteps {
		if !candidate.enabled {
			continue
		}
		due := true
		markKey := ""
		markPeriod := ""
		markToken := ""
		if interval != "everyTime" {
			due = !markExists(marks, profileItem.ID, candidate.markKey, token)
			markKey = candidate.markKey
			markPeriod = interval
			markToken = token
		}
		if !due {
			continue
		}
		paramsBytes, _ := json.Marshal(map[string]any{"enable": true})
		steps = append(steps, RunStepSnapshot{
			Name: entry.Name, Type: candidate.typ, Params: paramsBytes,
			Required: entry.IsRequired(), SourceTaskKey: entry.ID, ProfileID: profileItem.ID,
			MarkKey: markKey, MarkPeriod: markPeriod, MarkToken: markToken, DailyOnce: entry.DailyOnce,
		})
	}
	if len(steps) == 0 {
		return []RunStepSnapshot{{
			Name: entry.Name, Type: entry.Type, Params: normalizedParams,
			Required: entry.IsRequired(), SourceTaskKey: entry.ID, ProfileID: profileItem.ID,
			SkipReason: "interval_not_reached",
		}}, nil
	}
	return steps, nil
}
