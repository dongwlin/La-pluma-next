package usecase

import (
	"math"
	"strings"
)

var trainingChipStages = map[string]string{
	"医疗芯片": "PR-A-1", "医疗芯片组": "PR-A-2", "医疗双芯片": "PR-A-2",
	"重装芯片": "PR-A-1", "重装芯片组": "PR-A-2", "重装双芯片": "PR-A-2",
	"术师芯片": "PR-B-1", "术师芯片组": "PR-B-2", "术师双芯片": "PR-B-2",
	"狙击芯片": "PR-B-1", "狙击芯片组": "PR-B-2", "狙击双芯片": "PR-B-2",
	"先锋芯片": "PR-C-1", "先锋芯片组": "PR-C-2", "先锋双芯片": "PR-C-2",
	"辅助芯片": "PR-C-1", "辅助芯片组": "PR-C-2", "辅助双芯片": "PR-C-2",
	"近卫芯片": "PR-D-1", "近卫芯片组": "PR-D-2", "近卫双芯片": "PR-D-2",
	"特种芯片": "PR-D-1", "特种芯片组": "PR-D-2", "特种双芯片": "PR-D-2",
}

var trainingStageCodeMap = map[string]string{
	"pro_a_1": "PR-A-1", "pro_a_2": "PR-A-2", "pro_b_1": "PR-B-1", "pro_b_2": "PR-B-2",
	"pro_c_1": "PR-C-1", "pro_c_2": "PR-C-2", "pro_d_1": "PR-D-1", "pro_d_2": "PR-D-2",
	"ca_1": "CA-1", "ca_2": "CA-2", "ca_3": "CA-3", "ca_4": "CA-4", "ca_5": "CA-5",
	"ce_1": "CE-1", "ce_2": "CE-2", "ce_3": "CE-3", "ce_4": "CE-4", "ce_5": "CE-5", "ce_6": "CE-6",
	"ls_1": "LS-1", "ls_2": "LS-2", "ls_3": "LS-3", "ls_4": "LS-4", "ls_5": "LS-5", "ls_6": "LS-6",
	"ap_1": "AP-1", "ap_2": "AP-2", "ap_3": "AP-3", "ap_4": "AP-4", "ap_5": "AP-5",
	"sk_1": "SK-1", "sk_2": "SK-2", "sk_3": "SK-3", "sk_4": "SK-4", "sk_5": "SK-5",
}

type trainingEstimate struct {
	Stage          string
	StageID        string
	APCost         int
	ExpectedPerRun float64
	Samples        *int
	DataSource     string
	FallbackReason string
}

type trainingStageAccumulator struct {
	Stage         string
	StageID       string
	APCost        int
	DataSource    string
	Materials     []TrainingPlanStageMaterial
	ExpectedDrops float64
}

func estimateMaterialFarming(materialID string, definition TrainingMaterialDefinition, dropData *PenguinDropData) *trainingEstimate {
	if stageCode, ok := trainingChipStages[definition.Name]; ok {
		if found := penguinStageEstimate(stageCode, materialID, dropData); found != nil {
			return found
		}
		return &trainingEstimate{
			Stage: stageCode, APCost: trainingFallbackSanityCost, ExpectedPerRun: trainingFallbackDropRate,
			DataSource: "experience", FallbackReason: "掉落数据中无该关卡统计",
		}
	}
	if found := penguinBestFarmStage(materialID, dropData); found != nil {
		return found
	}
	rawStage := definition.BestStage
	if rawStage == "" && len(definition.BestStages) > 0 {
		rawStage = definition.BestStages[0]
	}
	if rawStage == "" {
		return nil
	}
	return &trainingEstimate{
		Stage: convertStageCode(rawStage), StageID: rawStage, APCost: trainingFallbackSanityCost,
		ExpectedPerRun: trainingFallbackDropRate, DataSource: "experience", FallbackReason: "掉落数据不可用",
	}
}

func penguinStageEstimate(stageRef, itemID string, dropData *PenguinDropData) *trainingEstimate {
	if dropData == nil || stageRef == "" || itemID == "" {
		return nil
	}
	stageID := ""
	if _, exists := dropData.Stages[stageRef]; exists {
		stageID = stageRef
	}
	if stageID == "" {
		for id, stage := range dropData.Stages {
			if strings.EqualFold(stage.Code, stageRef) {
				stageID = id
				break
			}
		}
	}
	if stageID == "" {
		return nil
	}
	var entry *PenguinDropEntry
	for index := range dropData.DropMatrix[itemID] {
		candidate := &dropData.DropMatrix[itemID][index]
		if candidate.StageID == stageID {
			entry = candidate
			break
		}
	}
	if entry == nil {
		for index := range dropData.DropMatrix[itemID] {
			candidate := &dropData.DropMatrix[itemID][index]
			if candidate.StageID == stageID+"_perm" {
				entry = candidate
				break
			}
		}
	}
	if entry == nil || entry.Samples < trainingMinStageSamples {
		return nil
	}
	stage := dropData.Stages[stageID]
	return &trainingEstimate{
		Stage: stage.Code, StageID: stageID, APCost: stage.APCost,
		ExpectedPerRun: entry.Expected, Samples: &entry.Samples, DataSource: "penguin-stats",
	}
}

var permanentZoneTypes = map[string]bool{"MAINLINE": true, "SUB": true, "WEEKLY": true, "ACTIVITY_PERMANENT": true}

func penguinBestFarmStage(itemID string, dropData *PenguinDropData) *trainingEstimate {
	if dropData == nil || itemID == "" {
		return nil
	}
	entries := dropData.DropMatrix[itemID]
	var best *trainingEstimate
	bestEfficiency := math.Inf(1)
	for index := range entries {
		entry := entries[index]
		if entry.Samples < trainingMinStageSamples || entry.Expected <= 0 {
			continue
		}
		stage, ok := dropData.Stages[entry.StageID]
		if !ok || !permanentZoneTypes[stage.ZoneType] {
			continue
		}
		efficiency := float64(stage.APCost) / entry.Expected
		if efficiency < bestEfficiency {
			bestEfficiency = efficiency
			samples := entry.Samples
			best = &trainingEstimate{
				Stage: stage.Code, StageID: entry.StageID, APCost: stage.APCost,
				ExpectedPerRun: entry.Expected, Samples: &samples, DataSource: "penguin-stats",
			}
		}
	}
	return best
}

func convertStageCode(stage string) string {
	trimmed := strings.TrimSpace(stage)
	lower := strings.ToLower(trimmed)
	if mapped, ok := trainingStageCodeMap[lower]; ok {
		return mapped
	}
	if strings.Contains(trimmed, "-") {
		return strings.ToUpper(trimmed)
	}
	return trimmed
}
