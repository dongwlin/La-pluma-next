package task

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

type CompiledStep struct {
	Params            json.RawMessage
	Smart             bool
	Pinned            bool
	TrainingOperators []string
}

type stageMarkers struct {
	present           bool
	smart             bool
	pinned            bool
	trainingOperators []string
}

func CompileSteps(taskType string, raw json.RawMessage, clientType string) ([]CompiledStep, *ParamError) {
	params, decodeErr := decodeParams(raw)
	if decodeErr != nil {
		return nil, paramErr("", "params 必须是 JSON 对象")
	}
	normalized, normalizeErr := NormalizeParams(taskType, params, clientType)
	if normalizeErr != nil {
		return nil, normalizeErr
	}
	if Type(taskType) != TypeFight {
		data, marshalErr := json.Marshal(normalized)
		if marshalErr != nil {
			return nil, paramErr("", "params 无法序列化")
		}
		return []CompiledStep{{Params: data}}, nil
	}
	steps, expandErr := expandFightSteps(normalized, clientType)
	if expandErr != nil {
		return nil, expandErr
	}
	return steps, nil
}

func normalizeFight(params map[string]any, clientType string) (map[string]any, *ParamError) {
	markers, markerErr := readStageMarkers(params)
	if markerErr != nil {
		return nil, markerErr
	}
	rawStages, hasStages := params["stages"]
	if hasStages {
		stages, stageErr := normalizeFightStages(rawStages)
		if stageErr != nil {
			return nil, stageErr
		}
		stages = attachStageMarkers(stages, markers)
		delete(params, "stage")
		delete(params, "times")
		delete(params, "smart")
		delete(params, "pinned")
		delete(params, "trainingOperators")
		params["stages"] = stages
	} else if markers.present {
		entry := map[string]any{}
		if value, exists := params["stage"]; exists {
			entry["stage"] = value
		}
		if value, exists := params["times"]; exists {
			entry["times"] = value
		}
		if markers.smart {
			entry["smart"] = true
		}
		if markers.pinned {
			entry["pinned"] = true
		}
		if markers.trainingOperators != nil {
			entry["trainingOperators"] = markers.trainingOperators
		}
		delete(params, "stage")
		delete(params, "times")
		delete(params, "smart")
		delete(params, "pinned")
		delete(params, "trainingOperators")
		normalized, entryErr := normalizeStageObject(entry)
		stages := []any{}
		if entryErr != nil {
			return nil, entryErr
		}
		if normalized != nil {
			stages = append(stages, normalized)
		}
		params["stages"] = stages
	} else {
		if err := normalizeStringField(params, "stage"); err != nil {
			return nil, err
		}
		if _, _, err := normalizeIntField(params, "times"); err != nil {
			return nil, err
		}
	}
	if err := normalizeStringField(params, "client_type"); err != nil {
		return nil, err
	}
	if err := injectClientType(params, clientType); err != nil {
		return nil, err
	}
	if err := normalizeIntFieldRequired(params, "medicine", 0, math.MaxInt); err != nil {
		return nil, err
	}
	if err := normalizeIntFieldRequired(params, "medicine_expire_days", 0, math.MaxInt); err != nil {
		return nil, err
	}
	if err := normalizeIntFieldRequired(params, "stone", 0, math.MaxInt); err != nil {
		return nil, err
	}
	if err := normalizeIntFieldRequired(params, "series", -1, 10); err != nil {
		return nil, err
	}
	for _, key := range []string{"DrGrandet", "report_to_penguin", "report_to_yituliu"} {
		if err := normalizeBoolField(params, key); err != nil {
			return nil, err
		}
	}
	for _, key := range []string{"penguin_id", "yituliu_id"} {
		if err := normalizeStringField(params, key); err != nil {
			return nil, err
		}
	}
	if value, ok := params["drops"]; ok && !isOmitted(value) {
		drops, err := normalizeDrops(value)
		if err != nil {
			return nil, err
		}
		params["drops"] = drops
	} else {
		delete(params, "drops")
	}
	return params, nil
}

func readStageMarkers(params map[string]any) (stageMarkers, *ParamError) {
	markers := stageMarkers{}
	if value, exists := params["smart"]; exists && value != nil {
		flag, ok := coerceBool(value)
		if !ok {
			return markers, paramErr("smart", "smart 必须是布尔值")
		}
		markers.present = true
		markers.smart = flag
	}
	if value, exists := params["pinned"]; exists && value != nil {
		flag, ok := coerceBool(value)
		if !ok {
			return markers, paramErr("pinned", "pinned 必须是布尔值")
		}
		markers.present = true
		markers.pinned = flag
	}
	if value, exists := params["trainingOperators"]; exists && value != nil {
		list, ok := normalizeStringArray(value)
		if !ok {
			return markers, paramErr("trainingOperators", "trainingOperators 必须是字符串数组")
		}
		markers.present = true
		markers.trainingOperators = cleanOperatorNames(list)
	}
	return markers, nil
}

func attachStageMarkers(stages []any, markers stageMarkers) []any {
	if !markers.present || len(stages) == 0 {
		return stages
	}
	first := stages[0]
	var record map[string]any
	switch typed := first.(type) {
	case string:
		record = map[string]any{"stage": typed}
	case map[string]any:
		record = cloneMap(typed)
	default:
		return stages
	}
	if markers.smart {
		record["smart"] = true
	}
	if markers.pinned {
		record["pinned"] = true
	}
	if markers.trainingOperators != nil {
		record["trainingOperators"] = markers.trainingOperators
	}
	out := make([]any, len(stages))
	copy(out, stages)
	out[0] = record
	return out
}

func normalizeFightStages(value any) ([]any, *ParamError) {
	stages := []any{}
	switch typed := value.(type) {
	case nil:
		return stages, nil
	case []any:
		for _, raw := range typed {
			entry, err := normalizeFightStageEntry(raw)
			if err != nil {
				return nil, err
			}
			if entry != nil {
				stages = append(stages, entry)
			}
		}
	case []string:
		for _, raw := range typed {
			entry, err := normalizeFightStageEntry(raw)
			if err != nil {
				return nil, err
			}
			if entry != nil {
				stages = append(stages, entry)
			}
		}
	default:
		return nil, paramErr("stages", "stages 必须是关卡数组")
	}
	return stages, nil
}

func normalizeFightStageEntry(raw any) (any, *ParamError) {
	if text, ok := raw.(string); ok {
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			return nil, nil
		}
		return trimmed, nil
	}
	record, ok := raw.(map[string]any)
	if !ok {
		return nil, paramErr("stages", "stages 项必须是字符串或对象")
	}
	return normalizeStageObject(record)
}

func normalizeStageObject(record map[string]any) (any, *ParamError) {
	rawStage, hasStage := record["stage"]
	if !hasStage || rawStage == nil {
		return nil, nil
	}
	stage, ok := rawStage.(string)
	if !ok {
		return nil, paramErr("stages", "stages 中的 stage 必须是字符串")
	}
	stage = strings.TrimSpace(stage)
	if stage == "" {
		return nil, nil
	}
	normalized := cloneMap(record)
	normalized["stage"] = stage
	if value, exists := normalized["times"]; exists {
		if value == nil {
			delete(normalized, "times")
		} else {
			times, err := normalizeStageTimes(value)
			if err != nil {
				return nil, err
			}
			normalized["times"] = times
		}
	}
	for _, key := range []string{"smart", "pinned"} {
		value, exists := normalized[key]
		if !exists {
			continue
		}
		if value == nil {
			delete(normalized, key)
			continue
		}
		flag, ok := coerceBool(value)
		if !ok {
			return nil, paramErr("stages", "stages 中的 %s 必须是布尔值", key)
		}
		normalized[key] = flag
	}
	if value, exists := normalized["trainingOperators"]; exists {
		if value == nil {
			delete(normalized, "trainingOperators")
		} else {
			list, ok := normalizeStringArray(value)
			if !ok {
				return nil, paramErr("stages", "stages 中的 trainingOperators 必须是字符串数组")
			}
			normalized["trainingOperators"] = cleanOperatorNames(list)
		}
	}
	return normalized, nil
}

func normalizeStageTimes(value any) (string, *ParamError) {
	if text, ok := value.(string); ok {
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			return "", nil
		}
		number, ok := coerceInt(trimmed)
		if !ok {
			return "", paramErr("stages", "stages 中的 times 必须是整数")
		}
		if number <= 0 {
			return "", nil
		}
		return strconv.Itoa(number), nil
	}
	number, ok := coerceInt(value)
	if !ok {
		return "", paramErr("stages", "stages 中的 times 必须是整数")
	}
	if number <= 0 {
		return "", nil
	}
	return strconv.Itoa(number), nil
}

func cleanOperatorNames(names []string) []string {
	out := make([]string, 0, len(names))
	for _, name := range names {
		trimmed := strings.TrimSpace(name)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func expandFightSteps(normalized map[string]any, clientType string) ([]CompiledStep, *ParamError) {
	rawStages, hasStages := normalized["stages"]
	if !hasStages {
		data, err := json.Marshal(normalized)
		if err != nil {
			return nil, paramErr("", "params 无法序列化")
		}
		smart, _ := normalized["smart"].(bool)
		pinned, _ := normalized["pinned"].(bool)
		return []CompiledStep{{Params: data, Smart: smart, Pinned: pinned}}, nil
	}
	stages, ok := rawStages.([]any)
	if !ok {
		return nil, paramErr("stages", "stages 必须是关卡数组")
	}
	steps := make([]CompiledStep, 0, len(stages))
	for _, raw := range stages {
		base := cloneMap(normalized)
		delete(base, "stages")
		delete(base, "stage")
		delete(base, "times")
		delete(base, "smart")
		delete(base, "pinned")
		delete(base, "trainingOperators")
		stage := ""
		times := ""
		smart := false
		pinned := false
		var operators []string
		switch typed := raw.(type) {
		case string:
			stage = strings.TrimSpace(typed)
		case map[string]any:
			stage, _ = typed["stage"].(string)
			stage = strings.TrimSpace(stage)
			if value, exists := typed["times"]; exists && value != nil {
				if text, ok := value.(string); ok {
					times = strings.TrimSpace(text)
				}
			}
			smart, _ = typed["smart"].(bool)
			pinned, _ = typed["pinned"].(bool)
			if names, ok := normalizeStringArray(typed["trainingOperators"]); ok {
				operators = cleanOperatorNames(names)
			}
		}
		if stage == "" {
			continue
		}
		base["stage"] = stage
		if times != "" {
			number, err := normalizeStageTimes(times)
			if err != nil {
				return nil, err
			}
			if number != "" {
				parsed, _ := strconv.Atoi(number)
				base["times"] = parsed
			}
		}
		stepParams, err := normalizeFightStep(base, clientType)
		if err != nil {
			return nil, err
		}
		data, marshalErr := json.Marshal(stepParams)
		if marshalErr != nil {
			return nil, paramErr("", "params 无法序列化")
		}
		steps = append(steps, CompiledStep{
			Params: data, Smart: smart, Pinned: pinned, TrainingOperators: operators,
		})
	}
	return steps, nil
}

func normalizeFightStep(params map[string]any, clientType string) (map[string]any, *ParamError) {
	params = cloneMap(params)
	if err := normalizeStringField(params, "stage"); err != nil {
		return nil, err
	}
	if _, _, err := normalizeIntField(params, "times"); err != nil {
		return nil, err
	}
	if err := normalizeStringField(params, "client_type"); err != nil {
		return nil, err
	}
	if err := injectClientType(params, clientType); err != nil {
		return nil, err
	}
	for _, key := range []string{"medicine", "medicine_expire_days", "stone"} {
		if err := normalizeIntFieldRequired(params, key, 0, math.MaxInt); err != nil {
			return nil, err
		}
	}
	if err := normalizeIntFieldRequired(params, "series", -1, 10); err != nil {
		return nil, err
	}
	for _, key := range []string{"DrGrandet", "report_to_penguin", "report_to_yituliu"} {
		if err := normalizeBoolField(params, key); err != nil {
			return nil, err
		}
	}
	for _, key := range []string{"penguin_id", "yituliu_id"} {
		if err := normalizeStringField(params, key); err != nil {
			return nil, err
		}
	}
	if value, ok := params["drops"]; ok && !isOmitted(value) {
		drops, err := normalizeDrops(value)
		if err != nil {
			return nil, err
		}
		params["drops"] = drops
	} else {
		delete(params, "drops")
	}
	return pruneEmpty(params, nil), nil
}
