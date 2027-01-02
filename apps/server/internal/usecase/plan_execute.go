package usecase

import (
	"context"
	"errors"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/plan"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

func (s *PlanService) Execute(ctx context.Context, planID string, input PlanExecuteInput) (CreateRunResult, *fault.Error) {
	if !idempotencyKeyPattern.MatchString(input.IdempotencyKey) {
		return CreateRunResult{}, fault.BadRequest("validation.invalid_argument", "幂等键不合法", "Idempotency-Key 必须为 1 至 128 位的可见标识")
	}
	return s.executePlan(ctx, planID, input.TokenID, input.TokenRole, input.IdempotencyKey, "plan", nil, input.AllowResourceConsumption)
}

func (s *PlanService) ExecuteScheduled(ctx context.Context, planID, slot, timezone string) (CreateRunResult, *fault.Error) {
	return s.executePlan(ctx, planID, "scheduler", "admin", "cron:"+slot, "cron", map[string]any{
		"scheduleId": planID, "time": slot, "timezone": timezone,
	}, false)
}

func (s *PlanService) executePlan(ctx context.Context, planID, tokenID, tokenRole, idempotencyKey, kind string, extra map[string]any, allowResourceConsumption bool) (CreateRunResult, *fault.Error) {
	item, err := s.repo.GetPlan(ctx, planID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return CreateRunResult{}, fault.NotFound("plan.not_found", "计划不存在", "未找到指定计划")
		}
		return CreateRunResult{}, fault.Internal("读取计划失败")
	}
	profileItems, profilesErr := s.planProfiles(ctx, item.ProfileIDs)
	if profilesErr != nil {
		return CreateRunResult{}, profilesErr
	}
	if len(profileItems) == 0 {
		return CreateRunResult{}, fault.Validation("/profileIds", "validation.invalid_argument", "计划没有可用配置")
	}
	item.Revision = plan.ComputeRevision(*item, profileItems)
	scope := idempotencyScope(tokenID, "plans.execute", item.ID, item.Revision)
	existing, found, lookupErr := s.repo.FindIdempotency(ctx, scope, idempotencyKey)
	if lookupErr != nil {
		return CreateRunResult{}, fault.Internal("读取幂等记录失败")
	}
	if found {
		view, viewErr := s.runs.GetRun(ctx, existing.RunID)
		if viewErr != nil {
			return CreateRunResult{}, viewErr
		}
		return CreateRunResult{Run: &view, Replayed: true}, nil
	}
	snapshot, compileErr := s.compilePlan(ctx, *item, profileItems)
	if compileErr != nil {
		return CreateRunResult{}, compileErr
	}
	snapshot.AllowResourceConsumption = allowResourceConsumption
	snapshot.TokenID = tokenID
	snapshot.TokenRole = tokenRole
	medicine, stone := planResourceConsumption(snapshot)
	if medicine > 0 || stone > 0 {
		if tokenRole != "admin" {
			return CreateRunResult{}, fault.Forbidden("auth.forbidden", "权限不足", "计划包含资源消耗步骤，需要 admin token")
		}
	}
	deviceKey := s.runs.connectionDeviceKey(profileItems[0].Connection)
	if deviceKey == "" {
		deviceKey = "unknown-device"
	}
	planIDValue := item.ID
	profileIDValue := profileItems[0].ID
	trigger := map[string]any{"kind": kind, "planId": item.ID, "planRevision": item.Revision, "tokenId": tokenID}
	for key, value := range extra {
		trigger[key] = value
	}
	result, createErr := s.runs.createFromSnapshot(ctx, createParams{
		tokenID: tokenID, idempotencyKey: idempotencyKey, scope: scope,
		profileID: &profileIDValue, planID: &planIDValue, deviceKey: deviceKey,
		operationID: run.OperationRunDailyChain, snapshot: snapshot, trigger: trigger,
	})
	if createErr != nil {
		return CreateRunResult{}, createErr
	}
	if (medicine > 0 || stone > 0) && result.Run != nil {
		s.runs.appendLog(ctx, logging.Record{
			Ts: clock.NowMillis(s.clock), Level: "warn", Visibility: logging.VisibilityUser,
			Source: "run", Kind: "milestone", Tone: logging.ToneWarn, RunID: result.Run.ID,
			Summary: "已授权消耗理智药/源石", Data: map[string]any{
				"planId": item.ID, "medicine": medicine, "stone": stone, "tokenId": tokenID,
			},
		})
	}
	return result, nil
}

func planResourceConsumption(snapshot RunInputSnapshot) (int, int) {
	return stepResourceConsumption(snapshot.Steps)
}

func stepResourceConsumption(steps []RunStepSnapshot) (int, int) {
	medicine := 0
	stone := 0
	for _, step := range steps {
		if step.Type != "Fight" {
			continue
		}
		params := parseNormalizedParams(step.Params)
		if params == nil {
			continue
		}
		medicine += numericParam(params, "medicine")
		stone += numericParam(params, "stone")
	}
	return medicine, stone
}
