package usecase

import (
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

type PreviewConfig struct {
	DefaultMode             string `json:"defaultMode"`
	SnapshotIntervalSeconds int    `json:"snapshotIntervalSeconds"`
}

func DefaultPreviewConfig() PreviewConfig {
	return PreviewConfig{DefaultMode: "snapshot", SnapshotIntervalSeconds: 10}
}

func NormalizePreviewDocument(raw map[string]any) (map[string]any, *fault.Error) {
	document := cloneNotificationMap(raw)
	if value, exists := document["defaultMode"]; !exists || value == nil || value == "" {
		document["defaultMode"] = "snapshot"
	} else if text, ok := value.(string); !ok || (text != "off" && text != "snapshot" && text != "live") {
		return nil, fault.Validation("/defaultMode", "validation.invalid_argument", "defaultMode 必须是 off、snapshot 或 live")
	}
	if value, exists := document["snapshotIntervalSeconds"]; !exists || value == nil {
		document["snapshotIntervalSeconds"] = 10
	} else if number, ok := jsonInt(value); !ok || number < 1 || number > 60 {
		return nil, fault.Validation("/snapshotIntervalSeconds", "validation.invalid_argument", "snapshotIntervalSeconds 必须是 1 至 60 的整数")
	} else {
		document["snapshotIntervalSeconds"] = number
	}
	return document, nil
}

func previewConfigFromDocument(document map[string]any) PreviewConfig {
	config := DefaultPreviewConfig()
	if text, ok := document["defaultMode"].(string); ok && (text == "off" || text == "snapshot" || text == "live") {
		config.DefaultMode = text
	}
	if number, ok := jsonInt(document["snapshotIntervalSeconds"]); ok && number >= 1 && number <= 60 {
		config.SnapshotIntervalSeconds = int(number)
	}
	return config
}
