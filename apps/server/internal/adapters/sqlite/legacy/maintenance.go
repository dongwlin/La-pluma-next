package legacy

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

const officialResourceGitURL = "https://github.com/MaaAssistantArknights/MaaResource.git"

func (im *Importer) normalizeMaintenance() (map[string]any, error) {
	autoUpdate := map[string]any{
		"enabled":    false,
		"updateCore": true,
	}
	if path := filepath.Join(im.userConfigsDir(), "auto-update.json"); fileExists(path) {
		obj, err := readJSONObject(path)
		if err != nil {
			return nil, errors.New("auto-update.json is corrupt: " + err.Error())
		}
		sum, _, _ := fileSHA256(path)
		im.Report.AddFile(2, FileReport{Path: "user-configs/auto-update.json", SHA256: sum, Rows: map[string]int{}})
		if _, ok := obj["enabled"].(bool); ok {
			autoUpdate["enabled"] = obj["enabled"]
		}
		if _, ok := obj["updateCore"].(bool); ok {
			autoUpdate["updateCore"] = obj["updateCore"]
		}
		for key, value := range obj {
			switch key {
			case "enabled", "updateCore":
			case "time", "updateCli":
				im.Report.Drop("user-configs/auto-update.json", key, "removed in target maintenance model")
			default:
				autoUpdate[key] = value
				im.Report.Warn("auto-update.json field preserved in maintenance.autoUpdate: " + key)
			}
		}
	} else {
		im.Report.Warn("user-configs/auto-update.json missing; defaults used")
	}

	coreChannel := "stable"
	resourceSource := defaultResourceSource()
	cliUnknown := false
	cliPath := im.maaCliConfigPath()
	if cliPath != "" && fileExists(cliPath) {
		data, err := os.ReadFile(cliPath)
		if err != nil {
			return nil, err
		}
		var doc map[string]any
		if err := toml.Unmarshal(data, &doc); err != nil {
			return nil, errors.New("cli.toml is corrupt: " + err.Error())
		}
		sum, _, _ := fileSHA256(cliPath)
		im.Report.AddFile(2, FileReport{Path: "maa-config/cli.toml", SHA256: sum, Rows: map[string]int{}})
		if core, ok := doc["core"].(map[string]any); ok {
			if channel, ok := core["channel"].(string); ok {
				coreChannel = normalizeCoreChannel(channel)
				if coreChannel == "stable" && !strings.EqualFold(strings.TrimSpace(channel), "stable") {
					im.Report.Warn("cli.toml [core].channel invalid; stable used")
				}
			}
			for key := range core {
				if key != "channel" {
					im.Report.Drop("maa-config/cli.toml", "core."+key, "unknown core key removed")
				}
			}
		}
		if _, ok := doc["cli"]; ok {
			im.Report.Drop("maa-config/cli.toml", "cli", "CLI self-update settings removed")
		}
		if resource, ok := doc["resource"].(map[string]any); ok {
			cliUnknown = im.mergeResourceSource(resource, resourceSource)
		}
		for key := range doc {
			if key != "core" && key != "cli" && key != "resource" {
				im.Report.Drop("maa-config/cli.toml", key, "unknown section removed")
				cliUnknown = true
			}
		}
	} else {
		im.Report.Warn("cli.toml missing; maintenance defaults used")
	}
	_ = cliUnknown
	return map[string]any{
		"coreChannel":    coreChannel,
		"resourceSource": resourceSource,
		"autoUpdate":     autoUpdate,
		"lastJob":        nil,
	}, nil
}

func defaultResourceSource() map[string]any {
	return map[string]any{
		"autoUpdate":          false,
		"warnOnUpdateFailure": false,
		"source":              "git",
		"git": map[string]any{
			"backend": "git",
			"branch":  nil,
			"url":     officialResourceGitURL,
		},
		"mirrorchyan": map[string]any{
			"cdk":           false,
			"checkInterval": 600,
		},
	}
}

func normalizeCoreChannel(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "beta":
		return "beta"
	case "alpha", "nightly":
		return "alpha"
	default:
		return "stable"
	}
}

func (im *Importer) mergeResourceSource(resource map[string]any, target map[string]any) bool {
	if v, ok := resource["auto_update"].(bool); ok {
		target["autoUpdate"] = v
	}
	if v, ok := resource["warn_on_update_failure"].(bool); ok {
		target["warnOnUpdateFailure"] = v
	}
	sourceTable, hasSource := resource["source"].(map[string]any)
	remoteTable, hasRemote := resource["remote"].(map[string]any)
	if hasSource && hasRemote {
		im.Report.Warn("cli.toml [resource] has both source and legacy remote; source takes precedence")
	}
	git := target["git"].(map[string]any)
	mirror := target["mirrorchyan"].(map[string]any)
	sourceKind := "git"
	if hasSource {
		if t, ok := sourceTable["type"].(string); ok && strings.EqualFold(strings.TrimSpace(t), "mirrorchyan") {
			sourceKind = "mirrorchyan"
		}
	}
	target["source"] = sourceKind

	read := func(key string) (any, bool) {
		if hasSource {
			if v, ok := sourceTable[key]; ok {
				return v, true
			}
		}
		if hasRemote {
			if v, ok := remoteTable[key]; ok {
				return v, true
			}
		}
		if v, ok := resource[key]; ok {
			return v, true
		}
		return nil, false
	}
	if value, ok := read("url"); ok {
		if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
			git["url"] = strings.TrimSpace(text)
			if git["url"] != officialResourceGitURL {
				im.Report.Warn("cli.toml resource source uses non-official git URL")
			}
		}
	}
	if value, ok := read("backend"); ok {
		if text, ok := value.(string); ok {
			if strings.EqualFold(strings.TrimSpace(text), "libgit2") {
				git["backend"] = "libgit2"
			} else {
				git["backend"] = "git"
			}
		}
	}
	if value, ok := read("branch"); ok {
		if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
			git["branch"] = strings.TrimSpace(text)
		} else {
			git["branch"] = nil
		}
	}
	if value, ok := read("cdk"); ok {
		cdk, prompt, note := normalizeCDK(value)
		mirror["cdk"] = cdk
		if prompt {
			im.Report.Warn("cli.toml MirrorChyan cdk prompt (true) cannot be migrated; set to false")
		}
		if note != "" {
			im.Report.Drop("maa-config/cli.toml", "resource.source.cdk", note)
		}
	}
	if value, ok := read("check_interval"); ok {
		if n, ok := finiteInt(value); ok && n >= 0 {
			mirror["checkInterval"] = n
		} else {
			im.Report.Warn("cli.toml MirrorChyan check_interval invalid; 600 used")
		}
	}
	known := map[string]struct{}{"auto_update": {}, "warn_on_update_failure": {}, "source": {}, "remote": {}, "url": {}, "backend": {}, "branch": {}, "cdk": {}, "check_interval": {}}
	unknown := false
	for key := range resource {
		if _, ok := known[key]; !ok {
			im.Report.Drop("maa-config/cli.toml", "resource."+key, "unknown resource key removed")
			unknown = true
		}
	}
	for tableName, table := range map[string]map[string]any{"source": sourceTable, "remote": remoteTable} {
		for key := range table {
			switch key {
			case "type", "url", "backend", "branch", "cdk", "check_interval":
			default:
				im.Report.Drop("maa-config/cli.toml", "resource."+tableName+"."+key, "unknown resource key removed")
				unknown = true
			}
		}
	}
	return unknown
}

func normalizeCDK(value any) (any, bool, string) {
	switch typed := value.(type) {
	case nil:
		return false, false, ""
	case bool:
		if typed {
			return false, true, ""
		}
		return false, false, ""
	case string:
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" {
			return false, false, ""
		}
		return trimmed, false, ""
	case map[string]any:
		if env, ok := typed["env"].(string); ok && strings.TrimSpace(env) != "" {
			return map[string]any{"env": strings.TrimSpace(env)}, false, ""
		}
		if cmdRaw, ok := typed["cmd"].([]any); ok {
			cmd := make([]string, 0, len(cmdRaw))
			valid := true
			for _, item := range cmdRaw {
				text, ok := item.(string)
				if !ok {
					valid = false
					break
				}
				cmd = append(cmd, text)
			}
			if valid && len(cmd) > 0 {
				return map[string]any{"cmd": cmd}, false, ""
			}
		}
	}
	return false, false, "unsupported cdk shape set to false"
}
