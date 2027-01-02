package task

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

type gachaParams struct {
	Once *bool `json:"once,omitempty" jsonschema:"description=是否单抽；false 为十连，省略时默认单抽"`
}

type miniGameParams struct {
	TaskNames  []string              `json:"task_names" jsonschema:"minItems=1,maxItems=8"`
	Sequential *bool                 `json:"sequential,omitempty"`
	Params     *miniGamePluginParams `json:"params,omitempty"`
}

type miniGamePluginParams struct {
	EventShop          *eventShopPluginParams          `json:"event_shop,omitempty"`
	AutoRaisePotential *autoRaisePotentialPluginParams `json:"auto_raise_potential,omitempty"`
}

type eventShopPluginParams struct {
	Blacklist []string `json:"blacklist"`
}

type autoRaisePotentialPluginParams struct {
	UseNormalToken *bool `json:"use_normal_token,omitempty"`
}

type strongholdProtocolParams struct {
	Mode     string `json:"mode,omitempty" jsonschema:"enum=badge,enum=score"`
	Theme    string `json:"theme,omitempty" jsonschema:"enum=Alliance,enum=Regulation"`
	Target   *int   `json:"target,omitempty"`
	Runs     *int   `json:"runs,omitempty"`
	Attempts *int   `json:"attempts,omitempty"`
}

var strongholdProtocolThemes = map[string]struct{}{
	"Alliance": {}, "Regulation": {},
}

const miniGameMaxTaskNames = 8

func normalizeGacha(params map[string]any) (map[string]any, *ParamError) {
	once := true
	if value, ok := params["once"]; ok && value != nil {
		flag, ok := coerceBool(value)
		if !ok {
			return nil, paramErr("once", "Gacha.params.once 必须是布尔值")
		}
		once = flag
	}
	return map[string]any{"once": once}, nil
}

func normalizeMiniGame(params map[string]any) (map[string]any, *ParamError) {
	rawNames, ok := params["task_names"]
	if !ok || isOmitted(rawNames) {
		return nil, paramErr("task_names", "MiniGame.params.task_names 必须是包含 1 至 8 个任务名的字符串数组")
	}
	names, ok := normalizeStringArray(rawNames)
	if !ok || len(names) == 0 || len(names) > miniGameMaxTaskNames {
		return nil, paramErr("task_names", "MiniGame.params.task_names 必须是包含 1 至 8 个任务名的字符串数组")
	}

	normalizedNames := make([]string, 0, len(names))
	seen := make(map[string]struct{}, len(names))
	hasEventShop := false
	hasAutoRaise := false
	for index, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" || len(name) > 512 || strings.ContainsAny(name, "\r\n\t") {
			return nil, paramErr("task_names", "MiniGame.params.task_names[%d] 必须是非空任务名", index)
		}
		if _, exists := seen[name]; exists {
			return nil, paramErr("task_names", "MiniGame.params.task_names 不能包含重复任务名")
		}
		seen[name] = struct{}{}
		normalizedNames = append(normalizedNames, name)
		switch name {
		case "SS@Store@Begin":
			hasEventShop = true
		case "MiniGame@AutoRaisePotential@Begin":
			hasAutoRaise = true
		}
	}

	out := map[string]any{"task_names": normalizedNames}
	if value, ok := params["sequential"]; ok && value != nil {
		flag, ok := coerceBool(value)
		if !ok {
			return nil, paramErr("sequential", "MiniGame.params.sequential 必须是布尔值")
		}
		out["sequential"] = flag
	}
	rawPluginParams, exists := params["params"]
	if !exists || rawPluginParams == nil {
		return out, nil
	}
	pluginParams, ok := rawPluginParams.(map[string]any)
	if !ok {
		return nil, paramErr("params", "MiniGame.params.params 必须是对象")
	}
	for key := range pluginParams {
		if key != "event_shop" && key != "auto_raise_potential" {
			return nil, paramErr("params", "MiniGame.params.params 包含不支持的小游戏参数 %q", key)
		}
	}

	normalizedParams := map[string]any{}
	if raw, exists := pluginParams["event_shop"]; exists && raw != nil {
		if !hasEventShop {
			return nil, paramErr("params", "event_shop 参数仅适用于 SS@Store@Begin")
		}
		entry, err := normalizeEventShopPluginParams(raw)
		if err != nil {
			return nil, err
		}
		if len(entry) > 0 {
			normalizedParams["event_shop"] = entry
		}
	}
	if raw, exists := pluginParams["auto_raise_potential"]; exists && raw != nil {
		if !hasAutoRaise {
			return nil, paramErr("params", "auto_raise_potential 参数仅适用于 MiniGame@AutoRaisePotential@Begin")
		}
		entry, err := normalizeAutoRaisePotentialPluginParams(raw)
		if err != nil {
			return nil, err
		}
		if len(entry) > 0 {
			normalizedParams["auto_raise_potential"] = entry
		}
	}
	if len(normalizedParams) > 0 {
		out["params"] = normalizedParams
	}
	return out, nil
}

func normalizeEventShopPluginParams(raw any) (map[string]any, *ParamError) {
	record, ok := raw.(map[string]any)
	if !ok {
		return nil, paramErr("params", "event_shop 必须是对象")
	}
	for key := range record {
		if key != "blacklist" {
			return nil, paramErr("params", "event_shop 包含不支持的字段 %q", key)
		}
	}
	rawBlacklist, ok := record["blacklist"]
	if !ok || rawBlacklist == nil {
		return map[string]any{}, nil
	}
	list, ok := normalizeStringArray(rawBlacklist)
	if !ok || len(list) > 100 {
		return nil, paramErr("params", "event_shop.blacklist 必须是不超过 100 项的关键词数组")
	}
	cleaned := make([]string, 0, len(list))
	seen := make(map[string]struct{}, len(list))
	for index, item := range list {
		text := strings.TrimSpace(item)
		if text == "" || len(text) > 100 || strings.ContainsAny(text, "\r\n\t") {
			return nil, paramErr("params", "event_shop.blacklist[%d] 必须是非空关键词", index)
		}
		if _, exists := seen[text]; exists {
			continue
		}
		seen[text] = struct{}{}
		cleaned = append(cleaned, text)
	}
	if len(cleaned) == 0 {
		return map[string]any{}, nil
	}
	return map[string]any{"blacklist": cleaned}, nil
}

func normalizeAutoRaisePotentialPluginParams(raw any) (map[string]any, *ParamError) {
	record, ok := raw.(map[string]any)
	if !ok {
		return nil, paramErr("params", "auto_raise_potential 必须是对象")
	}
	for key := range record {
		if key != "use_normal_token" {
			return nil, paramErr("params", "auto_raise_potential 包含不支持的字段 %q", key)
		}
	}
	rawFlag, ok := record["use_normal_token"]
	if !ok || rawFlag == nil {
		return map[string]any{}, nil
	}
	flag, ok := coerceBool(rawFlag)
	if !ok {
		return nil, paramErr("params", "auto_raise_potential.use_normal_token 必须是布尔值")
	}
	if !flag {
		return map[string]any{}, nil
	}
	return map[string]any{"use_normal_token": true}, nil
}

func normalizeStrongholdProtocol(params map[string]any) (map[string]any, *ParamError) {
	mode := "badge"
	if value, ok := params["mode"]; ok && !isOmitted(value) {
		text, ok := value.(string)
		if !ok {
			return nil, paramErr("mode", "StrongholdProtocol.params.mode 必须是 badge 或 score")
		}
		mode = strings.TrimSpace(text)
	}
	if mode != "badge" && mode != "score" {
		return nil, paramErr("mode", "StrongholdProtocol.params.mode 必须是 badge 或 score")
	}
	if mode == "score" {
		return map[string]any{"mode": mode}, nil
	}

	theme := "Regulation"
	if value, ok := params["theme"]; ok && !isOmitted(value) {
		text, ok := value.(string)
		if !ok {
			return nil, paramErr("theme", "StrongholdProtocol.params.theme 必须是 Alliance 或 Regulation")
		}
		theme = strings.TrimSpace(text)
	}
	if _, ok := strongholdProtocolThemes[theme]; !ok {
		return nil, paramErr("theme", "StrongholdProtocol.params.theme 必须是 Alliance 或 Regulation")
	}

	target := 3
	if value, ok := params["target"]; ok && !isOmitted(value) {
		n, ok := coerceInt(value)
		if !ok || (n != 3 && n != 6) {
			return nil, paramErr("target", "StrongholdProtocol.params.target 必须是 3 或 6")
		}
		target = n
	}

	runs := 60
	if value, ok := params["runs"]; ok && !isOmitted(value) {
		n, ok := coerceInt(value)
		if !ok || n < 1 || n > math.MaxInt32 {
			return nil, paramErr("runs", "StrongholdProtocol.params.runs 必须是正整数")
		}
		runs = n
	}

	attempts := 0
	if value, ok := params["attempts"]; ok && !isOmitted(value) {
		n, ok := coerceInt(value)
		if !ok || n < 0 || n > math.MaxInt32 {
			return nil, paramErr("attempts", "StrongholdProtocol.params.attempts 必须是非负整数")
		}
		attempts = n
	}

	return map[string]any{
		"mode": mode, "theme": theme, "target": target, "runs": runs, "attempts": attempts,
	}, nil
}

func CoreRequest(taskType string, params json.RawMessage) (string, json.RawMessage, error) {
	switch Type(taskType) {
	case TypeGacha:
		payload, err := gachaCoreParams(params)
		if err != nil {
			return "", nil, err
		}
		return string(TypeCustom), payload, nil
	case TypeMiniGame:
		return string(TypeCustom), params, nil
	default:
		return taskType, params, nil
	}
}

func gachaCoreParams(raw json.RawMessage) (json.RawMessage, error) {
	once := true
	trimmed := strings.TrimSpace(string(raw))
	if trimmed != "" && trimmed != "null" {
		var input map[string]any
		if err := json.Unmarshal(raw, &input); err != nil {
			return nil, fmt.Errorf("Gacha params must be a JSON object")
		}
		if value, ok := input["once"]; ok && value != nil {
			flag, ok := value.(bool)
			if !ok {
				return nil, fmt.Errorf("Gacha.params.once must be a boolean")
			}
			once = flag
		}
	}
	taskName := "GachaTenTimes"
	if once {
		taskName = "GachaOnce"
	}
	payload, err := json.Marshal(map[string]any{"task_names": []string{taskName}})
	if err != nil {
		return nil, err
	}
	return payload, nil
}
