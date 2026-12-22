package task

import (
	"math"
	"strconv"
	"strings"
)

var roguelikeThemes = map[string]struct{}{
	"Phantom": {}, "Mizuki": {}, "Sami": {}, "Sarkaz": {}, "JieGarden": {}, "BlackFlow": {},
}

var roguelikeModes = map[string]map[int]struct{}{
	"Phantom":   {0: {}, 1: {}, 4: {}, 6: {}, 7: {}},
	"Mizuki":    {0: {}, 1: {}, 4: {}, 6: {}, 7: {}},
	"Sami":      {0: {}, 1: {}, 4: {}, 5: {}, 6: {}, 7: {}},
	"Sarkaz":    {0: {}, 1: {}, 4: {}, 6: {}, 7: {}, 10001: {}},
	"JieGarden": {0: {}, 1: {}, 4: {}, 6: {}, 7: {}, 20001: {}},
	"BlackFlow": {0: {}, 1: {}, 30001: {}, 30003: {}},
}

var roguelikeBooleans = []string{
	"use_support", "use_nonfriend_support", "investment_enabled", "investment_with_more_score",
	"stop_when_investment_full", "start_with_elite_two", "only_start_with_elite_two",
	"stop_at_final_boss", "stop_at_max_level", "refresh_trader_with_dice", "use_foldartal",
	"check_collapsal_paradigms", "double_check_collapsal_paradigms", "monthly_squad_auto_iterate",
	"monthly_squad_check_comms", "deep_exploration_auto_iterate", "collectible_mode_shopping",
	"blackflow_start_utopia",
}

var roguelikeStrings = []string{
	"squad", "roles", "core_char", "first_floor_foldartal", "collectible_mode_squad",
	"collectible_mode_roles", "start_with_seed",
}

var roguelikeInts = []string{"starts_count", "difficulty", "investments_count"}

var roguelikeStringArrays = []string{"start_foldartal_list", "expected_collapsal_paradigms"}

var blackflowAnimals = map[string]struct{}{
	"swaddled_cat": {}, "swaddled_dog": {}, "swaddled_cerberus": {}, "swaddled_feathered_serpent": {},
}

var blackflowRewards = map[string]struct{}{
	"unnumbered_item": {}, "survey_advance": {}, "space_lease": {}, "regression_compensation": {},
	"forest_ride": {}, "nest_parasitism": {}, "pegasus": {}, "hippogriff": {}, "dragon": {},
	"hydra": {}, "bai_ze": {}, "golden_crow": {},
}

var blackflowStrategies = map[string]struct{}{
	"baby_animal": {}, "investment": {}, "burn_with_investment": {}, "burn": {},
	"ending1": {}, "ending2": {}, "ending3": {},
}

var blackflowCultivationTargets = map[string]struct{}{
	"swaddled_cat": {}, "swaddled_feathered_serpent": {}, "swaddled_dog": {}, "swaddled_cerberus": {},
}

var startListKeys = map[string]struct{}{
	"hot_water": {}, "shield": {}, "ingot": {}, "hope": {}, "random": {}, "key": {}, "dice": {}, "ideas": {},
}

var reclamationThemes = map[string]struct{}{"Tales": {}, "RelaunchAnchor": {}}
var reclamationModes = map[string]map[int]struct{}{
	"Tales":          {0: {}, 1: {}},
	"RelaunchAnchor": {16: {}, 32: {}, 48: {}},
}

func normalizeRoguelike(params map[string]any) (map[string]any, *ParamError) {
	if conflict, _ := params["_conflict_find_play_time_target"].(bool); conflict {
		return nil, paramErr("find_playTime_target", "Roguelike.params 同时包含 find_play_time_target 与 find_playTime_target 且取值不同")
	}
	delete(params, "_conflict_find_play_time_target")
	if err := normalizeStringField(params, "theme"); err != nil {
		return nil, err
	}
	theme := "Phantom"
	if value, ok := params["theme"].(string); ok && value != "" {
		theme = value
	}
	if _, ok := roguelikeThemes[theme]; !ok {
		return nil, paramErr("theme", "Roguelike.params.theme 必须是合法主题")
	}
	mode := 0
	if value, ok := params["mode"]; ok && !isOmitted(value) {
		n, ok := coerceInt(value)
		if !ok {
			return nil, paramErr("mode", "Roguelike.params.mode 必须是整数")
		}
		params["mode"] = n
		mode = n
	}
	if _, ok := roguelikeModes[theme][mode]; !ok {
		return nil, paramErr("mode", "Roguelike.params.mode %d 不适用于 %s 主题", mode, theme)
	}
	for _, key := range roguelikeBooleans {
		if err := normalizeBoolField(params, key); err != nil {
			return nil, err
		}
	}
	for _, key := range roguelikeStrings {
		if err := normalizeStringField(params, key); err != nil {
			return nil, err
		}
	}
	for _, key := range roguelikeInts {
		if _, _, err := normalizeIntField(params, key); err != nil {
			return nil, err
		}
	}
	for _, key := range roguelikeStringArrays {
		if value, ok := params[key]; ok && !isOmitted(value) {
			list, ok := normalizeStringArray(value)
			if !ok {
				return nil, paramErr(key, "%s 必须是字符串数组", key)
			}
			params[key] = list
		}
	}
	if value, ok := params["find_playTime_target"]; ok && !isOmitted(value) {
		n, ok := coerceInt(value)
		if !ok || n < 1 || n > 3 {
			return nil, paramErr("find_playTime_target", "find_playTime_target 必须是 1、2 或 3")
		}
		params["find_playTime_target"] = n
	}
	if mode == 20001 && params["find_playTime_target"] == nil {
		return nil, paramErr("find_playTime_target", "find_playTime_target 在 mode 20001 下必填")
	}
	onlyElite, _ := params["only_start_with_elite_two"].(bool)
	startElite, _ := params["start_with_elite_two"].(bool)
	if onlyElite && !startElite {
		return nil, paramErr("only_start_with_elite_two", "only_start_with_elite_two 只能与 start_with_elite_two 同时使用")
	}
	if mode != 4 && (startElite || onlyElite) {
		return nil, paramErr("start_with_elite_two", "start_with_elite_two 仅在 mode 4 下可用")
	}
	if value, ok := params["core_char_list"]; ok && !isOmitted(value) {
		if err := validateCoreCharList(value); err != nil {
			return nil, err
		}
	}
	if value, ok := params["collectible_mode_start_list"]; ok && !isOmitted(value) {
		raw, ok := value.(map[string]any)
		if !ok {
			return nil, paramErr("collectible_mode_start_list", "collectible_mode_start_list 必须是对象")
		}
		for key, item := range raw {
			if _, known := startListKeys[key]; !known {
				continue
			}
			if _, ok := coerceBool(item); !ok {
				return nil, paramErr("collectible_mode_start_list."+key, "%s 必须是布尔值", key)
			}
		}
	}
	if value, ok := params["blackflow_strategy"]; ok && !isOmitted(value) {
		text, ok := value.(string)
		if !ok {
			return nil, paramErr("blackflow_strategy", "blackflow_strategy 必须是字符串")
		}
		if _, ok := blackflowStrategies[text]; !ok {
			return nil, paramErr("blackflow_strategy", "blackflow_strategy 必须是合法策略")
		}
	}
	if value, ok := params["blackflow_cultivation_target"]; ok && !isOmitted(value) {
		text, ok := value.(string)
		if !ok {
			return nil, paramErr("blackflow_cultivation_target", "blackflow_cultivation_target 必须是字符串")
		}
		if _, ok := blackflowCultivationTargets[text]; !ok {
			return nil, paramErr("blackflow_cultivation_target", "blackflow_cultivation_target 必须是合法培养目标")
		}
	}
	if mode == 30003 && params["blackflow_start_animals"] == nil {
		return nil, paramErr("blackflow_start_animals", "blackflow_start_animals 在 mode 30003 下必填")
	}
	if value, ok := params["blackflow_start_animals"]; ok && !isOmitted(value) {
		list, ok := normalizeStringArray(value)
		if !ok {
			return nil, paramErr("blackflow_start_animals", "blackflow_start_animals 必须是动物标识字符串数组")
		}
		if len(list) > 2 {
			return nil, paramErr("blackflow_start_animals", "blackflow_start_animals 最多包含两项")
		}
		countSerpent := 0
		for _, animal := range list {
			if _, ok := blackflowAnimals[animal]; !ok {
				return nil, paramErr("blackflow_start_animals", "blackflow_start_animals 含未知动物 %s", animal)
			}
			if animal == "swaddled_feathered_serpent" {
				countSerpent++
			}
		}
		if countSerpent > 1 {
			return nil, paramErr("blackflow_start_animals", "blackflow_start_animals 最多包含一项襁褓羽蛇")
		}
		params["blackflow_start_animals"] = list
	}
	if mode == 30003 && params["blackflow_start_rewards"] == nil {
		return nil, paramErr("blackflow_start_rewards", "blackflow_start_rewards 在 mode 30003 下必填")
	}
	if value, ok := params["blackflow_start_rewards"]; ok && !isOmitted(value) {
		n, ok := coerceInt(value)
		if !ok || n < 0 || n > 0xFFF {
			return nil, paramErr("blackflow_start_rewards", "blackflow_start_rewards 必须是 0 至 4095 的整数")
		}
		params["blackflow_start_rewards"] = n
	}
	utopia, _ := params["blackflow_start_utopia"].(bool)
	if utopia {
		value, ok := params["blackflow_start_reward_priority"]
		if !ok {
			return nil, paramErr("blackflow_start_reward_priority", "blackflow_start_reward_priority 在 blackflow_start_utopia 启用时必须是奖励标识数组")
		}
		list, ok := normalizeStringArray(value)
		if !ok || len(list) == 0 {
			return nil, paramErr("blackflow_start_reward_priority", "blackflow_start_reward_priority 在 blackflow_start_utopia 启用时必须是奖励标识数组")
		}
		seen := map[string]struct{}{}
		for _, reward := range list {
			if _, known := blackflowRewards[reward]; !known {
				return nil, paramErr("blackflow_start_reward_priority", "blackflow_start_reward_priority 含未知奖励 %s", reward)
			}
			if _, dup := seen[reward]; dup {
				return nil, paramErr("blackflow_start_reward_priority", "blackflow_start_reward_priority 不能包含重复奖励 %s", reward)
			}
			seen[reward] = struct{}{}
		}
		params["blackflow_start_reward_priority"] = list
	}
	return params, nil
}

func validateCoreCharList(value any) *ParamError {
	list, ok := value.([]any)
	if !ok {
		return paramErr("core_char_list", "core_char_list 必须是 { name, use_support? } 对象数组")
	}
	for _, item := range list {
		record, ok := item.(map[string]any)
		if !ok {
			return paramErr("core_char_list", "core_char_list 必须是 { name, use_support? } 对象数组")
		}
		if _, ok := record["name"].(string); !ok {
			return paramErr("core_char_list", "core_char_list 必须是 { name, use_support? } 对象数组")
		}
	}
	return nil
}

func normalizeReclamation(params map[string]any) (map[string]any, *ParamError) {
	if err := normalizeStringField(params, "theme"); err != nil {
		return nil, err
	}
	theme := "Tales"
	if value, ok := params["theme"].(string); ok && value != "" {
		theme = value
	}
	if _, ok := reclamationThemes[theme]; !ok {
		return nil, paramErr("theme", "Reclamation.params.theme 必须是 Tales 或 RelaunchAnchor")
	}
	var mode *int
	if value, ok := params["mode"]; ok && !isOmitted(value) {
		n, ok := coerceInt(value)
		if !ok {
			return nil, paramErr("mode", "Reclamation.params.mode 必须是整数")
		}
		params["mode"] = n
		mode = &n
	}
	if mode == nil {
		if theme != "Tales" {
			return nil, paramErr("mode", "Reclamation.params.mode 在 %s 主题下必填", theme)
		}
	} else if _, ok := reclamationModes[theme][*mode]; !ok {
		return nil, paramErr("mode", "Reclamation.params.mode %d 不适用于 %s 主题", *mode, theme)
	}
	if err := normalizeBoolField(params, "clear_store"); err != nil {
		return nil, err
	}
	if value, ok := params["tools_to_craft"]; ok && !isOmitted(value) {
		list, ok := normalizeStringArray(value)
		if !ok {
			return nil, paramErr("tools_to_craft", "tools_to_craft 必须是非空工具名数组")
		}
		for _, tool := range list {
			if strings.TrimSpace(tool) == "" {
				return nil, paramErr("tools_to_craft", "tools_to_craft 必须是非空工具名数组")
			}
		}
		params["tools_to_craft"] = list
	}
	if theme == "Tales" && mode != nil && *mode == 1 {
		list, _ := params["tools_to_craft"].([]string)
		if len(list) == 0 {
			return nil, paramErr("tools_to_craft", "tools_to_craft 在沙洲遗闻模式 1 下必填")
		}
	}
	if err := normalizeIntFieldRequired(params, "increment_mode", 0, 1); err != nil {
		return nil, err
	}
	if err := normalizeIntFieldRequired(params, "num_craft_batches", 1, math.MaxInt); err != nil {
		return nil, err
	}
	return params, nil
}

func normalizeToggle(params map[string]any) (map[string]any, *ParamError) {
	if err := normalizeBoolField(params, "enable"); err != nil {
		return nil, err
	}
	for key := range params {
		if key != "enable" {
			delete(params, key)
		}
	}
	return params, nil
}

func normalizeSwitchTheme(params map[string]any) (map[string]any, *ParamError) {
	value, ok := params["themes"]
	if !ok {
		return nil, paramErr("themes", "SwitchTheme.params.themes 必须是主题名称字符串数组")
	}
	list, ok := normalizeStringArray(value)
	if !ok || len(list) == 0 {
		return nil, paramErr("themes", "SwitchTheme.params.themes 必须是主题名称字符串数组")
	}
	for _, theme := range list {
		if strings.TrimSpace(theme) == "" {
			return nil, paramErr("themes", "SwitchTheme.params.themes 必须是主题名称字符串数组")
		}
	}
	params["themes"] = list
	return params, nil
}

var operProgressFields = map[string]struct{}{
	"name": {}, "role": {}, "elite": {}, "skill_level": {}, "skill_mastery": {},
}

func normalizeOperProgress(params map[string]any) (map[string]any, *ParamError) {
	value, ok := params["plans"]
	if !ok {
		return nil, paramErr("plans", "OperProgress.params.plans 必须是培养计划数组")
	}
	list, ok := value.([]any)
	if !ok {
		return nil, paramErr("plans", "OperProgress.params.plans 必须是培养计划数组")
	}
	if len(list) == 0 {
		return nil, paramErr("plans", "OperProgress.params.plans 至少包含一项培养计划")
	}
	out := make([]map[string]any, 0, len(list))
	for index, item := range list {
		plan, ok := item.(map[string]any)
		if !ok {
			return nil, paramErr("plans", "OperProgress.params.plans[%d] 必须是对象", index)
		}
		prefix := "plans/" + strconv.Itoa(index)
		clean := map[string]any{}
		for key, fieldValue := range plan {
			if _, allowed := operProgressFields[key]; !allowed {
				return nil, paramErr(prefix, "OperProgress.params.plans[%d] 包含不支持的培养字段", index)
			}
			clean[key] = fieldValue
		}
		name, ok := clean["name"].(string)
		if !ok || strings.TrimSpace(name) == "" {
			return nil, paramErr(prefix+"/name", "OperProgress.params.plans[%d].name 必须是非空干员名", index)
		}
		if role, exists := clean["role"]; exists && role != nil {
			text, ok := role.(string)
			if !ok {
				return nil, paramErr(prefix+"/role", "OperProgress.params.plans[%d].role 必须是干员职业标识", index)
			}
			if _, ok := operatorRoles[text]; !ok {
				return nil, paramErr(prefix+"/role", "OperProgress.params.plans[%d].role 必须是干员职业标识", index)
			}
		}
		if elite, exists := clean["elite"]; exists && !isOmitted(elite) {
			n, ok := coerceInt(elite)
			if !ok || n < 1 || n > 2 {
				return nil, paramErr(prefix+"/elite", "OperProgress.params.plans[%d].elite 必须是 1 或 2", index)
			}
			clean["elite"] = n
		} else {
			delete(clean, "elite")
		}
		if skill, exists := clean["skill_level"]; exists && !isOmitted(skill) {
			n, ok := coerceInt(skill)
			if !ok || n < 2 || n > 7 {
				return nil, paramErr(prefix+"/skill_level", "OperProgress.params.plans[%d].skill_level 必须是 2 至 7 的整数", index)
			}
			clean["skill_level"] = n
		} else {
			delete(clean, "skill_level")
		}
		if mastery, exists := clean["skill_mastery"]; exists && !isOmitted(mastery) {
			levels, ok := normalizeIntArray(mastery)
			if !ok || len(levels) != 3 {
				return nil, paramErr(prefix+"/skill_mastery", "OperProgress.params.plans[%d].skill_mastery 必须是三个 0 至 3 的整数", index)
			}
			hasPositive := false
			for _, level := range levels {
				if level < 0 || level > 3 {
					return nil, paramErr(prefix+"/skill_mastery", "OperProgress.params.plans[%d].skill_mastery 必须是三个 0 至 3 的整数", index)
				}
				if level > 0 {
					hasPositive = true
				}
			}
			clean["skill_mastery"] = levels
			if !hasPositive {
				clean["_mastery_no_target"] = true
			}
		} else {
			delete(clean, "skill_mastery")
		}
		_, hasElite := clean["elite"]
		_, hasSkill := clean["skill_level"]
		hasMasteryTarget := false
		if levels, ok := clean["skill_mastery"].([]int); ok {
			for _, level := range levels {
				if level > 0 {
					hasMasteryTarget = true
				}
			}
		}
		delete(clean, "_mastery_no_target")
		if !hasElite && !hasSkill && !hasMasteryTarget {
			return nil, paramErr(prefix, "OperProgress.params.plans[%d] 至少选择一个培养目标", index)
		}
		out = append(out, clean)
	}
	params["plans"] = out
	return params, nil
}

func normalizeCopilot(params map[string]any) (map[string]any, *ParamError) {
	if err := normalizeStringField(params, "filename"); err != nil {
		return nil, err
	}
	if value, ok := params["copilot_list"]; ok && !isOmitted(value) {
		if _, ok := value.([]any); !ok {
			return nil, paramErr("copilot_list", "copilot_list 必须是数组")
		}
	}
	for _, key := range []string{
		"enable", "formation", "ignore_requirements", "add_trust", "use_sanity_potion",
	} {
		if err := normalizeBoolField(params, key); err != nil {
			return nil, err
		}
	}
	for _, key := range []string{"loop_times", "formation_index", "support_unit_usage"} {
		if _, _, err := normalizeIntField(params, key); err != nil {
			return nil, err
		}
	}
	if err := normalizeStringField(params, "support_unit_name"); err != nil {
		return nil, err
	}
	return params, nil
}

func normalizeSSSCopilot(params map[string]any) (map[string]any, *ParamError) {
	if err := normalizeStringField(params, "filename"); err != nil {
		return nil, err
	}
	if _, _, err := normalizeIntField(params, "loop_times"); err != nil {
		return nil, err
	}
	if value, ok := params["list"]; ok && !isOmitted(value) {
		if _, ok := value.([]any); !ok {
			return nil, paramErr("list", "list 必须是数组")
		}
	}
	return params, nil
}

func normalizeParadoxCopilot(params map[string]any) (map[string]any, *ParamError) {
	if err := normalizeStringField(params, "filename"); err != nil {
		return nil, err
	}
	if err := normalizeStringField(params, "execution_strategy"); err != nil {
		return nil, err
	}
	if value, ok := params["list"]; ok && !isOmitted(value) {
		if _, ok := value.([]any); !ok {
			return nil, paramErr("list", "list 必须是数组")
		}
	}
	return params, nil
}
