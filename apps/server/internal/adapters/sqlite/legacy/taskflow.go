package legacy

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/task"
)

var commandToType = map[string]string{
	"startup":        "StartUp",
	"closedown":      "CloseDown",
	"fight":          "Fight",
	"recruit":        "Recruit",
	"infrast":        "Infrast",
	"mall":           "Mall",
	"award":          "Award",
	"roguelike":      "Roguelike",
	"reclamation":    "Reclamation",
	"copilot":        "Copilot",
	"ssscopilot":     "SSSCopilot",
	"paradoxcopilot": "ParadoxCopilot",
	"operprogress":   "OperProgress",
	"switchtheme":    "SwitchTheme",
	"depot":          "Depot",
	"operbox":        "OperBox",
	"custom":         "Custom",
	"singlestep":     "SingleStep",
	"userdataupdate": "UserDataUpdate",
	"depotmaintain":  "DepotMaintain",
}

var stringParamKeys = map[string]struct{}{
	"filename": {}, "stage": {}, "account_name": {}, "penguin_id": {}, "yituliu_id": {},
	"theme": {}, "squad": {}, "roles": {}, "core_char": {}, "blackflow_strategy": {},
	"blackflow_cultivation_target": {}, "support_unit_usage": {}, "support_unit_1": {},
	"support_unit_2": {}, "execution_strategy": {}, "client_type": {}, "drones": {},
	"start_with_seed": {},
}

var commaArrayKeys = map[string]struct{}{
	"buy_first": {}, "blacklist": {}, "first_tags": {}, "preserve_tags": {},
}

var emptyArrayKept = map[string]map[string]struct{}{
	"Infrast": {"facility": {}}, "OperProgress": {"plans": {}}, "Recruit": {"confirm": {}, "select": {}},
	"SwitchTheme": {"themes": {}}, "DepotMaintain": {"planList": {}},
}

func (im *Importer) normalizeTaskFlow(raw []any, profileID, clientType string) []map[string]any {
	expanded := make([]any, 0, len(raw))
	for _, item := range raw {
		entry, ok := item.(map[string]any)
		if !ok {
			im.Report.Warn("taskFlow entry is not an object for profile " + profileID)
			continue
		}
		expanded = append(expanded, im.expandEntry(entry, profileID)...)
	}
	out := make([]map[string]any, 0, len(expanded))
	for _, item := range expanded {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		normalized := im.normalizeTaskFlowEntry(entry, profileID, clientType)
		if normalized == nil {
			continue
		}
		out = append(out, normalized)
	}
	out = ensureUniqueTaskIDs(out, im.Report)
	return out
}

func (im *Importer) expandEntry(entry map[string]any, profileID string) []any {
	entryType := resolveEntryType(entry)
	if entryType == "CloseDown" {
		params, _ := entry["params"].(map[string]any)
		if params != nil {
			_, hasDepot := params["recognizeDepotBeforeClose"]
			_, hasOperBox := params["recognizeOperBoxBeforeClose"]
			if hasDepot || hasOperBox {
				depot, _ := params["recognizeDepotBeforeClose"].(bool)
				operbox, _ := params["recognizeOperBoxBeforeClose"].(bool)
				id, _ := entry["id"].(string)
				if id == "" {
					id = "closedown"
				}
				enabled := true
				if value, ok := entry["enabled"].(bool); ok {
					enabled = value
				}
				base := map[string]any{"enabled": enabled}
				if required, ok := entry["required"].(bool); ok {
					base["required"] = required
				}
				result := make([]any, 0, 3)
				if depot {
					item := map[string]any{}
					for k, v := range base {
						item[k] = v
					}
					item["id"] = id + "#depot"
					item["name"] = "关闭前仓库识别"
					item["type"] = "Depot"
					item["params"] = map[string]any{"enable": true}
					result = append(result, item)
				}
				if operbox {
					item := map[string]any{}
					for k, v := range base {
						item[k] = v
					}
					item["id"] = id + "#operbox"
					item["name"] = "关闭前干员识别"
					item["type"] = "OperBox"
					item["params"] = map[string]any{"enable": true}
					result = append(result, item)
				}
				cleaned := cloneRecord(entry)
				paramsCopy := cloneRecord(params)
				if hasDepot {
					delete(paramsCopy, "recognizeDepotBeforeClose")
					im.Report.Drop("taskFlow:"+profileID, "params.recognizeDepotBeforeClose", "expanded to explicit CloseDown pre-step")
				}
				if hasOperBox {
					delete(paramsCopy, "recognizeOperBoxBeforeClose")
					im.Report.Drop("taskFlow:"+profileID, "params.recognizeOperBoxBeforeClose", "expanded to explicit CloseDown pre-step")
				}
				cleaned["params"] = paramsCopy
				result = append(result, cleaned)
				return result
			}
		}
	}
	if entryType == "Fight" {
		if split := im.splitFightEntry(entry, profileID); split != nil {
			return split
		}
	}
	return []any{entry}
}

func resolveEntryType(entry map[string]any) string {
	if taskType, ok := entry["taskType"].(string); ok && strings.TrimSpace(taskType) != "" {
		return strings.TrimSpace(taskType)
	}
	if typ, ok := entry["type"].(string); ok && strings.TrimSpace(typ) != "" {
		return strings.TrimSpace(typ)
	}
	commandID := ""
	if value, ok := entry["commandId"].(string); ok {
		commandID = strings.TrimSpace(value)
	} else if id, ok := entry["id"].(string); ok {
		parts := strings.SplitN(id, "-", 2)
		commandID = parts[0]
	}
	return commandToType[strings.ToLower(commandID)]
}

func (im *Importer) splitFightEntry(entry map[string]any, profileID string) []any {
	params, _ := entry["params"].(map[string]any)
	if params == nil {
		return nil
	}
	rawStages, hasStages := params["stages"]
	stages, stagesIsArray := rawStages.([]any)
	type stageEntry struct {
		stage string
		times any
	}
	entries := make([]stageEntry, 0)
	if hasStages && stagesIsArray && len(stages) > 0 {
		for _, raw := range stages {
			switch typed := raw.(type) {
			case string:
				if strings.TrimSpace(typed) != "" {
					entries = append(entries, stageEntry{stage: strings.TrimSpace(typed)})
				}
			case map[string]any:
				stage, _ := typed["stage"].(string)
				if strings.TrimSpace(stage) == "" {
					continue
				}
				for _, key := range []string{"smart", "pinned", "trainingOperators"} {
					if _, ok := typed[key]; ok {
						im.Report.Drop("taskFlow:"+profileID, "params.stages."+key, "legacy UI-only fight stage field")
					}
				}
				times := normalizeLegacyTimes(typed["times"])
				var timeValue any
				if times != "" {
					timeValue = times
				}
				entries = append(entries, stageEntry{stage: strings.TrimSpace(stage), times: timeValue})
			}
		}
	}
	if len(entries) == 0 {
		stage, _ := params["stage"].(string)
		if strings.TrimSpace(stage) == "" {
			im.Report.Warn("fight taskFlow entry dropped: empty stage for profile " + profileID)
			return nil
		}
		times := normalizeLegacyTimes(params["times"])
		var timeValue any
		if times != "" {
			timeValue = times
		}
		entries = append(entries, stageEntry{stage: strings.TrimSpace(stage), times: timeValue})
	}
	baseID, _ := entry["id"].(string)
	base := cloneRecord(entry)
	baseParams := cloneRecord(params)
	delete(baseParams, "stages")
	delete(baseParams, "stage")
	delete(baseParams, "times")
	for _, key := range []string{"smart", "pinned", "trainingOperators"} {
		if _, ok := baseParams[key]; ok {
			delete(baseParams, key)
			im.Report.Drop("taskFlow:"+profileID, "params."+key, "legacy UI-only fight field")
		}
	}
	base["params"] = baseParams
	result := make([]any, 0, len(entries))
	for index, stage := range entries {
		item := cloneRecord(base)
		itemParams := cloneRecord(baseParams)
		itemParams["stage"] = stage.stage
		if stage.times != nil {
			itemParams["times"] = stage.times
		}
		item["params"] = itemParams
		if index == 0 {
			item["id"] = baseID
		} else if baseID != "" {
			item["id"] = baseID + "#" + strconv.Itoa(index+1)
		}
		result = append(result, item)
	}
	return result
}

func normalizeLegacyTimes(value any) string {
	text := ""
	switch typed := value.(type) {
	case string:
		text = strings.TrimSpace(typed)
	case json.Number:
		text = typed.String()
	case float64:
		if math.Trunc(typed) == typed {
			text = strconv.FormatInt(int64(typed), 10)
		} else {
			text = strconv.FormatFloat(typed, 'f', -1, 64)
		}
	case int:
		text = strconv.Itoa(typed)
	case int64:
		text = strconv.FormatInt(typed, 10)
	}
	if text == "" {
		return ""
	}
	parsed, err := strconv.ParseFloat(text, 64)
	if err != nil || parsed <= 0 {
		return ""
	}
	return text
}

func (im *Importer) normalizeTaskFlowEntry(entry map[string]any, profileID, clientType string) map[string]any {
	rawType := resolveEntryType(entry)
	if rawType == "" {
		im.Report.Warn("taskFlow entry dropped: unknown type for profile " + profileID)
		return nil
	}
	if rawType == "VideoRecognition" {
		im.Report.Warn("taskFlow entry dropped: VideoRecognition excluded")
		return nil
	}
	if _, ok := task.Lookup(rawType); !ok {
		if rawType != string(task.PseudoUserDataUpdate) && rawType != string(task.PseudoDepotMaintain) {
			im.Report.Warn("taskFlow entry dropped: unsupported type " + rawType)
			return nil
		}
	}
	enabled := true
	if value, exists := entry["enabled"]; exists && value != nil {
		if b, ok := value.(bool); ok {
			enabled = b
		} else {
			im.Report.Warn("taskFlow entry enabled invalid; default true used")
		}
	}
	required := true
	if value, exists := entry["required"]; exists && value != nil {
		if b, ok := value.(bool); ok {
			required = b
		} else {
			im.Report.Warn("taskFlow entry required invalid; default true used")
		}
	}
	id := ""
	if value, ok := entry["id"].(string); ok {
		id = strings.TrimSpace(value)
	}
	rawParams, _ := entry["params"].(map[string]any)
	if rawParams == nil {
		if _, exists := entry["params"]; exists && entry["params"] != nil {
			im.Report.Warn("taskFlow entry params not object; empty params used")
		}
		rawParams = map[string]any{}
	}
	params := cloneRecord(rawParams)
	if err := im.transformLegacyParams(rawType, params, profileID); err != nil {
		im.Report.Warn("taskFlow entry dropped: " + err.Error())
		return nil
	}
	var normalized map[string]any
	var paramErr *task.ParamError
	if rawType == string(task.PseudoUserDataUpdate) || rawType == string(task.PseudoDepotMaintain) {
		normalized = normalizePseudoParams(rawType, params, im.Report)
	} else {
		normalized, paramErr = task.NormalizeParams(rawType, params, clientType)
		if paramErr != nil {
			if enabled {
				im.Report.Warn("taskFlow entry dropped for " + profileID + ": " + paramErr.Error())
				return nil
			}
			normalized = params
		}
	}
	paramsJSON, err := canonicalBytes(normalized)
	if err != nil {
		im.Report.Warn("taskFlow entry dropped: params cannot serialize")
		return nil
	}
	name := ""
	if value, ok := entry["name"].(string); ok {
		name = strings.TrimSpace(value)
	}
	if name == "" {
		name = rawType
	}
	result := map[string]any{
		"id":     id,
		"name":   name,
		"type":   rawType,
		"params": json.RawMessage(paramsJSON),
	}
	if !enabled {
		result["enabled"] = false
	}
	if !required {
		result["required"] = false
	}
	if value, exists := entry["daysOfWeek"]; exists && value != nil {
		if days, ok := normalizeDaysOfWeek(value); ok && len(days) > 0 {
			result["daysOfWeek"] = days
		} else {
			im.Report.Warn("taskFlow daysOfWeek invalid; ignored")
		}
	}
	if value, exists := entry["dailyOnce"]; exists && value != nil {
		if b, ok := value.(bool); ok && b {
			result["dailyOnce"] = true
		}
	}
	knownTop := map[string]struct{}{
		"id": {}, "name": {}, "taskType": {}, "type": {}, "commandId": {}, "params": {}, "enabled": {},
		"required": {}, "daysOfWeek": {}, "dailyOnce": {},
	}
	for key := range entry {
		if _, ok := knownTop[key]; ok {
			continue
		}
		im.Report.Drop("taskFlow:"+profileID, key, "taskFlow target schema has no such field")
	}
	if id == "" {
		derived := fingerprint(map[string]any{
			"name": name, "type": rawType, "params": json.RawMessage(paramsJSON), "enabled": enabled, "required": required,
		})
		id = derived[:16]
		result["id"] = id
		im.Report.Warn("taskFlow entry id derived for profile " + profileID + ": " + id)
	}
	return result
}

func normalizeDaysOfWeek(value any) ([]int, bool) {
	list, ok := value.([]any)
	if !ok {
		return nil, false
	}
	seen := map[int]struct{}{}
	out := make([]int, 0, len(list))
	for _, item := range list {
		n, ok := finiteInt(item)
		if !ok || n < 1 || n > 7 {
			continue
		}
		if _, dup := seen[int(n)]; dup {
			continue
		}
		seen[int(n)] = struct{}{}
		out = append(out, int(n))
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

func ensureUniqueTaskIDs(entries []map[string]any, report *Report) []map[string]any {
	seen := map[string]int{}
	for _, entry := range entries {
		id, _ := entry["id"].(string)
		count := seen[id]
		if count > 0 {
			newID := id + "-" + strconv.Itoa(count+1)
			for {
				if _, exists := seen[newID]; !exists {
					break
				}
				count++
				newID = id + "-" + strconv.Itoa(count+1)
			}
			report.Conflict(Conflict{Kind: "taskId", Kept: id, Dropped: newID, Reason: "duplicate taskFlow id renamed"})
			entry["id"] = newID
			id = newID
			report.Warn("duplicate taskFlow id renamed to " + newID)
		}
		seen[id] = seen[id] + 1
	}
	return entries
}

func cloneRecord(source map[string]any) map[string]any {
	out := make(map[string]any, len(source))
	for key, value := range source {
		switch typed := value.(type) {
		case map[string]any:
			out[key] = cloneRecord(typed)
		case []any:
			list := make([]any, len(typed))
			for i, item := range typed {
				if record, ok := item.(map[string]any); ok {
					list[i] = cloneRecord(record)
				} else {
					list[i] = item
				}
			}
			out[key] = list
		default:
			out[key] = value
		}
	}
	return out
}
