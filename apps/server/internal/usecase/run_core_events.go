package usecase

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

type coreWaiter struct {
	ch                chan CoreEvent
	done              chan struct{}
	once              sync.Once
	runID             string
	stepIndex         int
	profileID         string
	projector         *stepProjector
	lastProgressFlush int64
	droppedProgress   int
}

func (w *coreWaiter) close() {
	if w == nil {
		return
	}
	w.once.Do(func() { close(w.done) })
}

func (s *RunService) openWaiter(runID string, stepIndex int, profileID string, step run.Step) *coreWaiter {
	waiter := &coreWaiter{
		ch: make(chan CoreEvent, 4096), done: make(chan struct{}),
		runID: runID, stepIndex: stepIndex, profileID: profileID,
		projector: newStepProjector(step, profileID, clock.NowMillis(s.clock)),
	}
	s.evalMu.Lock()
	s.waiter = waiter
	s.evalMu.Unlock()
	return waiter
}

func (s *RunService) closeWaiter(waiter *coreWaiter) {
	if waiter == nil {
		return
	}
	s.evalMu.Lock()
	if s.waiter == waiter {
		s.waiter = nil
	}
	s.evalMu.Unlock()
	waiter.close()
}

func (s *RunService) coreEventPump(ctx context.Context) {
	defer s.wg.Done()
	if s.core == nil {
		return
	}
	events := s.core.Events()
	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-events:
			if !ok {
				s.deliverCoreEvent(ctx, CoreEvent{Type: "CoreClosed", AtMs: clock.NowMillis(s.clock)}, true)
				return
			}
			s.deliverCoreEvent(ctx, event, true)
		}
	}
}

func (s *RunService) deliverCoreEvent(ctx context.Context, event CoreEvent, writeLog bool) {
	s.evalMu.Lock()
	waiter := s.waiter
	if waiter == nil {
		s.evalMu.Unlock()
		if writeLog && isGlobalCoreEvent(event.Type) {
			s.logCoreEvent(ctx, "", nil, "", event)
		}
		return
	}
	runID := waiter.runID
	stepIndex := waiter.stepIndex
	profileID := waiter.profileID
	s.projectCoreEventLocked(ctx, waiter, event)
	s.evalMu.Unlock()
	if writeLog {
		s.logCoreEvent(ctx, runID, &stepIndex, profileID, event)
	}
	select {
	case waiter.ch <- event:
	case <-waiter.done:
	case <-ctx.Done():
	}
}

func (s *RunService) logCoreEvent(ctx context.Context, runID string, stepIndex *int, profileID string, event CoreEvent) {
	record := s.logFmt.Format(event, runID, stepIndex, profileID, clock.NowMillis(s.clock))
	s.appendLog(ctx, record)
}

func (s *RunService) InterruptActive(ctx context.Context, source, reason string) {
	if s == nil || s.repo == nil {
		return
	}
	now := clock.NowMillis(s.clock)
	items, _, err := s.repo.ListRuns(ctx, RunListFilter{Active: true, Limit: 200})
	if err != nil {
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "error", Visibility: logging.VisibilityUser,
			Source: "system", Kind: "system", Tone: logging.ToneError,
			Summary: "中断活动任务时读取列表失败",
			Data:    map[string]any{"error": err.Error()},
			Raw:     err.Error(),
		})
		return
	}
	_ = reason
	for _, item := range items {
		if item.State.Terminal() {
			continue
		}
		recovery, _ := json.Marshal(map[string]any{
			"source": source, "previousState": string(item.State), "deviceState": "unknown",
		})
		errorInfo := &run.ErrorInfo{
			Code: "execution.interrupted", Message: "执行引擎故障，Run 已中断且不会自动续跑", Retryable: false,
		}
		errorPayload, _ := json.Marshal(errorInfo)
		stateEvent, _ := json.Marshal(map[string]any{"state": "interrupted", "previousState": string(item.State)})
		terminalEvent, _ := json.Marshal(map[string]any{"state": "interrupted", "reason": source})
		resultRaw, resultRef := StoredTerminalResultPayload(
			s.dataDir, item.ID, item.InputJSON, item.ProgressJSON, run.StateInterrupted,
			errorInfo, item.StartedAtMs, now,
		)
		update := RunUpdate{
			RunID: item.ID, FromState: string(item.State), ToState: string(run.StateInterrupted),
			FinishedAtMs: &now, UpdatedAtMs: now,
			ResultJSON: resultRaw, ResultRef: resultRef,
			ErrorJSON: rawMessagePtr(errorPayload), RecoveryJSON: rawMessagePtr(recovery),
			StartIntent: boolPtr(false), ClearStopIntent: true,
			Events: []EventWrite{
				{Type: run.EventState, PayloadJSON: stateEvent, AtMs: now},
				{Type: run.EventTerminal, PayloadJSON: terminalEvent, AtMs: now},
			},
		}
		if _, updateErr := s.repo.UpdateRun(ctx, update); updateErr != nil {
			s.appendLog(ctx, logging.Record{
				Ts: now, Level: "error", Visibility: logging.VisibilityUser,
				Source: "system", Kind: "system", Tone: logging.ToneError, RunID: item.ID,
				Summary: "保存中断状态失败",
				Data:    map[string]any{"source": source, "error": updateErr.Error()},
				Raw:     updateErr.Error(),
			})
			continue
		}
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "error", Visibility: logging.VisibilityUser,
			Source: "run", Kind: "milestone", Tone: logging.ToneError, RunID: item.ID,
			Summary: "执行引擎故障，任务已中断",
			Data:    map[string]any{"source": source},
		})
		s.dispatchStoredRunNotification(*item, run.StateInterrupted, errorInfo, now)
	}
}

func (s *RunService) Shutdown(ctx context.Context) {
	s.mu.Lock()
	s.draining = true
	s.mu.Unlock()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		items, _, err := s.repo.ListRuns(ctx, RunListFilter{Active: true, Limit: 200})
		if err != nil {
			return
		}
		if len(items) == 0 {
			return
		}
		for _, item := range items {
			if item.State == run.StateStopping {
				continue
			}
			_, _, _ = s.StopRun(ctx, item.ID, "now")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
