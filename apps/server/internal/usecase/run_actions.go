package usecase

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/task"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

type StopResult struct {
	AlreadyTerminal bool
	AlreadyStopping bool
}

func (s *RunService) StopRun(ctx context.Context, runID, mode string) (RunView, StopResult, *fault.Error) {
	if mode == "" {
		mode = "now"
	}
	if mode != "now" && mode != "afterCombat" {
		return RunView{}, StopResult{}, fault.Validation("/mode", "validation.invalid_argument", "mode 必须是 now 或 afterCombat")
	}
	for attempt := 0; attempt < 4; attempt++ {
		item, err := s.repo.GetRun(ctx, runID)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return RunView{}, StopResult{}, fault.NotFound("run.not_found", "Run 不存在", "未找到指定 Run")
			}
			return RunView{}, StopResult{}, fault.Internal("读取 Run 失败")
		}
		if item.State.Terminal() {
			view, viewErr := s.projectRun(*item)
			return view, StopResult{AlreadyTerminal: true}, viewErr
		}
		if item.State == run.StateStopping {
			view, viewErr := s.projectRun(*item)
			return view, StopResult{AlreadyStopping: true}, viewErr
		}
		if mode == "afterCombat" {
			snapshot, parseErr := parseSnapshot(item.InputJSON)
			if parseErr != nil {
				return RunView{}, StopResult{}, fault.Internal("Run 输入快照损坏")
			}
			supported := false
			for _, step := range snapshot.Steps {
				if step.Type == string(task.TypeRoguelike) || step.Type == string(task.TypeReclamation) {
					supported = true
					break
				}
			}
			if !supported {
				return RunView{}, StopResult{}, fault.Validation("/mode", "validation.after_combat_unsupported", "afterCombat 仅适用于 Roguelike 或 Reclamation")
			}
		}
		now := clock.NowMillis(s.clock)
		snapshot, parseErr := parseSnapshot(item.InputJSON)
		if parseErr != nil {
			return RunView{}, StopResult{}, fault.Internal("Run 输入快照损坏")
		}
		switch item.State {
		case run.StateQueued, run.StatePaused:
			return s.directStop(ctx, *item, snapshot, now)
		case run.StateRunning:
			if mode == "now" {
				execSnapshot, execErr := s.parseExecutionSnapshot(*item, snapshot)
				if execErr != nil {
					return RunView{}, StopResult{}, execErr
				}
				execSnapshot.Progress = buildProgress(snapshot, execSnapshot.Steps, string(run.StateStopping), "")
				progressJSON, _ := json.Marshal(execSnapshot)
				stateEvent, _ := json.Marshal(map[string]any{"state": string(run.StateStopping), "previousState": string(run.StateRunning), "stopIntent": "now"})
				update := RunUpdate{
					RunID: runID, FromState: string(run.StateRunning), ToState: string(run.StateStopping),
					StopIntent: &mode, UpdatedAtMs: now, ProgressJSON: rawMessagePtr(progressJSON),
					Events: []EventWrite{{Type: run.EventState, PayloadJSON: stateEvent, AtMs: now}},
				}
				_, updateErr := s.repo.UpdateRun(ctx, update)
				if errors.Is(updateErr, ErrStateConflict) {
					continue
				}
				if updateErr != nil {
					return RunView{}, StopResult{}, fault.Internal("进入 stopping 失败")
				}
				s.signalStop(runID, "now")
				updated, getErr := s.repo.GetRun(ctx, runID)
				if getErr != nil {
					return RunView{}, StopResult{}, fault.Internal("读取 Run 失败")
				}
				view, viewErr := s.projectRun(*updated)
				return view, StopResult{}, viewErr
			}
			execSnapshot, execErr := s.parseExecutionSnapshot(*item, snapshot)
			if execErr != nil {
				return RunView{}, StopResult{}, execErr
			}
			execSnapshot.Progress = buildProgress(snapshot, execSnapshot.Steps, string(run.StateRunning), mode)
			progressJSON, _ := json.Marshal(execSnapshot)
			progressEvent, _ := json.Marshal(map[string]any{"stopIntent": mode})
			update := RunUpdate{
				RunID: runID, FromState: string(run.StateRunning), ToState: string(run.StateRunning),
				StopIntent: &mode, UpdatedAtMs: now, ProgressJSON: rawMessagePtr(progressJSON),
				Events: []EventWrite{{Type: run.EventProgress, PayloadJSON: progressEvent, AtMs: now}},
			}
			_, updateErr := s.repo.UpdateRun(ctx, update)
			if errors.Is(updateErr, ErrStateConflict) {
				continue
			}
			if updateErr != nil {
				return RunView{}, StopResult{}, fault.Internal("记录停止意图失败")
			}
			s.signalStop(runID, "afterCombat")
			updated, getErr := s.repo.GetRun(ctx, runID)
			if getErr != nil {
				return RunView{}, StopResult{}, fault.Internal("读取 Run 失败")
			}
			view, viewErr := s.projectRun(*updated)
			return view, StopResult{}, viewErr
		default:
			return RunView{}, StopResult{}, fault.Conflict("run.state_conflict", "Run 状态冲突", "当前状态不支持停止")
		}
	}
	return RunView{}, StopResult{}, fault.Conflict("run.state_conflict", "Run 状态冲突", "并发状态变更导致停止失败")
}

func (s *RunService) directStop(ctx context.Context, item run.Run, snapshot RunInputSnapshot, now int64) (RunView, StopResult, *fault.Error) {
	execSnapshot, execErr := s.parseExecutionSnapshot(item, snapshot)
	if execErr != nil {
		return RunView{}, StopResult{}, execErr
	}
	result := buildResultFromSteps(execSnapshot.Steps, run.CompletionNone)
	resultRaw, _ := json.Marshal(result)
	progress := buildProgress(snapshot, execSnapshot.Steps, string(run.StateStopped), "")
	execSnapshot.Progress = progress
	progressRaw, _ := json.Marshal(execSnapshot)
	stateEvent, _ := json.Marshal(map[string]any{"state": string(run.StateStopped), "previousState": string(item.State)})
	terminalEvent, _ := json.Marshal(map[string]any{"state": string(run.StateStopped), "completion": string(run.CompletionNone)})
	update := RunUpdate{
		RunID: item.ID, FromState: string(item.State), ToState: string(run.StateStopped),
		FinishedAtMs: &now, UpdatedAtMs: now, ResultJSON: rawMessagePtr(resultRaw), ProgressJSON: rawMessagePtr(progressRaw),
		ClearStopIntent: true, StartIntent: boolPtr(false),
		Events: []EventWrite{
			{Type: run.EventState, PayloadJSON: stateEvent, AtMs: now},
			{Type: run.EventTerminal, PayloadJSON: terminalEvent, AtMs: now},
		},
	}
	if _, updateErr := s.repo.UpdateRun(ctx, update); updateErr != nil {
		if errors.Is(updateErr, ErrStateConflict) {
			return RunView{}, StopResult{}, fault.Conflict("run.state_conflict", "Run 状态冲突", "状态已变化，请重试")
		}
		return RunView{}, StopResult{}, fault.Internal("停止 Run 失败")
	}
	updated, getErr := s.repo.GetRun(ctx, item.ID)
	if getErr != nil {
		return RunView{}, StopResult{}, fault.Internal("读取 Run 失败")
	}
	s.appendLog(ctx, logging.Record{
		Ts: now, Level: "info", Source: "app", RunID: item.ID, Msg: "run stopped",
		Fields: map[string]any{"previousState": string(item.State)},
	})
	view, viewErr := s.projectRun(*updated)
	return view, StopResult{}, viewErr
}

func buildResultFromSteps(steps []run.Step, completion run.Completion) run.Result {
	result := run.Result{Completion: completion, Steps: make([]run.StepResult, 0, len(steps)), Summary: run.Summarize(steps)}
	for _, step := range steps {
		stepResult := run.StepResult{
			Index: step.Index, State: step.State, Type: step.Type, Required: step.Required,
			Data: step.Data, Error: step.Error, Reason: step.Reason, SourceTaskKey: step.SourceTaskKey,
		}
		if step.StartedAtMs != nil {
			text := isoMillis(*step.StartedAtMs)
			stepResult.StartedAt = &text
		}
		if step.FinishedAtMs != nil {
			text := isoMillis(*step.FinishedAtMs)
			stepResult.FinishedAt = &text
		}
		result.Steps = append(result.Steps, stepResult)
	}
	return result
}

func (s *RunService) ContinueRun(ctx context.Context, runID string) (RunView, *fault.Error) {
	for attempt := 0; attempt < 4; attempt++ {
		item, err := s.repo.GetRun(ctx, runID)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return RunView{}, fault.NotFound("run.not_found", "Run 不存在", "未找到指定 Run")
			}
			return RunView{}, fault.Internal("读取 Run 失败")
		}
		if item.State != run.StatePaused {
			return RunView{}, fault.Conflict("run.state_conflict", "Run 状态冲突", "只有 paused 状态的 Run 可以 continue")
		}
		now := clock.NowMillis(s.clock)
		stateEvent, _ := json.Marshal(map[string]any{"state": string(run.StateQueued), "previousState": string(run.StatePaused)})
		update := RunUpdate{
			RunID: runID, FromState: string(run.StatePaused), ToState: string(run.StateQueued),
			UpdatedAtMs: now, ClearStopIntent: true,
			Events: []EventWrite{{Type: run.EventState, PayloadJSON: stateEvent, AtMs: now}},
		}
		_, updateErr := s.repo.UpdateRun(ctx, update)
		if errors.Is(updateErr, ErrStateConflict) {
			continue
		}
		if updateErr != nil {
			return RunView{}, fault.Internal("继续 Run 失败")
		}
		s.enqueue(runID)
		updated, getErr := s.repo.GetRun(ctx, runID)
		if getErr != nil {
			return RunView{}, fault.Internal("读取 Run 失败")
		}
		return s.projectRun(*updated)
	}
	return RunView{}, fault.Conflict("run.state_conflict", "Run 状态冲突", "并发状态变更导致 continue 失败")
}

func (s *RunService) SkipRun(ctx context.Context, runID string) (RunView, *fault.Error) {
	for attempt := 0; attempt < 4; attempt++ {
		item, err := s.repo.GetRun(ctx, runID)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return RunView{}, fault.NotFound("run.not_found", "Run 不存在", "未找到指定 Run")
			}
			return RunView{}, fault.Internal("读取 Run 失败")
		}
		if item.State != run.StatePaused {
			return RunView{}, fault.Conflict("run.state_conflict", "Run 状态冲突", "只有 paused 状态的 Run 可以 skip")
		}
		snapshot, parseErr := parseSnapshot(item.InputJSON)
		if parseErr != nil {
			return RunView{}, fault.Internal("Run 输入快照损坏")
		}
		execSnapshot, execErr := s.parseExecutionSnapshot(*item, snapshot)
		if execErr != nil {
			return RunView{}, execErr
		}
		nextIndex := -1
		for i := range execSnapshot.Steps {
			if execSnapshot.Steps[i].State == run.StepNotStarted {
				nextIndex = i
				break
			}
		}
		if nextIndex == -1 {
			return RunView{}, fault.Conflict("run.no_pending_step", "没有可跳过的步骤", "当前 Run 没有 not_started Step")
		}
		now := clock.NowMillis(s.clock)
		execSnapshot.Steps[nextIndex].State = run.StepSkipped
		execSnapshot.Steps[nextIndex].Reason = "user_skip"
		remainingPending := false
		for _, step := range execSnapshot.Steps {
			if step.State == run.StepNotStarted {
				remainingPending = true
				break
			}
		}
		stepEvent, _ := json.Marshal(map[string]any{
			"index": nextIndex, "type": execSnapshot.Steps[nextIndex].Type,
			"state": string(run.StepSkipped), "reason": "user_skip",
		})
		if remainingPending {
			execSnapshot.Progress = buildProgress(snapshot, execSnapshot.Steps, string(run.StateQueued), "")
			progressRaw, _ := json.Marshal(execSnapshot)
			stateEvent, _ := json.Marshal(map[string]any{"state": string(run.StateQueued), "previousState": string(run.StatePaused)})
			update := RunUpdate{
				RunID: runID, FromState: string(run.StatePaused), ToState: string(run.StateQueued),
				UpdatedAtMs: now, ProgressJSON: rawMessagePtr(progressRaw), ClearStopIntent: true,
				Events: []EventWrite{
					{Type: run.EventStep, PayloadJSON: stepEvent, AtMs: now},
					{Type: run.EventState, PayloadJSON: stateEvent, AtMs: now},
				},
			}
			_, updateErr := s.repo.UpdateRun(ctx, update)
			if errors.Is(updateErr, ErrStateConflict) {
				continue
			}
			if updateErr != nil {
				return RunView{}, fault.Internal("跳过步骤失败")
			}
			s.enqueue(runID)
			updated, getErr := s.repo.GetRun(ctx, runID)
			if getErr != nil {
				return RunView{}, fault.Internal("读取 Run 失败")
			}
			return s.projectRun(*updated)
		}
		state, completion := run.Outcome(execSnapshot.Steps)
		if state == run.StateInterrupted {
			state = run.StateSucceeded
		}
		result := buildResultFromSteps(execSnapshot.Steps, completion)
		resultRaw, _ := json.Marshal(result)
		execSnapshot.Progress = buildProgress(snapshot, execSnapshot.Steps, string(state), "")
		progressRaw, _ := json.Marshal(execSnapshot)
		stateEvent, _ := json.Marshal(map[string]any{"state": string(state), "previousState": string(run.StatePaused)})
		terminalEvent, _ := json.Marshal(map[string]any{"state": string(state), "completion": string(completion)})
		update := RunUpdate{
			RunID: runID, FromState: string(run.StatePaused), ToState: string(state),
			FinishedAtMs: &now, UpdatedAtMs: now, ResultJSON: rawMessagePtr(resultRaw), ProgressJSON: rawMessagePtr(progressRaw),
			ClearStopIntent: true, StartIntent: boolPtr(false),
			Events: []EventWrite{
				{Type: run.EventStep, PayloadJSON: stepEvent, AtMs: now},
				{Type: run.EventState, PayloadJSON: stateEvent, AtMs: now},
				{Type: run.EventTerminal, PayloadJSON: terminalEvent, AtMs: now},
			},
		}
		_, updateErr := s.repo.UpdateRun(ctx, update)
		if errors.Is(updateErr, ErrStateConflict) {
			continue
		}
		if updateErr != nil {
			return RunView{}, fault.Internal("跳过步骤失败")
		}
		updated, getErr := s.repo.GetRun(ctx, runID)
		if getErr != nil {
			return RunView{}, fault.Internal("读取 Run 失败")
		}
		return s.projectRun(*updated)
	}
	return RunView{}, fault.Conflict("run.state_conflict", "Run 状态冲突", "并发状态变更导致 skip 失败")
}

func (s *RunService) appendLog(ctx context.Context, record logging.Record) {
	_ = ctx
	if s.logs == nil {
		return
	}
	s.logs.Append(record)
}

func rawMessagePtr(data []byte) *json.RawMessage {
	raw := json.RawMessage(data)
	return &raw
}

func boolPtr(value bool) *bool {
	return &value
}
