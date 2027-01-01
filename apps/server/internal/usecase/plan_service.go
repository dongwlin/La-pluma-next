package usecase

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/plan"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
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
	scheduler         ScheduleSyncer
	data              *DataService
}

func NewPlanService(repo PlanRepository, profiles ProfileRepository, runs *RunService, settings SettingsRepository, snapshots RecognitionRepository, c clock.Clock, logger *slog.Logger, defaultClientType string) *PlanService {
	return &PlanService{
		repo: repo, profiles: profiles, runs: runs, settings: settings, snapshots: snapshots,
		clock: c, logger: logger, defaultClientType: defaultClientType,
	}
}

func (s *PlanService) SetScheduler(syncer ScheduleSyncer) {
	s.scheduler = syncer
}

func (s *PlanService) SetDataService(data *DataService) {
	s.data = data
}

type PlanCreateInput struct {
	Name              string
	ProfileIDs        []string
	FailurePolicy     string
	Schedule          *plan.Schedule
	TimezoneProfileID *string
}

type NullableStringPatch struct {
	Set   bool
	Value *string
}

type PlanUpdateInput struct {
	Name              *string
	ProfileIDs        *[]string
	FailurePolicy     *string
	Schedule          *plan.Schedule
	TimezoneProfileID NullableStringPatch
}

type PlanExecuteInput struct {
	TokenID                  string
	TokenRole                string
	IdempotencyKey           string
	AllowResourceConsumption bool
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
		failurePolicy = "continue"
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
	if s.scheduler != nil {
		s.scheduler.ReconcilePlan(ctx, item.ID)
	}
	return s.Get(ctx, item.ID)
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
	if input.TimezoneProfileID.Set {
		if input.TimezoneProfileID.Value == nil {
			updated.TimezoneProfileID = nil
		} else {
			timezone, tzErr := s.validateTimezoneProfile(ctx, input.TimezoneProfileID.Value)
			if tzErr != nil {
				return PlanView{}, tzErr
			}
			updated.TimezoneProfileID = timezone
		}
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
	if err := s.repo.UpdatePlanWithSchedule(ctx, &updated, schedule); err != nil {
		if errors.Is(err, ErrNotFound) {
			return PlanView{}, fault.NotFound("plan.not_found", "计划不存在", "未找到指定计划")
		}
		return PlanView{}, fault.Internal("更新计划失败")
	}
	if schedule != nil {
		updated.Schedule = *schedule
	}
	if s.scheduler != nil {
		s.scheduler.ReconcilePlan(ctx, planID)
	}
	return s.Get(ctx, planID)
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
	if s.scheduler != nil {
		s.scheduler.ReconcilePlan(ctx, planID)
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
	if s.scheduler != nil {
		s.scheduler.ReconcilePlan(ctx, planID)
	}
	return s.GetSchedule(ctx, planID)
}
