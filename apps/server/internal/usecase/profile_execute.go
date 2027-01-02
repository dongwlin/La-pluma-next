package usecase

import (
	"context"
	"errors"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

func (s *PlanService) ExecuteProfileTaskFlow(ctx context.Context, profileID string, input PlanExecuteInput) (CreateRunResult, *fault.Error) {
	if !idempotencyKeyPattern.MatchString(input.IdempotencyKey) {
		return CreateRunResult{}, fault.BadRequest("validation.invalid_argument", "幂等键不合法", "Idempotency-Key 必须为 1 至 128 位的可见标识")
	}
	normalized, idErr := profile.NormalizeID(profileID)
	if idErr != nil {
		return CreateRunResult{}, idErr
	}
	item, err := s.profiles.GetProfile(ctx, normalized)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return CreateRunResult{}, fault.NotFound("profile.not_found", "配置不存在", "未找到指定执行配置")
		}
		return CreateRunResult{}, fault.Internal("读取配置失败")
	}
	now := s.clock.Now()
	marks, marksErr := s.loadMarks(ctx)
	if marksErr != nil {
		return CreateRunResult{}, fault.Internal("读取每日任务标记失败")
	}
	steps, compileErr := s.compileProfileTaskFlow(ctx, *item, now, marks)
	if compileErr != nil {
		return CreateRunResult{}, compileErr
	}
	for index := range steps {
		steps[index].Index = index
	}
	connectionValue := item.Connection
	snapshot := RunInputSnapshot{
		ProfileID: item.ID, ProfileName: item.Name,
		Steps: steps, OnFailure: "continue",
		AllowResourceConsumption: input.AllowResourceConsumption,
		Connection:               &connectionValue,
		InstanceOptions:          item.InstanceOptions,
		TokenID:                  input.TokenID,
		TokenRole:                input.TokenRole,
	}
	medicine, stone := planResourceConsumption(snapshot)
	if medicine > 0 || stone > 0 {
		if input.TokenRole != "admin" {
			return CreateRunResult{}, fault.Forbidden("auth.forbidden", "权限不足", "配置包含资源消耗步骤，需要 admin token")
		}
	}
	deviceKey := s.runs.connectionDeviceKey(item.Connection)
	if deviceKey == "" {
		deviceKey = "unknown-device"
	}
	profileIDValue := item.ID
	result, createErr := s.runs.createFromSnapshot(ctx, createParams{
		tokenID: input.TokenID, idempotencyKey: input.IdempotencyKey,
		scope:     idempotencyScope(input.TokenID, "profiles.execute", item.ID),
		profileID: &profileIDValue, planID: nil, deviceKey: deviceKey,
		operationID: run.OperationRunDailyFlow, snapshot: snapshot,
		trigger: map[string]any{"kind": "profile", "profileId": item.ID, "tokenId": input.TokenID},
	})
	if createErr != nil {
		return CreateRunResult{}, createErr
	}
	if (medicine > 0 || stone > 0) && result.Run != nil {
		s.runs.appendLog(ctx, logging.Record{
			Ts: clock.NowMillis(s.clock), Level: "warn", Visibility: logging.VisibilityUser,
			Source: "run", Kind: "milestone", Tone: logging.ToneWarn, RunID: result.Run.ID,
			Summary: "已授权消耗理智药/源石", Data: map[string]any{
				"profileId": item.ID, "medicine": medicine, "stone": stone, "tokenId": input.TokenID,
			},
		})
	}
	return result, nil
}
