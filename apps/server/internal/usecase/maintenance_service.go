package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"sync"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

var maintenanceVersionPattern = regexp.MustCompile(`^[vV]?[0-9A-Za-z][0-9A-Za-z._+-]*$`)

type MaintenanceOptions struct {
	DataDir          string
	CoreDir          string
	ResourceDir      string
	BaseResourceDir  string
	ResourceExplicit bool
	Defaults         map[string]string
	CoreVersion      func() string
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
	reloader         MaintenanceReloader
	coreVersion      func() string
	references       ReferenceDataPort

	mu              sync.Mutex
	active          *maintenanceJobState
	ctx             context.Context
	cancel          context.CancelFunc
	wg              sync.WaitGroup
	autoStarted     bool
	notifier        NotificationSender
	failureNotified map[string]struct{}
}

func NewMaintenanceService(store SettingsRepository, port MaintenancePort, c clock.Clock, logger *slog.Logger, opts MaintenanceOptions) *MaintenanceService {
	return &MaintenanceService{
		store: store, port: port, clock: c, logger: logger,
		dataDir: opts.DataDir, coreDir: opts.CoreDir, resourceDir: opts.ResourceDir,
		baseResourceDir: opts.BaseResourceDir, resourceExplicit: opts.ResourceExplicit,
		coreVersion: opts.CoreVersion,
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
	warnOnFailure := false
	if auto, ok := document["autoUpdate"].(map[string]any); ok {
		warnOnFailure, _ = auto["warnOnFailure"].(bool)
	}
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
		previousStage := job.Stage
		job.Stage = MaintenanceStageFailed
		job.Error = &MaintenanceJobError{Code: "maintenance.interrupted", Message: "更新任务在完成前被中断，未自动重试"}
		job.UpdatedAt = isoMillis(now)
		job.FinishedAt = isoMillis(now)
		document["lastJob"] = jobMap(job)
		if s.writeMaintenanceDocument(ctx, document, revision, found) {
			if s.logger != nil {
				s.logger.Warn("recovered interrupted maintenance job as failed", "jobId", job.ID, "previousStage", previousStage)
			}
			if warnOnFailure {
				s.dispatchMaintenanceFailure(job)
			}
		}
	case maintenanceStageInProgress(job.Stage):
		previousStage := job.Stage
		job.Stage = MaintenanceStageFailed
		job.Error = &MaintenanceJobError{Code: "maintenance.interrupted", Message: "更新任务在完成前被中断，未自动重试"}
		job.UpdatedAt = isoMillis(now)
		job.FinishedAt = isoMillis(now)
		document["lastJob"] = jobMap(job)
		if s.writeMaintenanceDocument(ctx, document, revision, found) {
			if s.logger != nil {
				s.logger.Warn("recovered interrupted maintenance job as failed", "jobId", job.ID, "previousStage", previousStage)
			}
			if warnOnFailure {
				s.dispatchMaintenanceFailure(job)
			}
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
	resourceVersion := s.currentResourceVersion()
	if diagnostics.ResourceActive != nil || resourceVersion != "" {
		if resourceVersion == "" && diagnostics.ResourceActive != nil {
			resourceVersion = normalizeMaintenanceVersion(diagnostics.ResourceActive.Version)
		}
		diagnostics.ResourceReady = true
		diagnostics.ResourceVersion = resourceVersion
	}
	diagnostics.ReferenceData = s.referenceDataStatus()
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

func pointerFileForKind(kind string) string {
	if kind == "resource" {
		return resourceActivePointerFile
	}
	return coreActivePointerFile
}
