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
	if namespace == "maintenance" {
		if object, ok := decodeObject(record.DocumentJSON); ok {
			normalized, normalizeErr := NormalizeMaintenanceDocument(object)
			if normalizeErr != nil {
				return SettingRecord{}, fault.Internal("维护配置损坏")
			}
			encoded, encodeErr := json.Marshal(normalized)
			if encodeErr != nil {
				return SettingRecord{}, fault.Internal("序列化维护配置失败")
			}
			record.DocumentJSON = encoded
		}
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
		if value, exists := obj["displayName"]; !exists || value == nil {
			obj["displayName"] = ""
		} else if _, ok := value.(string); !ok {
			return nil, fault.Validation("/displayName", "validation.invalid_argument", "displayName 必须是字符串")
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
		normalized, notificationErr := NormalizeNotificationDocument(obj)
		if notificationErr != nil {
			return nil, notificationErr
		}
		return encodeObject(normalized), nil
	case "preview":
		normalized, previewErr := NormalizePreviewDocument(obj)
		if previewErr != nil {
			return nil, previewErr
		}
		return encodeObject(normalized), nil
	case "maintenance":
		normalized, maintenanceErr := NormalizeMaintenanceDocument(obj)
		if maintenanceErr != nil {
			return nil, maintenanceErr
		}
		return encodeObject(normalized), nil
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
	case int:
		return int64(typed), true
	case int32:
		return int64(typed), true
	case int64:
		return typed, true
	}
	return 0, false
}
