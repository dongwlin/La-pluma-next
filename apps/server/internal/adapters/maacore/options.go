package maacore

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
	"github.com/dongwlin/La-pluma-next/packages/maa-go"
)

var touchModeAliases = map[string]string{
	"adb":          "adb",
	"minitouch":    "minitouch",
	"maatouch":     "maatouch",
	"macplaytools": "MacPlayTools",
	"maafwadb":     "MaaFwAdb",
	"mumuextras":   "MumuExtras",
}

type normalizedOptions struct {
	TouchMode           string `json:"touchMode"`
	DeploymentWithPause string `json:"deploymentWithPause"`
	AdbLiteEnabled      string `json:"adbLiteEnabled"`
	KillAdbOnExit       string `json:"killAdbOnExit"`
	ClientType          string `json:"clientType"`
	Preset              string `json:"preset,omitempty"`
}

func normalizeTouchMode(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "maatouch", nil
	}
	normalized, ok := touchModeAliases[strings.ToLower(trimmed)]
	if !ok {
		return "", fmt.Errorf("maacore: unsupported touch_mode %q", trimmed)
	}
	return normalized, nil
}

func normalizeBoolOption(value any, fallback bool) (string, error) {
	switch typed := value.(type) {
	case nil:
		if fallback {
			return "1", nil
		}
		return "0", nil
	case bool:
		if typed {
			return "1", nil
		}
		return "0", nil
	case string:
		text := strings.ToLower(strings.TrimSpace(typed))
		switch text {
		case "1", "true", "yes", "on":
			return "1", nil
		case "0", "false", "no", "off", "":
			return "0", nil
		}
	}
	return "", fmt.Errorf("maacore: invalid boolean instance option %v", value)
}

func normalizedForConnection(conn usecase.CoreConnection) (normalizedOptions, error) {
	out := normalizedOptions{
		TouchMode: "maatouch", DeploymentWithPause: "0", AdbLiteEnabled: "0", KillAdbOnExit: "0",
		ClientType: strings.TrimSpace(conn.ClientType), Preset: profile.RuntimePreset(conn.Preset),
	}
	options := conn.InstanceOptions
	if out.Preset == profile.PresetPlayCover {
		out.TouchMode = "MacPlayTools"
	} else if raw, ok := options["touch_mode"]; ok {
		text, ok := raw.(string)
		if !ok {
			return out, fmt.Errorf("maacore: touch_mode must be a string")
		}
		mode, err := normalizeTouchMode(text)
		if err != nil {
			return out, err
		}
		out.TouchMode = mode
	}
	var err error
	if out.DeploymentWithPause, err = normalizeBoolOption(options["deployment_with_pause"], false); err != nil {
		return out, err
	}
	if out.AdbLiteEnabled, err = normalizeBoolOption(options["adb_lite_enabled"], false); err != nil {
		return out, err
	}
	if out.KillAdbOnExit, err = normalizeBoolOption(options["kill_adb_on_exit"], false); err != nil {
		return out, err
	}
	if out.ClientType == "" {
		if raw, ok := options["client_type"].(string); ok {
			out.ClientType = strings.TrimSpace(raw)
		}
	}
	return out, nil
}

func sessionOptions(conn usecase.CoreConnection) ([]maa.InstanceOption, error) {
	normalized, err := normalizedForConnection(conn)
	if err != nil {
		return nil, err
	}
	options := make([]maa.InstanceOption, 0, 5)
	options = append(options, maa.InstanceOption{Key: maa.InstanceOptionTouchMode, Value: normalized.TouchMode})
	options = append(options, maa.InstanceOption{Key: maa.InstanceOptionDeploymentPause, Value: normalized.DeploymentWithPause})
	options = append(options, maa.InstanceOption{Key: maa.InstanceOptionAdbLite, Value: normalized.AdbLiteEnabled})
	options = append(options, maa.InstanceOption{Key: maa.InstanceOptionKillAdbOnExit, Value: normalized.KillAdbOnExit})
	if normalized.ClientType != "" {
		options = append(options, maa.InstanceOption{Key: maa.InstanceOptionClientType, Value: normalized.ClientType})
	}
	return options, nil
}

func connectionSignature(conn usecase.CoreConnection) (string, error) {
	normalized, err := normalizedForConnection(conn)
	if err != nil {
		return "", err
	}
	document := struct {
		ADBPath string            `json:"adbPath"`
		Address string            `json:"address"`
		Config  string            `json:"config"`
		Options normalizedOptions `json:"options"`
	}{ADBPath: conn.ADBPath, Address: conn.Address, Config: conn.Config, Options: normalized}
	data, err := json.Marshal(document)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func cloneCoreConnection(conn usecase.CoreConnection) usecase.CoreConnection {
	copied := conn
	if conn.InstanceOptions != nil {
		copied.InstanceOptions = make(map[string]any, len(conn.InstanceOptions))
		for key, value := range conn.InstanceOptions {
			copied.InstanceOptions[key] = value
		}
	}
	return copied
}
