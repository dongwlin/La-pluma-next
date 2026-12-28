package usecase

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
)

const resourceCheckMarkerFile = "resource-check.json"

const defaultMirrorChyanCheckIntervalSeconds int64 = 600

type resourceCheckMarker struct {
	Source          string `json:"source"`
	CheckedAtMs     int64  `json:"checkedAtMs"`
	LatestVersion   string `json:"latestVersion,omitempty"`
	SnapshotVersion string `json:"snapshotVersion,omitempty"`
}

func resourceSourceKind(sourceConfig map[string]any) string {
	kind, _ := sourceConfig["source"].(string)
	kind = strings.TrimSpace(kind)
	if kind == "" {
		return "git"
	}
	return kind
}

func mirrorChyanCheckIntervalSeconds(sourceConfig map[string]any) int64 {
	mirror, _ := sourceConfig["mirrorchyan"].(map[string]any)
	if mirror == nil {
		return defaultMirrorChyanCheckIntervalSeconds
	}
	interval, ok := jsonInt(mirror["checkInterval"])
	if !ok || interval < 0 {
		return defaultMirrorChyanCheckIntervalSeconds
	}
	return interval
}

func readResourceCheckMarker(dataDir string) (resourceCheckMarker, bool) {
	var marker resourceCheckMarker
	if strings.TrimSpace(dataDir) == "" {
		return marker, false
	}
	data, err := os.ReadFile(filepath.Join(dataDir, resourceCheckMarkerFile))
	if err != nil {
		return marker, false
	}
	if json.Unmarshal(data, &marker) != nil || marker.CheckedAtMs <= 0 || strings.TrimSpace(marker.Source) == "" {
		return resourceCheckMarker{}, false
	}
	return marker, true
}

func writeResourceCheckMarker(dataDir string, marker resourceCheckMarker) error {
	if strings.TrimSpace(dataDir) == "" {
		return errors.New("data directory unavailable")
	}
	data, err := json.Marshal(marker)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	temp, err := os.CreateTemp(dataDir, "."+resourceCheckMarkerFile+".tmp-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer func() { _ = os.Remove(tempPath) }()
	if err := temp.Chmod(0o600); err != nil {
		_ = temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempPath, filepath.Join(dataDir, resourceCheckMarkerFile))
}

func (s *MaintenanceService) refreshResourceCheckMarker(sourceConfig map[string]any, latestVersion, snapshotVersion string) {
	if resourceSourceKind(sourceConfig) != "mirrorchyan" {
		return
	}
	marker := resourceCheckMarker{
		Source:          "mirrorchyan",
		CheckedAtMs:     clock.NowMillis(s.clock),
		LatestVersion:   normalizeMaintenanceVersion(latestVersion),
		SnapshotVersion: normalizeMaintenanceVersion(snapshotVersion),
	}
	if err := writeResourceCheckMarker(s.dataDir, marker); err != nil && s.logger != nil {
		s.logger.Warn("resource check marker write failed", "error", err.Error())
	}
}

func (s *MaintenanceService) resourceCheckFresh(sourceConfig map[string]any, nowMs int64) bool {
	if resourceSourceKind(sourceConfig) != "mirrorchyan" {
		return false
	}
	interval := mirrorChyanCheckIntervalSeconds(sourceConfig)
	if interval <= 0 {
		return false
	}
	marker, ok := readResourceCheckMarker(s.dataDir)
	if !ok || marker.Source != "mirrorchyan" || marker.CheckedAtMs <= 0 {
		return false
	}
	if pointer, exists := readActivePointer(s.dataDir, resourceActivePointerFile); exists {
		if normalizeMaintenanceVersion(marker.SnapshotVersion) != normalizeMaintenanceVersion(pointer.Version) {
			return false
		}
	}
	elapsed := nowMs - marker.CheckedAtMs
	return elapsed >= 0 && elapsed < interval*1000
}
