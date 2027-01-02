package usecase

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

func (s *RunService) expandDynamicSteps(ctx context.Context, runID string, snapshot RunInputSnapshot, steps []run.Step, index int, now int64) ([]run.Step, *run.ErrorInfo) {
	if index < 0 || index >= len(steps) || len(steps[index].Dynamic) == 0 {
		return steps, nil
	}
	fail := func(code, message string, fields map[string]any) *run.ErrorInfo {
		if fields == nil {
			fields = map[string]any{}
		}
		fields["sourceTaskKey"] = steps[index].SourceTaskKey
		fields["profileId"] = stepProfileID(snapshot, steps[index], index)
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "error", Visibility: logging.VisibilityUser,
			Source: "run", Kind: "milestone", Tone: logging.ToneError, RunID: runID, StepIndex: &steps[index].Index,
			Summary: "动态步骤展开失败", Data: fields, Raw: message,
		})
		return &run.ErrorInfo{Code: code, Message: message, Retryable: false}
	}
	if s.data == nil {
		return steps, fail("execution.dynamic_expansion_failed", "动态步骤展开失败：数据服务不可用", nil)
	}
	var spec dynamicExpansion
	if err := json.Unmarshal(steps[index].Dynamic, &spec); err != nil || spec.Kind != "depot_maintain" || spec.DepotMaintain == nil {
		return steps, fail("execution.dynamic_expansion_failed", "动态步骤展开失败：库存保持配置无效", nil)
	}
	profileID := stepProfileID(snapshot, steps[index], index)
	connection := s.connectionForProfile(ctx, snapshot, profileID)
	clientType := strings.TrimSpace(spec.ClientType)
	if clientType == "" {
		clientType = strings.TrimSpace(connection.ClientType)
	}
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
			Ts: now, Level: "warn", Visibility: logging.VisibilityUser,
			Source: "run", Kind: "milestone", Tone: logging.ToneWarn, RunID: runID,
			What: code, Summary: "库存保持警告：" + code, Data: fields,
		})
	}
	defs, validCount, buildErr := buildDepotMaintainFightSteps(
		ctx, s.data, profileID, clientType, steps[index].Name, steps[index].SourceTaskKey,
		steps[index].Required, *spec.DepotMaintain, warn,
	)
	if buildErr != nil {
		return steps, fail("execution.dynamic_expansion_failed", "动态步骤展开失败："+faultMessage(buildErr), map[string]any{"error": buildErr.Error()})
	}
	if len(defs) == 0 {
		reason := "no_plan"
		if validCount > 0 {
			reason = "inventory_enough"
		}
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "info", Visibility: logging.VisibilityUser,
			Source: "run", Kind: "milestone", Tone: logging.ToneInfo, RunID: runID, StepIndex: &steps[index].Index,
			Summary: "已跳过动态步骤", Data: map[string]any{
				"sourceTaskKey": steps[index].SourceTaskKey, "profileId": profileID, "reason": reason,
			},
		})
		if steps[index].DailyOnce {
			s.recordMark(ctx, runID, snapshot, steps, index)
		}
		return steps, nil
	}
	medicine, stone := stepResourceConsumption(defs)
	if medicine > 0 || stone > 0 {
		fields := map[string]any{
			"sourceTaskKey": steps[index].SourceTaskKey, "profileId": profileID,
			"medicine": medicine, "stone": stone,
		}
		if !snapshot.AllowResourceConsumption {
			return steps, fail("validation.resource_consumption_required", "消耗理智药或源石需要显式 allowResourceConsumption:true", fields)
		}
		if snapshot.TokenRole != "admin" {
			return steps, fail("auth.forbidden", "资源消耗需要 admin token", fields)
		}
		fields["planId"] = snapshot.PlanID
		fields["tokenId"] = snapshot.TokenID
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "warn", Visibility: logging.VisibilityUser,
			Source: "run", Kind: "milestone", Tone: logging.ToneWarn, RunID: runID,
			Summary: "已授权消耗理智药/源石", Data: fields,
		})
	}
	dynamicSteps := make([]run.Step, 0, len(defs))
	for _, def := range defs {
		dynamicSteps = append(dynamicSteps, run.Step{
			Name: def.Name, Type: def.Type, Params: def.Params, Required: def.Required,
			State: run.StepNotStarted, SourceTaskKey: def.SourceTaskKey, ProfileID: def.ProfileID,
			MarkKey: def.MarkKey, MarkPeriod: def.MarkPeriod, MarkToken: def.MarkToken,
			DailyOnce: steps[index].DailyOnce, Dynamic: def.Dynamic,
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
		return steps, fail("execution.state_persist_failed", "动态步骤保存失败", map[string]any{"error": err.Error()})
	}
	s.appendLog(ctx, logging.Record{
		Ts: now, Level: "info", Visibility: logging.VisibilityUser,
		Source: "run", Kind: "milestone", Tone: logging.ToneInfo, RunID: runID,
		Summary: "已展开动态步骤", Data: map[string]any{
			"sourceTaskKey": steps[index].SourceTaskKey, "added": len(dynamicSteps), "totalSteps": len(nextSteps),
		},
	})
	return nextSteps, nil
}

func faultMessage(err *fault.Error) string {
	if err == nil {
		return ""
	}
	if len(err.Errors) > 0 && strings.TrimSpace(err.Errors[0].Message) != "" {
		return err.Errors[0].Message
	}
	if strings.TrimSpace(err.Detail) != "" {
		return err.Detail
	}
	if strings.TrimSpace(err.Title) != "" {
		return err.Title
	}
	return err.Code
}
