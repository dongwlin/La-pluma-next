package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/id"
)

var maintenanceVersionPattern = regexp.MustCompile(`^[vV]?[0-9A-Za-z][0-9A-Za-z._+-]*$`)

type MaintenanceOptions struct {
	DataDir          string
	CoreDir          string
	ResourceDir      string
	BaseResourceDir  string
	ResourceExplicit bool
	UpdateInterval   time.Duration
	Defaults         map[string]string
}

type maintenanceJobState struct {
	job            MaintenanceJobView
	auto           bool
	coreInput      CoreUpdateInput
	resourceConfig map[string]any
}

type MaintenanceService struct {
	store            SettingsRepository
	runs             RunRepository
	port             MaintenancePort
	clock            clock.Clock
	logger           *slog.Logger
	dataDir          string
	coreDir          string
	resourceDir      string
	baseResourceDir  string
	resourceExplicit bool
	updateInterval   time.Duration
	reloader         MaintenanceReloader

	mu          sync.Mutex
	active      *maintenanceJobState
	ctx         context.Context
	cancel      context.CancelFunc
	wg          sync.WaitGroup
	autoStarted bool
}

func NewMaintenanceService(store SettingsRepository, port MaintenancePort, c clock.Clock, logger *slog.Logger, opts MaintenanceOptions) *MaintenanceService {
	interval := opts.UpdateInterval
	if interval <= 0 {
		interval = 6 * time.Hour
	}
	return &MaintenanceService{
		store: store, port: port, clock: c, logger: logger,
		dataDir: opts.DataDir, coreDir: opts.CoreDir, resourceDir: opts.ResourceDir,
		baseResourceDir: opts.BaseResourceDir, resourceExplicit: opts.ResourceExplicit, updateInterval: interval,
	}
}

func (s *MaintenanceService) SetReloader(reloader MaintenanceReloader) {
	s.mu.Lock()
	s.reloader = reloader
	s.mu.Unlock()
}

func (s *MaintenanceService) SetRuntimeDirs(coreDir, resourceDir string) {
	s.mu.Lock()
	s.coreDir = coreDir
	s.resourceDir = resourceDir
	s.mu.Unlock()
}

func (s *MaintenanceService) runtimeDirs() (string, string, string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.coreDir, s.resourceDir, s.baseResourceDir, s.resourceExplicit
}

func (s *MaintenanceService) SetRunRepository(runs RunRepository) {
	s.runs = runs
}

func (s *MaintenanceService) Init(ctx context.Context) *fault.Error {
	s.mu.Lock()
	if s.ctx == nil {
		s.ctx, s.cancel = context.WithCancel(ctx)
	}
	startAuto := !s.autoStarted
	s.autoStarted = true
	s.mu.Unlock()
	s.recoverStartup(ctx)
	if startAuto {
		s.startAutoUpdateLoop()
	}
	return nil
}

func (s *MaintenanceService) Shutdown(ctx context.Context) {
	s.mu.Lock()
	cancel := s.cancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func (s *MaintenanceService) serviceContext() context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx != nil {
		return s.ctx
	}
	return context.Background()
}

func (s *MaintenanceService) recoverStartup(ctx context.Context) {
	document, revision, found, err := s.maintenanceDocument(ctx)
	if err != nil || !found {
		return
	}
	raw, ok := document["lastJob"].(map[string]any)
	if !ok || raw == nil {
		return
	}
	var job MaintenanceJobView
	if decodeErr := decodeMapInto(raw, &job); decodeErr != nil || job.ID == "" {
		return
	}
	now := clock.NowMillis(s.clock)
	switch {
	case job.Stage == MaintenanceStageReloading:
		if s.reloadCommitted(job) {
			job.Stage = MaintenanceStageSucceeded
			job.Error = nil
			job.UpdatedAt = isoMillis(now)
			job.FinishedAt = isoMillis(now)
			document["lastJob"] = jobMap(job)
			if s.writeMaintenanceDocument(ctx, document, revision, found) && s.logger != nil {
				s.logger.Info("maintenance job completed after reload", "jobId", job.ID, "version", job.Version)
			}
			break
		}
		job.Stage = MaintenanceStageFailed
		job.Error = &MaintenanceJobError{Code: "maintenance.interrupted", Message: "更新任务在完成前被中断，未自动重试"}
		job.UpdatedAt = isoMillis(now)
		job.FinishedAt = isoMillis(now)
		document["lastJob"] = jobMap(job)
		if s.writeMaintenanceDocument(ctx, document, revision, found) && s.logger != nil {
			s.logger.Warn("recovered interrupted maintenance job as failed", "jobId", job.ID, "previousStage", job.Stage)
		}
	case maintenanceStageInProgress(job.Stage):
		job.Stage = MaintenanceStageFailed
		job.Error = &MaintenanceJobError{Code: "maintenance.interrupted", Message: "更新任务在完成前被中断，未自动重试"}
		job.UpdatedAt = isoMillis(now)
		job.FinishedAt = isoMillis(now)
		document["lastJob"] = jobMap(job)
		if s.writeMaintenanceDocument(ctx, document, revision, found) && s.logger != nil {
			s.logger.Warn("recovered interrupted maintenance job as failed", "jobId", job.ID, "previousStage", job.Stage)
		}
	case job.Stage == MaintenanceStageRestarting:
		job.Stage = MaintenanceStageSucceeded
		job.Error = nil
		job.UpdatedAt = isoMillis(now)
		job.FinishedAt = isoMillis(now)
		document["lastJob"] = jobMap(job)
		if s.writeMaintenanceDocument(ctx, document, revision, found) && s.logger != nil {
			s.logger.Info("maintenance job completed after restart", "jobId", job.ID, "version", job.Version)
		}
	}
}

func (s *MaintenanceService) reloadCommitted(job MaintenanceJobView) bool {
	if strings.TrimSpace(job.Version) == "" {
		return false
	}
	pointer, ok := readActivePointer(s.dataDir, pointerFileForKind(job.Kind))
	if !ok || pointer.Version != job.Version {
		return false
	}
	return job.SHA256 == "" || strings.EqualFold(pointer.SHA256, job.SHA256)
}

func (s *MaintenanceService) maintenanceDocument(ctx context.Context) (map[string]any, int64, bool, *fault.Error) {
	record, found, err := s.store.GetSetting(ctx, "maintenance")
	if err != nil {
		return nil, 0, false, fault.Internal("读取维护配置失败")
	}
	if !found {
		return DefaultMaintenanceDocument(), 0, false, nil
	}
	var raw map[string]any
	if decodeErr := json.Unmarshal(record.DocumentJSON, &raw); decodeErr != nil || raw == nil {
		return nil, 0, true, fault.Internal("维护配置损坏")
	}
	normalized, normalizeErr := NormalizeMaintenanceDocument(raw)
	if normalizeErr != nil {
		return nil, 0, true, fault.Internal("维护配置损坏")
	}
	return normalized, record.Revision, true, nil
}

func (s *MaintenanceService) writeMaintenanceDocument(ctx context.Context, document map[string]any, revision int64, found bool) bool {
	encoded, err := json.Marshal(document)
	if err != nil {
		return false
	}
	var expected *int64
	if found {
		value := revision
		expected = &value
	}
	_, err = s.store.PutSetting(ctx, "maintenance", encoded, expected, clock.NowMillis(s.clock))
	if err != nil && s.logger != nil {
		s.logger.Warn("persist maintenance settings failed", "error", err.Error())
	}
	return err == nil
}

func (s *MaintenanceService) mutateMaintenance(ctx context.Context, mutate func(map[string]any)) error {
	for attempt := 0; attempt < 4; attempt++ {
		document, revision, found, docErr := s.maintenanceDocument(ctx)
		if docErr != nil {
			return docErr
		}
		mutate(document)
		normalized, normalizeErr := NormalizeMaintenanceDocument(document)
		if normalizeErr != nil {
			return normalizeErr
		}
		encoded, err := json.Marshal(normalized)
		if err != nil {
			return err
		}
		var expected *int64
		if found {
			value := revision
			expected = &value
		}
		_, putErr := s.store.PutSetting(ctx, "maintenance", encoded, expected, clock.NowMillis(s.clock))
		if errors.Is(putErr, ErrRevisionConflict) {
			continue
		}
		return putErr
	}
	return ErrRevisionConflict
}

func (s *MaintenanceService) Diagnostics(ctx context.Context) (MaintenanceDiagnostics, *fault.Error) {
	document, _, _, err := s.maintenanceDocument(ctx)
	if err != nil {
		return MaintenanceDiagnostics{}, err
	}
	diagnostics := MaintenanceDiagnostics{LastJob: nil}
	s.mu.Lock()
	if s.active != nil {
		job := s.active.job
		diagnostics.LastJob = cloneJobView(job)
		diagnostics.Active = true
	}
	s.mu.Unlock()
	if diagnostics.LastJob == nil {
		if raw, ok := document["lastJob"].(map[string]any); ok && raw != nil {
			var job MaintenanceJobView
			if decodeErr := decodeMapInto(raw, &job); decodeErr == nil && job.ID != "" {
				diagnostics.LastJob = &job
			}
		}
	}
	if pointer, ok := readActivePointer(s.dataDir, coreActivePointerFile); ok {
		diagnostics.CoreActive = &pointer
	}
	if pointer, ok := readActivePointer(s.dataDir, resourceActivePointerFile); ok {
		diagnostics.ResourceActive = &pointer
	}
	return diagnostics, nil
}

func (s *MaintenanceService) StartCoreUpdate(ctx context.Context, input CoreUpdateInput) (MaintenanceJobView, *fault.Error) {
	document, _, _, docErr := s.maintenanceDocument(ctx)
	if docErr != nil {
		return MaintenanceJobView{}, docErr
	}
	channel := strings.ToLower(strings.TrimSpace(input.Channel))
	if channel == "" {
		channel, _ = document["coreChannel"].(string)
	}
	if channel == "" {
		channel = "stable"
	}
	if channel != "stable" && channel != "beta" && channel != "alpha" {
		return MaintenanceJobView{}, fault.Validation("/channel", "validation.invalid_argument", "channel 必须是 stable、beta 或 alpha")
	}
	version := strings.TrimSpace(input.Version)
	if version != "" {
		if !maintenanceVersionPattern.MatchString(version) {
			return MaintenanceJobView{}, fault.Validation("/version", "validation.invalid_argument", "version 格式不合法")
		}
		version = strings.TrimPrefix(strings.TrimPrefix(version, "v"), "V")
	}
	sha, shaErr := validateMaintenanceSHA(input.SHA256)
	if shaErr != nil {
		return MaintenanceJobView{}, shaErr
	}
	return s.startJob("core", "manual", channel, version, sha, CoreUpdateInput{Channel: channel, Version: version, SHA256: sha}, nil)
}

func (s *MaintenanceService) StartResourceUpdate(ctx context.Context, input ResourceUpdateInput) (MaintenanceJobView, *fault.Error) {
	sha, shaErr := validateMaintenanceSHA(input.SHA256)
	if shaErr != nil {
		return MaintenanceJobView{}, shaErr
	}
	document, _, _, docErr := s.maintenanceDocument(ctx)
	if docErr != nil {
		return MaintenanceJobView{}, docErr
	}
	sourceConfig, _ := document["resourceSource"].(map[string]any)
	return s.startJob("resource", "manual", "", "", sha, CoreUpdateInput{}, cloneNotificationMap(sourceConfig))
}

func validateMaintenanceSHA(value string) (string, *fault.Error) {
	trimmed := strings.ToLower(strings.TrimSpace(value))
	if trimmed == "" {
		return "", nil
	}
	if len(trimmed) != 64 {
		return "", fault.Validation("/sha256", "validation.invalid_argument", "sha256 必须是 64 位十六进制字符串")
	}
	for _, ch := range trimmed {
		if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') {
			return "", fault.Validation("/sha256", "validation.invalid_argument", "sha256 必须是 64 位十六进制字符串")
		}
	}
	return trimmed, nil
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
	now := clock.NowMillis(s.clock)
	job := MaintenanceJobView{
		ID: id.NewV4(), Kind: kind, Trigger: trigger, Stage: MaintenanceStageQueued,
		Channel: channel, Version: version, SHA256: sha,
		StartedAt: isoMillis(now), UpdatedAt: isoMillis(now),
	}
	if pointer, ok := readActivePointer(s.dataDir, pointerFileForKind(kind)); ok {
		job.PreviousVersion = pointer.Version
	}
	state := &maintenanceJobState{job: job, auto: trigger == "auto", coreInput: coreInput, resourceConfig: resourceConfig}
	s.active = state
	s.wg.Add(1)
	s.mu.Unlock()
	if err := s.persistJob(job); err != nil {
		s.mu.Lock()
		if s.active == state {
			s.active = nil
		}
		s.mu.Unlock()
		s.wg.Done()
		return MaintenanceJobView{}, fault.Internal("保存维护任务状态失败")
	}
	go func() {
		defer s.wg.Done()
		s.runJob(state)
	}()
	return job, nil
}

func pointerFileForKind(kind string) string {
	if kind == "resource" {
		return resourceActivePointerFile
	}
	return coreActivePointerFile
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

func (s *MaintenanceService) finishJob(jobID string, stage string, jobErr *MaintenanceJobError) {
	s.mu.Lock()
	if s.active == nil || s.active.job.ID != jobID {
		s.mu.Unlock()
		return
	}
	state := s.active
	s.active = nil
	now := isoMillis(clock.NowMillis(s.clock))
	state.job.Stage = stage
	state.job.UpdatedAt = now
	state.job.FinishedAt = now
	state.job.Error = jobErr
	view := *cloneJobView(state.job)
	autoJob := state.auto
	s.mu.Unlock()
	_ = s.mutateMaintenance(context.Background(), func(document map[string]any) {
		document["lastJob"] = jobMap(view)
		if autoJob {
			settings, _ := document["autoUpdate"].(map[string]any)
			if settings == nil {
				settings = map[string]any{"enabled": false, "updateCore": true}
				document["autoUpdate"] = settings
			}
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
