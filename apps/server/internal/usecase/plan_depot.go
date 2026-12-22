package usecase

import (
	"context"
	"encoding/json"
	"math"
	"sort"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/task"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

func (s *PlanService) expandDepotMaintain(ctx context.Context, profileItem profile.Profile, entry profile.TaskFlowEntry, clientType, skipReason string) ([]RunStepSnapshot, *fault.Error) {
	params, ok := decodeParamsMap(entry.Params)
	if !ok {
		return nil, pseudoParamError(entry.ID, "", "参数必须是对象")
	}
	allowed := map[string]struct{}{
		"updateDepot": {}, "skipDuringActivity": {}, "skipDuringResourceCollection": {},
		"onlyFirstInsufficientPlan": {}, "sortByProgress": {}, "countDualChipAsChipPack": {},
		"useAutoSeries": {}, "useMedicine": {}, "useStone": {}, "useExpiringMedicine": {},
		"planList": {},
	}
	for key := range params {
		if _, known := allowed[key]; !known {
			return nil, pseudoParamError(entry.ID, key, "DepotMaintain 不支持字段 "+key)
		}
	}
	var paramErr *fault.Error
	updateDepot := boolParam(params, "updateDepot", true, entry.ID, &paramErr)
	if paramErr != nil {
		return nil, paramErr
	}
	if _, exists := params["skipDuringActivity"]; exists {
		boolParam(params, "skipDuringActivity", false, entry.ID, &paramErr)
		if paramErr != nil {
			return nil, paramErr
		}
		if params["skipDuringActivity"] == true && s.logger != nil {
			s.logger.Warn("DepotMaintain skipDuringActivity is not evaluated in this stage", "entry", entry.ID)
		}
	}
	if _, exists := params["skipDuringResourceCollection"]; exists {
		boolParam(params, "skipDuringResourceCollection", false, entry.ID, &paramErr)
		if paramErr != nil {
			return nil, paramErr
		}
		if params["skipDuringResourceCollection"] == true && s.logger != nil {
			s.logger.Warn("DepotMaintain skipDuringResourceCollection is not evaluated in this stage", "entry", entry.ID)
		}
	}
	onlyFirst := boolParam(params, "onlyFirstInsufficientPlan", false, entry.ID, &paramErr)
	if paramErr != nil {
		return nil, paramErr
	}
	sortByProgress := boolParam(params, "sortByProgress", false, entry.ID, &paramErr)
	if paramErr != nil {
		return nil, paramErr
	}
	boolParam(params, "countDualChipAsChipPack", false, entry.ID, &paramErr)
	if paramErr != nil {
		return nil, paramErr
	}
	useAutoSeries := boolParam(params, "useAutoSeries", false, entry.ID, &paramErr)
	if paramErr != nil {
		return nil, paramErr
	}
	useMedicine := boolParam(params, "useMedicine", true, entry.ID, &paramErr)
	if paramErr != nil {
		return nil, paramErr
	}
	useStone := boolParam(params, "useStone", true, entry.ID, &paramErr)
	if paramErr != nil {
		return nil, paramErr
	}
	useExpiringMedicine := boolParam(params, "useExpiringMedicine", false, entry.ID, &paramErr)
	if paramErr != nil {
		return nil, paramErr
	}
	planList := []map[string]any{}
	if rawList, exists := params["planList"]; exists && rawList != nil {
		list, ok := rawList.([]any)
		if !ok {
			return nil, pseudoParamError(entry.ID, "planList", "planList 必须是数组")
		}
		for _, rawEntry := range list {
			entryMap, ok := rawEntry.(map[string]any)
			if !ok {
				return nil, pseudoParamError(entry.ID, "planList", "planList 条目必须是对象")
			}
			for key := range entryMap {
				switch key {
				case "stage", "dropId", "dropCount", "useMedicine", "medicineCount", "useStone", "stoneCount":
				default:
					return nil, pseudoParamError(entry.ID, "planList", "planList 条目不支持字段 "+key)
				}
			}
			planList = append(planList, entryMap)
		}
	}
	normalizedParams, _ := json.Marshal(params)
	if skipReason != "" {
		return []RunStepSnapshot{{
			Name: entry.Name, Type: entry.Type, Params: normalizedParams,
			Required: entry.IsRequired(), SourceTaskKey: entry.ID, ProfileID: profileItem.ID,
			SkipReason: skipReason,
		}}, nil
	}
	if !updateDepot && len(planList) == 0 {
		return []RunStepSnapshot{{
			Name: entry.Name, Type: entry.Type, Params: normalizedParams,
			Required: entry.IsRequired(), SourceTaskKey: entry.ID, ProfileID: profileItem.ID,
			SkipReason: "no_plan",
		}}, nil
	}
	steps := make([]RunStepSnapshot, 0, len(planList)+1)
	if updateDepot {
		paramsBytes, _ := json.Marshal(map[string]any{"enable": true})
		steps = append(steps, RunStepSnapshot{
			Name: entry.Name, Type: string(task.TypeDepot), Params: paramsBytes,
			Required: entry.IsRequired(), SourceTaskKey: entry.ID, ProfileID: profileItem.ID,
		})
	}
	counts := s.latestDepotCounts(ctx, profileItem.ID)
	type parsedTarget struct {
		valid         bool
		stage         string
		dropID        string
		dropCount     int
		current       int
		useMedicine   bool
		medicineCount int
		useStone      bool
		stoneCount    int
	}
	targets := make([]parsedTarget, 0, len(planList))
	for _, raw := range planList {
		target := parsedTarget{}
		stage, _ := raw["stage"].(string)
		dropID, _ := raw["dropId"].(string)
		count, countOK := jsonInt(raw["dropCount"])
		target.stage = strings.TrimSpace(stage)
		target.dropID = strings.TrimSpace(dropID)
		target.dropCount = int(count)
		target.valid = target.stage != "" && target.dropID != "" && countOK && target.dropCount > 0
		if !target.valid {
			if s.logger != nil {
				s.logger.Warn("DepotMaintain plan entry skipped as invalid", "entry", entry.ID, "stage", stage, "dropId", dropID)
			}
			targets = append(targets, target)
			continue
		}
		target.current = counts[target.dropID]
		if value, ok := raw["useMedicine"].(bool); ok {
			target.useMedicine = value
		}
		if value, ok := raw["useStone"].(bool); ok {
			target.useStone = value
		}
		if value, ok := jsonInt(raw["medicineCount"]); ok {
			target.medicineCount = int(value)
		}
		if value, ok := jsonInt(raw["stoneCount"]); ok {
			target.stoneCount = int(value)
		}
		targets = append(targets, target)
	}
	if sortByProgress {
		sort.SliceStable(targets, func(i, j int) bool {
			left, right := targets[i], targets[j]
			if left.valid != right.valid {
				return left.valid
			}
			if !left.valid {
				return false
			}
			leftProgress := float64(left.current) / float64(left.dropCount)
			rightProgress := float64(right.current) / float64(right.dropCount)
			return leftProgress < rightProgress
		})
	}
	for _, target := range targets {
		if !target.valid {
			continue
		}
		need := target.dropCount - target.current
		if need <= 0 {
			continue
		}
		medicine := 0
		if useMedicine && target.useMedicine {
			medicine = target.medicineCount
		}
		stone := 0
		if useStone && target.useStone {
			stone = target.stoneCount
		}
		medExpire := 0
		if useExpiringMedicine {
			medExpire = 2
		}
		series := 1
		if useAutoSeries {
			series = 0
		}
		fightParams := map[string]any{
			"stage": target.stage, "drops": map[string]int{target.dropID: need},
			"times": math.MaxInt32, "medicine": medicine, "stone": stone,
			"medicine_expire_days": medExpire, "series": series,
		}
		normalizedMap, paramErr := task.NormalizeParams("Fight", fightParams, clientType)
		if paramErr != nil {
			return nil, pseudoParamError(entry.ID, "planList", paramErr.Message)
		}
		paramsBytes, _ := json.Marshal(normalizedMap)
		steps = append(steps, RunStepSnapshot{
			Name: entry.Name, Type: string(task.TypeFight), Params: paramsBytes,
			Required: entry.IsRequired(), SourceTaskKey: entry.ID, ProfileID: profileItem.ID,
		})
		if onlyFirst {
			break
		}
	}
	if len(steps) == 0 {
		return []RunStepSnapshot{{
			Name: entry.Name, Type: entry.Type, Params: normalizedParams,
			Required: entry.IsRequired(), SourceTaskKey: entry.ID, ProfileID: profileItem.ID,
			SkipReason: "no_plan",
		}}, nil
	}
	return steps, nil
}

func (s *PlanService) latestDepotCounts(ctx context.Context, profileID string) map[string]int {
	result := map[string]int{}
	if s.snapshots == nil {
		return result
	}
	record, found, err := s.snapshots.GetSnapshot(ctx, profileID, "depot")
	if err != nil || !found || record == nil {
		return result
	}
	var payload map[string]any
	if err := json.Unmarshal(record.PayloadJSON, &payload); err != nil {
		return result
	}
	items, _ := payload["items"].([]any)
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		id, _ := item["id"].(string)
		if id == "" {
			continue
		}
		if count, ok := jsonInt(item["count"]); ok {
			result[id] = int(count)
		}
	}
	return result
}
