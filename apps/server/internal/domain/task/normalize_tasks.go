package task

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

func normalizeStartUp(params map[string]any, clientType string) (map[string]any, *ParamError) {
	out := map[string]any{}
	for _, key := range []string{"client_type", "account_name", "start_game_enabled"} {
		if value, ok := params[key]; ok {
			out[key] = value
		}
	}
	if err := normalizeStringField(out, "client_type"); err != nil {
		return nil, err
	}
	if err := normalizeStringField(out, "account_name"); err != nil {
		return nil, err
	}
	if err := normalizeBoolField(out, "start_game_enabled"); err != nil {
		return nil, err
	}
	if err := injectClientType(out, clientType); err != nil {
		return nil, err
	}
	return out, nil
}

func normalizeCloseDown(params map[string]any, clientType string) (map[string]any, *ParamError) {
	out := map[string]any{}
	if value, ok := params["client_type"]; ok {
		out["client_type"] = value
	}
	if err := normalizeStringField(out, "client_type"); err != nil {
		return nil, err
	}
	if err := injectClientType(out, clientType); err != nil {
		return nil, err
	}
	return out, nil
}

func injectClientType(params map[string]any, clientType string) *ParamError {
	value, ok := params["client_type"]
	if !ok || value == "" || value == nil {
		trimmed := strings.TrimSpace(clientType)
		if trimmed != "" {
			params["client_type"] = trimmed
			value = trimmed
		}
	}
	if value != nil && value != "" {
		text, ok := value.(string)
		if !ok {
			return paramErr("client_type", "client_type 必须是字符串")
		}
		if _, ok := clientTypes[text]; !ok {
			return paramErr("client_type", "client_type 必须是 Official/Bilibili/Txwy/YoStarEN/YoStarJP/YoStarKR 之一")
		}
	}
	return nil
}

func normalizeFight(params map[string]any, clientType string) (map[string]any, *ParamError) {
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

func normalizeIntFieldRequired(params map[string]any, key string, minValue, maxValue int) *ParamError {
	n, present, err := normalizeIntField(params, key)
	if err != nil || !present {
		return err
	}
	if n < minValue || n > maxValue {
		if maxValue == math.MaxInt {
			return paramErr(key, "%s 不能小于 %d", key, minValue)
		}
		return paramErr(key, "%s 必须是 %d 至 %d 的整数", key, minValue, maxValue)
	}
	return nil
}

func normalizeDrops(value any) (map[string]int, *ParamError) {
	out := map[string]int{}
	switch typed := value.(type) {
	case map[string]int:
		for key, count := range typed {
			if count <= 0 {
				return nil, paramErr("drops", "掉落目标数量必须为正整数")
			}
			out[strings.TrimSpace(key)] = count
		}
	case map[string]any:
		for key, raw := range typed {
			count, ok := coerceInt(raw)
			if !ok || count <= 0 {
				return nil, paramErr("drops", "掉落目标数量必须为正整数")
			}
			out[strings.TrimSpace(key)] = count
		}
	case string:
		trimmed := strings.TrimSpace(typed)
		if strings.HasPrefix(trimmed, "{") {
			var parsed map[string]any
			if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil {
				return normalizeDrops(parsed)
			}
		}
		entries := strings.Split(typed, ",")
		for _, entry := range entries {
			trimmed := strings.TrimSpace(entry)
			if trimmed == "" {
				continue
			}
			parts := strings.SplitN(trimmed, "=", 2)
			if len(parts) != 2 {
				return nil, paramErr("drops", "掉落目标格式应为物品 ID=数量，多个目标用逗号分隔")
			}
			id := strings.TrimSpace(parts[0])
			count, err := strconv.Atoi(strings.TrimSpace(parts[1]))
			if id == "" || err != nil || count <= 0 {
				return nil, paramErr("drops", "掉落目标格式应为物品 ID=数量，多个目标用逗号分隔")
			}
			out[id] = count
		}
	default:
		return nil, paramErr("drops", "drops 必须是对象或物品 ID=数量 字符串")
	}
	return out, nil
}

func normalizeRecruit(params map[string]any) (map[string]any, *ParamError) {
	for _, key := range []string{"refresh", "force_refresh", "set_time", "expedite"} {
		if err := normalizeBoolField(params, key); err != nil {
			return nil, err
		}
	}
	skipRobot, _ := params["skip_robot"].(bool)
	if _, hasPreserve := params["preserve_tags"]; !hasPreserve && skipRobot {
		params["preserve_tags"] = []string{"支援机械"}
	}
	delete(params, "skip_robot")
	normalizeCommaArray(params, "preserve_tags")
	normalizeCommaArray(params, "first_tags")
	for _, key := range []string{"preserve_tags", "first_tags"} {
		if value, ok := params[key]; ok {
			if _, ok := normalizeStringArray(value); !ok {
				return nil, paramErr(key, "%s 必须是字符串数组", key)
			}
		}
	}
	for _, key := range []string{"select", "confirm"} {
		if value, ok := params[key]; ok && value != nil {
			list, ok := normalizeIntArray(value)
			if !ok {
				return nil, paramErr(key, "%s 必须是星级整数数组", key)
			}
			params[key] = list
		}
	}
	if _, _, err := normalizeIntField(params, "times"); err != nil {
		return nil, err
	}
	if err := normalizeIntFieldRequired(params, "level3_recruitment_permit_reserve", 0, math.MaxInt); err != nil {
		return nil, err
	}
	if err := normalizeIntFieldRequired(params, "extra_tags_mode", 0, 2); err != nil {
		return nil, err
	}
	if _, _, err := normalizeIntField(params, "expedite_times"); err != nil {
		return nil, err
	}
	if value, ok := params["recruitment_time"]; ok && !isOmitted(value) {
		raw, ok := value.(map[string]any)
		if !ok {
			return nil, paramErr("recruitment_time", "recruitment_time 必须是对象")
		}
		normalized := make(map[string]int, len(raw))
		for level, minutes := range raw {
			n, ok := coerceInt(minutes)
			if !ok {
				return nil, paramErr("recruitment_time", "recruitment_time 值必须是整数")
			}
			normalized[level] = n
		}
		params["recruitment_time"] = normalized
	}
	return params, nil
}

func normalizeInfrast(params map[string]any) (map[string]any, *ParamError) {
	mode, present, err := normalizeIntField(params, "mode")
	if err != nil {
		return nil, err
	}
	if present && mode != 0 && mode != 10000 && mode != 20000 {
		return nil, paramErr("mode", "Infrast.params.mode 必须是 0、10000 或 20000")
	}
	if value, ok := params["threshold"]; ok && !isOmitted(value) {
		f, ok := coerceFloat(value)
		if !ok || f < 0 || f > 1 {
			return nil, paramErr("threshold", "threshold 必须是 0 至 1 的数字")
		}
		params["threshold"] = f
	}
	if value, ok := params["facility"]; ok && !isOmitted(value) {
		list, ok := normalizeStringArray(value)
		if !ok {
			return nil, paramErr("facility", "facility 必须是设施数组")
		}
		for _, item := range list {
			if _, ok := infrastFacilities[item]; !ok {
				return nil, paramErr("facility", "facility 只能包含合法设施名")
			}
		}
		params["facility"] = list
	}
	for _, key := range []string{"filename", "drones"} {
		if err := normalizeStringField(params, key); err != nil {
			return nil, err
		}
	}
	if drones, ok := params["drones"].(string); ok && drones != "" {
		switch drones {
		case "_NotUse", "Money", "SyntheticJade", "CombatRecord", "PureGold", "OriginStone", "Chip":
		default:
			return nil, paramErr("drones", "drones 必须是 Core 支持的无人机用途枚举")
		}
	}
	for _, key := range []string{"plan_index"} {
		if _, _, err := normalizeIntField(params, key); err != nil {
			return nil, err
		}
	}
	for _, key := range []string{
		"replenish", "continue_training", "dorm_notstationed_enabled", "dorm_trust_enabled",
		"reception_message_board", "reception_clue_exchange", "reception_send_clue",
		"fiammetta_recovery_enabled", "use_pinus_sylvestris", "use_perception_information",
		"use_worldly_plight", "use_abyssal_hunter",
	} {
		if err := normalizeBoolField(params, key); err != nil {
			return nil, err
		}
	}
	if value, ok := params["fiammetta_targets"]; ok && !isOmitted(value) {
		list, ok := normalizeStringArray(value)
		if !ok {
			return nil, paramErr("fiammetta_targets", "fiammetta_targets 必须是字符串数组")
		}
		params["fiammetta_targets"] = list
	}
	filename, _ := params["filename"].(string)
	if mode == 10000 && strings.TrimSpace(filename) == "" {
		return nil, paramErr("filename", "自定义换班需要填写排班文件路径")
	}
	if mode == 10000 {
		if _, ok := params["plan_index"]; !ok {
			params["plan_index"] = 0
		}
	}
	return params, nil
}

func normalizeMall(params map[string]any) (map[string]any, *ParamError) {
	for _, key := range []string{"buy_first", "blacklist"} {
		normalizeCommaArray(params, key)
		if value, ok := params[key]; ok {
			if _, ok := normalizeStringArray(value); !ok {
				return nil, paramErr(key, "%s 必须是字符串数组", key)
			}
		}
	}
	for _, key := range []string{
		"visit_friends", "shopping", "force_shopping_if_credit_full", "only_buy_discount",
		"reserve_max_credit", "credit_fight",
	} {
		if err := normalizeBoolField(params, key); err != nil {
			return nil, err
		}
	}
	if _, _, err := normalizeIntField(params, "formation_index"); err != nil {
		return nil, err
	}
	return params, nil
}

func normalizeAward(params map[string]any) (map[string]any, *ParamError) {
	for _, key := range []string{"award", "mail", "recruit", "orundum", "mining", "specialaccess", "signinevent"} {
		if err := normalizeBoolField(params, key); err != nil {
			return nil, err
		}
	}
	return params, nil
}
