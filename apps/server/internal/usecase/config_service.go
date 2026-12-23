package usecase

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/operator"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

var ConfigNamespaces = []string{"ui", "automation", "notifications", "preview", "maintenance"}

type OperatorDirectory interface {
	HasOperator(ctx context.Context, id string) bool
}

type ConfigService struct {
	store     SettingsRepository
	operators OperatorDirectory
}

func NewConfigService(store SettingsRepository) *ConfigService {
	return &ConfigService{store: store}
}

func (s *ConfigService) SetOperatorDirectory(directory OperatorDirectory) {
	s.operators = directory
}

func (s *ConfigService) Namespaces() []string {
	out := make([]string, len(ConfigNamespaces))
	copy(out, ConfigNamespaces)
	return out
}

func validateNamespace(namespace string) bool {
	for _, candidate := range ConfigNamespaces {
		if candidate == namespace {
			return true
		}
	}
	return false
}

func (s *ConfigService) Get(ctx context.Context, namespace string) (SettingRecord, *fault.Error) {
	if !validateNamespace(namespace) {
		return SettingRecord{}, fault.NotFound("config.namespace_not_found", "配置类型不存在", "namespace 不在可配置集合中")
	}
	record, found, err := s.store.GetSetting(ctx, namespace)
	if err != nil {
		return SettingRecord{}, fault.Internal("读取配置失败")
	}
	if !found {
		return SettingRecord{}, fault.NotFound("config.namespace_not_found", "配置不存在", "尚未写入该配置类型")
	}
	return record, nil
}

func (s *ConfigService) Put(ctx context.Context, namespace string, document json.RawMessage, expectedRevision *int64, nowMs int64) (SettingRecord, *fault.Error) {
	if !validateNamespace(namespace) {
		return SettingRecord{}, fault.NotFound("config.namespace_not_found", "配置类型不存在", "namespace 不在可配置集合中")
	}
	normalized, err := s.validateConfigDocument(ctx, namespace, document)
	if err != nil {
		return SettingRecord{}, err
	}
	record, storeErr := s.store.PutSetting(ctx, namespace, normalized, expectedRevision, nowMs)
	if storeErr != nil {
		if storeErr == ErrRevisionConflict {
			return SettingRecord{}, fault.Conflict("config.revision_conflict", "配置已被更新", "revision 与当前记录不一致")
		}
		return SettingRecord{}, fault.Internal("保存配置失败")
	}
	return record, nil
}

func decodeObject(raw json.RawMessage) (map[string]any, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return nil, false
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, false
	}
	obj, ok := value.(map[string]any)
	return obj, ok
}

func encodeObject(obj map[string]any) json.RawMessage {
	data, err := json.Marshal(obj)
	if err != nil {
		return json.RawMessage("{}")
	}
	return data
}

func (s *ConfigService) validateConfigDocument(ctx context.Context, namespace string, raw json.RawMessage) (json.RawMessage, *fault.Error) {
	obj, ok := decodeObject(raw)
	if !ok {
		return nil, fault.Validation("/", "validation.invalid_argument", "配置文档必须是 JSON 对象")
	}
	switch namespace {
	case "ui":
		operatorValue, exists := obj["operatorId"]
		if !exists || operatorValue == nil {
			obj["operatorId"] = operator.DefaultID
		} else {
			text, ok := operatorValue.(string)
			if !ok || strings.TrimSpace(text) == "" {
				return nil, fault.Validation("/operatorId", "validation.invalid_argument", "operatorId 必须是非空字符串")
			}
			text = strings.TrimSpace(text)
			if s.operators != nil && !s.operators.HasOperator(ctx, text) {
				return nil, fault.Validation("/operatorId", "validation.invalid_argument", "operatorId 不在干员目录中")
			}
			obj["operatorId"] = text
		}
		if value, exists := obj["signature"]; !exists || value == nil {
			obj["signature"] = ""
		} else if _, ok := value.(string); !ok {
			return nil, fault.Validation("/signature", "validation.invalid_argument", "signature 必须是字符串")
		}
		for _, key := range []string{"combatTasks", "roguelikeTasks"} {
			if value, exists := obj[key]; exists && value != nil {
				if _, ok := value.(map[string]any); !ok {
					return nil, fault.Validation("/"+key, "validation.invalid_argument", key+" 必须是对象")
				}
			}
		}
	case "automation":
		if _, exists := obj["activeProfileId"]; exists {
			return nil, fault.Validation("/activeProfileId", "validation.invalid_argument", "activeProfileId 由 profiles.active 管理")
		}
	case "notifications":
		if value, exists := obj["enabled"]; exists && value != nil {
			if _, ok := value.(bool); !ok {
				return nil, fault.Validation("/enabled", "validation.invalid_argument", "enabled 必须是布尔值")
			}
		}
		if value, exists := obj["channels"]; exists && value != nil {
			channels, ok := value.(map[string]any)
			if !ok {
				return nil, fault.Validation("/channels", "validation.invalid_argument", "channels 必须是对象")
			}
			for name, rawChannel := range channels {
				channel, ok := rawChannel.(map[string]any)
				if !ok {
					return nil, fault.Validation("/channels/"+name, "validation.invalid_argument", "通知渠道必须是对象")
				}
				if enabled, exists := channel["enabled"]; exists && enabled != nil {
					if _, ok := enabled.(bool); !ok {
						return nil, fault.Validation("/channels/"+name+"/enabled", "validation.invalid_argument", "enabled 必须是布尔值")
					}
				}
			}
		}
	case "preview":
		if value, exists := obj["defaultMode"]; exists && value != nil {
			text, ok := value.(string)
			if !ok || (text != "off" && text != "snapshot" && text != "live") {
				return nil, fault.Validation("/defaultMode", "validation.invalid_argument", "defaultMode 必须是 off、snapshot 或 live")
			}
		}
		if value, exists := obj["snapshotIntervalSeconds"]; exists && value != nil {
			number, ok := jsonInt(value)
			if !ok || number < 1 || number > 60 {
				return nil, fault.Validation("/snapshotIntervalSeconds", "validation.invalid_argument", "snapshotIntervalSeconds 必须是 1 至 60 的整数")
			}
		}
	case "maintenance":
		if value, exists := obj["coreChannel"]; exists && value != nil {
			text, ok := value.(string)
			if !ok || (text != "stable" && text != "beta" && text != "alpha") {
				return nil, fault.Validation("/coreChannel", "validation.invalid_argument", "coreChannel 必须是 stable、beta 或 alpha")
			}
		}
		if value, exists := obj["autoUpdate"]; exists && value != nil {
			settings, ok := value.(map[string]any)
			if !ok {
				return nil, fault.Validation("/autoUpdate", "validation.invalid_argument", "autoUpdate 必须是对象")
			}
			for _, key := range []string{"enabled", "updateCore"} {
				if raw, exists := settings[key]; exists && raw != nil {
					if _, ok := raw.(bool); !ok {
						return nil, fault.Validation("/autoUpdate/"+key, "validation.invalid_argument", key+" 必须是布尔值")
					}
				}
			}
		}
		if value, exists := obj["resourceSource"]; exists && value != nil {
			source, ok := value.(map[string]any)
			if !ok {
				return nil, fault.Validation("/resourceSource", "validation.invalid_argument", "resourceSource 必须是对象")
			}
			if raw, exists := source["source"]; exists && raw != nil {
				text, ok := raw.(string)
				if !ok || (text != "git" && text != "mirrorchyan") {
					return nil, fault.Validation("/resourceSource/source", "validation.invalid_argument", "source 必须是 git 或 mirrorchyan")
				}
			}
		}
	}
	return encodeObject(obj), nil
}

func jsonInt(value any) (int64, bool) {
	switch typed := value.(type) {
	case json.Number:
		n, err := typed.Int64()
		return n, err == nil
	case float64:
		if math.Trunc(typed) == typed {
			return int64(typed), true
		}
	case int64:
		return typed, true
	}
	return 0, false
}
