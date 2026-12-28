package usecase

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

func (s *RunService) executeQueued(ctx context.Context, runID string) {
	item, err := s.repo.GetRun(ctx, runID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return
		}
		now := clock.NowMillis(s.clock)
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "error", Source: "app", RunID: runID,
			Msg: "run admit read failed", Fields: map[string]any{"error": err.Error()},
		})
		s.failQueuedRunWithoutRead(ctx, runID, now)
		return
	}
	if item.State != run.StateQueued {
		if !item.State.Terminal() {
			now := clock.NowMillis(s.clock)
			s.appendLog(ctx, logging.Record{
				Ts: now, Level: "warn", Source: "app", RunID: runID,
				Msg: "queued run state mismatch", Fields: map[string]any{"state": string(item.State)},
			})
		}
		return
	}
	snapshot, parseErr := parseSnapshot(item.InputJSON)
	if parseErr != nil {
		now := clock.NowMillis(s.clock)
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "error", Source: "app", RunID: runID,
			Msg: "run input snapshot invalid", Fields: map[string]any{"error": parseErr.Error()},
		})
		s.finalizeRun(ctx, *item, RunInputSnapshot{}, nil, run.StateFailed, run.CompletionNone, &run.ErrorInfo{
			Code: "execution.input_invalid", Message: "Run 输入快照损坏", Retryable: false,
		}, nil, now)
		return
	}
	execSnapshot, execErr := s.parseExecutionSnapshot(*item, snapshot)
	if execErr != nil {
		now := clock.NowMillis(s.clock)
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "error", Source: "app", RunID: runID,
			Msg: "run execution state invalid", Fields: map[string]any{"error": execErr.Error()},
		})
		s.finalizeRun(ctx, *item, snapshot, nil, run.StateFailed, run.CompletionNone, &run.ErrorInfo{
			Code: "execution.state_persist_failed", Message: "读取步骤状态失败", Retryable: false,
		}, nil, now)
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
		if errors.Is(updateErr, ErrStateConflict) {
			s.appendLog(ctx, logging.Record{
				Ts: now, Level: "warn", Source: "app", RunID: runID,
				Msg: "run admit state conflict", Fields: map[string]any{"error": updateErr.Error()},
			})
			return
		}
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "error", Source: "app", RunID: runID, Msg: "run admit failed",
			Fields: map[string]any{"error": updateErr.Error()},
		})
		s.finalizeRun(ctx, *item, snapshot, steps, run.StateFailed, run.CompletionNone, &run.ErrorInfo{
			Code: "execution.state_persist_failed", Message: "Run 状态保存失败", Retryable: false,
		}, nil, now)
		return
	}
	startFields := map[string]any{"operationId": item.OperationID}
	if snapshot.PlanID != "" {
		startFields["planId"] = snapshot.PlanID
	}
	if snapshot.ProfileID != "" {
		startFields["profileId"] = snapshot.ProfileID
		if snapshot.ProfileName != "" {
			startFields["profileName"] = snapshot.ProfileName
		}
	} else if len(snapshot.Profiles) > 0 {
		startFields["profileId"] = snapshot.Profiles[0].ProfileID
		if snapshot.Profiles[0].ProfileName != "" {
			startFields["profileName"] = snapshot.Profiles[0].ProfileName
		}
	}
	s.appendLog(ctx, logging.Record{
		Ts: now, Level: "info", Source: "app", RunID: runID, Msg: "run started", Fields: startFields,
	})
	handle := s.registerHandle(runID)
	defer s.unregisterHandle(runID, handle)
	s.executeRunning(ctx, runID, snapshot, steps, handle)
}
