package usecase

import (
	"context"
	"encoding/json"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
)

const progressFlushIntervalMs int64 = 300

func shouldFlushProgressEvent(event CoreEvent) bool {
	if event.Type != "SubTaskExtraInfo" {
		return false
	}
	switch event.What {
	case "StageDrops", "RoguelikeSettlement", "RoguelikeCombatEnd", "CopilotListLoadTaskFileSuccess",
		"BlackFlowStrategyResult", "OperProgressSummary", "SwitchThemeSkipped", "SwitchThemeNotFound":
		return true
	}
	return false
}

func (s *RunService) projectCoreEventLocked(ctx context.Context, waiter *coreWaiter, event CoreEvent) {
	if waiter == nil || waiter.projector == nil {
		return
	}
	if !waiter.projector.Apply(event) {
		return
	}
	now := clock.NowMillis(s.clock)
	if waiter.lastProgressFlush > 0 && now-waiter.lastProgressFlush < progressFlushIntervalMs && !shouldFlushProgressEvent(event) {
		waiter.droppedProgress++
		return
	}
	s.flushProgressLocked(ctx, waiter, now)
}

func (s *RunService) flushProgressLocked(ctx context.Context, waiter *coreWaiter, now int64) {
	item, err := s.repo.GetRun(ctx, waiter.runID)
	if err != nil || item.State.Terminal() {
		return
	}
	snapshot, parseErr := parseSnapshot(item.InputJSON)
	if parseErr != nil {
		return
	}
	execSnapshot, execErr := s.parseExecutionSnapshot(*item, snapshot)
	if execErr != nil || waiter.stepIndex < 0 || waiter.stepIndex >= len(execSnapshot.Steps) {
		return
	}
	progressJSON := waiter.projector.StepProgress()
	if len(progressJSON) > 0 {
		execSnapshot.Steps[waiter.stepIndex].Progress = progressJSON
	}
	state := string(item.State)
	stopIntent := ""
	if item.StopIntent != nil {
		stopIntent = *item.StopIntent
	}
	progress := buildProgress(snapshot, execSnapshot.Steps, state, stopIntent)
	if waiter.droppedProgress > 0 {
		progress.Degraded = true
	}
	execSnapshot.Progress = progress
	encodedProgress, err := json.Marshal(execSnapshot)
	if err != nil {
		return
	}
	events := make([]EventWrite, 0, 2)
	if waiter.droppedProgress > 0 {
		gapPayload, _ := json.Marshal(map[string]any{"kind": "progress", "dropped": waiter.droppedProgress})
		events = append(events, EventWrite{Type: run.EventGap, PayloadJSON: gapPayload, AtMs: now})
	}
	progressPayload, _ := json.Marshal(map[string]any{
		"kind": "progress", "stepIndex": waiter.stepIndex, "type": execSnapshot.Steps[waiter.stepIndex].Type,
		"progress": progressJSON, "degraded": waiter.droppedProgress > 0,
	})
	events = append(events, EventWrite{Type: run.EventProgress, PayloadJSON: progressPayload, AtMs: now})
	if _, appendErr := s.repo.AppendEvents(ctx, waiter.runID, events, rawMessagePtr(encodedProgress), now); appendErr == nil {
		waiter.lastProgressFlush = now
		waiter.droppedProgress = 0
	}
}
