package usecase

import (
	"context"
	"strings"
	"unicode"
)

func (s *MaintenanceService) CheckUpdate(ctx context.Context) MaintenanceUpdateCheck {
	result := MaintenanceUpdateCheck{}
	document, _, _, docErr := s.maintenanceDocument(ctx)
	if docErr != nil {
		result.Core.Error = "读取维护配置失败"
		result.Resource.Error = "读取维护配置失败"
		return result
	}
	channel, _ := document["coreChannel"].(string)
	if channel == "" {
		channel = "stable"
	}
	result.Core = s.checkCoreUpdate(ctx, channel)
	sourceConfig, _ := document["resourceSource"].(map[string]any)
	result.Resource = s.checkResourceUpdate(ctx, sourceConfig)
	return result
}

func (s *MaintenanceService) checkCoreUpdate(ctx context.Context, channel string) MaintenanceComponentCheck {
	current := ""
	if s.coreVersion != nil {
		current = normalizeMaintenanceVersion(s.coreVersion())
	}
	if current == "" {
		if pointer, ok := readActivePointer(s.dataDir, coreActivePointerFile); ok {
			current = normalizeMaintenanceVersion(pointer.Version)
		}
	}
	check := MaintenanceComponentCheck{CurrentVersion: current}
	release, err := s.port.ResolveCoreRelease(ctx, channel, "")
	if err != nil {
		check.Error = readableMaintenanceCheckError(err, "Core 版本清单获取失败")
		return check
	}
	latest := normalizeMaintenanceVersion(release.Version)
	check.LatestVersion = latest
	check.Available = latest != "" && (current == "" || latest != current)
	return check
}

func (s *MaintenanceService) currentResourceVersion() string {
	if pointer, ok := readActivePointer(s.dataDir, resourceActivePointerFile); ok {
		return normalizeMaintenanceVersion(pointer.Version)
	}
	_, resourceDir, _, _ := s.runtimeDirs()
	if strings.TrimSpace(resourceDir) != "" {
		if version, err := s.port.ReadResourceVersion(resourceDir); err == nil {
			return normalizeMaintenanceVersion(version)
		}
	}
	return ""
}

func (s *MaintenanceService) checkResourceUpdate(ctx context.Context, sourceConfig map[string]any) MaintenanceComponentCheck {
	current := s.currentResourceVersion()
	check := MaintenanceComponentCheck{CurrentVersion: current}
	latest, err := s.port.CheckResourceVersion(ctx, sourceConfig, current)
	if err != nil {
		check.Error = readableMaintenanceCheckError(err, "资源版本检查失败")
		return check
	}
	latest = normalizeMaintenanceVersion(latest)
	s.refreshResourceCheckMarker(sourceConfig, latest, current)
	check.LatestVersion = latest
	check.Available = latest != "" && (current == "" || latest != current)
	return check
}

func normalizeMaintenanceVersion(value string) string {
	trimmed := strings.TrimSpace(value)
	trimmed = strings.TrimPrefix(trimmed, "v")
	trimmed = strings.TrimPrefix(trimmed, "V")
	return strings.TrimSpace(trimmed)
}

func readableMaintenanceCheckError(err error, fallback string) string {
	if err == nil {
		return ""
	}
	message := strings.TrimSpace(err.Error())
	if message == "" || !containsHan(message) {
		return fallback
	}
	return message
}

func containsHan(value string) bool {
	for _, r := range value {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}
