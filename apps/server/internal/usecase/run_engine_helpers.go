package usecase

import (
	"context"
	"encoding/json"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

func (s *RunService) failQueuedRunWithoutRead(ctx context.Context, runID string, now int64) {
	info := &run.ErrorInfo{Code: "execution.state_persist_failed", Message: "读取 Run 状态失败", Retryable: false}
	resultRaw, resultRef := s.terminalResultPayload(ctx, runID, RunInputSnapshot{}, nil, run.CompletionNone, run.StateFailed, info, nil, now)
	progress := buildProgress(RunInputSnapshot{}, nil, string(run.StateFailed), "")
	progressRaw, _ := json.Marshal(executionSnapshot{Progress: progress, Steps: []run.Step{}})
	stateEvent, _ := json.Marshal(map[string]any{"state": string(run.StateFailed), "previousState": string(run.StateQueued)})
	terminalEvent, _ := json.Marshal(map[string]any{"state": string(run.StateFailed), "completion": string(run.CompletionNone)})
	errorRaw, _ := json.Marshal(info)
	update := RunUpdate{
		RunID: runID, FromState: string(run.StateQueued), ToState: string(run.StateFailed),
		FinishedAtMs: &now, UpdatedAtMs: now, ResultJSON: resultRaw, ResultRef: resultRef,
		ErrorJSON: rawMessagePtr(errorRaw), ProgressJSON: rawMessagePtr(progressRaw),
		ClearStopIntent: true, StartIntent: boolPtr(false),
		Events: []EventWrite{
			{Type: run.EventState, PayloadJSON: stateEvent, AtMs: now},
			{Type: run.EventTerminal, PayloadJSON: terminalEvent, AtMs: now},
		},
	}
	if _, err := s.repo.UpdateRun(ctx, update); err != nil {
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "error", Visibility: logging.VisibilityUser,
			Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
			Summary: "保存队列任务失败状态失败", Data: map[string]any{"error": err.Error()}, Raw: err.Error(),
		})
		return
	}
	result := buildTerminalResult(RunInputSnapshot{}, nil, run.CompletionNone, run.StateFailed, info, nil, now)
	s.dispatchRunNotification(runID, RunInputSnapshot{}, result, run.StateFailed, info)
}

func (s *RunService) failDynamicExpansion(ctx context.Context, runID string, snapshot RunInputSnapshot, steps []run.Step, index int, info *run.ErrorInfo, now int64) {
	if index < 0 || index >= len(steps) {
		return
	}
	step := &steps[index]
	step.State = run.StepFailed
	step.Error = info
	finished := now
	step.FinishedAtMs = &finished
	if step.StartedAtMs == nil {
		started := now
		step.StartedAtMs = &started
	}
	eventPayload, _ := json.Marshal(map[string]any{
		"index": index, "type": step.Type, "state": string(run.StepFailed),
		"error": map[string]any{"code": info.Code, "message": info.Message},
	})
	progressJSON, _ := json.Marshal(executionSnapshot{Progress: buildProgress(snapshot, steps, string(run.StateRunning), ""), Steps: steps})
	if _, err := s.repo.AppendEvents(ctx, runID, []EventWrite{{Type: run.EventStep, PayloadJSON: eventPayload, AtMs: now}}, rawMessagePtr(progressJSON), now); err != nil {
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "error", Visibility: logging.VisibilityUser,
			Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID, StepIndex: &step.Index,
			Summary: "保存步骤事件失败", Data: stepLogFieldsForStep(snapshot, *step, index, map[string]any{"error": err.Error()}), Raw: err.Error(),
		})
	}
	s.stopRuntimeAfterCloseDown(ctx, runID, snapshot, *step)
	reloaded, err := s.repo.GetRun(ctx, runID)
	if err != nil {
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "error", Visibility: logging.VisibilityUser,
			Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
			Summary: "动态步骤展开失败后重新读取任务失败", Data: map[string]any{"error": err.Error()}, Raw: err.Error(),
		})
		return
	}
	if reloaded.State.Terminal() {
		return
	}
	target := run.StateFailed
	if reloaded.State == run.StateStopping {
		target = run.StateStopped
	}
	s.finalizeRun(ctx, *reloaded, snapshot, steps, target, completionForFailure(steps, target), info, nil, now)
}
