package usecase

import (
	"context"
	"encoding/json"
	"sort"
)

func (s *TrainingService) loadOperatorMaterials(ctx context.Context) map[string]OperatorMaterialData {
	result := map[string]OperatorMaterialData{}
	if s.reference == nil {
		return result
	}
	data, found, err := s.reference.OperatorMaterialsDocument(ctx)
	if err != nil || !found {
		return result
	}
	return parseOperatorMaterialsDocument(data)
}

func parseOperatorMaterialsDocument(data []byte) map[string]OperatorMaterialData {
	result := map[string]OperatorMaterialData{}
	var document map[string]any
	if json.Unmarshal(data, &document) != nil {
		return result
	}
	operators, _ := document["operators"].(map[string]any)
	for id, raw := range operators {
		record, ok := raw.(map[string]any)
		if !ok || record == nil {
			continue
		}
		name, _ := stringField(record, "name")
		if name == "" {
			continue
		}
		entry := OperatorMaterialData{ID: id, Name: name}
		if explicitID, ok := stringField(record, "id"); ok {
			entry.ID = explicitID
		}
		if rarity, ok := intField(record, "rarity"); ok {
			entry.Rarity = rarity
		}
		if profession, ok := stringField(record, "profession"); ok {
			entry.Profession = profession
		}
		if elite1, ok := record["elite1"].(map[string]any); ok {
			entry.Elite1 = parseTrainingElitePlan(elite1)
		}
		if elite2, ok := record["elite2"].(map[string]any); ok {
			entry.Elite2 = parseTrainingElitePlan(elite2)
		}
		result[id] = entry
	}
	return result
}

func parseTrainingElitePlan(raw map[string]any) *TrainingElitePlan {
	plan := &TrainingElitePlan{}
	if lmd, ok := intField(raw, "lmd"); ok {
		plan.LMD = lmd
	}
	plan.Materials = parseTrainingMaterialRequirements(raw["materials"])
	plan.Chips = parseTrainingMaterialRequirements(raw["chips"])
	return plan
}

func parseTrainingMaterialRequirements(value any) []TrainingMaterialRequirement {
	list, ok := value.([]any)
	if !ok {
		return nil
	}
	requirements := make([]TrainingMaterialRequirement, 0, len(list))
	for _, raw := range list {
		record, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		id, _ := stringField(record, "id")
		name, _ := stringField(record, "name")
		count, countOK := intField(record, "count")
		if id == "" || name == "" || !countOK || count <= 0 {
			continue
		}
		requirements = append(requirements, TrainingMaterialRequirement{ID: id, Name: name, Count: count})
	}
	return requirements
}

func calculateOperatorMaterials(operatorID string, opData OperatorMaterialData, currentElite, targetElite int, depot map[string]int) TrainingMaterialCalculation {
	if targetElite < 1 || targetElite > 2 {
		targetElite = 2
	}
	needElite1 := currentElite < 1 && targetElite >= 1
	needElite2 := currentElite < 2 && targetElite >= 2
	order := []string{}
	neededByID := map[string]int{}
	names := map[string]string{}
	lmdNeeded := 0
	addRequirements := func(plan *TrainingElitePlan) {
		if plan == nil {
			return
		}
		lmdNeeded += plan.LMD
		for _, group := range [][]TrainingMaterialRequirement{plan.Materials, plan.Chips} {
			for _, requirement := range group {
				if requirement.Count <= 0 {
					continue
				}
				if _, exists := neededByID[requirement.ID]; !exists {
					order = append(order, requirement.ID)
				}
				neededByID[requirement.ID] += requirement.Count
				if names[requirement.ID] == "" {
					names[requirement.ID] = requirement.Name
				}
			}
		}
	}
	if needElite1 {
		addRequirements(opData.Elite1)
	}
	if needElite2 {
		addRequirements(opData.Elite2)
	}
	materials := make([]TrainingMaterialNeed, 0, len(order))
	for _, id := range order {
		needed := neededByID[id]
		have := depot[id]
		still := needed - have
		if still < 0 {
			still = 0
		}
		name := names[id]
		if name == "" {
			name = "材料_" + id
		}
		materials = append(materials, TrainingMaterialNeed{ID: id, Name: name, Needed: needed, Have: have, StillNeeded: still})
	}
	lmdHave := depot["4001"]
	lmdStill := lmdNeeded - lmdHave
	if lmdStill < 0 {
		lmdStill = 0
	}
	lmd := LMDRequirement{Needed: lmdNeeded, Have: lmdHave, StillNeeded: lmdStill}
	complete := lmdStill == 0
	for _, material := range materials {
		if material.StillNeeded > 0 {
			complete = false
			break
		}
	}
	_ = operatorID
	return TrainingMaterialCalculation{Materials: materials, LMD: lmd, IsComplete: complete}
}

func parseMaterialDefinitions(ctx context.Context, reference TrainingReference, catalog GameDataCatalog) map[string]TrainingMaterialDefinition {
	result := map[string]TrainingMaterialDefinition{}
	if catalog != nil {
		if items, err := catalog.ItemCatalog(ctx); err == nil {
			for id, item := range items {
				definition := TrainingMaterialDefinition{
					ID: id, Name: item.Name, Rarity: item.Rarity, IconID: item.IconID,
				}
				if definition.IconID == "" && item.Icon != "" {
					definition.IconID = trimPNGExtension(item.Icon)
				}
				result[id] = definition
			}
		}
	}
	if reference != nil {
		if data, found, err := reference.MaterialsDocument(ctx); err == nil && found {
			var document map[string]any
			if json.Unmarshal(data, &document) == nil {
				materials, _ := document["materials"].(map[string]any)
				for id, raw := range materials {
					record, ok := raw.(map[string]any)
					if !ok {
						continue
					}
					definition := result[id]
					definition.ID = id
					if name, ok := stringField(record, "name"); ok {
						definition.Name = name
					}
					if rarity, ok := intField(record, "rarity"); ok {
						definition.Rarity = rarity
					}
					if iconID, ok := stringField(record, "iconId"); ok {
						definition.IconID = iconID
					} else if icon, ok := stringField(record, "icon"); ok {
						definition.IconID = trimPNGExtension(icon)
					}
					if best, ok := stringField(record, "bestStage"); ok {
						definition.BestStage = best
					}
					if stages, ok := record["bestStages"].([]any); ok {
						definition.BestStages = []string{}
						for _, entry := range stages {
							if stageMap, ok := entry.(map[string]any); ok {
								if stage, ok := stringField(stageMap, "stage"); ok {
									definition.BestStages = append(definition.BestStages, stage)
								}
							}
						}
					}
					if definition.Name != "" {
						result[id] = definition
					}
				}
			}
		}
	}
	return result
}

type TrainingMaterialDefinition struct {
	ID         string
	Name       string
	Rarity     int
	IconID     string
	BestStage  string
	BestStages []string
}

func trimPNGExtension(value string) string {
	value = trimSpace(value)
	if len(value) > 4 && value[len(value)-4:] == ".png" {
		return value[:len(value)-4]
	}
	return value
}

func trimSpace(value string) string {
	start := 0
	end := len(value)
	for start < end && (value[start] == ' ' || value[start] == '\t' || value[start] == '\n' || value[start] == '\r') {
		start++
	}
	for end > start && (value[end-1] == ' ' || value[end-1] == '\t' || value[end-1] == '\n' || value[end-1] == '\r') {
		end--
	}
	return value[start:end]
}

func parseMaterialFormulasDocument(data []byte) map[string]map[string]int {
	result := map[string]map[string]int{}
	var document map[string]any
	if json.Unmarshal(data, &document) != nil {
		return result
	}
	for id, raw := range document {
		record, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		materials, _ := record["materials"].(map[string]any)
		formula := map[string]int{}
		for materialID, quantity := range materials {
			if value, ok := intValue(quantity); ok && value > 0 {
				formula[materialID] = value
			}
		}
		if len(formula) > 0 {
			result[id] = formula
		}
	}
	return result
}

type PenguinDropStage struct {
	Code     string
	APCost   int
	ZoneType string
}

type PenguinDropEntry struct {
	StageID  string
	Expected float64
	Samples  int
}

type PenguinDropData struct {
	Metadata   map[string]any
	Stages     map[string]PenguinDropStage
	DropMatrix map[string][]PenguinDropEntry
}

func parsePenguinDropDataDocument(data []byte) *PenguinDropData {
	var document map[string]any
	if json.Unmarshal(data, &document) != nil {
		return nil
	}
	stagesRaw, ok := document["stages"].(map[string]any)
	if !ok {
		return nil
	}
	matrixRaw, ok := document["dropMatrix"].(map[string]any)
	if !ok {
		return nil
	}
	result := &PenguinDropData{
		Stages: map[string]PenguinDropStage{}, DropMatrix: map[string][]PenguinDropEntry{},
	}
	if metadata, ok := document["metadata"].(map[string]any); ok {
		result.Metadata = metadata
	}
	for stageID, raw := range stagesRaw {
		record, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		code, _ := stringField(record, "code")
		apCost, ok := intField(record, "apCost")
		if code == "" || !ok {
			continue
		}
		zoneType, _ := stringField(record, "zoneType")
		if zoneType == "" {
			zoneType = "UNKNOWN"
		}
		result.Stages[stageID] = PenguinDropStage{Code: code, APCost: apCost, ZoneType: zoneType}
	}
	for itemID, rawList := range matrixRaw {
		list, ok := rawList.([]any)
		if !ok {
			continue
		}
		entries := make([]PenguinDropEntry, 0, len(list))
		for _, raw := range list {
			record, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			stageID, _ := stringField(record, "stageId")
			expected, expectedOK := floatField(record, "expected")
			samples, samplesOK := intField(record, "samples")
			if stageID == "" || !expectedOK || !samplesOK {
				continue
			}
			entries = append(entries, PenguinDropEntry{StageID: stageID, Expected: expected, Samples: samples})
		}
		result.DropMatrix[itemID] = entries
	}
	return result
}

func floatField(fields map[string]any, key string) (float64, bool) {
	value, exists := fields[key]
	if !exists || value == nil {
		return 0, false
	}
	switch typed := value.(type) {
	case float64:
		return typed, true
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case json.Number:
		parsed, err := typed.Float64()
		return parsed, err == nil
	}
	return 0, false
}

func sortedMapKeys(values map[string]int) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
