package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

func (s *RunService) handleOutcome(ctx context.Context, runID string, snapshot RunInputSnapshot, steps []run.Step, index int, outcome taskOutcome, now int64, startedAt *int64) {
	if startedAt != nil {
		steps[index].StartedAtMs = startedAt
	}
	finishedAt := now
	steps[index].FinishedAtMs = &finishedAt
	steps[index].State = outcome.state
	steps[index].Error = outcome.err
	eventPayload, _ := json.Marshal(map[string]any{
		"index": index, "type": steps[index].Type, "state": string(outcome.state),
	})
	if outcome.err != nil {
		payloadWithError, _ := json.Marshal(map[string]any{
			"index": index, "type": steps[index].Type, "state": string(outcome.state),
			"error": map[string]any{"code": outcome.err.Code, "message": outcome.err.Message},
		})
		eventPayload = payloadWithError
	}
	progressJSON, _ := json.Marshal(executionSnapshot{
		Progress: buildProgress(snapshot, steps, string(run.StateRunning), ""),
		Steps:    steps,
	})
	if _, appendErr := s.repo.AppendEvents(ctx, runID, []EventWrite{{Type: run.EventStep, PayloadJSON: eventPayload, AtMs: now}}, rawMessagePtr(progressJSON), now); appendErr != nil {
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "error", Visibility: logging.VisibilityUser,
			Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
			StepIndex: &steps[index].Index, Summary: "保存步骤事件失败",
			Data: stepLogFieldsForStep(snapshot, steps[index], index, map[string]any{"error": appendErr.Error()}),
			Raw:  appendErr.Error(),
		})
	}
	level := "info"
	visibility := logging.VisibilityDebug
	tone := logging.ToneSuccess
	summary := "步骤完成：" + stepDisplayName(steps[index])
	if outcome.state != run.StepSucceeded {
		level = "warn"
		visibility = logging.VisibilityUser
		if outcome.state == run.StepStopped {
			tone = logging.ToneWarn
			summary = "步骤已停止：" + stepDisplayName(steps[index])
		} else {
			tone = logging.ToneError
			summary = "步骤未成功：" + stepDisplayName(steps[index])
		}
	}
	s.appendLog(ctx, logging.Record{
		Ts: now, Level: level, Visibility: visibility,
		Source: "run", Kind: "milestone", Tone: tone, RunID: runID, StepIndex: &steps[index].Index,
		Summary: summary,
		Data:    stepLogFieldsForStep(snapshot, steps[index], index, map[string]any{"state": string(outcome.state), "type": steps[index].Type}),
	})
	if outcome.state == run.StepSucceeded {
		s.recordCopilotProgress(ctx, runID, snapshot, steps, index, finishedAt)
		if len(steps[index].Dynamic) == 0 {
			s.recordMark(ctx, runID, snapshot, steps, index)
		}
	}
}

type markWrite struct {
	key   string
	token string
}

func (s *RunService) recordMark(ctx context.Context, runID string, snapshot RunInputSnapshot, steps []run.Step, index int) {
	step := steps[index]
	if step.MarkKey == "" && !step.DailyOnce {
		return
	}
	profileID := stepProfileID(snapshot, step, index)
	clientType := s.profileScheduleClientType(ctx, snapshot, profileID)
	now := s.clock.Now()
	nowMs := now.UnixMilli()
	day, _ := gameDay(now, clientType)
	marks := make([]markWrite, 0, 2)
	if step.MarkKey != "" {
		token := step.MarkToken
		if token == "" {
			token = day
			period := step.MarkPeriod
			if period == "" {
				period = "daily"
			}
			if period == "weekly" {
				local := now.In(fixedZoneForClientType(clientType)).Add(-4 * time.Hour)
				year, week := local.ISOWeek()
				token = formatYearWeek(year, week)
			}
		}
		marks = append(marks, markWrite{key: step.MarkKey, token: token})
	}
	if step.DailyOnce {
		key := step.SourceTaskKey
		if key == "" {
			key = step.MarkKey
		}
		if key != "" && allStepsSucceededForKey(snapshot, steps, profileID, key) {
			marks = append(marks, markWrite{key: key, token: day})
		}
	}
	if len(marks) == 0 {
		return
	}
	s.writeDailyMarks(ctx, runID, profileID, marks, day, nowMs)
}

func allStepsSucceededForKey(snapshot RunInputSnapshot, steps []run.Step, profileID, key string) bool {
	matched := false
	for index, candidate := range steps {
		if candidate.SourceTaskKey != key {
			continue
		}
		if stepProfileID(snapshot, candidate, index) != profileID {
			continue
		}
		matched = true
		if candidate.State != run.StepSucceeded {
			return false
		}
	}
	return matched
}

func (s *RunService) writeDailyMarks(ctx context.Context, runID, profileID string, marks []markWrite, day string, now int64) {
	if profileID == "" {
		return
	}
	logFailure := func(message string, fields map[string]any, err error) {
		if fields == nil {
			fields = map[string]any{}
		}
		fields["profileId"] = profileID
		fields["error"] = err.Error()
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "error", Visibility: logging.VisibilityUser,
			Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
			Summary: "日常标记处理失败：" + message, Data: fields, Raw: err.Error(),
		})
	}
	record, found, err := s.storeSetting(ctx, "daily_task_marks")
	if err != nil {
		logFailure("daily mark load failed", nil, err)
		return
	}
	document := map[string]any{}
	if found && len(record.DocumentJSON) > 0 {
		if unmarshalErr := json.Unmarshal(record.DocumentJSON, &document); unmarshalErr != nil {
			logFailure("daily mark document corrupt", nil, unmarshalErr)
			return
		}
	}
	profilesMap, _ := document["profiles"].(map[string]any)
	if profilesMap == nil {
		profilesMap = map[string]any{}
		document["profiles"] = profilesMap
	}
	profileMarks, _ := profilesMap[profileID].(map[string]any)
	if profileMarks == nil {
		profileMarks = map[string]any{}
		profilesMap[profileID] = profileMarks
	}
	for _, mark := range marks {
		taskMarks, _ := profileMarks[mark.key].(map[string]any)
		if taskMarks == nil {
			taskMarks = map[string]any{}
			profileMarks[mark.key] = taskMarks
		}
		taskMarks[mark.token] = true
	}
	pruneProfileMarks(profileMarks, day)
	encoded, err := json.Marshal(document)
	if err != nil {
		logFailure("daily mark encode failed", nil, err)
		return
	}
	if _, err := s.saveSetting(ctx, "daily_task_marks", encoded); err != nil {
		keys := make([]string, 0, len(marks))
		for _, mark := range marks {
			keys = append(keys, mark.key)
		}
		logFailure("daily mark save failed", map[string]any{"keys": keys}, err)
	}
}

func formatYearWeek(year, week int) string {
	yearText := formatInt(year)
	weekText := formatInt(week)
	if week < 10 {
		weekText = "0" + weekText
	}
	return yearText + "-W" + weekText
}

func (s *RunService) finishByOutcome(ctx context.Context, item run.Run, snapshot RunInputSnapshot, steps []run.Step, stopMode string, now int64) {
	state, completion := run.Outcome(steps)
	var errInfo *run.ErrorInfo
	var recovery map[string]any
	switch state {
	case run.StateFailed:
		errInfo = &run.ErrorInfo{Code: "run.failed", Message: "存在失败的必要步骤", Retryable: false}
	case run.StateInterrupted:
		errInfo = &run.ErrorInfo{Code: "execution.unknown_result", Message: "步骤结果无法确认，已中断且不会重试", Retryable: false}
		recovery = map[string]any{"source": "engine_step_unknown", "previousState": string(item.State), "deviceState": "unknown"}
	}
	if stopMode != "" && item.State == run.StateStopping {
		state = run.StateStopped
		completion = run.CompletionNone
		errInfo = nil
		recovery = nil
	}
	s.finalizeRun(ctx, item, snapshot, steps, state, completion, errInfo, recovery, now)
}

func (s *RunService) finishFailedStep(ctx context.Context, runID string, snapshot RunInputSnapshot, steps []run.Step, index int, info *run.ErrorInfo, now int64, startedAt *int64) bool {
	step := &steps[index]
	if startedAt != nil {
		step.StartedAtMs = startedAt
	}
	step.State = run.StepFailed
	step.Error = info
	finished := now
	step.FinishedAtMs = &finished
	eventPayload, _ := json.Marshal(map[string]any{
		"index": index, "type": step.Type, "state": string(run.StepFailed),
		"error": map[string]any{"code": info.Code, "message": info.Message},
	})
	progressJSON, _ := json.Marshal(executionSnapshot{Progress: buildProgress(snapshot, steps, string(run.StateRunning), ""), Steps: steps})
	if _, appendErr := s.repo.AppendEvents(ctx, runID, []EventWrite{{Type: run.EventStep, PayloadJSON: eventPayload, AtMs: now}}, rawMessagePtr(progressJSON), now); appendErr != nil {
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "error", Visibility: logging.VisibilityUser,
			Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID, StepIndex: &step.Index,
			Summary: "保存步骤事件失败",
			Data:    stepLogFieldsForStep(snapshot, *step, index, map[string]any{"error": appendErr.Error()}),
			Raw:     appendErr.Error(),
		})
	}
	s.stopRuntimeAfterCloseDown(ctx, runID, snapshot, *step)
	item, err := s.repo.GetRun(ctx, runID)
	if err != nil {
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "error", Visibility: logging.VisibilityUser,
			Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
			Summary: "步骤失败后重新读取任务失败", Data: map[string]any{"error": err.Error()}, Raw: err.Error(),
		})
		return false
	}
	if step.Required && snapshot.OnFailure != "continue" {
		target := run.StateFailed
		if item.State == run.StateStopping {
			target = run.StateStopped
		}
		s.finalizeRun(ctx, *item, snapshot, steps, target, completionForFailure(steps, target), info, nil, now)
		return false
	}
	return true
}

func (s *RunService) finishStepUnknown(ctx context.Context, item run.Run, snapshot RunInputSnapshot, steps []run.Step, index int, info *run.ErrorInfo, now int64) {
	step := &steps[index]
	step.State = run.StepUnknown
	step.Error = info
	finished := now
	step.FinishedAtMs = &finished
	eventPayload, _ := json.Marshal(map[string]any{
		"index": index, "type": step.Type, "state": string(run.StepUnknown),
		"error": map[string]any{"code": info.Code, "message": info.Message},
	})
	progressJSON, _ := json.Marshal(executionSnapshot{Progress: buildProgress(snapshot, steps, string(run.StateRunning), ""), Steps: steps})
	if _, appendErr := s.repo.AppendEvents(ctx, item.ID, []EventWrite{{Type: run.EventStep, PayloadJSON: eventPayload, AtMs: now}}, rawMessagePtr(progressJSON), now); appendErr != nil {
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "error", Visibility: logging.VisibilityUser,
			Source: "system", Kind: "system", Tone: logging.ToneError, RunID: item.ID, StepIndex: &step.Index,
			Summary: "保存步骤事件失败",
			Data:    stepLogFieldsForStep(snapshot, *step, index, map[string]any{"error": appendErr.Error()}),
			Raw:     appendErr.Error(),
		})
	}
	if step.Required {
		source := run.RecoveryEnginePoisoned
		if info == nil || info.Code != "execution.core_fault" {
			source = "engine_step_unknown"
		}
		recovery := map[string]any{"source": source, "previousState": string(item.State), "deviceState": "unknown"}
		interruptErr := &run.ErrorInfo{Code: "execution.unknown_result", Message: "步骤结果无法确认，已中断且不会重试", Retryable: false}
		s.finalizeRun(ctx, item, snapshot, steps, run.StateInterrupted, run.CompletionNone, interruptErr, recovery, now)
	}
}

func (s *RunService) pauseRun(ctx context.Context, runID string, snapshot RunInputSnapshot, steps []run.Step) error {
	now := clock.NowMillis(s.clock)
	progressJSON, _ := json.Marshal(executionSnapshot{Progress: buildProgress(snapshot, steps, string(run.StatePaused), ""), Steps: steps})
	stateEvent, _ := json.Marshal(map[string]any{"state": string(run.StatePaused), "previousState": string(run.StateRunning)})
	update := RunUpdate{
		RunID: runID, FromState: string(run.StateRunning), ToState: string(run.StatePaused),
		UpdatedAtMs: now, ProgressJSON: rawMessagePtr(progressJSON), StartIntent: boolPtr(false),
		Events: []EventWrite{{Type: run.EventState, PayloadJSON: stateEvent, AtMs: now}},
	}
	if _, err := s.repo.UpdateRun(ctx, update); err != nil {
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "error", Visibility: logging.VisibilityUser,
			Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
			Summary: "保存任务暂停状态失败", Data: map[string]any{"error": err.Error()}, Raw: err.Error(),
		})
		return err
	}
	s.appendLog(ctx, logging.Record{
		Ts: now, Level: "info", Visibility: logging.VisibilityUser,
		Source: "run", Kind: "milestone", Tone: logging.ToneInfo, RunID: runID,
		Summary: "任务已暂停，等待人工确认",
	})
	return nil
}

func stripStepResultData(result run.Result) run.Result {
	steps := make([]run.StepResult, 0, len(result.Steps))
	for _, step := range result.Steps {
		step.Data = nil
		steps = append(steps, step)
	}
	result.Steps = steps
	return result
}

func (s *RunService) finalizeRun(ctx context.Context, item run.Run, snapshot RunInputSnapshot, steps []run.Step, target run.State, completion run.Completion, info *run.ErrorInfo, recovery map[string]any, now int64) {
	if item.State.Terminal() {
		return
	}
	resultRaw, resultRef := s.terminalResultPayload(ctx, item.ID, snapshot, steps, completion, target, info, item.StartedAtMs, now)
	progress := buildProgress(snapshot, steps, string(target), "")
	progressRaw, _ := json.Marshal(executionSnapshot{Progress: progress, Steps: steps})
	stateEvent, _ := json.Marshal(map[string]any{"state": string(target), "previousState": string(item.State)})
	terminalEvent, _ := json.Marshal(map[string]any{"state": string(target), "completion": string(completion)})
	update := RunUpdate{
		RunID: item.ID, FromState: string(item.State), ToState: string(target),
		FinishedAtMs: &now, UpdatedAtMs: now, ResultJSON: resultRaw, ResultRef: resultRef,
		ProgressJSON: rawMessagePtr(progressRaw), ClearStopIntent: true, StartIntent: boolPtr(false),
		Events: []EventWrite{
			{Type: run.EventState, PayloadJSON: stateEvent, AtMs: now},
			{Type: run.EventTerminal, PayloadJSON: terminalEvent, AtMs: now},
		},
	}
	if info != nil {
		encoded, _ := json.Marshal(info)
		update.ErrorJSON = rawMessagePtr(encoded)
	}
	if recovery != nil {
		encoded, _ := json.Marshal(recovery)
		update.RecoveryJSON = rawMessagePtr(encoded)
	}
	if _, err := s.repo.UpdateRun(ctx, update); err != nil {
		if errors.Is(err, ErrStateConflict) {
			reloaded, getErr := s.repo.GetRun(ctx, item.ID)
			if getErr != nil {
				s.appendLog(ctx, logging.Record{
					Ts: clock.NowMillis(s.clock), Level: "error", Visibility: logging.VisibilityUser,
					Source: "system", Kind: "system", Tone: logging.ToneError, RunID: item.ID,
					Summary: "结算时重新读取任务失败", Data: map[string]any{"error": getErr.Error()}, Raw: getErr.Error(),
				})
				return
			}
			if reloaded.State.Terminal() {
				return
			}
			retryTarget := target
			if reloaded.State == run.StateStopping {
				retryTarget = run.StateStopped
				completion = run.CompletionNone
			}
			s.finalizeRun(ctx, *reloaded, snapshot, steps, retryTarget, completion, info, recovery, clock.NowMillis(s.clock))
			return
		}
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "error", Visibility: logging.VisibilityUser,
			Source: "system", Kind: "system", Tone: logging.ToneError, RunID: item.ID,
			Summary: "保存任务结算状态失败",
			Data:    map[string]any{"state": string(target), "error": err.Error()},
			Raw:     err.Error(),
		})
		return
	}
	level := "info"
	tone := logging.ToneSuccess
	summary := "任务已完成"
	switch target {
	case run.StateFailed:
		level = "error"
		tone = logging.ToneError
		summary = "任务执行失败"
	case run.StateInterrupted:
		level = "error"
		tone = logging.ToneError
		summary = "任务已中断"
	case run.StateStopped:
		level = "warn"
		tone = logging.ToneWarn
		summary = "任务已停止"
	}
	s.appendLog(ctx, logging.Record{
		Ts: now, Level: level, Visibility: logging.VisibilityUser,
		Source: "run", Kind: "milestone", Tone: tone, RunID: item.ID,
		Summary: summary,
		Data:    map[string]any{"state": string(target), "completion": string(completion), "planId": snapshot.PlanID},
	})
	if target != run.StateStopped {
		result := buildTerminalResult(snapshot, steps, completion, target, info, item.StartedAtMs, now)
		s.dispatchRunNotification(item.ID, snapshot, result, target, info)
	}
	s.invokeCompletionHook(ctx, item.ID, snapshot, steps, target)
}

func (s *RunService) invokeCompletionHook(ctx context.Context, runID string, snapshot RunInputSnapshot, steps []run.Step, state run.State) {
	hook := s.completionHook
	if hook == nil {
		return
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			s.appendLog(ctx, logging.Record{
				Ts: clock.NowMillis(s.clock), Level: "error", Visibility: logging.VisibilityUser,
				Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
				Summary: "任务完成回调发生 panic", Data: map[string]any{"panic": fmt.Sprint(recovered)},
				Raw: fmt.Sprint(recovered),
			})
		}
	}()
	if err := hook(ctx, snapshot, steps, state); err != nil {
		s.appendLog(ctx, logging.Record{
			Ts: clock.NowMillis(s.clock), Level: "error", Visibility: logging.VisibilityUser,
			Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
			Summary: "任务完成回调执行失败", Data: map[string]any{"error": err.Error()},
			Raw: err.Error(),
		})
	}
}
