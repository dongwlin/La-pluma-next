package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

const stopBeforeStartBarrier = 2 * time.Second

type taskOutcome struct {
	state    run.StepState
	err      *run.ErrorInfo
	stopMode string
}

func (s *RunService) worker() {
	defer s.wg.Done()
	ctx := s.ctx
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		if s.core == nil || !s.core.Available() {
			select {
			case <-ctx.Done():
				return
			case <-s.wake:
				continue
			}
		}
		entry, ok := s.popQueue()
		if !ok {
			select {
			case <-ctx.Done():
				return
			case <-s.wake:
				continue
			}
		}
		s.executeQueued(ctx, entry.runID)
	}
}

func (s *RunService) popQueue() (queueEntry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.queue) == 0 {
		return queueEntry{}, false
	}
	best := 0
	for i := 1; i < len(s.queue); i++ {
		if s.queue[i].admitSeq < s.queue[best].admitSeq {
			best = i
		}
	}
	entry := s.queue[best]
	s.queue = append(s.queue[:best], s.queue[best+1:]...)
	return entry, true
}

func (s *RunService) executeQueued(ctx context.Context, runID string) {
	item, err := s.repo.GetRun(ctx, runID)
	if err != nil || item.State != run.StateQueued {
		return
	}
	snapshot, parseErr := parseSnapshot(item.InputJSON)
	if parseErr != nil {
		return
	}
	execSnapshot, execErr := s.parseExecutionSnapshot(*item, snapshot)
	if execErr != nil {
		return
	}
	now := clock.NowMillis(s.clock)
	steps := execSnapshot.Steps
	execSnapshot.Progress = buildProgress(snapshot, steps, string(run.StateRunning), "")
	progressJSON, _ := json.Marshal(execSnapshot)
	stateEvent, _ := json.Marshal(map[string]any{
		"state": string(run.StateRunning), "previousState": string(run.StateQueued),
	})
	startedAt := now
	if item.StartedAtMs != nil {
		startedAt = *item.StartedAtMs
	}
	update := RunUpdate{
		RunID: runID, FromState: string(run.StateQueued), ToState: string(run.StateRunning),
		StartedAtMs: &startedAt, UpdatedAtMs: now, ProgressJSON: rawMessagePtr(progressJSON),
		StartIntent: boolPtr(true),
		Events:      []EventWrite{{Type: run.EventState, PayloadJSON: stateEvent, AtMs: now}},
	}
	if _, updateErr := s.repo.UpdateRun(ctx, update); updateErr != nil {
		if !errors.Is(updateErr, ErrStateConflict) {
			s.appendLog(ctx, logging.Record{
				Ts: now, Level: "error", Source: "app", RunID: runID, Msg: "run admit failed",
				Fields: map[string]any{"error": updateErr.Error()},
			})
		}
		return
	}
	s.appendLog(ctx, logging.Record{Ts: now, Level: "info", Source: "app", RunID: runID, Msg: "run started"})
	handle := s.registerHandle(runID)
	defer s.unregisterHandle(runID, handle)
	s.executeRunning(ctx, runID, snapshot, steps, handle)
}

func (s *RunService) executeRunning(ctx context.Context, runID string, snapshot RunInputSnapshot, steps []run.Step, handle *runHandle) {
	execSnapshot := executionSnapshot{Steps: steps}
	for {
		item, err := s.repo.GetRun(ctx, runID)
		if err != nil {
			return
		}
		if item.State.Terminal() {
			return
		}
		now := clock.NowMillis(s.clock)
		if item.StopIntent != nil || item.State == run.StateStopping {
			mode := "now"
			if item.StopIntent != nil {
				mode = *item.StopIntent
			}
			if item.State == run.StateRunning {
				stateEvent, _ := json.Marshal(map[string]any{
					"state": string(run.StateStopping), "previousState": string(run.StateRunning),
				})
				execSnapshot.Progress = buildProgress(snapshot, steps, string(run.StateStopping), "")
				progressJSON, _ := json.Marshal(execSnapshot)
				update := RunUpdate{
					RunID: runID, FromState: string(run.StateRunning), ToState: string(run.StateStopping),
					StopIntent: &mode, UpdatedAtMs: now, ProgressJSON: rawMessagePtr(progressJSON),
					Events: []EventWrite{{Type: run.EventState, PayloadJSON: stateEvent, AtMs: now}},
				}
				if _, updateErr := s.repo.UpdateRun(ctx, update); updateErr != nil {
					if errors.Is(updateErr, ErrStateConflict) {
						continue
					}
					return
				}
				item, err = s.repo.GetRun(ctx, runID)
				if err != nil {
					return
				}
			}
			s.finalizeRun(ctx, *item, snapshot, steps, run.StateStopped, run.CompletionNone, nil, nil, now)
			return
		}
		nextIndex := -1
		for i := range steps {
			if steps[i].State == run.StepNotStarted {
				nextIndex = i
				break
			}
		}
		if nextIndex == -1 {
			s.finishByOutcome(ctx, *item, snapshot, steps, "", now)
			return
		}
		step := &steps[nextIndex]
		step.StartedAtMs = &now
		step.State = run.StepRunning
		stepEvent, _ := json.Marshal(map[string]any{
			"index": step.Index, "type": step.Type, "state": string(run.StepRunning),
		})
		progressJSON, _ := json.Marshal(executionSnapshot{
			Progress: buildProgress(snapshot, steps, string(run.StateRunning), ""),
			Steps:    steps,
		})
		if _, appendErr := s.repo.AppendEvents(ctx, runID, []EventWrite{{Type: run.EventStep, PayloadJSON: stepEvent, AtMs: now}}, rawMessagePtr(progressJSON), now); appendErr != nil {
			s.finishStepUnknown(ctx, *item, snapshot, steps, nextIndex, &run.ErrorInfo{
				Code: "execution.state_persist_failed", Message: "步骤状态保存失败", Retryable: false,
			}, now)
			return
		}
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "info", Source: "app", RunID: runID, StepIndex: &step.Index,
			Msg: "step started", Fields: map[string]any{"type": step.Type, "name": step.Name},
		})
		if startErr := s.core.StartTask(ctx, step.Type, step.Params); startErr != nil {
			code := "execution.core_rejected"
			if errors.Is(startErr, ErrCoreUnavailable) {
				code = "execution.core_unavailable"
			}
			info := &run.ErrorInfo{Code: code, Message: "Core 拒绝启动任务", Retryable: false}
			if !s.finishFailedStep(ctx, runID, snapshot, steps, nextIndex, info, "", now, startTimeOf(step)) {
				return
			}
			continue
		}
		outcome := s.waitTask(ctx, runID, item.StartedAtMs, handle, step)
		s.handleOutcome(ctx, runID, snapshot, steps, nextIndex, outcome, now, startTimeOf(step))
		if outcome.state == run.StepSucceeded && snapshot.PauseAfterEach && outcome.stopMode == "" {
			remaining := false
			for _, candidate := range steps {
				if candidate.State == run.StepNotStarted {
					remaining = true
					break
				}
			}
			if remaining {
				s.pauseRun(ctx, runID, snapshot, steps)
				return
			}
		}
		if outcome.stopMode != "" || outcome.state == run.StepStopped {
			reloaded, getErr := s.repo.GetRun(ctx, runID)
			if getErr != nil {
				return
			}
			if reloaded.State.Terminal() {
				return
			}
			target := run.StateStopped
			switch outcome.state {
			case run.StepFailed, run.StepUnknown:
				if reloaded.State == run.StateStopping {
					target = run.StateStopped
				} else {
					target = run.StateFailed
				}
			}
			if reloaded.State == run.StateRunning {
				mode := outcome.stopMode
				if mode == "" {
					mode = "now"
				}
				now2 := clock.NowMillis(s.clock)
				stateEvent, _ := json.Marshal(map[string]any{"state": string(run.StateStopping), "previousState": string(run.StateRunning)})
				progressJSON, _ := json.Marshal(executionSnapshot{Progress: buildProgress(snapshot, steps, string(run.StateStopping), ""), Steps: steps})
				_, _ = s.repo.UpdateRun(ctx, RunUpdate{
					RunID: runID, FromState: string(run.StateRunning), ToState: string(run.StateStopping),
					StopIntent: &mode, UpdatedAtMs: now2, ProgressJSON: rawMessagePtr(progressJSON),
					Events: []EventWrite{{Type: run.EventState, PayloadJSON: stateEvent, AtMs: now2}},
				})
				reloaded, getErr = s.repo.GetRun(ctx, runID)
				if getErr != nil {
					return
				}
			}
			s.finalizeRun(ctx, *reloaded, snapshot, steps, target, run.CompletionNone, nil, nil, clock.NowMillis(s.clock))
			return
		}
		switch outcome.state {
		case run.StepFailed, run.StepUnknown:
			required := step.Required
			if required && outcome.state == run.StepUnknown {
				s.finishStepUnknown(ctx, *item, snapshot, steps, nextIndex, outcome.err, clock.NowMillis(s.clock))
				return
			}
			if required && snapshot.OnFailure != "continue" {
				reloaded, getErr := s.repo.GetRun(ctx, runID)
				if getErr != nil {
					return
				}
				target := run.StateFailed
				if reloaded.State == run.StateStopping {
					target = run.StateStopped
				}
				errInfo := outcome.err
				if errInfo == nil {
					errInfo = &run.ErrorInfo{Code: "run.failed", Message: "步骤执行失败", Retryable: false}
				}
				s.finalizeRun(ctx, *reloaded, snapshot, steps, target, completionForFailure(steps, target), errInfo, nil, clock.NowMillis(s.clock))
				return
			}
		}
	}
}

func startTimeOf(step *run.Step) *int64 {
	return step.StartedAtMs
}

func completionForFailure(steps []run.Step, target run.State) run.Completion {
	if target == run.StateStopped {
		return run.CompletionNone
	}
	_, completion := run.Outcome(steps)
	return completion
}

func (s *RunService) waitTask(ctx context.Context, runID string, startedAt *int64, handle *runHandle, step *run.Step) taskOutcome {
	events := s.core.Events()
	stopCh := handle.stopCh
	var barrier <-chan time.Time
	var timer *time.Timer
	stopMode := ""
	sawStart := false
	for {
		select {
		case event, ok := <-events:
			if !ok {
				return taskOutcome{state: run.StepUnknown, err: &run.ErrorInfo{
					Code: "execution.core_closed", Message: "Core 事件通道已关闭", Retryable: false,
				}, stopMode: stopMode}
			}
			s.logCoreEvent(ctx, runID, step, event)
			switch event.Type {
			case "TaskChainStart":
				sawStart = true
			case "TaskChainCompleted":
				if idleErr := s.core.WaitIdle(ctx); idleErr != nil {
					return taskOutcome{state: run.StepUnknown, err: &run.ErrorInfo{
						Code: "execution.idle_failed", Message: "任务线程未确认 idle", Retryable: false,
					}, stopMode: stopMode}
				}
				return taskOutcome{state: run.StepSucceeded, stopMode: stopMode}
			case "TaskChainError":
				_ = s.core.WaitIdle(ctx)
				return taskOutcome{state: run.StepFailed, err: taskErrorInfo(event), stopMode: stopMode}
			case "TaskChainStopped":
				_ = s.core.WaitIdle(ctx)
				return taskOutcome{state: run.StepStopped, stopMode: stopMode}
			}
		case <-stopCh:
			stopCh = nil
			stopMode = handle.getMode()
			if stopMode == "" {
				stopMode = "now"
			}
			if stopMode == "now" {
				_ = s.core.Stop(ctx)
				if !sawStart {
					timer = time.NewTimer(stopBeforeStartBarrier)
					barrier = timer.C
				}
			}
		case <-barrier:
			barrier = nil
			return taskOutcome{state: run.StepStopped, stopMode: stopMode}
		case <-ctx.Done():
			if timer != nil {
				timer.Stop()
			}
			return taskOutcome{state: run.StepUnknown, err: &run.ErrorInfo{
				Code: "execution.canceled", Message: "执行上下文已取消", Retryable: false,
			}, stopMode: stopMode}
		}
	}
}

func (s *RunService) logCoreEvent(ctx context.Context, runID string, step *run.Step, event CoreEvent) {
	what := event.Type
	message := ""
	if len(event.Details) > 0 {
		message = string(event.Details)
		if len(message) > 512 {
			message = message[:512]
		}
	}
	s.appendLog(ctx, logging.Record{
		Ts: clock.NowMillis(s.clock), Level: "info", Source: "core", RunID: runID,
		StepIndex: &step.Index, TaskChain: event.TaskChain, What: what, Message: message,
	})
}

func taskErrorInfo(event CoreEvent) *run.ErrorInfo {
	info := &run.ErrorInfo{Code: "execution.task_failed", Message: "Core 任务执行失败", Retryable: false}
	if len(event.Details) == 0 {
		return info
	}
	var payload map[string]any
	if err := json.Unmarshal(event.Details, &payload); err != nil {
		return info
	}
	for _, key := range []string{"message", "why", "error"} {
		if text, ok := payload[key].(string); ok && strings.TrimSpace(text) != "" {
			info.Message = text
			break
		}
	}
	return info
}
