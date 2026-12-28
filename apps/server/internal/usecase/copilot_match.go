package usecase

import (
	"context"
	"encoding/json"
	"strings"
)

type CopilotMatchSummary struct {
	Mode       string   `json:"mode"`
	Missing    []string `json:"missing"`
	Training   []string `json:"training"`
	Check      []string `json:"check"`
	TotalSlots int      `json:"totalSlots"`
}

type ownedOperatorSnapshot struct {
	Name   string
	Rarity int
	Elite  int
	Level  int
}

func (s *CopilotService) SetSnapshots(store RecognitionRepository) {
	s.snapshots = store
}

func (s *CopilotService) ownedOperators(ctx context.Context, profileIDInput string) (map[string]ownedOperatorSnapshot, bool) {
	if s.snapshots == nil || s.profiles == nil {
		return nil, false
	}
	profileID := strings.TrimSpace(profileIDInput)
	if profileID != "" {
		profileItem, profileErr := lookupProfile(ctx, s.profiles, profileID)
		if profileErr != nil {
			return nil, false
		}
		profileID = profileItem.ID
	} else {
		active, err := s.profiles.ActiveProfile(ctx)
		if err != nil || active == nil {
			return nil, false
		}
		profileID = active.ID
	}
	record, found, err := s.snapshots.GetSnapshot(ctx, profileID, "operbox")
	if err != nil || !found || record == nil {
		return nil, false
	}
	var payload struct {
		Data      []map[string]any `json:"data"`
		Operators []map[string]any `json:"operators"`
	}
	if err := json.Unmarshal(record.PayloadJSON, &payload); err != nil {
		return nil, false
	}
	if len(payload.Data) == 0 && len(payload.Operators) > 0 {
		payload.Data = payload.Operators
	}
	owned := buildOwnedOperatorMap(payload.Data)
	if len(owned) == 0 {
		return nil, false
	}
	return owned, true
}

func buildOwnedOperatorMap(entries []map[string]any) map[string]ownedOperatorSnapshot {
	owned := map[string]ownedOperatorSnapshot{}
	for _, entry := range entries {
		name, _ := stringField(entry, "name")
		if name == "" {
			continue
		}
		snapshot := ownedOperatorSnapshot{
			Name: name, Rarity: optionalNonNegativeInt(entry["rarity"], 6),
			Elite: optionalNonNegativeInt(entry["elite"], 0), Level: optionalNonNegativeInt(entry["level"], 1),
		}
		owned[name] = snapshot
	}
	return owned
}

func optionalNonNegativeInt(value any, fallback int) int {
	if value == nil {
		return fallback
	}
	if n, ok := intValue(value); ok && n >= 0 {
		return n
	}
	return fallback
}

var maxLevelsByRarity = map[int][]int{
	0: {30, 0, 0}, 1: {30, 0, 0}, 2: {30, 0, 0}, 3: {40, 55, 0},
	4: {45, 60, 70}, 5: {50, 70, 80}, 6: {50, 80, 90},
}

func maxLevelsForRarity(rarity int) []int {
	if levels, ok := maxLevelsByRarity[rarity]; ok {
		return levels
	}
	return maxLevelsByRarity[6]
}

func progressScore(rarity, elite, level int) int {
	maxLevels := maxLevelsForRarity(rarity)
	score := level
	if score < 1 {
		score = 1
	}
	for index := 0; index < elite; index++ {
		if index < len(maxLevels) {
			score += maxLevels[index]
		}
	}
	return score
}

func inferElite(rarity, level int) int {
	maxLevels := maxLevelsForRarity(rarity)
	inferred := 0
	for inferred < len(maxLevels)-1 && level > maxLevels[inferred] {
		inferred++
	}
	return inferred
}

func meetsProgress(requirements map[string]any, owned ownedOperatorSnapshot) bool {
	requiredLevel, hasLevel := optionalRequirementInt(requirements["level"])
	requiredElite, hasElite := optionalRequirementInt(requirements["elite"])
	if !hasLevel && !hasElite {
		return true
	}
	level := 1
	if hasLevel {
		level = requiredLevel
	}
	elite := inferElite(owned.Rarity, level)
	if hasElite {
		elite = requiredElite
	}
	return progressScore(owned.Rarity, owned.Elite, owned.Level) >= progressScore(owned.Rarity, elite, level)
}

func optionalRequirementInt(value any) (int, bool) {
	if value == nil {
		return 0, false
	}
	if text, ok := value.(string); ok && strings.TrimSpace(text) == "" {
		return 0, false
	}
	n, ok := intValue(value)
	if !ok || n < 0 {
		return 0, false
	}
	return n, true
}

func hasUnverifiableRequirement(requirements map[string]any) bool {
	if skill, ok := optionalRequirementInt(requirements["skill_level"]); ok && skill > 0 {
		return true
	}
	if module, exists := requirements["module"]; exists && module != nil {
		if number, ok := intValue(module); !ok || number > 0 {
			return true
		}
	}
	return false
}

func evaluateCopilotSlot(slot map[string]any, owned ownedOperatorSnapshot) string {
	requirements, _ := slot["requirements"].(map[string]any)
	if requirements != nil && !meetsProgress(requirements, owned) {
		return "unmet"
	}
	if requirements != nil && hasUnverifiableRequirement(requirements) {
		return "unverified"
	}
	return "met"
}

func readObjectList(value any) []map[string]any {
	raw, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if record, ok := item.(map[string]any); ok {
			out = append(out, record)
		}
	}
	return out
}

func resolveCopilotMatch(content map[string]any, owned map[string]ownedOperatorSnapshot) *CopilotMatchSummary {
	if len(owned) == 0 || content == nil {
		return nil
	}
	operators := readObjectList(content["opers"])
	groups := readObjectList(content["groups"])
	missing := []string{}
	training := []string{}
	check := []string{}
	for _, operator := range operators {
		name, _ := stringField(operator, "name")
		if name == "" {
			name = "未命名干员"
		}
		snapshot, ok := owned[name]
		if !ok {
			missing = append(missing, name)
			continue
		}
		switch evaluateCopilotSlot(operator, snapshot) {
		case "unmet":
			training = append(training, name)
		case "unverified":
			check = append(check, name)
		}
	}
	for _, group := range groups {
		name, status := evaluateCopilotGroup(group, owned)
		switch status {
		case "missing":
			missing = append(missing, name)
		case "train":
			training = append(training, name)
		case "check":
			check = append(check, name)
		}
	}
	totalSlots := len(operators) + len(groups)
	return &CopilotMatchSummary{
		Mode:    resolveCopilotMatchMode(missing, training, check, totalSlots),
		Missing: missing, Training: training, Check: check, TotalSlots: totalSlots,
	}
}

func evaluateCopilotGroup(group map[string]any, owned map[string]ownedOperatorSnapshot) (string, string) {
	candidates := readObjectList(group["opers"])
	name, _ := stringField(group, "name")
	if name == "" {
		names := make([]string, 0, len(candidates))
		for _, candidate := range candidates {
			if text, _ := stringField(candidate, "name"); text != "" {
				names = append(names, text)
			}
		}
		if len(names) > 0 {
			name = strings.Join(names, " / ")
		} else {
			name = "未命名分组"
		}
	}
	hasOwned := false
	hasUnverified := false
	for _, candidate := range candidates {
		candidateName, _ := stringField(candidate, "name")
		snapshot, ok := owned[candidateName]
		if !ok {
			continue
		}
		hasOwned = true
		status := evaluateCopilotSlot(candidate, snapshot)
		if status == "met" {
			return name, "ready"
		}
		if status == "unverified" {
			hasUnverified = true
		}
	}
	if !hasOwned {
		return name, "missing"
	}
	if hasUnverified {
		return name, "check"
	}
	return name, "train"
}

func resolveCopilotMatchMode(missing, training, check []string, totalSlots int) string {
	const maxSlots = 13
	if totalSlots > maxSlots || len(missing) >= 2 {
		return "blocked"
	}
	if len(missing) == 1 {
		if len(training) > 0 {
			return "train"
		}
		if len(check) > 0 {
			return "check"
		}
		return "borrow"
	}
	if len(training) > 0 {
		if len(training) == 1 && totalSlots < maxSlots && len(check) == 0 {
			return "borrow"
		}
		return "train"
	}
	if len(check) > 0 {
		return "check"
	}
	if totalSlots == maxSlots {
		return "borrow"
	}
	return "ready"
}
