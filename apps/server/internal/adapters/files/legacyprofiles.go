package files

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/id"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
	"github.com/pelletier/go-toml/v2"
)

type LegacyProfileSource struct {
	profilesDir string
}

func NewLegacyProfileSource(configDir string) *LegacyProfileSource {
	root := strings.TrimSpace(configDir)
	if root == "" {
		return &LegacyProfileSource{}
	}
	return &LegacyProfileSource{profilesDir: filepath.Join(root, "profiles")}
}

func (s *LegacyProfileSource) ListCandidates() ([]usecase.ProfileImportCandidate, error) {
	items := []usecase.ProfileImportCandidate{}
	if s.profilesDir == "" {
		return items, nil
	}
	entries, err := os.ReadDir(s.profilesDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return items, nil
		}
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".toml") {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".toml")
		if name == "default" || id.ValidV4(name) {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		items = append(items, usecase.ProfileImportCandidate{Name: name})
	}
	return items, nil
}

func (s *LegacyProfileSource) ReadCandidate(name string) (usecase.LegacyProfileRecord, error) {
	if s.profilesDir == "" || name == "" || filepath.Base(name) != name || strings.ContainsAny(name, `/\`) {
		return usecase.LegacyProfileRecord{}, usecase.ErrNotFound
	}
	path := filepath.Join(s.profilesDir, name+".toml")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return usecase.LegacyProfileRecord{}, usecase.ErrNotFound
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return usecase.LegacyProfileRecord{}, err
	}
	var document map[string]any
	if err := toml.Unmarshal(data, &document); err != nil {
		return usecase.LegacyProfileRecord{}, err
	}
	connection := map[string]any{}
	if raw, ok := document["connection"].(map[string]any); ok {
		connection = raw
	}
	result := usecase.LegacyProfileRecord{
		Connection: profile.Connection{}, InstanceOptions: map[string]any{},
	}
	if text, ok := stringValue(connection["adb_path"]); ok {
		result.Connection.ADBPath = text
	}
	if text, ok := stringValue(connection["address"]); ok {
		result.Connection.Address = text
	} else if text, ok := stringValue(connection["device"]); ok {
		result.Connection.Address = text
	}
	if text, ok := stringValue(connection["config"]); ok {
		result.Connection.Config = text
	}
	if text, ok := stringValue(connection["client_type"]); ok {
		result.Connection.ClientType = text
	} else if text, ok := stringValue(connection["clientType"]); ok {
		result.Connection.ClientType = text
	}
	if text, ok := stringValue(connection["preset"]); ok {
		result.Connection.Preset = normalizeLegacyPreset(text)
	} else if text, ok := stringValue(connection["type"]); ok {
		result.Connection.Preset = normalizeLegacyPreset(text)
	}
	if value, ok := connection["auto_reconnect"].(bool); ok {
		result.Connection.AutoReconnect = &value
	} else if behavior, ok := document["behavior"].(map[string]any); ok {
		if value, ok := behavior["auto_reconnect"].(bool); ok {
			result.Connection.AutoReconnect = &value
		}
	}
	if text, ok := stringValue(connection["runtime_start"]); ok {
		result.Connection.RuntimeStart = profile.NormalizeRuntimeStart(text)
	} else if value, ok := connection["runtime_start"].(bool); ok {
		result.Connection.RuntimeStart = profile.RuntimeStartManual
		if value {
			result.Connection.RuntimeStart = profile.RuntimeStartAuto
		}
	} else {
		result.Connection.RuntimeStart = profile.RuntimeStartAuto
	}
	result.Connection.RuntimeStop = profile.NormalizeRuntimeStop(result.Connection.RuntimeStop)
	if options, ok := document["instance_options"].(map[string]any); ok {
		for key, value := range options {
			if key == "touch_mode" {
				if text, ok := stringValue(value); ok {
					result.InstanceOptions[key] = normalizeLegacyTouchMode(text)
					continue
				}
			}
			result.InstanceOptions[key] = value
		}
	}
	return result, nil
}

func stringValue(value any) (string, bool) {
	text, ok := value.(string)
	if !ok {
		return "", false
	}
	text = strings.TrimSpace(text)
	return text, text != ""
}

var legacyPresetNames = map[string]string{
	"adb": "ADB", "mumupro": "MuMuPro", "playcover": "PlayCover",
	"playtools": "PlayCover", "waydroid": "Waydroid", "androws": "Androws",
}

var legacyTouchModes = map[string]string{
	"adb": "adb", "minitouch": "minitouch", "maatouch": "maatouch",
	"macplaytools": "MacPlayTools", "maafwadb": "MaaFwAdb",
}

func normalizeLegacyPreset(value string) string {
	if normalized, ok := legacyPresetNames[strings.ToLower(strings.TrimSpace(value))]; ok {
		return normalized
	}
	return strings.TrimSpace(value)
}

func normalizeLegacyTouchMode(value string) string {
	if normalized, ok := legacyTouchModes[strings.ToLower(strings.TrimSpace(value))]; ok {
		return normalized
	}
	return strings.TrimSpace(value)
}
