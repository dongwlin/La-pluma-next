package usecase

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/id"
)

type maintenanceJobState struct {
	job             MaintenanceJobView
	auto            bool
	coreInput       CoreUpdateInput
	resourceConfig  map[string]any
	ctx             context.Context
	cancel          context.CancelFunc
	cancelRequested bool
	irreversible    bool
}

func (s *MaintenanceService) startJob(kind, trigger, channel, version, sha string, coreInput CoreUpdateInput, resourceConfig map[string]any) (MaintenanceJobView, *fault.Error) {
	if trigger != "auto" && s.runs != nil {
		items, _, runErr := s.runs.ListRuns(context.Background(), RunListFilter{Active: true, Limit: 1})
		if runErr == nil && len(items) > 0 {
			conflict := fault.Conflict("maintenance.active_run", "存在活动 Run", "请先停止或等待活动 Run 结束后再更新")
			conflict.Retryable = true
			return MaintenanceJobView{}, conflict
		}
	}
	s.mu.Lock()
	if s.active != nil {
		s.mu.Unlock()
		conflict := fault.Conflict("maintenance.update_in_progress", "已有更新任务进行中", "同一时刻只能运行一个更新任务")
		conflict.Retryable = true
		return MaintenanceJobView{}, conflict
	}
	base := s.ctx
	if base == nil {
		base = context.Background()
	}
	jobCtx, jobCancel := context.WithCancel(base)
	now := clock.NowMillis(s.clock)
	job := MaintenanceJobView{
		ID: id.NewV4(), Kind: kind, Trigger: trigger, Stage: MaintenanceStageQueued,
		Channel: channel, Version: version, SHA256: sha,
		StartedAt: isoMillis(now), UpdatedAt: isoMillis(now),
	}
	if pointer, ok := readActivePointer(s.dataDir, pointerFileForKind(kind)); ok {
		job.PreviousVersion = pointer.Version
	}
	state := &maintenanceJobState{
		job: job, auto: trigger == "auto", coreInput: coreInput, resourceConfig: resourceConfig,
		ctx: jobCtx, cancel: jobCancel,
	}
	s.active = state
	s.wg.Add(1)
	s.mu.Unlock()
	if err := s.persistJob(job); err != nil {
		s.mu.Lock()
		if s.active == state {
			s.active = nil
		}
		s.mu.Unlock()
		jobCancel()
		s.wg.Done()
		return MaintenanceJobView{}, fault.Internal("保存维护任务状态失败")
	}
	go func() {
		defer s.wg.Done()
		defer jobCancel()
		s.runJob(state)
	}()
	return job, nil
}

func (s *MaintenanceService) persistJob(job MaintenanceJobView) error {
	return s.mutateMaintenance(context.Background(), func(document map[string]any) {
		document["lastJob"] = jobMap(job)
	})
}

func (s *MaintenanceService) updateJob(jobID string, mutate func(*MaintenanceJobView)) MaintenanceJobView {
	s.mu.Lock()
	if s.active == nil || s.active.job.ID != jobID {
		s.mu.Unlock()
		return MaintenanceJobView{}
	}
	if mutate != nil {
		mutate(&s.active.job)
	}
	s.active.job.UpdatedAt = isoMillis(clock.NowMillis(s.clock))
	view := s.active.job
	view = *cloneJobView(view)
	s.mu.Unlock()
	_ = s.persistJob(view)
	return view
}

func (s *MaintenanceService) updateProgress(jobID string, percent int) {
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	s.mu.Lock()
	if s.active != nil && s.active.job.ID == jobID &&
		(s.active.job.Stage == MaintenanceStageDownloading || s.active.job.Stage == MaintenanceStageExtracting) {
		s.active.job.ProgressPercent = percent
	}
	s.mu.Unlock()
}

func (s *MaintenanceService) beginSwitch(jobID string) bool {
	s.mu.Lock()
	if s.active == nil || s.active.job.ID != jobID {
		s.mu.Unlock()
		return false
	}
	state := s.active
	if state.irreversible || state.cancelRequested || (state.ctx != nil && state.ctx.Err() != nil) {
		s.mu.Unlock()
		return false
	}
	state.irreversible = true
	state.job.Stage = MaintenanceStageSwitching
	state.job.ProgressPercent = 0
	state.job.UpdatedAt = isoMillis(clock.NowMillis(s.clock))
	view := *cloneJobView(state.job)
	s.mu.Unlock()
	_ = s.persistJob(view)
	return true
}

func (s *MaintenanceService) CancelJob(jobID string) (MaintenanceJobView, *fault.Error) {
	requestID := strings.TrimSpace(jobID)
	s.mu.Lock()
	if s.active == nil {
		s.mu.Unlock()
		return MaintenanceJobView{}, fault.Conflict("maintenance.no_active_job", "没有进行中的更新任务", "当前没有可取消的维护任务")
	}
	state := s.active
	if requestID != "" && requestID != state.job.ID {
		s.mu.Unlock()
		return MaintenanceJobView{}, fault.Conflict("maintenance.job_mismatch", "维护任务不匹配", "指定的任务与当前进行中的维护任务不一致")
	}
	state.cancelRequested = true
	if maintenanceStageCancelable(state.job.Stage) && state.cancel != nil {
		state.cancel()
	}
	view := *cloneJobView(state.job)
	s.mu.Unlock()
	return view, nil
}

func (s *MaintenanceService) finishJob(jobID string, stage string, jobErr *MaintenanceJobError) {
	s.mu.Lock()
	if s.active == nil || s.active.job.ID != jobID {
		s.mu.Unlock()
		return
	}
	state := s.active
	if !state.irreversible && (state.cancelRequested || (state.ctx != nil && state.ctx.Err() != nil)) {
		stage = MaintenanceStageCanceled
		jobErr = nil
	}
	s.active = nil
	cancel := state.cancel
	now := isoMillis(clock.NowMillis(s.clock))
	state.job.Stage = stage
	state.job.ProgressPercent = 0
	state.job.UpdatedAt = now
	state.job.FinishedAt = now
	state.job.Error = jobErr
	view := *cloneJobView(state.job)
	autoJob := state.auto
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	warnOnFailure := false
	_ = s.mutateMaintenance(context.Background(), func(document map[string]any) {
		document["lastJob"] = jobMap(view)
		settings, _ := document["autoUpdate"].(map[string]any)
		if settings == nil {
			settings = map[string]any{
				"enabled": false, "updateCore": true, "updateResource": false, "warnOnFailure": false,
			}
			document["autoUpdate"] = settings
		}
		if flag, ok := settings["warnOnFailure"].(bool); ok {
			warnOnFailure = flag
		}
		if autoJob {
			if jobErr != nil {
				settings["lastError"] = jobErr.Message
				settings["lastErrorAt"] = now
			} else {
				settings["lastError"] = ""
			}
		}
	})
	if s.logger != nil {
		if stage == MaintenanceStageFailed {
			s.logger.Warn("maintenance job failed", "jobId", jobID, "kind", view.Kind, "stage", stage)
		} else {
			s.logger.Info("maintenance job finished", "jobId", jobID, "kind", view.Kind, "stage", stage)
		}
	}
	if stage == MaintenanceStageFailed && warnOnFailure {
		s.dispatchMaintenanceFailure(view)
	}
}

func cloneJobView(job MaintenanceJobView) *MaintenanceJobView {
	copied := job
	if job.Error != nil {
		value := *job.Error
		copied.Error = &value
	}
	return &copied
}

func jobMap(job MaintenanceJobView) map[string]any {
	data, _ := json.Marshal(job)
	var result map[string]any
	_ = json.Unmarshal(data, &result)
	return result
}

func decodeMapInto(source map[string]any, target any) error {
	data, err := json.Marshal(source)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}
