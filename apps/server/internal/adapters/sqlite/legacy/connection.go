package legacy

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/pelletier/go-toml/v2"
)

type parsedConnection struct {
	Connection      map[string]any
	InstanceOptions map[string]any
	ClientType      string
}

var presetAliases = map[string]string{
	"adb":       "ADB",
	"mumupro":   "MuMuPro",
	"playcover": "PlayCover",
	"playtools": "PlayCover",
	"waydroid":  "Waydroid",
	"androws":   "Androws",
}

var touchModeAliases = map[string]string{
	"adb":          "adb",
	"minitouch":    "minitouch",
	"maatouch":     "maatouch",
	"macplaytools": "MacPlayTools",
	"maafwadb":     "MaaFwAdb",
}

func (im *Importer) parseProfileTOML(profileID string, allowDefault bool) parsedConnection {
	result := parsedConnection{
		Connection: map[string]any{
			"adb_path":    im.defaultADBPath(),
			"address":     im.defaultADBAddress(),
			"config":      im.defaultConfigName(),
			"client_type": im.defaultClientType(),
		},
		InstanceOptions: map[string]any{},
		ClientType:      im.defaultClientType(),
	}
	var path string
	if dir := im.maaProfilesDir(); dir != "" {
		path = filepath.Join(dir, profileID+".toml")
		if !fileExists(path) && allowDefault {
			candidate := filepath.Join(dir, "default.toml")
			if fileExists(candidate) {
				path = candidate
			}
		}
	}
	if path == "" || !fileExists(path) {
		im.Report.Warn("profile TOML missing for " + profileID + "; defaults used")
		im.Report.AddFile(3, FileReport{
			Path: "maa-config/profiles/" + profileID + ".toml", Rows: map[string]int{},
			Skipped: []string{"TOML missing; defaults used"},
		})
		return result
	}
	data, err := os.ReadFile(path)
	if err != nil {
		im.Report.Warn("profile TOML unreadable for " + profileID + "; defaults used")
		return result
	}
	var doc map[string]any
	if err := toml.Unmarshal(data, &doc); err != nil {
		im.Report.Warn("profile TOML parse failed for " + profileID + "; defaults used")
		im.Report.AddFile(3, FileReport{
			Path: "maa-config/profiles/" + profileID + ".toml", Rows: map[string]int{},
			Quarantined: []string{"TOML parse failed; defaults used"},
		})
		return result
	}
	sum, _, _ := fileSHA256(path)
	im.Report.AddFile(3, FileReport{
		Path: "maa-config/profiles/" + profileID + ".toml", SHA256: sum,
		Rows: map[string]int{"profiles": 1},
	})
	record, _ := doc["connection"].(map[string]any)
	result = im.normalizeConnection(profileID, record, doc)
	return result
}

func (im *Importer) defaultConfigName() string {
	if runtime.GOOS == "darwin" {
		return "CompatMac"
	}
	return "CompatPOSIXShell"
}

func (im *Importer) normalizeConnection(profileID string, raw map[string]any, doc map[string]any) parsedConnection {
	connection := map[string]any{}
	connection["adb_path"] = im.defaultADBPath()
	connection["address"] = im.defaultADBAddress()
	connection["config"] = im.defaultConfigName()
	clientType := im.defaultClientType()
	if raw != nil {
		migrated := make(map[string]any, len(raw))
		for key, value := range raw {
			migrated[key] = value
		}
		if value, ok := migrated["type"]; ok {
			if _, exists := migrated["preset"]; !exists {
				migrated["preset"] = value
			}
			delete(migrated, "type")
		}
		if value, ok := migrated["device"]; ok {
			if _, exists := migrated["address"]; !exists {
				migrated["address"] = value
			}
			delete(migrated, "device")
		}
		known := map[string]struct{}{
			"adb_path": {}, "address": {}, "config": {}, "preset": {}, "auto_reconnect": {},
			"runtime_start": {}, "client_type": {}, "clientType": {},
		}
		for key, value := range migrated {
			if _, ok := known[key]; !ok {
				connection[key] = value
				im.Report.Warn("profile TOML connection field preserved: " + profileID + "." + key)
				continue
			}
			switch key {
			case "adb_path":
				if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
					connection["adb_path"] = strings.TrimSpace(text)
				} else {
					im.Report.Warn("profile TOML adb_path invalid; default used for " + profileID)
				}
			case "address":
				if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
					connection["address"] = strings.TrimSpace(text)
				} else {
					im.Report.Warn("profile TOML address invalid; default used for " + profileID)
				}
			case "config":
				if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
					connection["config"] = strings.TrimSpace(text)
				} else {
					im.Report.Warn("profile TOML config invalid; default used for " + profileID)
				}
			case "preset":
				if text, ok := value.(string); ok {
					if normalized, ok := presetAliases[strings.ToLower(strings.TrimSpace(text))]; ok {
						connection["preset"] = normalized
						if normalized != "ADB" {
							connection["legacyPreset"] = normalized
							im.Report.Warn("profile connection preset " + normalized + " kept; explicit values required")
						}
					} else if strings.TrimSpace(text) != "" {
						connection["preset"] = strings.TrimSpace(text)
						connection["legacyPreset"] = strings.TrimSpace(text)
						im.Report.Warn("profile connection preset unknown: " + text)
					}
				}
			case "auto_reconnect":
				if b, ok := value.(bool); ok {
					connection["auto_reconnect"] = b
				}
			case "runtime_start":
				if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
					connection["runtime_start"] = profile.NormalizeRuntimeStart(text)
				} else if b, ok := value.(bool); ok {
					connection["runtime_start"] = profile.RuntimeStartManual
					if b {
						connection["runtime_start"] = profile.RuntimeStartAuto
					}
				}
			case "client_type", "clientType":
				if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
					clientType = strings.TrimSpace(text)
				}
			}
		}
	}
	if behavior, ok := doc["behavior"].(map[string]any); ok {
		if _, exists := connection["auto_reconnect"]; !exists {
			if b, ok := behavior["auto_reconnect"].(bool); ok {
				connection["auto_reconnect"] = b
			}
		}
		for key := range behavior {
			if key != "auto_reconnect" {
				im.Report.Drop("profile:"+profileID, "behavior."+key, "behavior section not in target schema")
			}
		}
	}
	connection["client_type"] = clientType

	instanceOptions := map[string]any{}
	if rawOptions, ok := doc["instance_options"].(map[string]any); ok {
		for key, value := range rawOptions {
			switch key {
			case "touch_mode":
				text, ok := value.(string)
				if !ok {
					im.Report.Warn("profile touch_mode invalid for " + profileID)
					continue
				}
				normalized, ok := touchModeAliases[strings.ToLower(strings.TrimSpace(text))]
				if !ok {
					instanceOptions["touch_mode"] = text
					im.Report.Warn("profile touch_mode unknown kept: " + text)
				} else {
					instanceOptions["touch_mode"] = normalized
				}
			case "deployment_with_pause", "adb_lite_enabled", "kill_adb_on_exit":
				b, ok := value.(bool)
				if !ok {
					im.Report.Warn("profile instance option not boolean: " + key)
					continue
				}
				instanceOptions[key] = b
			default:
				instanceOptions[key] = value
				im.Report.Warn("profile instance option preserved: " + profileID + "." + key)
			}
		}
	}
	for key := range doc {
		if key != "connection" && key != "behavior" && key != "instance_options" {
			im.Report.Drop("profile:"+profileID, key, "legacy profile section not in target schema")
		}
	}
	return parsedConnection{Connection: connection, InstanceOptions: instanceOptions, ClientType: clientType}
}
