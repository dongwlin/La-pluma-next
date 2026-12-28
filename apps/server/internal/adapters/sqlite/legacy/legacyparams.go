package legacy

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/task"
)

func (im *Importer) transformLegacyParams(rawType string, params map[string]any, profileID string) error {
	renameLegacyKey(params, "clientType", "client_type")
	renameLegacyKey(params, "accountName", "account_name")
	renameLegacyKey(params, "medicineExpireDays", "medicine_expire_days")
	if value, ok := params["expiringMedicine"]; ok {
		delete(params, "expiringMedicine")
		if _, exists := params["medicine_expire_days"]; !exists {
			n, ok := finiteNumber(value)
			if ok && n > 0 {
				params["medicine_expire_days"] = 2
			} else {
				params["medicine_expire_days"] = 0
			}
			im.Report.Drop("taskFlow:"+profileID, "params.expiringMedicine", "converted to medicine_expire_days")
		} else {
			im.Report.Drop("taskFlow:"+profileID, "params.expiringMedicine", "superseded by medicine_expire_days")
		}
	}
	if legacy, ok := params["find_play_time_target"]; ok {
		if current, exists := params["find_playTime_target"]; exists {
			if !equalValues(current, legacy) {
				return fmt.Errorf("Roguelike params contain conflicting find_play_time_target and find_playTime_target")
			}
			delete(params, "find_play_time_target")
		} else {
			params["find_playTime_target"] = legacy
			delete(params, "find_play_time_target")
		}
	}
	if rawType == "StartUp" {
		delete(params, "adbPath")
		delete(params, "address")
		delete(params, "adb_path")
	}
	if rawType == "Recruit" {
		if value, ok := params["preserve_tags"]; ok {
			if text, ok := value.(string); ok && text == "" {
				delete(params, "preserve_tags")
			}
		}
	}
	known := knownParamKeys(rawType)
	for key, value := range params {
		if key == "stages" || key == "skip_robot" {
			continue
		}
		if rawType == "Fight" && (key == "smart" || key == "pinned" || key == "trainingOperators") {
			continue
		}
		if _, isComma := commaArrayKeys[key]; isComma {
			if text, ok := value.(string); ok {
				parts := strings.Split(text, ",")
				out := make([]string, 0, len(parts))
				for _, part := range parts {
					if trimmed := strings.TrimSpace(part); trimmed != "" {
						out = append(out, trimmed)
					}
				}
				if len(out) == 0 {
					delete(params, key)
				} else {
					params[key] = out
				}
				continue
			}
		}
		if value == nil {
			delete(params, key)
			continue
		}
		if text, ok := value.(string); ok {
			if text == "" {
				delete(params, key)
				continue
			}
			if _, isString := stringParamKeys[key]; !isString {
				trimmed := strings.TrimSpace(text)
				upper := strings.ToUpper(strings.TrimSpace(text))
				if strings.HasPrefix(upper, "UI_") || strings.HasPrefix(upper, "BELOW_") ||
					strings.HasPrefix(upper, "WAVE_") || strings.HasPrefix(upper, "INGOT_") ||
					strings.HasPrefix(upper, "HOPE_") || strings.HasPrefix(upper, "RANDOM_") ||
					strings.HasPrefix(upper, "DICE_") || strings.HasPrefix(upper, "IDEAS_") ||
					strings.HasPrefix(upper, "KEY_") || strings.HasPrefix(upper, "SHIELD_") ||
					strings.HasPrefix(upper, "HOT_WATER") {
					continue
				}
				if n, ok := parseNumericText(trimmed); ok {
					params[key] = n
					continue
				}
			}
		}
		if _, isComma := commaArrayKeys[key]; isComma {
			continue
		}
		if known != nil {
			if _, ok := known[key]; !ok {
				im.Report.Warn("unknown params key preserved for " + rawType + " (" + profileID + "): " + key)
			}
		}
	}
	return nil
}

func renameLegacyKey(params map[string]any, from, to string) {
	if value, ok := params[from]; ok {
		if _, exists := params[to]; !exists || params[to] == nil || params[to] == "" {
			params[to] = value
		}
		delete(params, from)
	}
}

func equalValues(a, b any) bool {
	left, _ := canonicalBytes(a)
	right, _ := canonicalBytes(b)
	return string(left) == string(right)
}

func parseNumericText(text string) (any, bool) {
	if text == "" {
		return nil, false
	}
	if n, err := strconv.ParseInt(text, 10, 64); err == nil {
		return n, true
	}
	if f, err := strconv.ParseFloat(text, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		if math.Trunc(f) == f && f >= math.MinInt64 && f <= math.MaxInt64 {
			return int64(f), true
		}
		return f, true
	}
	return nil, false
}

func knownParamKeys(rawType string) map[string]struct{} {
	info, ok := task.Lookup(rawType)
	if !ok {
		return nil
	}
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(info.Schema, &schema); err != nil || len(schema.Properties) == 0 {
		return nil
	}
	out := make(map[string]struct{}, len(schema.Properties))
	for key := range schema.Properties {
		out[key] = struct{}{}
	}
	return out
}

func normalizePseudoParams(rawType string, params map[string]any, report *Report) map[string]any {
	switch rawType {
	case "UserDataUpdate":
		allowed := map[string]struct{}{"updateOperBox": {}, "updateDepot": {}, "triggerInterval": {}}
		for key, value := range params {
			if _, ok := allowed[key]; !ok {
				report.Warn("unknown UserDataUpdate param preserved: " + key)
				continue
			}
			switch key {
			case "updateOperBox", "updateDepot":
				if _, ok := value.(bool); !ok {
					report.Warn("UserDataUpdate param not boolean; ignored: " + key)
					delete(params, key)
				}
			case "triggerInterval":
				text, ok := value.(string)
				if !ok || (text != "everyTime" && text != "daily" && text != "weekly") {
					report.Warn("UserDataUpdate triggerInterval invalid; default everyTime used")
					delete(params, "triggerInterval")
				}
			}
		}
	case "DepotMaintain":
		allowed := map[string]struct{}{
			"updateDepot": {}, "skipDuringActivity": {}, "skipDuringResourceCollection": {},
			"onlyFirstInsufficientPlan": {}, "sortByProgress": {}, "countDualChipAsChipPack": {},
			"useAutoSeries": {}, "useMedicine": {}, "useStone": {}, "useExpiringMedicine": {},
			"planList": {},
		}
		for key, value := range params {
			if _, ok := allowed[key]; !ok {
				report.Warn("unknown DepotMaintain param preserved: " + key)
				continue
			}
			switch key {
			case "updateDepot", "skipDuringActivity", "skipDuringResourceCollection",
				"onlyFirstInsufficientPlan", "sortByProgress", "countDualChipAsChipPack",
				"useAutoSeries", "useMedicine", "useStone", "useExpiringMedicine":
				if _, ok := value.(bool); !ok {
					report.Warn("DepotMaintain param not boolean; ignored: " + key)
					delete(params, key)
				}
			case "planList":
				list, ok := value.([]any)
				if !ok {
					report.Warn("DepotMaintain planList not array; ignored")
					delete(params, "planList")
					continue
				}
				plans := make([]map[string]any, 0, len(list))
				for _, item := range list {
					record, ok := item.(map[string]any)
					if !ok {
						report.Warn("DepotMaintain plan entry not object; ignored")
						continue
					}
					clean := cloneRecord(record)
					for _, intKey := range []string{"dropCount", "medicineCount", "stoneCount"} {
						if raw, exists := clean[intKey]; exists {
							if n, ok := finiteInt(raw); ok {
								clean[intKey] = n
							} else if text, ok := raw.(string); ok {
								if n, ok := parseNumericText(strings.TrimSpace(text)); ok {
									clean[intKey] = n
								} else {
									delete(clean, intKey)
								}
							} else {
								delete(clean, intKey)
							}
						}
					}
					for _, boolKey := range []string{"useMedicine", "useStone"} {
						if raw, exists := clean[boolKey]; exists {
							if _, ok := raw.(bool); !ok {
								delete(clean, boolKey)
							}
						}
					}
					plans = append(plans, clean)
				}
				params["planList"] = plans
			}
		}
	}
	return params
}
