package usecase

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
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

func (s *MaintenanceService) runCoreJob(state *maintenanceJobState) {
	ctx := s.serviceContext()
	jobID := state.job.ID
	channel := state.coreInput.Channel
	if channel == "" {
		channel = "stable"
	}
	tempRoot := filepath.Join(s.dataDir, "maintenance-tmp")
	if err := os.MkdirAll(tempRoot, 0o755); err != nil {
		s.failJob(jobID, "maintenance.core_update_failed", "无法创建维护临时目录")
		return
	}
	tempDir, err := os.MkdirTemp(tempRoot, "core-"+jobID+"-")
	if err != nil {
		s.failJob(jobID, "maintenance.core_update_failed", "无法创建维护临时目录")
		return
	}
	defer func() { _ = os.RemoveAll(tempDir) }()

	s.setStage(jobID, MaintenanceStageDownloading, func(job *MaintenanceJobView) {
		job.Channel = channel
	})
	release, releaseErr := s.port.ResolveCoreRelease(ctx, channel, state.coreInput.Version)
	if releaseErr != nil {
		s.failJob(jobID, "maintenance.core_download_failed", "Core 版本清单获取失败")
		return
	}
	release.Version = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(release.Version), "v"), "V")
	s.updateJob(jobID, func(job *MaintenanceJobView) { job.Version = release.Version })
	archivePath := filepath.Join(tempDir, "core-archive")
	sha, downloadErr := s.port.DownloadCoreArchive(ctx, release, archivePath, state.coreInput.SHA256)
	if downloadErr != nil {
		s.failJob(jobID, "maintenance.core_download_failed", "Core 安装包下载或校验失败")
		return
	}
	s.setStage(jobID, MaintenanceStageVerifying, func(job *MaintenanceJobView) { job.SHA256 = sha })
	if state.coreInput.SHA256 != "" && !strings.EqualFold(state.coreInput.SHA256, sha) {
		s.failJob(jobID, "maintenance.core_verify_failed", "Core 安装包 SHA-256 不匹配")
		return
	}
	s.setStage(jobID, MaintenanceStageExtracting, nil)
	versionsRoot := filepath.Join(s.dataDir, "core-versions")
	if err := os.MkdirAll(versionsRoot, 0o755); err != nil {
		s.failJob(jobID, "maintenance.core_extract_failed", "无法创建 Core 版本目录")
		return
	}
	stagingDir := filepath.Join(versionsRoot, ".staging-"+jobID)
	_ = os.RemoveAll(stagingDir)
	if extractErr := s.port.ExtractCoreArchive(ctx, archivePath, stagingDir); extractErr != nil {
		_ = os.RemoveAll(stagingDir)
		s.failJob(jobID, "maintenance.core_extract_failed", "Core 安装包解压失败")
		return
	}
	verifyResourceDir := s.resourceDir
	if info, statErr := os.Stat(filepath.Join(stagingDir, "resource")); statErr == nil && info.IsDir() {
		verifyResourceDir = stagingDir
	}
	runtimeVersion, verifyErr := s.port.VerifyCore(ctx, stagingDir, verifyResourceDir)
	if verifyErr != nil {
		_ = os.RemoveAll(stagingDir)
		s.failJob(jobID, "maintenance.core_verify_failed", "Core 必需符号或版本验证失败")
		return
	}
	s.updateJob(jobID, func(job *MaintenanceJobView) { job.RuntimeVersion = strings.TrimSpace(runtimeVersion) })
	component := safeMaintenanceComponent(release.Version, "core")
	targetDir := filepath.Join(versionsRoot, component)
	existing, hasExisting := readActivePointer(s.dataDir, coreActivePointerFile)
	if state.auto && hasExisting && existing.Version == release.Version && existing.SHA256 == sha {
		_ = os.RemoveAll(stagingDir)
		s.finishJob(jobID, MaintenanceStageSucceeded, nil)
		return
	}
	s.setStage(jobID, MaintenanceStageSwitching, nil)
	if publishErr := publishVersionedDir(stagingDir, targetDir); publishErr != nil {
		_ = os.RemoveAll(stagingDir)
		s.failJob(jobID, "maintenance.core_switch_failed", "Core 版本切换失败")
		return
	}
	pointer := MaintenanceActivePointer{
		Version: release.Version, Path: filepath.ToSlash(filepath.Join("core-versions", component)),
		SHA256: sha, ActivatedAt: isoMillis(clock.NowMillis(s.clock)),
	}
	if pointerErr := writeActivePointer(s.dataDir, coreActivePointerFile, pointer); pointerErr != nil {
		s.failJob(jobID, "maintenance.core_switch_failed", "Core active 指针写入失败")
		return
	}
	if !s.markRestarting(jobID, func(job *MaintenanceJobView) {
		job.Version = release.Version
		job.SHA256 = sha
	}) {
		return
	}
}

func (s *MaintenanceService) runResourceJob(state *maintenanceJobState) {
	ctx := s.serviceContext()
	jobID := state.job.ID
	versionsRoot := filepath.Join(s.dataDir, "resource-versions")
	if err := os.MkdirAll(versionsRoot, 0o755); err != nil {
		s.failJob(jobID, "maintenance.resource_update_failed", "无法创建资源版本目录")
		return
	}
	s.setStage(jobID, MaintenanceStageDownloading, nil)
	prepared, prepareErr := s.port.PrepareResource(ctx, state.resourceConfig, versionsRoot, state.job.SHA256)
	if prepareErr != nil {
		s.failJob(jobID, "maintenance.resource_update_failed", "资源同步下载或结构校验失败")
		return
	}
	if strings.TrimSpace(prepared.StagedDir) == "" {
		s.failJob(jobID, "maintenance.resource_update_failed", "资源同步未生成有效目录")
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
		s.failJob(jobID, "maintenance.resource_verify_failed", "资源 SHA-256 不匹配")
		return
	}
	s.setStage(jobID, MaintenanceStageVerifying, func(job *MaintenanceJobView) {
		job.Version = version
		job.SHA256 = sha
	})
	existing, hasExisting := readActivePointer(s.dataDir, resourceActivePointerFile)
	if state.auto && hasExisting && existing.Version == version && existing.SHA256 == sha {
		_ = os.RemoveAll(prepared.StagedDir)
		s.finishJob(jobID, MaintenanceStageSucceeded, nil)
		return
	}
	component := safeMaintenanceComponent(version, "resource")
	targetDir := filepath.Join(versionsRoot, component)
	s.setStage(jobID, MaintenanceStageExtracting, nil)
	s.mergeResourceBase(prepared.StagedDir)
	if publishErr := publishVersionedDir(prepared.StagedDir, targetDir); publishErr != nil {
		_ = os.RemoveAll(prepared.StagedDir)
		s.failJob(jobID, "maintenance.resource_update_failed", "资源版本切换失败")
		return
	}
	s.setStage(jobID, MaintenanceStageSwitching, nil)
	pointer := MaintenanceActivePointer{
		Version: version, Path: filepath.ToSlash(filepath.Join("resource-versions", component)),
		SHA256: sha, ActivatedAt: isoMillis(clock.NowMillis(s.clock)),
	}
	if pointerErr := writeActivePointer(s.dataDir, resourceActivePointerFile, pointer); pointerErr != nil {
		s.failJob(jobID, "maintenance.resource_switch_failed", "资源 active 指针写入失败")
		return
	}
	_ = s.markRestarting(jobID, func(job *MaintenanceJobView) {
		job.Version = version
		job.SHA256 = sha
	})
}
