package usecase

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

const (
	stopBeforeStartBarrier = 2 * time.Second
	afterCombatMaxWait     = 600 * time.Second
)

func isOfflineConfirmStart(event CoreEvent) bool {
	if event.Type != "SubTaskStart" || len(event.Details) == 0 {
		return false
	}
	var payload struct {
		Task string `json:"task"`
	}
	if err := json.Unmarshal(event.Details, &payload); err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(payload.Task), "OfflineConfirm")
}

func autoReconnectEnabled(connection profile.Connection) bool {
	return connection.AutoReconnect == nil || *connection.AutoReconnect
}

func coreEventWhat(event CoreEvent) string {
	if event.What != "" {
		return event.What
	}
	if len(event.Raw) > 0 {
		var envelope struct {
			What string `json:"what"`
		}
		if json.Unmarshal(event.Raw, &envelope) == nil && envelope.What != "" {
			return envelope.What
		}
	}
	return ""
}

func (s *RunService) waitTask(ctx context.Context, runID string, snapshot RunInputSnapshot, steps []run.Step, index int, handle *runHandle, waiter *coreWaiter) taskOutcome {
	events := waiter.ch
	stopCh := handle.stopCh
	var barrierC <-chan time.Time
	var barrierTimer *time.Timer
	var afterCombatC <-chan time.Time
	var afterCombatTimer *time.Timer
	stopMode := ""
	stopRequested := ""
	afterCombatPending := false
	connection, _ := s.rawConnectionFor(ctx, snapshot, stepProfileID(snapshot, steps[index], index))
	autoReconnect := autoReconnectEnabled(connection)
	sawStart := false
	inCombat := false
	combatEnded := false

	clearBarrier := func() {
		if barrierTimer != nil {
			barrierTimer.Stop()
			barrierTimer = nil
		}
		barrierC = nil
	}
	clearAfterCombat := func() {
		if afterCombatTimer != nil {
			afterCombatTimer.Stop()
			afterCombatTimer = nil
		}
		afterCombatC = nil
	}
	defer clearBarrier()
	defer clearAfterCombat()

	startBarrier := func() {
		if barrierC == nil && barrierTimer == nil {
			barrierTimer = time.NewTimer(stopBeforeStartBarrier)
			barrierC = barrierTimer.C
		}
	}
	triggerStop := func(mode string) {
		if stopMode == "" {
			s.markStopping(ctx, runID, snapshot, steps, mode)
			if stopErr := s.core.Stop(ctx); stopErr != nil {
				s.appendLog(ctx, logging.Record{
					Ts: clock.NowMillis(s.clock), Level: "error", Visibility: logging.VisibilityUser,
					Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
					StepIndex: &index, Summary: "停止 Core 任务失败",
					Data: map[string]any{"error": stopErr.Error()}, Raw: stopErr.Error(),
				})
			}
			stopMode = mode
		}
		stopRequested = mode
		if !sawStart {
			startBarrier()
		}
	}

	for {
		select {
		case event := <-events:
			switch event.Type {
			case "CoreClosed", "SessionFault":
				code := "execution.core_closed"
				message := "Core 事件通道已关闭"
				if event.Type == "SessionFault" {
					code = "execution.core_fault"
					message = "Core 会话发生故障"
				}
				return taskOutcome{state: run.StepUnknown, err: &run.ErrorInfo{
					Code: code, Message: message, Retryable: false,
				}, stopMode: stopRequested}
			case "TaskChainStart":
				sawStart = true
				clearBarrier()
			case "TaskChainCompleted":
				if idleErr := s.core.WaitIdle(ctx); idleErr != nil {
					s.appendLog(ctx, logging.Record{
						Ts: clock.NowMillis(s.clock), Level: "warn", Visibility: logging.VisibilityUser,
						Source: "system", Kind: "system", Tone: logging.ToneWarn, RunID: runID,
						StepIndex: &index, Summary: "等待 Core 任务线程空闲失败",
						Data: map[string]any{"error": idleErr.Error()}, Raw: idleErr.Error(),
					})
					return taskOutcome{state: run.StepUnknown, err: &run.ErrorInfo{
						Code: "execution.idle_failed", Message: "任务线程未确认 idle", Retryable: false,
					}, stopMode: stopRequested}
				}
				return taskOutcome{state: run.StepSucceeded, stopMode: stopRequested}
			case "TaskChainError":
				if idleErr := s.core.WaitIdle(ctx); idleErr != nil {
					s.appendLog(ctx, logging.Record{
						Ts: clock.NowMillis(s.clock), Level: "warn", Visibility: logging.VisibilityUser,
						Source: "system", Kind: "system", Tone: logging.ToneWarn, RunID: runID,
						StepIndex: &index, Summary: "等待 Core 任务线程空闲失败",
						Data: map[string]any{"error": idleErr.Error()}, Raw: idleErr.Error(),
					})
				}
				return taskOutcome{state: run.StepFailed, err: taskErrorInfo(event), stopMode: stopRequested}
			case "TaskChainStopped":
				if idleErr := s.core.WaitIdle(ctx); idleErr != nil {
					s.appendLog(ctx, logging.Record{
						Ts: clock.NowMillis(s.clock), Level: "warn", Visibility: logging.VisibilityUser,
						Source: "system", Kind: "system", Tone: logging.ToneWarn, RunID: runID,
						StepIndex: &index, Summary: "等待 Core 任务线程空闲失败",
						Data: map[string]any{"error": idleErr.Error()}, Raw: idleErr.Error(),
					})
				}
				finalMode := stopRequested
				if stopMode != "" {
					finalMode = stopMode
				}
				if finalMode == "" {
					finalMode = "now"
				}
				return taskOutcome{state: run.StepStopped, stopMode: finalMode}
			case "SubTaskStart":
				if !autoReconnect && isOfflineConfirmStart(event) && stopMode == "" {
					clearAfterCombat()
					afterCombatPending = false
					triggerStop("now")
				}
			case "SubTaskExtraInfo":
				what := coreEventWhat(event)
				switch what {
				case "StageInfo":
					inCombat = true
					combatEnded = false
				case "RoguelikeCombatEnd":
					inCombat = false
					combatEnded = true
					if afterCombatPending && stopMode == "" {
						clearAfterCombat()
						triggerStop("afterCombat")
					}
				}
			}
		case mode := <-stopCh:
			if mode == "now" {
				stopRequested = "now"
				clearAfterCombat()
				triggerStop("now")
				continue
			}
			if mode != "afterCombat" {
				continue
			}
			if stopMode == "now" {
				continue
			}
			stopRequested = "afterCombat"
			if afterCombatPending {
				continue
			}
			afterCombatPending = true
			if inCombat && !combatEnded {
				afterCombatTimer = time.NewTimer(afterCombatMaxWait)
				afterCombatC = afterCombatTimer.C
			} else {
				triggerStop("afterCombat")
			}
		case <-afterCombatC:
			afterCombatC = nil
			afterCombatTimer = nil
			if afterCombatPending && stopMode == "" {
				triggerStop("afterCombat")
			}
		case <-barrierC:
			barrierC = nil
			barrierTimer = nil
			finalMode := stopMode
			if finalMode == "" {
				finalMode = stopRequested
			}
			if finalMode == "" {
				finalMode = "now"
			}
			return taskOutcome{state: run.StepStopped, stopMode: finalMode}
		case <-ctx.Done():
			return taskOutcome{state: run.StepUnknown, err: &run.ErrorInfo{
				Code: "execution.canceled", Message: "执行上下文已取消", Retryable: false,
			}, stopMode: stopMode}
		}
	}
}

func (s *RunService) markStopping(ctx context.Context, runID string, snapshot RunInputSnapshot, steps []run.Step, mode string) {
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
	if item.State != run.StateRunning {
		return
	}
	now := clock.NowMillis(s.clock)
	execSnapshot := executionSnapshot{
		Progress: buildProgress(snapshot, steps, string(run.StateStopping), ""),
		Steps:    steps,
	}
	progressJSON, _ := json.Marshal(execSnapshot)
	stateEvent, _ := json.Marshal(map[string]any{
		"state": string(run.StateStopping), "previousState": string(run.StateRunning), "stopIntent": mode,
	})
	update := RunUpdate{
		RunID: runID, FromState: string(run.StateRunning), ToState: string(run.StateStopping),
		StopIntent: &mode, UpdatedAtMs: now, ProgressJSON: rawMessagePtr(progressJSON),
		Events: []EventWrite{{Type: run.EventState, PayloadJSON: stateEvent, AtMs: now}},
	}
	if _, updateErr := s.repo.UpdateRun(ctx, update); updateErr != nil {
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "error", Visibility: logging.VisibilityUser,
			Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
			Summary: "保存任务停止状态失败", Data: map[string]any{"error": updateErr.Error()}, Raw: updateErr.Error(),
		})
	}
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
