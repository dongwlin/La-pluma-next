package usecase

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

var maintenanceComponentPattern = regexp.MustCompile(`[^0-9A-Za-z._+-]+`)

func (s *MaintenanceService) runJob(state *maintenanceJobState) {
	switch state.job.Kind {
	case "resource":
		s.runResourceJob(state)
	default:
		s.runCoreJob(state)
	}
}

func (s *MaintenanceService) setStage(jobID, stage string, mutate func(*MaintenanceJobView)) {
	s.updateJob(jobID, func(job *MaintenanceJobView) {
		job.ProgressPercent = 0
		job.Stage = stage
		if mutate != nil {
			mutate(job)
		}
	})
}

func (s *MaintenanceService) failJob(jobID, code, message string) {
	if s.logger != nil {
		s.logger.Warn("maintenance job failed", "jobId", jobID, "code", code)
	}
	s.finishJob(jobID, MaintenanceStageFailed, &MaintenanceJobError{Code: code, Message: message})
}

func (s *MaintenanceService) failJobUnlessCanceled(ctx context.Context, jobID, code, message string) {
	if ctx.Err() != nil {
		s.finishJob(jobID, MaintenanceStageCanceled, nil)
		return
	}
	s.failJob(jobID, code, message)
}

func safeMaintenanceComponent(value, fallback string) string {
	cleaned := strings.TrimSpace(value)
	cleaned = maintenanceComponentPattern.ReplaceAllString(cleaned, "_")
	cleaned = strings.Trim(cleaned, "._-")
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return fallback
	}
	if len(cleaned) > 128 {
		cleaned = cleaned[:128]
	}
	return cleaned
}

func shortMaintenanceHash(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if len(value) > 12 {
		return value[:12]
	}
	return value
}

func (s *MaintenanceService) versionTarget(kind, version, sha, jobID string) (string, error) {
	versionsRoot := filepath.Join(s.dataDir, kind+"-versions")
	if err := os.MkdirAll(versionsRoot, 0o755); err != nil {
		return "", err
	}
	component := safeMaintenanceComponent(version, kind)
	if suffix := shortMaintenanceHash(sha); suffix != "" {
		component += "-" + suffix
	}
	target := filepath.Join(versionsRoot, component)
	if _, err := os.Stat(target); err == nil {
		target = filepath.Join(versionsRoot, component+"-"+shortMaintenanceHash(jobID))
	}
	return target, nil
}

func (s *MaintenanceService) publishVersionAt(stagingDir, target string) error {
	return publishVersionedDir(stagingDir, target)
}

func (s *MaintenanceService) pointerPath(target string) string {
	if relative, err := filepath.Rel(s.dataDir, target); err == nil && !strings.HasPrefix(relative, "..") {
		return filepath.ToSlash(relative)
	}
	return target
}

func (s *MaintenanceService) currentCoreBase() (string, string) {
	if pointer, ok := readActivePointer(s.dataDir, coreActivePointerFile); ok {
		return pointer.Version, activePointerPath(s.dataDir, pointer)
	}
	coreDir, _, _, _ := s.runtimeDirs()
	return "core:" + coreDir, coreDir
}

func (s *MaintenanceService) verifyCoreCandidate(ctx context.Context, coreDir, resourceRoot string) (string, error) {
	return s.port.VerifyCore(ctx, coreDir, resourceRoot)
}

func (s *MaintenanceService) reload(ctx context.Context, coreDir, resourceRoot string) error {
	s.mu.Lock()
	reloader := s.reloader
	s.mu.Unlock()
	if reloader == nil {
		return fault.Unavailable("maintenance.reload_unavailable", "无法执行进程内重载", "维护重载器未配置")
	}
	return reloader.Reload(ctx, MaintenanceReloadRequest{CoreDir: coreDir, ResourceRoot: resourceRoot})
}

func (s *MaintenanceService) runCoreJob(state *maintenanceJobState) {
	ctx := state.ctx
	if ctx == nil {
		ctx = s.serviceContext()
	}
	jobID := state.job.ID
	if ctx.Err() != nil {
		s.finishJob(jobID, MaintenanceStageCanceled, nil)
		return
	}
	channel := state.coreInput.Channel
	if channel == "" {
		channel = "stable"
	}
	tempRoot := filepath.Join(s.dataDir, "maintenance-tmp")
	if err := os.MkdirAll(tempRoot, 0o755); err != nil {
		s.failJobUnlessCanceled(ctx, jobID, "maintenance.core_update_failed", "无法创建维护临时目录")
		return
	}
	tempDir, err := os.MkdirTemp(tempRoot, "core-"+jobID+"-")
	if err != nil {
		s.failJobUnlessCanceled(ctx, jobID, "maintenance.core_update_failed", "无法创建维护临时目录")
		return
	}
	defer func() { _ = os.RemoveAll(tempDir) }()

	s.setStage(jobID, MaintenanceStageDownloading, func(job *MaintenanceJobView) {
		job.Channel = channel
	})
	if ctx.Err() != nil {
		s.finishJob(jobID, MaintenanceStageCanceled, nil)
		return
	}
	release, releaseErr := s.port.ResolveCoreRelease(ctx, channel, state.coreInput.Version)
	if releaseErr != nil {
		s.failJobUnlessCanceled(ctx, jobID, "maintenance.core_download_failed", "Core 版本清单获取失败")
		return
	}
	release.Version = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(release.Version), "v"), "V")
	s.updateJob(jobID, func(job *MaintenanceJobView) { job.Version = release.Version })
	archivePath := filepath.Join(tempDir, "core-archive")
	progress := func(percent int) { s.updateProgress(jobID, percent) }
	sha, downloadErr := s.port.DownloadCoreArchive(ctx, release, archivePath, state.coreInput.SHA256, progress)
	if downloadErr != nil {
		s.failJobUnlessCanceled(ctx, jobID, "maintenance.core_download_failed", "Core 安装包下载或校验失败")
		return
	}
	s.setStage(jobID, MaintenanceStageVerifying, func(job *MaintenanceJobView) { job.SHA256 = sha })
	if state.coreInput.SHA256 != "" && !strings.EqualFold(state.coreInput.SHA256, sha) {
		s.failJobUnlessCanceled(ctx, jobID, "maintenance.core_verify_failed", "Core 安装包 SHA-256 不匹配")
		return
	}
	s.setStage(jobID, MaintenanceStageExtracting, nil)
	if ctx.Err() != nil {
		s.finishJob(jobID, MaintenanceStageCanceled, nil)
		return
	}
	stagingDir := filepath.Join(tempDir, "core-staging")
	if extractErr := s.port.ExtractCoreArchive(ctx, archivePath, stagingDir); extractErr != nil {
		s.failJobUnlessCanceled(ctx, jobID, "maintenance.core_extract_failed", "Core 安装包解压失败")
		return
	}

	oldCoreDir, oldResourceDir, _, _ := s.runtimeDirs()
	existing, hasExisting := readActivePointer(s.dataDir, coreActivePointerFile)
	if state.auto && hasExisting && existing.Version == release.Version && existing.SHA256 == sha {
		s.finishJob(jobID, MaintenanceStageSucceeded, nil)
		return
	}

	coreTarget, targetErr := s.versionTarget("core", release.Version, sha, jobID)
	if targetErr != nil {
		s.failJobUnlessCanceled(ctx, jobID, "maintenance.core_switch_failed", "Core 版本目录发布失败")
		return
	}

	resourcePlan, planErr := s.planCoreResource(ctx, stagingDir, coreTarget, release.Version, tempDir, progress)
	if planErr != nil {
		s.failJobUnlessCanceled(ctx, jobID, "maintenance.core_verify_failed", planErr.Error())
		return
	}
	runtimeVersion, verifyErr := s.verifyCoreCandidate(ctx, stagingDir, resourcePlan.verifyRoot)
	if verifyErr != nil {
		if s.logger != nil {
			s.logger.Warn("core candidate verify failed", "coreDir", stagingDir, "resourceRoot", resourcePlan.verifyRoot, "error", verifyErr.Error())
		}
		s.failJobUnlessCanceled(ctx, jobID, "maintenance.core_verify_failed", "Core 必需符号、版本或资源验证失败")
		return
	}
	s.updateJob(jobID, func(job *MaintenanceJobView) { job.RuntimeVersion = strings.TrimSpace(runtimeVersion) })

	if !s.beginSwitch(jobID) {
		s.finishJob(jobID, MaintenanceStageCanceled, nil)
		return
	}
	if resourcePlan.resourceStaging != "" {
		resourceTarget, targetErr := s.versionTarget("resource", resourcePlan.resourceVersion, resourcePlan.resourceSHA, jobID)
		if targetErr != nil {
			s.failJob(jobID, "maintenance.core_switch_failed", "资源版本目录发布失败")
			return
		}
		if publishErr := s.publishVersionAt(resourcePlan.resourceStaging, resourceTarget); publishErr != nil {
			s.failJob(jobID, "maintenance.core_switch_failed", "资源版本目录发布失败")
			return
		}
		resourcePlan.resourceTarget = resourceTarget
		resourcePlan.resourceRoot = resourceTarget
	}
	if publishErr := s.publishVersionAt(stagingDir, coreTarget); publishErr != nil {
		if resourcePlan.resourceTarget != "" {
			_ = os.RemoveAll(resourcePlan.resourceTarget)
		}
		s.failJob(jobID, "maintenance.core_switch_failed", "Core 版本目录发布失败")
		return
	}

	s.setStage(jobID, MaintenanceStageReloading, nil)
	if reloadErr := s.reload(ctx, coreTarget, resourcePlan.resourceRoot); reloadErr != nil {
		_ = os.RemoveAll(coreTarget)
		if resourcePlan.resourceTarget != "" {
			_ = os.RemoveAll(resourcePlan.resourceTarget)
		}
		s.failJob(jobID, "maintenance.reload_failed", "Core 进程内重载失败，已保留旧版本")
		return
	}

	now := isoMillis(clock.NowMillis(s.clock))
	oldResourcePointer, hadOldResourcePointer := readActivePointer(s.dataDir, resourceActivePointerFile)
	if resourcePlan.resourceTarget != "" {
		resourcePointer := MaintenanceActivePointer{
			Version: resourcePlan.resourceVersion, Path: s.pointerPath(resourcePlan.resourceTarget),
			SHA256: resourcePlan.resourceSHA, ActivatedAt: now,
		}
		if pointerErr := writeActivePointer(s.dataDir, resourceActivePointerFile, resourcePointer); pointerErr != nil {
			_ = s.reload(ctx, oldCoreDir, oldResourceDir)
			_ = os.RemoveAll(coreTarget)
			_ = os.RemoveAll(resourcePlan.resourceTarget)
			s.failJob(jobID, "maintenance.core_switch_failed", "资源 active 指针写入失败")
			return
		}
	}
	corePointer := MaintenanceActivePointer{
		Version: release.Version, Path: s.pointerPath(coreTarget),
		SHA256: sha, ActivatedAt: now,
	}
	if pointerErr := writeActivePointer(s.dataDir, coreActivePointerFile, corePointer); pointerErr != nil {
		if resourcePlan.resourceTarget != "" {
			if hadOldResourcePointer {
				_ = writeActivePointer(s.dataDir, resourceActivePointerFile, oldResourcePointer)
			} else {
				_ = os.Remove(pointerFilePath(s.dataDir, resourceActivePointerFile))
			}
			_ = os.RemoveAll(resourcePlan.resourceTarget)
		}
		_ = os.RemoveAll(coreTarget)
		_ = s.reload(ctx, oldCoreDir, oldResourceDir)
		s.failJob(jobID, "maintenance.core_switch_failed", "Core active 指针写入失败")
		return
	}

	s.SetRuntimeDirs(coreTarget, resourcePlan.resourceRoot)
	if resourcePlan.resourceTarget != "" {
		if document, _, _, docErr := s.maintenanceDocument(ctx); docErr == nil {
			sourceConfig, _ := document["resourceSource"].(map[string]any)
			s.refreshResourceCheckMarker(sourceConfig, resourcePlan.resourceVersion, resourcePlan.resourceVersion)
		}
	}
	s.finishJob(jobID, MaintenanceStageSucceeded, nil)
}

type coreResourcePlan struct {
	verifyRoot      string
	resourceRoot    string
	resourceStaging string
	resourceTarget  string
	resourceVersion string
	resourceSHA     string
}

func (s *MaintenanceService) planCoreResource(ctx context.Context, coreStaging, coreTarget, coreVersion, tempDir string, progress MaintenanceProgressFunc) (coreResourcePlan, error) {
	_, _, baseResourceDir, resourceExplicit := s.runtimeDirs()
	if _, ok := readActivePointer(s.dataDir, resourceActivePointerFile); ok {
		document, _, _, docErr := s.maintenanceDocument(ctx)
		if docErr != nil {
			return coreResourcePlan{}, errors.New(docErr.Detail)
		}
		sourceConfig, _ := document["resourceSource"].(map[string]any)
		prepared, prepareErr := s.port.PrepareResource(ctx, sourceConfig, filepath.Join(tempDir, "resource-staging"), "", progress)
		if prepareErr != nil {
			return coreResourcePlan{}, errors.New("无法基于新 Core 重建资源版本")
		}
		if mergeErr := MergeResourceBase(ctx, prepared.StagedDir, true, true, coreStaging, baseResourceDir); mergeErr != nil {
			_ = os.RemoveAll(prepared.StagedDir)
			return coreResourcePlan{}, mergeErr
		}
		manifest := ResourceVersionManifest{
			BaseCoreVersion: coreVersion, BaseCorePath: coreTarget,
			SourceVersion: prepared.Version, SourceSHA256: prepared.SHA256,
		}
		if manifestErr := writeResourceManifest(prepared.StagedDir, manifest); manifestErr != nil {
			_ = os.RemoveAll(prepared.StagedDir)
			return coreResourcePlan{}, manifestErr
		}
		return coreResourcePlan{
			verifyRoot: prepared.StagedDir, resourceRoot: prepared.StagedDir,
			resourceStaging: prepared.StagedDir, resourceVersion: prepared.Version, resourceSHA: prepared.SHA256,
		}, nil
	}
	if resourceExplicit && strings.TrimSpace(baseResourceDir) != "" {
		return coreResourcePlan{verifyRoot: baseResourceDir, resourceRoot: baseResourceDir}, nil
	}
	return coreResourcePlan{verifyRoot: coreStaging, resourceRoot: coreTarget}, nil
}

func (s *MaintenanceService) runResourceJob(state *maintenanceJobState) {
	ctx := state.ctx
	if ctx == nil {
		ctx = s.serviceContext()
	}
	jobID := state.job.ID
	if ctx.Err() != nil {
		s.finishJob(jobID, MaintenanceStageCanceled, nil)
		return
	}
	s.setStage(jobID, MaintenanceStageDownloading, nil)
	if ctx.Err() != nil {
		s.finishJob(jobID, MaintenanceStageCanceled, nil)
		return
	}
	mirrorChyan := resourceSourceKind(state.resourceConfig) == "mirrorchyan"
	if mirrorChyan {
		current := s.currentResourceVersion()
		latest, checkErr := s.port.CheckResourceVersion(ctx, state.resourceConfig, current)
		if checkErr != nil {
			s.failJobUnlessCanceled(ctx, jobID, "maintenance.resource_update_failed", "资源同步下载或结构校验失败")
			return
		}
		latest = normalizeMaintenanceVersion(latest)
		if current != "" && latest == current && state.job.SHA256 == "" {
			s.refreshResourceCheckMarker(state.resourceConfig, latest, current)
			s.setStage(jobID, MaintenanceStageVerifying, func(job *MaintenanceJobView) { job.Version = latest })
			s.finishJob(jobID, MaintenanceStageSucceeded, nil)
			return
		}
	}
	progress := func(percent int) { s.updateProgress(jobID, percent) }
	prepared, prepareErr := s.port.PrepareResource(ctx, state.resourceConfig, filepath.Join(s.dataDir, "resource-versions"), state.job.SHA256, progress)
	if prepareErr != nil {
		s.failJobUnlessCanceled(ctx, jobID, "maintenance.resource_update_failed", "资源同步下载或结构校验失败")
		return
	}
	if ctx.Err() != nil {
		_ = os.RemoveAll(prepared.StagedDir)
		s.finishJob(jobID, MaintenanceStageCanceled, nil)
		return
	}
	if strings.TrimSpace(prepared.StagedDir) == "" {
		s.failJobUnlessCanceled(ctx, jobID, "maintenance.resource_update_failed", "资源同步未生成有效目录")
		return
	}
	version := strings.TrimSpace(prepared.Version)
	if version == "" {
		fallback := prepared.SHA256
		if len(fallback) > 12 {
			fallback = fallback[:12]
		}
		version = "res-" + fallback
	}
	sha := prepared.SHA256
	if state.job.SHA256 != "" && !strings.EqualFold(state.job.SHA256, sha) {
		_ = os.RemoveAll(prepared.StagedDir)
		s.failJobUnlessCanceled(ctx, jobID, "maintenance.resource_verify_failed", "资源 SHA-256 不匹配")
		return
	}
	s.setStage(jobID, MaintenanceStageVerifying, func(job *MaintenanceJobView) {
		job.Version = version
		job.SHA256 = sha
	})

	coreDir, oldResourceDir, baseResourceDir, _ := s.runtimeDirs()
	baseVersion, basePath := s.currentCoreBase()
	existing, hasExisting := readActivePointer(s.dataDir, resourceActivePointerFile)
	if state.auto && hasExisting && existing.Version == version && existing.SHA256 == sha {
		manifest, manifestOK := readResourceManifest(activePointerPath(s.dataDir, existing))
		if manifestOK && manifest.BaseCoreVersion == baseVersion && filepath.Clean(manifest.BaseCorePath) == filepath.Clean(basePath) {
			_ = os.RemoveAll(prepared.StagedDir)
			s.finishJob(jobID, MaintenanceStageSucceeded, nil)
			return
		}
	}

	s.setStage(jobID, MaintenanceStageExtracting, nil)
	if ctx.Err() != nil {
		_ = os.RemoveAll(prepared.StagedDir)
		s.finishJob(jobID, MaintenanceStageCanceled, nil)
		return
	}
	if mergeErr := MergeResourceBase(ctx, prepared.StagedDir, true, false, coreDir, baseResourceDir); mergeErr != nil {
		_ = os.RemoveAll(prepared.StagedDir)
		s.failJobUnlessCanceled(ctx, jobID, "maintenance.resource_update_failed", "资源基础目录合并失败")
		return
	}
	manifest := ResourceVersionManifest{
		BaseCoreVersion: baseVersion, BaseCorePath: basePath,
		SourceVersion: version, SourceSHA256: sha,
	}
	if manifestErr := writeResourceManifest(prepared.StagedDir, manifest); manifestErr != nil {
		_ = os.RemoveAll(prepared.StagedDir)
		s.failJobUnlessCanceled(ctx, jobID, "maintenance.resource_update_failed", "资源版本信息写入失败")
		return
	}
	if _, verifyErr := s.verifyCoreCandidate(ctx, coreDir, prepared.StagedDir); verifyErr != nil {
		_ = os.RemoveAll(prepared.StagedDir)
		s.failJobUnlessCanceled(ctx, jobID, "maintenance.resource_verify_failed", "资源无法由当前 Core 加载")
		return
	}
	if !s.beginSwitch(jobID) {
		_ = os.RemoveAll(prepared.StagedDir)
		s.finishJob(jobID, MaintenanceStageCanceled, nil)
		return
	}
	target, publishErr := s.versionTarget("resource", version, sha, jobID)
	if publishErr != nil {
		_ = os.RemoveAll(prepared.StagedDir)
		s.failJob(jobID, "maintenance.resource_switch_failed", "资源版本目录发布失败")
		return
	}
	if publishErr := s.publishVersionAt(prepared.StagedDir, target); publishErr != nil {
		_ = os.RemoveAll(prepared.StagedDir)
		s.failJob(jobID, "maintenance.resource_switch_failed", "资源版本目录发布失败")
		return
	}

	s.setStage(jobID, MaintenanceStageReloading, nil)
	if reloadErr := s.reload(ctx, coreDir, target); reloadErr != nil {
		_ = os.RemoveAll(target)
		s.failJob(jobID, "maintenance.reload_failed", "资源进程内重载失败，已保留旧版本")
		return
	}
	now := isoMillis(clock.NowMillis(s.clock))
	pointer := MaintenanceActivePointer{
		Version: version, Path: s.pointerPath(target), SHA256: sha, ActivatedAt: now,
	}
	if pointerErr := writeActivePointer(s.dataDir, resourceActivePointerFile, pointer); pointerErr != nil {
		_ = s.reload(ctx, coreDir, oldResourceDir)
		_ = os.RemoveAll(target)
		s.failJob(jobID, "maintenance.resource_switch_failed", "资源 active 指针写入失败")
		return
	}
	s.SetRuntimeDirs(coreDir, target)
	if mirrorChyan {
		s.refreshResourceCheckMarker(state.resourceConfig, version, version)
	}
	s.finishJob(jobID, MaintenanceStageSucceeded, nil)
}
