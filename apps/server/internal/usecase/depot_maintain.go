package usecase

import (
	"context"
	"encoding/json"
	"math"
	"sort"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/task"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

type depotPlanSpec struct {
	Stage         string `json:"stage"`
	DropID        string `json:"dropId"`
	DropCount     int    `json:"dropCount"`
	UseMedicine   bool   `json:"useMedicine,omitempty"`
	MedicineCount int    `json:"medicineCount,omitempty"`
	UseStone      bool   `json:"useStone,omitempty"`
	StoneCount    int    `json:"stoneCount,omitempty"`
}

type depotMaintainSpec struct {
	UpdateDepot                  bool            `json:"updateDepot"`
	SkipDuringActivity           bool            `json:"skipDuringActivity,omitempty"`
	SkipDuringResourceCollection bool            `json:"skipDuringResourceCollection,omitempty"`
	OnlyFirstInsufficientPlan    bool            `json:"onlyFirstInsufficientPlan,omitempty"`
	SortByProgress               bool            `json:"sortByProgress,omitempty"`
	CountDualChipAsChipPack      bool            `json:"countDualChipAsChipPack,omitempty"`
	UseAutoSeries                bool            `json:"useAutoSeries,omitempty"`
	UseMedicine                  bool            `json:"useMedicine"`
	UseStone                     bool            `json:"useStone"`
	UseExpiringMedicine          bool            `json:"useExpiringMedicine,omitempty"`
	PlanList                     []depotPlanSpec `json:"planList"`
}

type dynamicExpansion struct {
	Kind          string             `json:"kind"`
	ClientType    string             `json:"clientType,omitempty"`
	DepotMaintain *depotMaintainSpec `json:"depotMaintain,omitempty"`
}

func parseDepotMaintainSpec(entryID string, params map[string]any) (depotMaintainSpec, map[string]any, *fault.Error) {
	allowed := map[string]struct{}{
		"updateDepot": {}, "skipDuringActivity": {}, "skipDuringResourceCollection": {},
		"onlyFirstInsufficientPlan": {}, "sortByProgress": {}, "countDualChipAsChipPack": {},
		"useAutoSeries": {}, "useMedicine": {}, "useStone": {}, "useExpiringMedicine": {},
		"planList": {},
	}
	for key := range params {
		if _, known := allowed[key]; !known {
			return depotMaintainSpec{}, nil, pseudoParamError(entryID, key, "DepotMaintain 不支持字段 "+key)
		}
	}
	var paramErr *fault.Error
	spec := depotMaintainSpec{
		UpdateDepot:                  boolParam(params, "updateDepot", true, entryID, &paramErr),
		SkipDuringActivity:           boolParam(params, "skipDuringActivity", false, entryID, &paramErr),
		SkipDuringResourceCollection: boolParam(params, "skipDuringResourceCollection", false, entryID, &paramErr),
		OnlyFirstInsufficientPlan:    boolParam(params, "onlyFirstInsufficientPlan", false, entryID, &paramErr),
		SortByProgress:               boolParam(params, "sortByProgress", false, entryID, &paramErr),
		CountDualChipAsChipPack:      boolParam(params, "countDualChipAsChipPack", false, entryID, &paramErr),
		UseAutoSeries:                boolParam(params, "useAutoSeries", false, entryID, &paramErr),
		UseMedicine:                  boolParam(params, "useMedicine", true, entryID, &paramErr),
		UseStone:                     boolParam(params, "useStone", true, entryID, &paramErr),
		UseExpiringMedicine:          boolParam(params, "useExpiringMedicine", false, entryID, &paramErr),
	}
	if paramErr != nil {
		return depotMaintainSpec{}, nil, paramErr
	}
	planList := []depotPlanSpec{}
	if rawList, exists := params["planList"]; exists && rawList != nil {
		list, ok := rawList.([]any)
		if !ok {
			return depotMaintainSpec{}, nil, pseudoParamError(entryID, "planList", "planList 必须是数组")
		}
		for _, rawEntry := range list {
			entry, ok := rawEntry.(map[string]any)
			if !ok {
				return depotMaintainSpec{}, nil, pseudoParamError(entryID, "planList", "planList 条目必须是对象")
			}
			plan := depotPlanSpec{}
			for key := range entry {
				switch key {
				case "stage", "dropId", "dropCount", "useMedicine", "medicineCount", "useStone", "stoneCount":
				default:
					return depotMaintainSpec{}, nil, pseudoParamError(entryID, "planList", "planList 条目不支持字段 "+key)
				}
			}
			plan.Stage, _ = entry["stage"].(string)
			plan.DropID, _ = entry["dropId"].(string)
			plan.Stage = strings.TrimSpace(plan.Stage)
			plan.DropID = strings.TrimSpace(plan.DropID)
			if value, ok := jsonInt(entry["dropCount"]); ok {
				plan.DropCount = int(value)
			}
			if value, ok := entry["useMedicine"].(bool); ok {
				plan.UseMedicine = value
			}
			if value, ok := jsonInt(entry["medicineCount"]); ok {
				plan.MedicineCount = int(value)
			}
			if value, ok := entry["useStone"].(bool); ok {
				plan.UseStone = value
			}
			if value, ok := jsonInt(entry["stoneCount"]); ok {
				plan.StoneCount = int(value)
			}
			planList = append(planList, plan)
		}
	}
	spec.PlanList = planList
	return spec, params, nil
}

type depotWarningFunc func(code string, fields map[string]any)

func buildDepotMaintainFightSteps(
	ctx context.Context, data *DataService, profileID, clientType, entryName, entryID string,
	required bool, spec depotMaintainSpec, warn depotWarningFunc,
) ([]RunStepSnapshot, int, *fault.Error) {
	counts := map[string]int{}
	if data != nil {
		counts = data.DepotCounts(ctx, profileID)
	}
	type target struct {
		valid         bool
		index         int
		stage         string
		dropID        string
		dropCount     int
		current       int
		useMedicine   bool
		medicineCount int
		useStone      bool
		stoneCount    int
	}
	targets := make([]target, 0, len(spec.PlanList))
	validCount := 0
	for index, plan := range spec.PlanList {
		item := target{
			index: index, stage: plan.Stage, dropID: plan.DropID, dropCount: plan.DropCount,
			useMedicine: plan.UseMedicine, medicineCount: plan.MedicineCount,
			useStone: plan.UseStone, stoneCount: plan.StoneCount,
		}
		item.valid = item.stage != "" && item.dropID != "" && item.dropCount > 0
		if !item.valid {
			if warn != nil {
				warn("depot_plan_invalid", map[string]any{"planIndex": index + 1, "stage": item.stage, "dropId": item.dropID})
			}
			targets = append(targets, item)
			continue
		}
		if data != nil && !data.StageOpen(ctx, profileID, clientType, item.stage) {
			if warn != nil {
				warn("depot_plan_stage_not_open", map[string]any{"planIndex": index + 1, "stage": item.stage, "dropId": item.dropID})
			}
			targets = append(targets, item)
			continue
		}
		validCount++
		item.current = counts[item.dropID]
		if spec.CountDualChipAsChipPack && data != nil {
			item.current += data.DualChipConversion(ctx, item.dropID, counts)
		}
		targets = append(targets, item)
	}
	if spec.SortByProgress {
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
	steps := make([]RunStepSnapshot, 0, len(targets))
	for _, item := range targets {
		if !item.valid {
			continue
		}
		need := item.dropCount - item.current
		if need <= 0 {
			continue
		}
		medicine := 0
		if spec.UseMedicine && item.useMedicine {
			medicine = item.medicineCount
		}
		stone := 0
		if spec.UseStone && item.useStone {
			stone = item.stoneCount
		}
		medExpire := 0
		if spec.UseExpiringMedicine {
			medExpire = 2
		}
		series := 1
		if spec.UseAutoSeries {
			series = 0
		}
		fightParams := map[string]any{
			"stage": item.stage, "drops": map[string]int{item.dropID: need},
			"times": math.MaxInt32, "medicine": medicine, "stone": stone,
			"medicine_expire_days": medExpire, "series": series,
		}
		normalized, paramErr := task.NormalizeParams("Fight", fightParams, clientType)
		if paramErr != nil {
			return nil, validCount, pseudoParamError(entryID, "planList", paramErr.Message)
		}
		paramsBytes, _ := json.Marshal(normalized)
		steps = append(steps, RunStepSnapshot{
			Name: entryName, Type: string(task.TypeFight), Params: paramsBytes,
			Required: required, SourceTaskKey: entryID, ProfileID: profileID,
		})
		if spec.OnlyFirstInsufficientPlan {
			break
		}
	}
	return steps, validCount, nil
}
