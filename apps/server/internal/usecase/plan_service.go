package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/plan"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/id"
)

type PlanService struct {
	repo              PlanRepository
	profiles          ProfileRepository
	runs              *RunService
	settings          SettingsRepository
	snapshots         RecognitionRepository
	clock             clock.Clock
	logger            *slog.Logger
	defaultClientType string
}

func NewPlanService(repo PlanRepository, profiles ProfileRepository, runs *RunService, settings SettingsRepository, snapshots RecognitionRepository, c clock.Clock, logger *slog.Logger, defaultClientType string) *PlanService {
	return &PlanService{
		repo: repo, profiles: profiles, runs: runs, settings: settings, snapshots: snapshots,
		clock: c, logger: logger, defaultClientType: defaultClientType,
	}
}

type PlanCreateInput struct {
	Name              string
	ProfileIDs        []string
	FailurePolicy     string
	Schedule          *plan.Schedule
	TimezoneProfileID *string
}

type PlanUpdateInput struct {
	Name              *string
	ProfileIDs        *[]string
	FailurePolicy     *string
	Schedule          *plan.Schedule
	TimezoneProfileID *string
}

type PlanExecuteInput struct {
	TokenID        string
	TokenRole      string
	IdempotencyKey string
}

func validateSchedule(input plan.Schedule) (plan.Schedule, *fault.Error) {
	check := func(values []string, field string) ([]string, *fault.Error) {
		out := make([]string, 0, len(values))
		seen := map[string]struct{}{}
		for _, value := range values {
			trimmed := strings.TrimSpace(value)
			if len(trimmed) != 5 || trimmed[2] != ':' {
				return nil, fault.Validation("/schedule/"+field, "validation.invalid_argument", "时间必须是 HH:mm")
			}
			hour := int(trimmed[0]-'0')*10 + int(trimmed[1]-'0')
			minute := int(trimmed[3]-'0')*10 + int(trimmed[4]-'0')
			for _, pos := range []int{0, 1, 3, 4} {
				if trimmed[pos] < '0' || trimmed[pos] > '9' {
					return nil, fault.Validation("/schedule/"+field, "validation.invalid_argument", "时间必须是 HH:mm")
				}
			}
			if hour > 23 || minute > 59 {
				return nil, fault.Validation("/schedule/"+field, "validation.invalid_argument", "时间必须是 HH:mm")
			}
			if _, dup := seen[trimmed]; dup {
				continue
			}
			seen[trimmed] = struct{}{}
			out = append(out, trimmed)
		}
		return out, nil
	}
	times, err := check(input.Times, "times")
	if err != nil {
		return plan.Schedule{}, err
	}
	paused, err := check(input.PausedTimes, "pausedTimes")
	if err != nil {
		return plan.Schedule{}, err
	}
	timesSet := map[string]struct{}{}
	for _, value := range times {
		timesSet[value] = struct{}{}
	}
	filteredPaused := make([]string, 0, len(paused))
	for _, value := range paused {
		if _, overlap := timesSet[value]; overlap {
			continue
		}
		filteredPaused = append(filteredPaused, value)
	}
	return plan.Schedule{Enabled: input.Enabled, Times: times, PausedTimes: filteredPaused}, nil
}

func (s *PlanService) normalizeProfileIDs(ctx context.Context, ids []string) ([]string, *fault.Error) {
	if len(ids) == 0 {
		return nil, fault.Validation("/profileIds", "validation.invalid_argument", "profileIds 至少包含一项")
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		normalized, idErr := profile.NormalizeID(raw)
		if idErr != nil {
			return nil, fault.Validation("/profileIds", "validation.invalid_argument", "profileIds 必须是 UUIDv4")
		}
		if _, dup := seen[normalized]; dup {
			return nil, fault.Validation("/profileIds", "validation.invalid_argument", "profileIds 不能重复")
		}
		if _, err := s.profiles.GetProfile(ctx, normalized); err != nil {
			return nil, fault.Validation("/profileIds", "validation.invalid_argument", "profileIds 引用了不存在的配置")
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	return out, nil
}

func (s *PlanService) validateTimezoneProfile(ctx context.Context, input *string) (*string, *fault.Error) {
	if input == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*input)
	if trimmed == "" {
		return nil, nil
	}
	normalized, idErr := profile.NormalizeID(trimmed)
	if idErr != nil {
		return nil, fault.Validation("/timezoneProfileId", "validation.invalid_argument", "timezoneProfileId 必须是 UUIDv4")
	}
	if _, err := s.profiles.GetProfile(ctx, normalized); err != nil {
		return nil, fault.Validation("/timezoneProfileId", "validation.invalid_argument", "timezoneProfileId 引用了不存在的配置")
	}
	return &normalized, nil
}

func (s *PlanService) planProfiles(ctx context.Context, ids []string) ([]profile.Profile, *fault.Error) {
	items := make([]profile.Profile, 0, len(ids))
	for _, profileID := range ids {
		item, err := s.profiles.GetProfile(ctx, profileID)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				continue
			}
			return nil, fault.Internal("读取计划引用的配置失败")
		}
		items = append(items, *item)
	}
	return items, nil
}

func (s *PlanService) withRevision(ctx context.Context, item plan.Plan) (PlanView, *fault.Error) {
	profiles, err := s.planProfiles(ctx, item.ProfileIDs)
	if err != nil {
		return PlanView{}, err
	}
	item.Revision = plan.ComputeRevision(item, profiles)
	return PlanViewFrom(item), nil
}

func (s *PlanService) List(ctx context.Context) ([]PlanView, *fault.Error) {
	items, err := s.repo.ListPlans(ctx)
	if err != nil {
		return nil, fault.Internal("读取计划列表失败")
	}
	views := make([]PlanView, 0, len(items))
	for _, item := range items {
		view, viewErr := s.withRevision(ctx, item)
		if viewErr != nil {
			return nil, viewErr
		}
		views = append(views, view)
	}
	return views, nil
}

func (s *PlanService) Get(ctx context.Context, planID string) (PlanView, *fault.Error) {
	item, err := s.repo.GetPlan(ctx, planID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return PlanView{}, fault.NotFound("plan.not_found", "计划不存在", "未找到指定计划")
		}
		return PlanView{}, fault.Internal("读取计划失败")
	}
	return s.withRevision(ctx, *item)
}

func (s *PlanService) Create(ctx context.Context, input PlanCreateInput) (PlanView, *fault.Error) {
	name, nameErr := plan.ValidateName(input.Name)
	if nameErr != nil {
		return PlanView{}, fault.BadRequest("validation.invalid_argument", "计划名称不合法", "name 长度必须在 1-64 之间")
	}
	profileIDs, idsErr := s.normalizeProfileIDs(ctx, input.ProfileIDs)
	if idsErr != nil {
		return PlanView{}, idsErr
	}
	timezone, tzErr := s.validateTimezoneProfile(ctx, input.TimezoneProfileID)
	if tzErr != nil {
		return PlanView{}, tzErr
	}
	failurePolicy := input.FailurePolicy
	if failurePolicy == "" {
		failurePolicy = "stop"
	}
	if failurePolicy != "stop" && failurePolicy != "continue" {
		return PlanView{}, fault.Validation("/failurePolicy", "validation.invalid_argument", "failurePolicy 必须是 stop 或 continue")
	}
	schedule := plan.Schedule{Enabled: false, Times: []string{}, PausedTimes: []string{}}
	if input.Schedule != nil {
		normalized, scheduleErr := validateSchedule(*input.Schedule)
		if scheduleErr != nil {
			return PlanView{}, scheduleErr
		}
		schedule = normalized
	}
	now := clock.NowMillis(s.clock)
	item := &plan.Plan{
		ID: id.NewV4(), Name: name, ProfileIDs: profileIDs,
		FailurePolicy: failurePolicy, TimezoneProfileID: timezone,
		Schedule: schedule, CreatedAtMs: now, UpdatedAtMs: now,
	}
	if err := s.repo.CreatePlan(ctx, item); err != nil {
		if errors.Is(err, ErrConflict) {
			return PlanView{}, fault.Conflict("plan.id_conflict", "计划标识冲突", "计划已存在")
		}
		return PlanView{}, fault.Internal("创建计划失败")
	}
	return s.withRevision(ctx, *item)
}

func (s *PlanService) Update(ctx context.Context, planID string, input PlanUpdateInput) (PlanView, *fault.Error) {
	existing, err := s.repo.GetPlan(ctx, planID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return PlanView{}, fault.NotFound("plan.not_found", "计划不存在", "未找到指定计划")
		}
		return PlanView{}, fault.Internal("读取计划失败")
	}
	updated := *existing
	if input.Name != nil {
		name, nameErr := plan.ValidateName(*input.Name)
		if nameErr != nil {
			return PlanView{}, fault.BadRequest("validation.invalid_argument", "计划名称不合法", "name 长度必须在 1-64 之间")
		}
		updated.Name = name
	}
	if input.ProfileIDs != nil {
		profileIDs, idsErr := s.normalizeProfileIDs(ctx, *input.ProfileIDs)
		if idsErr != nil {
			return PlanView{}, idsErr
		}
		updated.ProfileIDs = profileIDs
	}
	if input.FailurePolicy != nil {
		if *input.FailurePolicy != "stop" && *input.FailurePolicy != "continue" {
			return PlanView{}, fault.Validation("/failurePolicy", "validation.invalid_argument", "failurePolicy 必须是 stop 或 continue")
		}
		updated.FailurePolicy = *input.FailurePolicy
	}
	if input.TimezoneProfileID != nil {
		timezone, tzErr := s.validateTimezoneProfile(ctx, input.TimezoneProfileID)
		if tzErr != nil {
			return PlanView{}, tzErr
		}
		updated.TimezoneProfileID = timezone
	}
	var schedule *plan.Schedule
	if input.Schedule != nil {
		normalized, scheduleErr := validateSchedule(*input.Schedule)
		if scheduleErr != nil {
			return PlanView{}, scheduleErr
		}
		schedule = &normalized
	}
	updated.UpdatedAtMs = clock.NowMillis(s.clock)
	if err := s.repo.UpdatePlan(ctx, &updated); err != nil {
		if errors.Is(err, ErrNotFound) {
			return PlanView{}, fault.NotFound("plan.not_found", "计划不存在", "未找到指定计划")
		}
		return PlanView{}, fault.Internal("更新计划失败")
	}
	if schedule != nil {
		if err := s.repo.PutPlanSchedule(ctx, planID, *schedule); err != nil {
			return PlanView{}, fault.Internal("更新计划定时失败")
		}
		updated.Schedule = *schedule
	}
	return s.withRevision(ctx, updated)
}

func (s *PlanService) Delete(ctx context.Context, planID string) *fault.Error {
	if _, err := s.repo.GetPlan(ctx, planID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return fault.NotFound("plan.not_found", "计划不存在", "未找到指定计划")
		}
		return fault.Internal("读取计划失败")
	}
	inUse, err := s.repo.HasActiveRunForPlan(ctx, planID)
	if err != nil {
		return fault.Internal("检查计划占用失败")
	}
	if inUse {
		return fault.Conflict("plan.in_use", "计划正在使用", "存在引用该计划的非终态 Run")
	}
	if err := s.repo.DeletePlan(ctx, planID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return fault.NotFound("plan.not_found", "计划不存在", "未找到指定计划")
		}
		return fault.Internal("删除计划失败")
	}
	return nil
}

func (s *PlanService) GetSchedule(ctx context.Context, planID string) (ScheduleView, *fault.Error) {
	view, viewErr := s.Get(ctx, planID)
	if viewErr != nil {
		return ScheduleView{}, viewErr
	}
	return view.Schedule, nil
}

func (s *PlanService) PutSchedule(ctx context.Context, planID string, input plan.Schedule) (ScheduleView, *fault.Error) {
	item, err := s.repo.GetPlan(ctx, planID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ScheduleView{}, fault.NotFound("plan.not_found", "计划不存在", "未找到指定计划")
		}
		return ScheduleView{}, fault.Internal("读取计划失败")
	}
	normalized, scheduleErr := validateSchedule(input)
	if scheduleErr != nil {
		return ScheduleView{}, scheduleErr
	}
	if err := s.repo.PutPlanSchedule(ctx, planID, normalized); err != nil {
		if errors.Is(err, ErrNotFound) {
			return ScheduleView{}, fault.NotFound("plan.not_found", "计划不存在", "未找到指定计划")
		}
		return ScheduleView{}, fault.Internal("更新计划定时失败")
	}
	item.Schedule = normalized
	view, viewErr := s.withRevision(ctx, *item)
	if viewErr != nil {
		return ScheduleView{}, viewErr
	}
	return view.Schedule, nil
}

func (s *PlanService) Execute(ctx context.Context, planID string, input PlanExecuteInput) (CreateRunResult, *fault.Error) {
	if !idempotencyKeyPattern.MatchString(input.IdempotencyKey) {
		return CreateRunResult{}, fault.BadRequest("validation.invalid_argument", "幂等键不合法", "Idempotency-Key 必须为 1 至 128 位的可见标识")
	}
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
	scope := idempotencyScope(input.TokenID, "plans.execute", item.ID, item.Revision)
	if existing, found, lookupErr := s.repo.FindIdempotency(ctx, scope, input.IdempotencyKey); lookupErr == nil && found {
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
	deviceKey := deriveDeviceKey(profileItems[0].Connection.Address)
	if deviceKey == "" {
		deviceKey = "unknown-device"
	}
	planIDValue := item.ID
	profileIDValue := profileItems[0].ID
	result, createErr := s.runs.createFromSnapshot(ctx, createParams{
		tokenID: input.TokenID, idempotencyKey: input.IdempotencyKey, scope: scope,
		profileID: &profileIDValue, planID: &planIDValue, deviceKey: deviceKey,
		operationID: run.OperationRunDailyChain, snapshot: snapshot,
		trigger: map[string]any{"kind": "plan", "planId": item.ID, "planRevision": item.Revision, "tokenId": input.TokenID},
	})
	if createErr != nil {
		return CreateRunResult{}, createErr
	}
	return result, nil
}

var _ = json.Marshal
