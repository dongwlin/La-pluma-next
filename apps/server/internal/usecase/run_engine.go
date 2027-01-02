package usecase

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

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
		s.mu.Lock()
		if s.maintenance || s.core == nil || !s.core.Available() {
			s.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-s.wake:
				continue
			}
		}
		entry, ok := s.popQueueLocked()
		if ok {
			s.executing++
		}
		s.mu.Unlock()
		if !ok {
			select {
			case <-ctx.Done():
				return
			case <-s.wake:
				continue
			}
		}
		func() {
			defer func() {
				s.mu.Lock()
				s.executing--
				s.mu.Unlock()
			}()
			s.executeQueued(ctx, entry.runID)
		}()
	}
}

func (s *RunService) popQueueLocked() (queueEntry, bool) {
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

func (s *RunService) executeRunning(ctx context.Context, runID string, snapshot RunInputSnapshot, steps []run.Step, handle *runHandle) {
	for {
		item, err := s.repo.GetRun(ctx, runID)
		if err != nil {
			s.appendLog(ctx, logging.Record{
				Ts: clock.NowMillis(s.clock), Level: "error", Visibility: logging.VisibilityUser,
				Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
				Summary: "重新读取任务状态失败", Data: map[string]any{"error": err.Error()}, Raw: err.Error(),
			})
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
				progressJSON, _ := json.Marshal(executionSnapshot{
					Progress: buildProgress(snapshot, steps, string(run.StateStopping), ""),
					Steps:    steps,
				})
				update := RunUpdate{
					RunID: runID, FromState: string(run.StateRunning), ToState: string(run.StateStopping),
					StopIntent: &mode, UpdatedAtMs: now, ProgressJSON: rawMessagePtr(progressJSON),
					Events: []EventWrite{{Type: run.EventState, PayloadJSON: stateEvent, AtMs: now}},
				}
				if _, updateErr := s.repo.UpdateRun(ctx, update); updateErr != nil {
					if errors.Is(updateErr, ErrStateConflict) {
						continue
					}
					s.appendLog(ctx, logging.Record{
						Ts: now, Level: "error", Visibility: logging.VisibilityUser,
						Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
						Summary: "保存任务停止状态失败", Data: map[string]any{"error": updateErr.Error()}, Raw: updateErr.Error(),
					})
					return
				}
				item, err = s.repo.GetRun(ctx, runID)
				if err != nil || item.State.Terminal() {
					if err != nil {
						s.appendLog(ctx, logging.Record{
							Ts: clock.NowMillis(s.clock), Level: "error", Visibility: logging.VisibilityUser,
							Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
							Summary: "保存停止状态后重新读取任务失败", Data: map[string]any{"error": err.Error()}, Raw: err.Error(),
						})
					}
					return
				}
			}
			s.finalizeRun(ctx, *item, snapshot, steps, run.StateStopped, run.CompletionNone, nil, nil, clock.NowMillis(s.clock))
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
		profileID := stepProfileID(snapshot, *step, nextIndex)
		waiter := s.openWaiter(runID, nextIndex, profileID, *step)
		if _, appendErr := s.repo.AppendEvents(ctx, runID, []EventWrite{{Type: run.EventStep, PayloadJSON: stepEvent, AtMs: now}}, rawMessagePtr(progressJSON), now); appendErr != nil {
			s.closeWaiter(waiter)
			s.captureProjection(ctx, runID, snapshot, waiter, steps, nextIndex, run.StepFailed, &run.ErrorInfo{
				Code: "execution.state_persist_failed", Message: "步骤状态保存失败", Retryable: false,
			}, now)
			s.stopRuntimeAfterCloseDown(ctx, runID, snapshot, *step)
			s.finishStepUnknown(ctx, *item, snapshot, steps, nextIndex, &run.ErrorInfo{
				Code: "execution.state_persist_failed", Message: "步骤状态保存失败", Retryable: false,
			}, now)
			return
		}
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "info", Visibility: logging.VisibilityDebug,
			Source: "run", Kind: "milestone", Tone: logging.ToneInfo, RunID: runID, StepIndex: &step.Index,
			Summary: "开始步骤：" + stepDisplayName(*step),
			Data:    stepLogFieldsForStep(snapshot, *step, nextIndex, map[string]any{"type": step.Type, "name": step.Name}),
		})
		connection, prepareErr := s.prepareExecutionConnection(ctx, s.connectionForProfile(ctx, snapshot, profileID))
		if prepareErr != nil {
			s.closeWaiter(waiter)
			stepIndex := step.Index
			s.appendLog(ctx, logging.Record{
				Ts: clock.NowMillis(s.clock), Level: "error", Visibility: logging.VisibilityUser,
				Source: "system", Kind: "connection", Tone: logging.ToneError, RunID: runID, StepIndex: &stepIndex,
				Summary: "准备设备运行时失败",
				Data:    stepLogFieldsForStep(snapshot, *step, nextIndex, map[string]any{"error": prepareErr.Error()}),
				Raw:     prepareErr.Error(),
			})
			code := "execution.runtime_failed"
			message := "设备运行时启动失败"
			if profile.RuntimePreset(connection.Preset) == "" || errors.Is(prepareErr, errADBPathUnavailable) {
				code = "execution.connect_failed"
				message = "ADB 可执行文件路径不可用"
			}
			info := &run.ErrorInfo{Code: code, Message: message, Retryable: false}
			s.captureProjection(ctx, runID, snapshot, waiter, steps, nextIndex, run.StepFailed, info, clock.NowMillis(s.clock))
			if !s.finishFailedStep(ctx, runID, snapshot, steps, nextIndex, info, clock.NowMillis(s.clock), startTimeOf(step)) {
				return
			}
			continue
		}
		if connectErr := s.core.EnsureConnection(ctx, connection); connectErr != nil {
			s.closeWaiter(waiter)
			info := &run.ErrorInfo{Code: "execution.connect_failed", Message: "Core 未能连接当前设备", Retryable: false}
			s.captureProjection(ctx, runID, snapshot, waiter, steps, nextIndex, run.StepFailed, info, clock.NowMillis(s.clock))
			if !s.finishFailedStep(ctx, runID, snapshot, steps, nextIndex, info, clock.NowMillis(s.clock), startTimeOf(step)) {
				return
			}
			continue
		}
		if s.stopRequestedBeforeStart(ctx, runID, handle) {
			s.closeWaiter(waiter)
			s.captureProjection(ctx, runID, snapshot, waiter, steps, nextIndex, run.StepStopped, nil, clock.NowMillis(s.clock))
			s.stopRuntimeAfterCloseDown(ctx, runID, snapshot, *step)
			s.finalizePreStartStop(ctx, runID, snapshot, steps, nextIndex, handle)
			return
		}
		taskParams := step.Params
		if s.params != nil {
			resolved, resolveErr := s.params.Resolve(step.Type, step.Params)
			if resolveErr != nil {
				s.closeWaiter(waiter)
				info := &run.ErrorInfo{Code: "execution.task_file_invalid", Message: "任务文件路径不合法", Retryable: false}
				s.captureProjection(ctx, runID, snapshot, waiter, steps, nextIndex, run.StepFailed, info, clock.NowMillis(s.clock))
				if !s.finishFailedStep(ctx, runID, snapshot, steps, nextIndex, info, clock.NowMillis(s.clock), startTimeOf(step)) {
					return
				}
				continue
			}
			taskParams = resolved
		}
		if startErr := s.core.StartTask(ctx, step.Type, taskParams); startErr != nil {
			s.closeWaiter(waiter)
			code := "execution.core_rejected"
			if errors.Is(startErr, ErrCoreUnavailable) {
				code = "execution.core_unavailable"
			}
			info := &run.ErrorInfo{Code: code, Message: "Core 拒绝启动任务", Retryable: false}
			s.captureProjection(ctx, runID, snapshot, waiter, steps, nextIndex, run.StepFailed, info, clock.NowMillis(s.clock))
			if !s.finishFailedStep(ctx, runID, snapshot, steps, nextIndex, info, clock.NowMillis(s.clock), startTimeOf(step)) {
				return
			}
			continue
		}
		outcome := s.waitTask(ctx, runID, snapshot, steps, nextIndex, handle, waiter)
		s.closeWaiter(waiter)
		finishedNow := clock.NowMillis(s.clock)
		s.captureProjection(ctx, runID, snapshot, waiter, steps, nextIndex, outcome.state, outcome.err, finishedNow)
		s.handleOutcome(ctx, runID, snapshot, steps, nextIndex, outcome, finishedNow, startTimeOf(step))
		s.stopRuntimeAfterCloseDown(ctx, runID, snapshot, steps[nextIndex])
		if outcome.state == run.StepSucceeded && outcome.stopMode == "" {
			nextSteps, expandErr := s.expandDynamicSteps(ctx, runID, snapshot, steps, nextIndex, clock.NowMillis(s.clock))
			if expandErr != nil {
				s.failDynamicExpansion(ctx, runID, snapshot, steps, nextIndex, expandErr, clock.NowMillis(s.clock))
				return
			}
			steps = nextSteps
		}
		if outcome.state == run.StepSucceeded && snapshot.PauseAfterEach && outcome.stopMode == "" {
			remaining := false
			for _, candidate := range steps {
				if candidate.State == run.StepNotStarted {
					remaining = true
					break
				}
			}
			if remaining {
				if pauseErr := s.pauseRun(ctx, runID, snapshot, steps); pauseErr != nil {
					if errors.Is(pauseErr, ErrStateConflict) {
						continue
					}
					if reloaded, getErr := s.repo.GetRun(ctx, runID); getErr == nil && !reloaded.State.Terminal() {
						s.finalizeRun(ctx, *reloaded, snapshot, steps, run.StateFailed, run.CompletionNone, &run.ErrorInfo{
							Code: "execution.state_persist_failed", Message: "Run 暂停保存失败", Retryable: false,
						}, nil, clock.NowMillis(s.clock))
					}
				}
				return
			}
		}
		if outcome.stopMode != "" || outcome.state == run.StepStopped {
			reloaded, getErr := s.repo.GetRun(ctx, runID)
			if getErr != nil {
				s.appendLog(ctx, logging.Record{
					Ts: clock.NowMillis(s.clock), Level: "error", Visibility: logging.VisibilityUser,
					Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
					Summary: "重新读取任务状态失败", Data: map[string]any{"error": getErr.Error()}, Raw: getErr.Error(),
				})
				return
			}
			if reloaded.State.Terminal() {
				return
			}
			target := run.StateStopped
			if outcome.state == run.StepFailed || outcome.state == run.StepUnknown {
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
				stateEvent, _ := json.Marshal(map[string]any{
					"state": string(run.StateStopping), "previousState": string(run.StateRunning),
				})
				progressJSON, _ := json.Marshal(executionSnapshot{
					Progress: buildProgress(snapshot, steps, string(run.StateStopping), ""),
					Steps:    steps,
				})
				if _, updateErr := s.repo.UpdateRun(ctx, RunUpdate{
					RunID: runID, FromState: string(run.StateRunning), ToState: string(run.StateStopping),
					StopIntent: &mode, UpdatedAtMs: now2, ProgressJSON: rawMessagePtr(progressJSON),
					Events: []EventWrite{{Type: run.EventState, PayloadJSON: stateEvent, AtMs: now2}},
				}); updateErr != nil && !errors.Is(updateErr, ErrStateConflict) {
					s.appendLog(ctx, logging.Record{
						Ts: now2, Level: "error", Visibility: logging.VisibilityUser,
						Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
						Summary: "保存任务停止状态失败", Data: map[string]any{"error": updateErr.Error()}, Raw: updateErr.Error(),
					})
					return
				}
				reloaded, getErr = s.repo.GetRun(ctx, runID)
				if getErr != nil {
					s.appendLog(ctx, logging.Record{
						Ts: clock.NowMillis(s.clock), Level: "error", Visibility: logging.VisibilityUser,
						Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
						Summary: "保存停止状态后重新读取任务失败", Data: map[string]any{"error": getErr.Error()}, Raw: getErr.Error(),
					})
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
					s.appendLog(ctx, logging.Record{
						Ts: clock.NowMillis(s.clock), Level: "error", Visibility: logging.VisibilityUser,
						Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
						Summary: "重新读取任务状态失败", Data: map[string]any{"error": getErr.Error()}, Raw: getErr.Error(),
					})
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

func (s *RunService) stopRequestedBeforeStart(ctx context.Context, runID string, handle *runHandle) bool {
	item, err := s.repo.GetRun(ctx, runID)
	if err != nil {
		s.appendLog(ctx, logging.Record{
			Ts: clock.NowMillis(s.clock), Level: "error", Visibility: logging.VisibilityUser,
			Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
			Summary: "重新读取任务状态失败", Data: map[string]any{"error": err.Error()}, Raw: err.Error(),
		})
		return true
	}
	if item.State.Terminal() {
		return true
	}
	if item.StopIntent != nil || item.State == run.StateStopping {
		return true
	}
	return handle.getMode() != ""
}

func (s *RunService) finalizePreStartStop(ctx context.Context, runID string, snapshot RunInputSnapshot, steps []run.Step, index int, handle *runHandle) {
	item, err := s.repo.GetRun(ctx, runID)
	if err != nil {
		s.appendLog(ctx, logging.Record{
			Ts: clock.NowMillis(s.clock), Level: "error", Visibility: logging.VisibilityUser,
			Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
			Summary: "重新读取任务状态失败", Data: map[string]any{"error": err.Error()}, Raw: err.Error(),
		})
		return
	}
	if item.State.Terminal() {
		return
	}
	mode := handle.getMode()
	if item.StopIntent != nil {
		mode = *item.StopIntent
	}
	if mode == "" {
		mode = "now"
	}
	now := clock.NowMillis(s.clock)
	step := &steps[index]
	step.State = run.StepStopped
	finished := now
	step.FinishedAtMs = &finished
	if step.StartedAtMs == nil {
		started := now
		step.StartedAtMs = &started
	}
	stepEvent, _ := json.Marshal(map[string]any{
		"index": index, "type": step.Type, "state": string(run.StepStopped), "reason": "stop_before_start",
	})
	if item.State == run.StateRunning {
		progressJSON, _ := json.Marshal(executionSnapshot{
			Progress: buildProgress(snapshot, steps, string(run.StateStopping), ""),
			Steps:    steps,
		})
		stateEvent, _ := json.Marshal(map[string]any{
			"state": string(run.StateStopping), "previousState": string(run.StateRunning), "stopIntent": mode,
		})
		update := RunUpdate{
			RunID: runID, FromState: string(run.StateRunning), ToState: string(run.StateStopping),
			StopIntent: &mode, UpdatedAtMs: now, ProgressJSON: rawMessagePtr(progressJSON),
			Events: []EventWrite{
				{Type: run.EventStep, PayloadJSON: stepEvent, AtMs: now},
				{Type: run.EventState, PayloadJSON: stateEvent, AtMs: now},
			},
		}
		if _, updateErr := s.repo.UpdateRun(ctx, update); updateErr != nil {
			s.appendLog(ctx, logging.Record{
				Ts: now, Level: "error", Visibility: logging.VisibilityUser,
				Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
				Summary: "保存任务停止状态失败", Data: map[string]any{"error": updateErr.Error()}, Raw: updateErr.Error(),
			})
			return
		}
		item, err = s.repo.GetRun(ctx, runID)
		if err != nil {
			s.appendLog(ctx, logging.Record{
				Ts: clock.NowMillis(s.clock), Level: "error", Visibility: logging.VisibilityUser,
				Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
				Summary: "保存停止状态后重新读取任务失败", Data: map[string]any{"error": err.Error()}, Raw: err.Error(),
			})
			return
		}
		if item.State.Terminal() {
			return
		}
	} else {
		progressJSON, _ := json.Marshal(executionSnapshot{
			Progress: buildProgress(snapshot, steps, string(item.State), ""),
			Steps:    steps,
		})
		if _, appendErr := s.repo.AppendEvents(ctx, runID, []EventWrite{{Type: run.EventStep, PayloadJSON: stepEvent, AtMs: now}}, rawMessagePtr(progressJSON), now); appendErr != nil {
			s.appendLog(ctx, logging.Record{
				Ts: now, Level: "error", Visibility: logging.VisibilityUser,
				Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID, StepIndex: &index,
				Summary: "保存步骤事件失败", Data: map[string]any{"error": appendErr.Error()}, Raw: appendErr.Error(),
			})
		}
	}
	s.finalizeRun(ctx, *item, snapshot, steps, run.StateStopped, run.CompletionNone, nil, nil, clock.NowMillis(s.clock))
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
