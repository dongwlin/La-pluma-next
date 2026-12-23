package usecase

import (
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

const officialResourceGitURL = "https://github.com/MaaAssistantArknights/MaaResource.git"

func DefaultMaintenanceDocument() map[string]any {
	return map[string]any{
		"coreChannel": "stable",
		"resourceSource": map[string]any{
			"autoUpdate":          false,
			"warnOnUpdateFailure": false,
			"source":              "git",
			"git": map[string]any{
				"backend": "git", "branch": nil, "url": officialResourceGitURL,
			},
			"mirrorchyan": map[string]any{
				"cdk": false, "checkInterval": 600,
			},
		},
		"autoUpdate": map[string]any{"enabled": false, "updateCore": true},
		"lastJob":    nil,
	}
}

func NormalizeMaintenanceDocument(raw map[string]any) (map[string]any, *fault.Error) {
	document := cloneNotificationMap(raw)
	channel := "stable"
	if value, exists := document["coreChannel"]; exists && value != nil {
		text, ok := value.(string)
		if !ok || (text != "stable" && text != "beta" && text != "alpha") {
			return nil, fault.Validation("/coreChannel", "validation.invalid_argument", "coreChannel 必须是 stable、beta 或 alpha")
		}
		channel = text
	}
	document["coreChannel"] = channel
	resourceSource, sourceErr := normalizeResourceSource(document["resourceSource"])
	if sourceErr != nil {
		return nil, sourceErr
	}
	document["resourceSource"] = resourceSource
	autoUpdate, autoErr := normalizeAutoUpdateDocument(document["autoUpdate"])
	if autoErr != nil {
		return nil, autoErr
	}
	document["autoUpdate"] = autoUpdate
	if value, exists := document["lastJob"]; !exists || value == nil {
		document["lastJob"] = nil
	} else if _, ok := value.(map[string]any); !ok {
		return nil, fault.Validation("/lastJob", "validation.invalid_argument", "lastJob 必须是对象或 null")
	}
	return document, nil
}

func normalizeResourceSource(value any) (map[string]any, *fault.Error) {
	source := map[string]any{}
	if value != nil {
		parsed, ok := value.(map[string]any)
		if !ok {
			return nil, fault.Validation("/resourceSource", "validation.invalid_argument", "resourceSource 必须是对象")
		}
		source = cloneNotificationMap(parsed)
	}
	for _, key := range []string{"autoUpdate", "warnOnUpdateFailure"} {
		if raw, exists := source[key]; !exists || raw == nil {
			source[key] = false
		} else if _, ok := raw.(bool); !ok {
			return nil, fault.Validation("/resourceSource/"+key, "validation.invalid_argument", key+" 必须是布尔值")
		}
	}
	kind := "git"
	if raw, exists := source["source"]; exists && raw != nil {
		text, ok := raw.(string)
		if !ok || (text != "git" && text != "mirrorchyan" && text != "local") {
			return nil, fault.Validation("/resourceSource/source", "validation.invalid_argument", "source 必须是 git、mirrorchyan 或 local")
		}
		kind = text
	}
	source["source"] = kind
	git, gitErr := normalizeResourceGit(source["git"])
	if gitErr != nil {
		return nil, gitErr
	}
	source["git"] = git
	mirror, mirrorErr := normalizeResourceMirrorChyan(source["mirrorchyan"])
	if mirrorErr != nil {
		return nil, mirrorErr
	}
	source["mirrorchyan"] = mirror
	if rawLocal, exists := source["local"]; exists && rawLocal != nil {
		local, ok := rawLocal.(map[string]any)
		if !ok {
			return nil, fault.Validation("/resourceSource/local", "validation.invalid_argument", "local 必须是对象")
		}
		cloned := cloneNotificationMap(local)
		if rawPath, exists := cloned["path"]; exists && rawPath != nil {
			if _, ok := rawPath.(string); !ok {
				return nil, fault.Validation("/resourceSource/local/path", "validation.invalid_argument", "path 必须是字符串")
			}
		}
		source["local"] = cloned
	}
	if kind == "local" {
		local, _ := source["local"].(map[string]any)
		path, _ := local["path"].(string)
		if strings.TrimSpace(path) == "" {
			return nil, fault.Validation("/resourceSource/local/path", "validation.invalid_argument", "本地资源源需要填写 path")
		}
	}
	if kind == "git" {
		url, _ := git["url"].(string)
		if strings.TrimSpace(url) == "" {
			return nil, fault.Validation("/resourceSource/git/url", "validation.invalid_argument", "Git 资源源需要填写 url")
		}
	}
	return source, nil
}

func normalizeResourceGit(value any) (map[string]any, *fault.Error) {
	git := map[string]any{"backend": "git", "branch": nil, "url": officialResourceGitURL}
	if value != nil {
		parsed, ok := value.(map[string]any)
		if !ok {
			return nil, fault.Validation("/resourceSource/git", "validation.invalid_argument", "git 必须是对象")
		}
		for key, raw := range parsed {
			git[key] = raw
		}
	}
	if backend, exists := git["backend"]; exists && backend != nil {
		text, ok := backend.(string)
		if !ok || (text != "git" && text != "libgit2") {
			return nil, fault.Validation("/resourceSource/git/backend", "validation.invalid_argument", "backend 必须是 git 或 libgit2")
		}
	} else {
		git["backend"] = "git"
	}
	if url, exists := git["url"]; !exists || url == nil {
		git["url"] = officialResourceGitURL
	} else if text, ok := url.(string); !ok || strings.TrimSpace(text) == "" {
		return nil, fault.Validation("/resourceSource/git/url", "validation.invalid_argument", "url 必须是非空字符串")
	}
	if branch, exists := git["branch"]; exists && branch != nil {
		if _, ok := branch.(string); !ok {
			return nil, fault.Validation("/resourceSource/git/branch", "validation.invalid_argument", "branch 必须是字符串或 null")
		}
	}
	if _, exists := git["branch"]; !exists {
		git["branch"] = nil
	}
	return git, nil
}

func normalizeResourceMirrorChyan(value any) (map[string]any, *fault.Error) {
	mirror := map[string]any{"cdk": false, "checkInterval": 600}
	if value != nil {
		parsed, ok := value.(map[string]any)
		if !ok {
			return nil, fault.Validation("/resourceSource/mirrorchyan", "validation.invalid_argument", "mirrorchyan 必须是对象")
		}
		for key, raw := range parsed {
			mirror[key] = raw
		}
	}
	if raw, exists := mirror["checkInterval"]; !exists || raw == nil {
		mirror["checkInterval"] = 600
	} else if n, ok := jsonInt(raw); !ok || n < 0 {
		return nil, fault.Validation("/resourceSource/mirrorchyan/checkInterval", "validation.invalid_argument", "checkInterval 必须是非负整数")
	} else {
		mirror["checkInterval"] = n
	}
	if _, exists := mirror["cdk"]; !exists {
		mirror["cdk"] = false
	} else if cdkErr := validateMirrorChyanSecretShape(mirror["cdk"]); cdkErr != nil {
		return nil, cdkErr
	}
	return mirror, nil
}

func validateMirrorChyanSecretShape(value any) *fault.Error {
	switch typed := value.(type) {
	case nil, bool, string:
		return nil
	case map[string]any:
		if env, exists := typed["env"]; exists {
			if _, ok := env.(string); !ok {
				return fault.Validation("/resourceSource/mirrorchyan/cdk", "validation.invalid_argument", "env 必须是字符串")
			}
			return nil
		}
		if cmd, exists := typed["cmd"]; exists {
			list, ok := cmd.([]any)
			if !ok {
				return fault.Validation("/resourceSource/mirrorchyan/cdk", "validation.invalid_argument", "cmd 必须是字符串数组")
			}
			for _, item := range list {
				if _, ok := item.(string); !ok {
					return fault.Validation("/resourceSource/mirrorchyan/cdk", "validation.invalid_argument", "cmd 必须是字符串数组")
				}
			}
			return nil
		}
	}
	return fault.Validation("/resourceSource/mirrorchyan/cdk", "validation.invalid_argument", "cdk 必须是 false、字符串、{env} 或 {cmd}")
}

func normalizeAutoUpdateDocument(value any) (map[string]any, *fault.Error) {
	settings := map[string]any{"enabled": false, "updateCore": true}
	if value != nil {
		parsed, ok := value.(map[string]any)
		if !ok {
			return nil, fault.Validation("/autoUpdate", "validation.invalid_argument", "autoUpdate 必须是对象")
		}
		for key, raw := range parsed {
			settings[key] = raw
		}
	}
	for _, key := range []string{"enabled", "updateCore"} {
		if raw, exists := settings[key]; exists && raw != nil {
			if _, ok := raw.(bool); !ok {
				return nil, fault.Validation("/autoUpdate/"+key, "validation.invalid_argument", key+" 必须是布尔值")
			}
		}
	}
	if _, exists := settings["enabled"]; !exists || settings["enabled"] == nil {
		settings["enabled"] = false
	}
	if _, exists := settings["updateCore"]; !exists || settings["updateCore"] == nil {
		settings["updateCore"] = true
	}
	if raw, exists := settings["lastError"]; exists && raw != nil {
		if _, ok := raw.(string); !ok {
			return nil, fault.Validation("/autoUpdate/lastError", "validation.invalid_argument", "lastError 必须是字符串")
		}
	}
	return settings, nil
}
