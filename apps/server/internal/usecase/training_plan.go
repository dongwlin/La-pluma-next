package usecase

import (
	"context"
	"math"
	"sort"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

const trainingFallbackDropRate = 0.5
const trainingFallbackSanityCost = 18
const trainingMinStageSamples = 50

func (s *TrainingService) GeneratePlan(ctx context.Context, profileID, mode, clientTypeOverride string) (TrainingPlan, *fault.Error) {
	profileItem, profileErr := lookupProfile(ctx, s.profiles, profileID)
	if profileErr != nil {
		return TrainingPlan{}, profileErr
	}
	if mode == "" {
		mode = "current"
	}
	if mode != "current" && mode != "all" {
		return TrainingPlan{}, fault.Validation("/mode", "validation.invalid_argument", "mode 必须是 current 或 all")
	}
	clientType := strings.TrimSpace(clientTypeOverride)
	if clientType == "" {
		clientType = profileClientType(profileItem, s.defaultType)
	}
	clientType = normalizeActivityClient(clientType)
	now := s.clock.Now()
	gameDate, _ := gameDay(now, clientType)
	root, _, _, err := s.loadTrainingRoot(ctx)
	if err != nil {
		return TrainingPlan{}, fault.Internal("读取训练队列失败")
	}
	doc := trainingProfileDoc(root, profileItem.ID, isoMillis(now.UnixMilli()))
	queue := trainingDocQueue(doc)
	if len(queue) == 0 {
		return TrainingPlan{}, fault.Validation("/queue", "validation.invalid_argument", "养成队列为空")
	}
	revision := trainingQueueRevision(queue)
	depotCounts := s.depotCounts(ctx, profileItem.ID)
	materialsData := s.loadOperatorMaterials(ctx)
	definitions := parseMaterialDefinitions(ctx, s.reference, s.data.catalog)
	formulas := map[string]map[string]int{}
	if s.reference != nil {
		if data, found, refErr := s.reference.MaterialFormulasDocument(ctx); refErr == nil && found {
			formulas = parseMaterialFormulasDocument(data)
		}
	}
	var dropData *PenguinDropData
	if s.reference != nil {
		if data, found, refErr := s.reference.PenguinDropDataDocument(ctx); refErr == nil && found {
			dropData = parsePenguinDropDataDocument(data)
		}
	}
	queueItems := queue
	if mode == "current" {
		queueItems = queue[:1]
	}
	operators := make([]TrainingPlanOperator, 0)
	materialNeeds := map[string]int{}
	materialOrder := make([]string, 0)
	totalLMDNeeded := 0
	warnings := make([]string, 0)
	for _, item := range queueItems {
		operatorID, _ := stringField(item, "operatorId")
		currentElite, _ := intField(item, "currentElite")
		targetElite, _ := intField(item, "targetElite")
		if targetElite == 0 {
			targetElite = 2
		}
		opData, ok := materialsData[operatorID]
		if !ok {
			warnings = append(warnings, "干员 "+operatorID+" 缺少材料数据，已跳过")
			continue
		}
		calc := calculateOperatorMaterials(operatorID, opData, currentElite, targetElite, depotCounts)
		totalLMDNeeded += calc.LMD.Needed
		if calc.IsComplete {
			continue
		}
		missing := make([]TrainingMaterialNeed, 0)
		for _, material := range calc.Materials {
			if material.StillNeeded <= 0 {
				continue
			}
			missing = append(missing, material)
			if _, exists := materialNeeds[material.ID]; !exists {
				materialOrder = append(materialOrder, material.ID)
			}
			materialNeeds[material.ID] += material.StillNeeded
		}
		operators = append(operators, TrainingPlanOperator{
			ID: operatorID, Name: opData.Name, Rarity: opData.Rarity,
			CurrentElite: currentElite, TargetElite: targetElite, Materials: missing,
		})
	}
	lmdHave := depotCounts["4001"]
	if totalLMDNeeded > lmdHave {
		warnings = append(warnings, "尚缺 "+itoa(totalLMDNeeded-lmdHave)+" 龙门币；当前计划不包含龙门币刷取估算，请另行安排。")
	}
	plan := TrainingPlan{
		ProfileID: profileItem.ID, QueueRevision: revision, Mode: mode,
		ClientType: clientType, GameDate: gameDate,
		Operators: operators, MaterialHierarchy: []TrainingMaterialHierarchyEntry{},
		Stages: []TrainingPlanStage{}, OpenStages: []TrainingPlanStage{}, ClosedStages: []TrainingPlanStage{},
		Warnings: warnings,
	}
	if len(materialOrder) == 0 {
		plan.Materials = []TrainingMaterialNeed{}
		if len(warnings) == 0 {
			plan.Warnings = []string{"所有干员的材料已集齐！"}
		}
		plan.Summary = s.planSummary(ctx, profileID, clientType, gameDate, len(operators), 0, 0, now)
		return plan, nil
	}
	sort.Strings(materialOrder)
	farmable := map[string]int{}
	for _, materialID := range materialOrder {
		needed := materialNeeds[materialID]
		result, blocked := expandMaterialBranch(materialID, needed, depotCounts, definitions, formulas, map[string]bool{})
		if blocked {
			name := definitions[materialID].Name
			if name == "" {
				name = materialID
			}
			warnings = append(warnings, "材料 "+name+" 的配方存在循环引用，已回退为直接刷取")
			have := depotCounts[materialID]
			still := needed - have
			if still > 0 {
				farmable[materialID] += still
			}
			continue
		}
		for id, count := range result {
			if count > 0 {
				farmable[id] += count
			}
		}
	}
	farmableOrder := make([]string, 0, len(farmable))
	for id := range farmable {
		farmableOrder = append(farmableOrder, id)
	}
	sort.Strings(farmableOrder)
	hierarchy := make([]TrainingMaterialHierarchyEntry, 0, len(farmableOrder))
	stagesMap := map[string]*trainingStageAccumulator{}
	fallbackNames := make([]string, 0)
	allOpen := false
	if s.data != nil {
		if activity, activityErr := s.data.activityForClient(ctx, clientType); activityErr == nil {
			allOpen = activity.ResourceCollection.Open
		}
	}
	for _, materialID := range farmableOrder {
		needed := farmable[materialID]
		if needed <= 0 {
			continue
		}
		definition, ok := definitions[materialID]
		if !ok || definition.Name == "" {
			warnings = append(warnings, "材料 "+materialID+" 在数据库中不存在")
			continue
		}
		hierarchy = append(hierarchy, TrainingMaterialHierarchyEntry{
			ID: materialID, Name: definition.Name, IconID: definition.IconID,
			Needed: needed, Have: depotCounts[materialID], StillNeeded: needed, Children: []any{},
		})
		estimate := estimateMaterialFarming(materialID, definition, dropData)
		if estimate == nil {
			warnings = append(warnings, "材料 "+definition.Name+" 没有最优关卡信息")
			continue
		}
		if estimate.FallbackReason != "" {
			fallbackNames = append(fallbackNames, definition.Name)
		}
		stage := stagesMap[estimate.Stage]
		if stage == nil {
			stage = &trainingStageAccumulator{
				Stage: estimate.Stage, StageID: estimate.StageID, APCost: estimate.APCost, DataSource: estimate.DataSource,
			}
			stagesMap[estimate.Stage] = stage
		}
		stage.Materials = append(stage.Materials, TrainingPlanStageMaterial{
			ID: materialID, Name: definition.Name, Count: needed,
		})
		if estimate.ExpectedPerRun > 0 {
			stage.ExpectedDrops += float64(needed) / estimate.ExpectedPerRun
		}
		apCost := estimate.APCost
		if apCost <= 0 {
			apCost = trainingFallbackSanityCost
		}
		_ = apCost
	}
	if len(fallbackNames) > 0 {
		sort.Strings(fallbackNames)
		warnings = append(warnings, "企鹅物流掉落数据不可用，"+itoa(len(fallbackNames))+" 种材料按经验估算（掉率 50%、每关 18 理智）："+strings.Join(fallbackNames, "、"))
	}
	stageKeys := make([]string, 0, len(stagesMap))
	for key := range stagesMap {
		stageKeys = append(stageKeys, key)
	}
	sort.Strings(stageKeys)
	stages := make([]TrainingPlanStage, 0, len(stageKeys))
	openStages := make([]TrainingPlanStage, 0)
	closedStages := make([]TrainingPlanStage, 0)
	for _, key := range stageKeys {
		stage := stagesMap[key]
		totalTimes := int(math.Ceil(stage.ExpectedDrops))
		if totalTimes < 1 {
			totalTimes = 1
		}
		apCost := stage.APCost
		if apCost <= 0 {
			apCost = trainingFallbackSanityCost
		}
		isOpen := stageOpenForClient(stage.Stage, now, clientType, allOpen)
		entry := TrainingPlanStage{
			Stage: stage.Stage, StageID: stage.StageID, APCost: apCost, SanityPerRun: apCost,
			DataSource: stage.DataSource, Materials: stage.Materials, TotalTimes: totalTimes,
			Sanity: totalTimes * apCost, IsOpen: isOpen,
		}
		if entry.Materials == nil {
			entry.Materials = []TrainingPlanStageMaterial{}
		}
		stages = append(stages, entry)
		if isOpen {
			openStages = append(openStages, entry)
		} else {
			closedStages = append(closedStages, entry)
		}
		plan.TotalSanity += entry.Sanity
	}
	plan.MaterialHierarchy = hierarchy
	plan.Stages = stages
	plan.OpenStages = openStages
	plan.ClosedStages = closedStages
	plan.Materials = flattenRootNeeds(materialOrder, materialNeeds, depotCounts, definitions)
	if dropData != nil && dropData.Metadata != nil {
		plan.DropDataInfo = dropData.Metadata
	}
	plan.Warnings = warnings
	plan.EstimatedTime = int(math.Ceil(float64(plan.TotalSanity) / 240 * 60))
	plan.Summary = s.planSummary(ctx, profileItem.ID, clientType, gameDate, len(operators), len(openStages), len(closedStages), now)
	return plan, nil
}

func flattenRootNeeds(order []string, needs map[string]int, depot map[string]int, definitions map[string]TrainingMaterialDefinition) []TrainingMaterialNeed {
	out := make([]TrainingMaterialNeed, 0, len(order))
	for _, id := range order {
		needed := needs[id]
		have := depot[id]
		still := needed - have
		if still < 0 {
			still = 0
		}
		name := definitions[id].Name
		if name == "" {
			name = "材料_" + id
		}
		out = append(out, TrainingMaterialNeed{ID: id, Name: name, Needed: needed, Have: have, StillNeeded: still})
	}
	return out
}

func (s *TrainingService) planSummary(ctx context.Context, profileID, clientType, gameDate string, backlog, openCount, closedCount int, nowTime timeLike) *TrainingPlanSummary {
	summary := &TrainingPlanSummary{
		BacklogCount: maxInt(backlog-1, 0), OpenStageCount: openCount, ClosedStageCount: closedCount,
		GameDate: gameDate, ClientType: clientType,
		TodayOpenResourceStages: []any{}, TodayClosedResourceStages: []any{},
	}
	if s.data == nil {
		return summary
	}
	view, err := s.data.OpenStages(ctx, profileID, clientType)
	if err != nil {
		return summary
	}
	for _, item := range view.Open {
		summary.TodayOpenResourceStages = append(summary.TodayOpenResourceStages, map[string]any{
			"stage": item.Stage, "name": item.Name, "isOpen": true,
		})
	}
	for _, item := range view.Closed {
		summary.TodayClosedResourceStages = append(summary.TodayClosedResourceStages, map[string]any{
			"stage": item.Stage, "name": item.Name, "isOpen": false,
		})
	}
	_ = nowTime
	return summary
}

type timeLike interface{}

func maxInt(left, right int) int {
	if left > right {
		return left
	}
	return right
}

func expandMaterialBranch(materialID string, needed int, depot map[string]int, definitions map[string]TrainingMaterialDefinition, formulas map[string]map[string]int, visiting map[string]bool) (map[string]int, bool) {
	definition, exists := definitions[materialID]
	if !exists {
		return map[string]int{}, false
	}
	have := depot[materialID]
	stillNeeded := needed - have
	if stillNeeded <= 0 {
		return map[string]int{}, false
	}
	if visiting[materialID] {
		return map[string]int{}, true
	}
	if strings.Contains(definition.Name, "芯片组") {
		return map[string]int{materialID: stillNeeded}, false
	}
	formula := formulas[materialID]
	if len(formula) == 0 {
		return map[string]int{materialID: stillNeeded}, false
	}
	nextVisiting := map[string]bool{}
	for key, value := range visiting {
		nextVisiting[key] = value
	}
	nextVisiting[materialID] = true
	farmable := map[string]int{}
	formulaKeys := make([]string, 0, len(formula))
	for id := range formula {
		formulaKeys = append(formulaKeys, id)
	}
	sort.Strings(formulaKeys)
	for _, subID := range formulaKeys {
		quantity := formula[subID]
		subNeeded := quantity * stillNeeded
		subResult, blocked := expandMaterialBranch(subID, subNeeded, depot, definitions, formulas, nextVisiting)
		if blocked {
			return map[string]int{}, true
		}
		for id, count := range subResult {
			farmable[id] += count
		}
	}
	return farmable, false
}
