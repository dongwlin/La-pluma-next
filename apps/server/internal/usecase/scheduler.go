package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/plan"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
	"github.com/robfig/cron/v3"
)

type planRegistration struct {
	planID     string
	generation uint64
	times      []string
	timezone   string
	entries    []cron.EntryID
}

type Scheduler struct {
	plans             *PlanService
	repo              PlanRepository
	profiles          ProfileRepository
	clock             clock.Clock
	logger            *slog.Logger
	logs              *LogsService
	defaultClientType string

	cron          *cron.Cron
	reconcileMu   sync.Mutex
	mu            sync.Mutex
	closed        bool
	clockStarted  bool
	generation    uint64
	registrations map[string]*planRegistration
	admission     func() bool
	ctx           context.Context
	cancel        context.CancelFunc
}

func NewScheduler(plans *PlanService, repo PlanRepository, profiles ProfileRepository, c clock.Clock, logger *slog.Logger, logs *LogsService, defaultClientType string) *Scheduler {
	ctx, cancel := context.WithCancel(context.Background())
	return &Scheduler{
		plans: plans, repo: repo, profiles: profiles, clock: c, logger: logger, logs: logs,
		defaultClientType: defaultClientType, cron: cron.New(),
		registrations: map[string]*planRegistration{}, ctx: ctx, cancel: cancel,
	}
}

func (s *Scheduler) SetAdmissionGate(gate func() bool) {
	s.mu.Lock()
	s.admission = gate
	s.mu.Unlock()
}

func (s *Scheduler) StartClock() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.clockStarted {
		return
	}
	s.clockStarted = true
	s.cron.Start()
}

func (s *Scheduler) Close(ctx context.Context) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	s.mu.Unlock()
	stopCtx := s.cron.Stop()
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case <-stopCtx.Done():
	case <-ctx.Done():
	}
	s.cancel()
}

func (s *Scheduler) SyncAll(ctx context.Context) {
	items, err := s.repo.ListPlans(ctx)
	if err != nil {
		s.logError("scheduler list plans failed", "error", err.Error())
		return
	}
	active := make(map[string]struct{}, len(items))
	for _, item := range items {
		active[item.ID] = struct{}{}
		s.ReconcilePlan(ctx, item.ID)
	}
	s.reconcileMu.Lock()
	defer s.reconcileMu.Unlock()
	s.mu.Lock()
	stale := make([]string, 0)
	for planID := range s.registrations {
		if _, ok := active[planID]; !ok {
			stale = append(stale, planID)
		}
	}
	s.mu.Unlock()
	for _, planID := range stale {
		s.removeRegistration(planID)
	}
}

func (s *Scheduler) ReconcilePlan(ctx context.Context, planID string) {
	s.reconcileMu.Lock()
	defer s.reconcileMu.Unlock()
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return
	}
	item, err := s.repo.GetPlan(ctx, planID)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			s.logError("scheduler read plan failed", "planId", planID, "error", err.Error())
			return
		}
		s.removeRegistration(planID)
		return
	}
	schedule := plan.NormalizeSchedule(item.Schedule)
	if !schedule.Enabled || len(schedule.Times) == 0 {
		s.removeRegistration(planID)
		if schedule.Enabled {
			s.setRegistrationStatus(ctx, planID, nil, ptrString("计划已启用定时但未设置执行时间"))
		} else {
			s.setRegistrationStatus(ctx, planID, nil, nil)
		}
		return
	}
	timezone, timezoneErr := s.resolveTimezone(ctx, *item)
	if timezoneErr != nil {
		s.removeRegistration(planID)
		s.setRegistrationStatus(ctx, planID, nil, ptrString(timezoneErr.Error()))
		s.logError("scheduler resolve timezone failed", "planId", planID, "error", timezoneErr.Error())
		return
	}
	s.mu.Lock()
	s.generation++
	reg := &planRegistration{planID: planID, generation: s.generation, timezone: timezone}
	s.mu.Unlock()
	added := make([]cron.EntryID, 0, len(schedule.Times))
	failures := make([]string, 0)
	registeredTimes := make([]string, 0, len(schedule.Times))
	for _, timePoint := range schedule.Times {
		hour, minute, ok := parseScheduleClock(timePoint)
		if !ok {
			failures = append(failures, timePoint+": 时间格式无效")
			continue
		}
		expression := fmt.Sprintf("CRON_TZ=%s %d %d * * *", timezone, minute, hour)
		entryID, addErr := s.cron.AddFunc(expression, func() {
			s.trigger(reg, timePoint)
		})
		if addErr != nil {
			failures = append(failures, timePoint+": "+addErr.Error())
			continue
		}
		added = append(added, entryID)
		registeredTimes = append(registeredTimes, timePoint)
		s.logInfo("scheduled plan registered", "planId", planID, "time", timePoint, "timezone", timezone)
	}
	if len(added) == 0 {
		message := "没有成功设置任何定时任务"
		if len(failures) > 0 {
			message += ": " + strings.Join(failures, "; ")
		}
		s.setRegistrationStatus(ctx, planID, item.Schedule.RegisteredAtMs, ptrString(message))
		s.logError("scheduler register plan failed", "planId", planID, "error", message)
		return
	}
	reg.times = registeredTimes
	reg.entries = added
	s.mu.Lock()
	previous := s.registrations[planID]
	s.registrations[planID] = reg
	s.mu.Unlock()
	if previous != nil && previous != reg {
		for _, entryID := range previous.entries {
			s.cron.Remove(entryID)
		}
	}
	now := clock.NowMillis(s.clock)
	var lastErr *string
	if len(failures) > 0 {
		lastErr = ptrString("部分时间点注册失败: " + strings.Join(failures, "; "))
	}
	s.setRegistrationStatus(ctx, planID, &now, lastErr)
}

func planReferencesProfile(item plan.Plan, profileID string) bool {
	trimmed := strings.TrimSpace(profileID)
	if trimmed == "" {
		return false
	}
	for _, id := range item.ProfileIDs {
		if id == trimmed {
			return true
		}
	}
	return item.TimezoneProfileID != nil && strings.TrimSpace(*item.TimezoneProfileID) == trimmed
}

func (s *Scheduler) ReconcileProfile(ctx context.Context, profileID string) (bool, bool, string) {
	items, err := s.repo.ListPlans(ctx)
	if err != nil {
		return false, true, ""
	}
	attempted := false
	failures := make([]string, 0)
	for _, item := range items {
		if !planReferencesProfile(item, profileID) {
			continue
		}
		schedule := plan.NormalizeSchedule(item.Schedule)
		if !schedule.Enabled || len(schedule.Times) == 0 {
			continue
		}
		attempted = true
		s.ReconcilePlan(ctx, item.ID)
		updated, getErr := s.repo.GetPlan(ctx, item.ID)
		if getErr != nil {
			failures = append(failures, "读取计划失败")
			continue
		}
		if updated.Schedule.LastError != nil && strings.TrimSpace(*updated.Schedule.LastError) != "" {
			failures = append(failures, strings.TrimSpace(*updated.Schedule.LastError))
		}
	}
	if !attempted {
		return false, true, ""
	}
	if len(failures) > 0 {
		return true, false, strings.Join(failures, "; ")
	}
	return true, true, ""
}

func (s *Scheduler) removeRegistration(planID string) {
	s.mu.Lock()
	previous := s.registrations[planID]
	delete(s.registrations, planID)
	s.mu.Unlock()
	if previous == nil {
		return
	}
	for _, entryID := range previous.entries {
		s.cron.Remove(entryID)
	}
}

func (s *Scheduler) setRegistrationStatus(ctx context.Context, planID string, registeredAtMs *int64, lastError *string) {
	if err := s.repo.UpdatePlanScheduleRegistration(ctx, planID, registeredAtMs, lastError); err != nil {
		if !errors.Is(err, ErrNotFound) {
			s.logError("scheduler update status failed", "planId", planID, "error", err.Error())
		}
	}
}

func (s *Scheduler) resolveTimezone(ctx context.Context, item plan.Plan) (string, error) {
	timezoneProfileID := ""
	if item.TimezoneProfileID != nil && strings.TrimSpace(*item.TimezoneProfileID) != "" {
		timezoneProfileID = strings.TrimSpace(*item.TimezoneProfileID)
	} else if len(item.ProfileIDs) > 0 {
		timezoneProfileID = item.ProfileIDs[0]
	}
	if timezoneProfileID == "" {
		return "", errors.New("计划没有可用的配置")
	}
	itemProfile, err := s.profiles.GetProfile(ctx, timezoneProfileID)
	if err != nil {
		return "", errors.New("计划引用的配置不存在")
	}
	clientType := itemProfile.Connection.ClientTypeOrDefault(s.defaultClientType)
	timezone := profile.ZoneForClientType(clientType)
	if _, err := time.LoadLocation(timezone); err != nil {
		return "", fmt.Errorf("无法解析计划时区 %q: %w", timezone, err)
	}
	return timezone, nil
}

func (s *Scheduler) trigger(reg *planRegistration, timePoint string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			s.logError("scheduler trigger panic", "planId", reg.planID, "panic", fmt.Sprint(recovered))
		}
	}()
	s.mu.Lock()
	current := s.registrations[reg.planID]
	closed := s.closed
	admission := s.admission
	s.mu.Unlock()
	if closed || current != reg {
		return
	}
	if admission != nil && !admission() {
		s.appendScheduleLog("warn", reg.planID, timePoint, "scheduled plan trigger skipped", map[string]any{
			"reason": "device_not_ready",
		})
		return
	}
	location, err := time.LoadLocation(reg.timezone)
	if err != nil {
		location = time.UTC
	}
	slot := s.clock.Now().In(location).Format("2006-01-02T15:04")
	result, triggerErr := s.plans.ExecuteScheduled(s.ctx, reg.planID, slot, reg.timezone)
	if triggerErr != nil {
		s.appendScheduleLog("error", reg.planID, timePoint, "scheduled plan trigger failed", map[string]any{
			"slot": slot, "code": triggerErr.Code, "message": triggerErr.Detail, "error": triggerErr.Title,
		})
		return
	}
	runID := ""
	if result.Run != nil {
		runID = result.Run.ID
	}
	message := "scheduled plan triggered"
	level := "info"
	if result.Replayed {
		message = "scheduled plan already triggered"
	}
	s.appendScheduleLog(level, reg.planID, timePoint, message, map[string]any{
		"slot": slot, "runId": runID, "replayed": result.Replayed, "timezone": reg.timezone,
	})
}

func (s *Scheduler) appendScheduleLog(level, planID, timePoint, message string, fields map[string]any) {
	merged := map[string]any{"planId": planID, "time": timePoint}
	for key, value := range fields {
		merged[key] = value
	}
	if s.logs != nil {
		tone := logging.ToneInfo
		switch level {
		case "error":
			tone = logging.ToneError
		case "warn":
			tone = logging.ToneWarn
		}
		summary := message
		switch message {
		case "scheduled plan trigger skipped":
			summary = "定时计划触发已跳过（设备未就绪）"
		case "scheduled plan trigger failed":
			summary = "定时计划触发失败"
		case "scheduled plan triggered":
			summary = "定时计划已触发"
		case "scheduled plan already triggered":
			summary = "定时计划已触发过（幂等跳过）"
		}
		raw := ""
		if level == "error" {
			if errText, ok := fields["error"].(string); ok && errText != "" {
				raw = errText
			}
		}
		s.logs.Append(logging.Record{
			Ts: clock.NowMillis(s.clock), Level: level, Visibility: logging.VisibilityUser,
			Source: "system", Kind: "system", Tone: tone,
			Summary: summary, Data: merged, Raw: raw,
		})
	}
	if s.logger != nil {
		switch level {
		case "error":
			s.logger.Error(message, "planId", planID, "time", timePoint, "fields", merged)
		case "warn":
			s.logger.Warn(message, "planId", planID, "time", timePoint, "fields", merged)
		default:
			s.logger.Info(message, "planId", planID, "time", timePoint, "fields", merged)
		}
	}
}

func (s *Scheduler) logInfo(message string, args ...any) {
	if s.logger != nil {
		s.logger.Info(message, args...)
	}
}

func (s *Scheduler) logError(message string, args ...any) {
	if s.logger != nil {
		s.logger.Error(message, args...)
	}
}

func parseScheduleClock(value string) (int, int, bool) {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) != 5 || trimmed[2] != ':' {
		return 0, 0, false
	}
	for _, index := range []int{0, 1, 3, 4} {
		if trimmed[index] < '0' || trimmed[index] > '9' {
			return 0, 0, false
		}
	}
	hour := int(trimmed[0]-'0')*10 + int(trimmed[1]-'0')
	minute := int(trimmed[3]-'0')*10 + int(trimmed[4]-'0')
	if hour > 23 || minute > 59 {
		return 0, 0, false
	}
	return hour, minute, true
}

func ptrString(value string) *string {
	return &value
}

func (s *Scheduler) ReconcileAll(ctx context.Context) {
	s.SyncAll(ctx)
}
