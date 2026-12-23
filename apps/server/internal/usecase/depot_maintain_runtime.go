package usecase

import (
	"context"
	"encoding/json"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

func (s *RunService) expandDynamicSteps(ctx context.Context, runID string, snapshot RunInputSnapshot, steps []run.Step, index int, now int64) []run.Step {
	if index < 0 || index >= len(steps) || len(steps[index].Dynamic) == 0 || s.data == nil {
		return steps
	}
	var spec dynamicExpansion
	if err := json.Unmarshal(steps[index].Dynamic, &spec); err != nil || spec.Kind != "depot_maintain" || spec.DepotMaintain == nil {
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "warn", Source: "app", RunID: runID, StepIndex: &steps[index].Index,
			Msg: "dynamic step spec invalid", Fields: map[string]any{"type": steps[index].Type},
		})
		return steps
	}
	profileID := stepProfileID(snapshot, steps[index], index)
	connection := s.connectionForProfile(ctx, snapshot, profileID)
	clientType := connection.ClientType
	if clientType == "" {
		clientType = "Official"
	}
	warn := func(code string, fields map[string]any) {
		if fields == nil {
			fields = map[string]any{}
		}
		fields["sourceTaskKey"] = steps[index].SourceTaskKey
		fields["profileId"] = profileID
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "warn", Source: "app", RunID: runID, Msg: code, Fields: fields,
		})
	}
	defs, _, buildErr := buildDepotMaintainFightSteps(
		ctx, s.data, profileID, clientType, steps[index].Name, steps[index].SourceTaskKey,
		steps[index].Required, *spec.DepotMaintain, warn,
	)
	if buildErr != nil || len(defs) == 0 {
		return steps
	}
	dynamicSteps := make([]run.Step, 0, len(defs))
	for _, def := range defs {
		dynamicSteps = append(dynamicSteps, run.Step{
			Name: def.Name, Type: def.Type, Params: def.Params, Required: def.Required,
			State: run.StepNotStarted, SourceTaskKey: def.SourceTaskKey, ProfileID: def.ProfileID,
			MarkKey: def.MarkKey, MarkPeriod: def.MarkPeriod, MarkToken: def.MarkToken,
			DailyOnce: def.DailyOnce, Dynamic: def.Dynamic,
		})
	}
	nextSteps := make([]run.Step, 0, len(steps)+len(dynamicSteps))
	nextSteps = append(nextSteps, steps[:index+1]...)
	nextSteps = append(nextSteps, dynamicSteps...)
	nextSteps = append(nextSteps, steps[index+1:]...)
	for position := range nextSteps {
		nextSteps[position].Index = position
	}
	progressJSON, _ := json.Marshal(executionSnapshot{
		Progress: buildProgress(snapshot, nextSteps, string(run.StateRunning), ""),
		Steps:    nextSteps,
	})
	payload, _ := json.Marshal(map[string]any{
		"kind": "steps", "sourceTaskKey": steps[index].SourceTaskKey,
		"added": len(dynamicSteps), "totalSteps": len(nextSteps),
	})
	if _, err := s.repo.AppendEvents(ctx, runID, []EventWrite{{
		Type: run.EventProgress, PayloadJSON: payload, AtMs: now,
	}}, rawMessagePtr(progressJSON), now); err != nil {
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "error", Source: "app", RunID: runID, Msg: "dynamic steps persist failed",
			Fields: map[string]any{"error": err.Error()},
		})
		return steps
	}
	s.appendLog(ctx, logging.Record{
		Ts: now, Level: "info", Source: "app", RunID: runID,
		Msg: "dynamic steps expanded", Fields: map[string]any{
			"sourceTaskKey": steps[index].SourceTaskKey, "added": len(dynamicSteps), "totalSteps": len(nextSteps),
		},
	})
	return nextSteps
}
