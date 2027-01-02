package task

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

type ParamError struct {
	Pointer string
	Code    string
	Message string
}

func (e *ParamError) Error() string {
	return e.Message
}

func paramErr(field, format string, args ...any) *ParamError {
	return &ParamError{
		Pointer: "/params/" + field,
		Code:    "validation.invalid_argument",
		Message: fmt.Sprintf(format, args...),
	}
}

var clientTypes = map[string]struct{}{
	"Official": {},
	"Bilibili": {},
	"Txwy":     {},
	"YoStarEN": {},
	"YoStarJP": {},
	"YoStarKR": {},
}

var operatorRoles = map[string]struct{}{
	"Unknown": {}, "Pioneer": {}, "Warrior": {}, "Tank": {},
	"Sniper": {}, "Caster": {}, "Medic": {}, "Support": {}, "Special": {},
}

var infrastFacilities = map[string]struct{}{
	"Mfg": {}, "Trade": {}, "Power": {}, "Control": {}, "Reception": {},
	"Office": {}, "Recycle": {}, "Dorm": {}, "Processing": {}, "Training": {}, "AssistantChange": {},
}

var emptyArrayKept = map[Type]map[string]struct{}{
	TypeFight:        {"stages": {}},
	TypeInfrast:      {"facility": {}},
	TypeOperProgress: {"plans": {}},
	TypeRecruit:      {"confirm": {}, "select": {}},
	TypeSwitchTheme:  {"themes": {}},
}

func CompileRaw(taskType string, raw json.RawMessage, clientType string) (json.RawMessage, *ParamError) {
	params, decodeErr := decodeParams(raw)
	if decodeErr != nil {
		return nil, paramErr("", "params 必须是 JSON 对象")
	}
	normalized, normalizeErr := NormalizeParams(taskType, params, clientType)
	if normalizeErr != nil {
		return nil, normalizeErr
	}
	data, marshalErr := json.Marshal(normalized)
	if marshalErr != nil {
		return nil, paramErr("", "params 无法序列化")
	}
	return data, nil
}

func decodeParams(raw json.RawMessage) (map[string]any, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return map[string]any{}, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("not an object")
	}
	return obj, nil
}

func NormalizeParams(taskType string, raw map[string]any, clientType string) (map[string]any, *ParamError) {
	if Type(taskType) == TypeVideoRecognition {
		return nil, paramErr("type", "VideoRecognition 不可用")
	}
	if _, ok := builtins[Type(taskType)]; !ok {
		return nil, paramErr("type", "未知任务类型 %q", taskType)
	}
	params := cloneMap(raw)
	applyCommonAliases(params)
	keep := emptyArrayKept[Type(taskType)]
	var err *ParamError
	switch Type(taskType) {
	case TypeStartUp:
		params, err = normalizeStartUp(params, clientType)
	case TypeCloseDown:
		params, err = normalizeCloseDown(params, clientType)
	case TypeFight:
		params, err = normalizeFight(params, clientType)
	case TypeRecruit:
		params, err = normalizeRecruit(params)
	case TypeInfrast:
		params, err = normalizeInfrast(params)
	case TypeMall:
		params, err = normalizeMall(params)
	case TypeAward:
		params, err = normalizeAward(params)
	case TypeRoguelike:
		params, err = normalizeRoguelike(params)
	case TypeReclamation:
		params, err = normalizeReclamation(params)
	case TypeDepot, TypeOperBox:
		params, err = normalizeToggle(params)
	case TypeSwitchTheme:
		params, err = normalizeSwitchTheme(params)
	case TypeOperProgress:
		params, err = normalizeOperProgress(params)
	case TypeGacha:
		params, err = normalizeGacha(params)
	case TypeMiniGame:
		params, err = normalizeMiniGame(params)
	case TypeStrongholdProtocol:
		params, err = normalizeStrongholdProtocol(params)
	case TypeCopilot:
		params, err = normalizeCopilot(params)
	case TypeSSSCopilot:
		params, err = normalizeSSSCopilot(params)
	case TypeParadoxCopilot:
		params, err = normalizeParadoxCopilot(params)
	case TypeCustom, TypeSingleStep:
		params = pruneEmpty(params, keep)
	}
	if err != nil {
		return nil, err
	}
	return pruneEmpty(params, keep), nil
}

func applyCommonAliases(params map[string]any) {
	renameKey(params, "clientType", "client_type")
	renameKey(params, "accountName", "account_name")
	renameKey(params, "medicineExpireDays", "medicine_expire_days")
	if value, ok := params["expiringMedicine"]; ok {
		delete(params, "expiringMedicine")
		if _, exists := params["medicine_expire_days"]; !exists {
			if n, ok := coerceInt(value); ok && n > 0 {
				params["medicine_expire_days"] = 2
			} else {
				params["medicine_expire_days"] = 0
			}
		}
	}
	if legacy, ok := params["find_play_time_target"]; ok {
		if current, exists := params["find_playTime_target"]; exists {
			if !valuesEqual(current, legacy) {
				params["_conflict_find_play_time_target"] = true
			}
		} else {
			params["find_playTime_target"] = legacy
		}
		delete(params, "find_play_time_target")
	}
	delete(params, "adbPath")
	delete(params, "address")
}

func renameKey(params map[string]any, from, to string) {
	if value, ok := params[from]; ok {
		if _, exists := params[to]; !exists {
			params[to] = value
		}
		delete(params, from)
	}
}

func valuesEqual(a, b any) bool {
	ab, _ := json.Marshal(a)
	bb, _ := json.Marshal(b)
	return bytes.Equal(ab, bb)
}

func cloneMap(source map[string]any) map[string]any {
	out := make(map[string]any, len(source))
	for key, value := range source {
		out[key] = cloneValue(value)
	}
	return out
}

func cloneValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return cloneMap(typed)
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = cloneValue(item)
		}
		return out
	default:
		return typed
	}
}

func pruneEmpty(params map[string]any, keep map[string]struct{}) map[string]any {
	for key, value := range params {
		if value == nil {
			delete(params, key)
			continue
		}
		if text, ok := value.(string); ok && text == "" {
			delete(params, key)
			continue
		}
		if list, ok := value.([]any); ok && len(list) == 0 {
			if _, preserved := keep[key]; !preserved {
				delete(params, key)
			}
		}
		if list, ok := value.([]string); ok && len(list) == 0 {
			if _, preserved := keep[key]; !preserved {
				delete(params, key)
			}
		}
	}
	return params
}

func coerceInt(value any) (int, bool) {
	switch typed := value.(type) {
	case int:
		return typed, true
	case int64:
		return int(typed), true
	case float64:
		if math.Trunc(typed) == typed && !math.IsInf(typed, 0) && !math.IsNaN(typed) {
			return int(typed), true
		}
	case json.Number:
		if n, err := typed.Int64(); err == nil {
			return int(n), true
		}
		if f, err := typed.Float64(); err == nil && math.Trunc(f) == f {
			return int(f), true
		}
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return 0, false
		}
		if n, err := strconv.Atoi(text); err == nil {
			return n, true
		}
		if f, err := strconv.ParseFloat(text, 64); err == nil && math.Trunc(f) == f {
			return int(f), true
		}
	}
	return 0, false
}

func coerceFloat(value any) (float64, bool) {
	switch typed := value.(type) {
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case float64:
		return typed, !math.IsNaN(typed) && !math.IsInf(typed, 0)
	case json.Number:
		f, err := typed.Float64()
		return f, err == nil
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(text, 64)
		return f, err == nil
	}
	return 0, false
}

func coerceBool(value any) (bool, bool) {
	if b, ok := value.(bool); ok {
		return b, true
	}
	if text, ok := value.(string); ok {
		switch strings.ToLower(strings.TrimSpace(text)) {
		case "true":
			return true, true
		case "false":
			return false, true
		}
	}
	return false, false
}

func isOmitted(value any) bool {
	return value == nil || value == ""
}

func normalizeIntField(params map[string]any, key string) (int, bool, *ParamError) {
	value, ok := params[key]
	if !ok || isOmitted(value) {
		delete(params, key)
		return 0, false, nil
	}
	n, ok := coerceInt(value)
	if !ok {
		return 0, false, paramErr(key, "%s 必须是整数", key)
	}
	params[key] = n
	return n, true, nil
}

func normalizeBoolField(params map[string]any, key string) *ParamError {
	value, ok := params[key]
	if !ok || value == nil {
		return nil
	}
	b, ok := coerceBool(value)
	if !ok {
		return paramErr(key, "%s 必须是布尔值", key)
	}
	params[key] = b
	return nil
}

func normalizeStringField(params map[string]any, key string) *ParamError {
	value, ok := params[key]
	if !ok || value == nil {
		return nil
	}
	text, ok := value.(string)
	if !ok {
		return paramErr(key, "%s 必须是字符串", key)
	}
	params[key] = strings.TrimSpace(text)
	return nil
}

func normalizeCommaArray(params map[string]any, key string) {
	value, ok := params[key]
	if !ok || value == nil {
		return
	}
	if list, ok := value.([]any); ok {
		out := make([]string, 0, len(list))
		for _, item := range list {
			if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
				out = append(out, strings.TrimSpace(text))
			}
		}
		params[key] = out
		return
	}
	text, ok := value.(string)
	if !ok {
		return
	}
	parts := strings.Split(text, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	params[key] = out
}

func normalizeStringArray(value any) ([]string, bool) {
	switch typed := value.(type) {
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			text, ok := item.(string)
			if !ok {
				return nil, false
			}
			out = append(out, text)
		}
		return out, true
	case []string:
		out := append([]string(nil), typed...)
		return out, true
	case string:
		if typed == "" {
			return []string{}, true
		}
		parts := strings.Split(typed, ",")
		out := make([]string, 0, len(parts))
		for _, part := range parts {
			out = append(out, strings.TrimSpace(part))
		}
		return out, true
	default:
		return nil, false
	}
}

func normalizeIntArray(value any) ([]int, bool) {
	list, ok := value.([]any)
	if !ok {
		if typed, ok := value.([]int); ok {
			return append([]int(nil), typed...), true
		}
		return nil, false
	}
	out := make([]int, 0, len(list))
	for _, item := range list {
		n, ok := coerceInt(item)
		if !ok {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}
