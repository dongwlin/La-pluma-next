package usecase

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

type CopilotOperatorDetail struct {
	Name       string  `json:"name"`
	Group      string  `json:"group,omitempty"`
	Elite      *int    `json:"elite,omitempty"`
	Level      *int    `json:"level,omitempty"`
	SkillLevel *int    `json:"skillLevel,omitempty"`
	Module     *string `json:"module,omitempty"`
}

type parsedCopilotContent struct {
	Raw             map[string]any
	Title           string
	Details         string
	StageName       string
	Difficulty      int
	HasDifficulty   bool
	RecommMode      string
	PresetFormation bool
	Operators       []string
	OperatorDetails []CopilotOperatorDetail
	GroupNames      []string
}

var copilotStageSuffixPattern = regexp.MustCompile(`#[fn]#$`)
var copilotTitleStagePattern = regexp.MustCompile(`(?i)\b(?:[A-Z]{1,5}|\d{1,2})-(?:(?:EX|S|MO|TR)-)?\d+\b`)
var copilotStageCodeSuffixPattern = regexp.MustCompile(`[（(][^()（）]*[)）]\s*$`)
var copilotInternalStagePattern = regexp.MustCompile(`(?i)^[a-z0-9][a-z0-9-]*(?:_[a-z0-9][a-z0-9-]*)+$`)

func parseCopilotContent(raw any) map[string]any {
	if record, ok := raw.(map[string]any); ok {
		content := record["content"]
		if content == nil {
			return record
		}
		if nested, ok := content.(map[string]any); ok {
			return nested
		}
		if text, ok := content.(string); ok {
			var parsed map[string]any
			if json.Unmarshal([]byte(text), &parsed) == nil && parsed != nil {
				return parsed
			}
		}
		return map[string]any{}
	}
	if text, ok := raw.(string); ok {
		var parsed map[string]any
		if json.Unmarshal([]byte(text), &parsed) == nil && parsed != nil {
			return parsed
		}
	}
	return map[string]any{}
}

func parseCopilotContentFields(content map[string]any) parsedCopilotContent {
	parsed := parsedCopilotContent{Raw: content}
	if content == nil {
		return parsed
	}
	if doc, ok := content["doc"].(map[string]any); ok {
		parsed.Title, _ = stringField(doc, "title")
		parsed.Details, _ = stringField(doc, "details")
	}
	parsed.StageName, _ = stringField(content, "stage_name")
	if difficulty, ok := intField(content, "difficulty"); ok {
		parsed.Difficulty = difficulty
		parsed.HasDifficulty = true
	}
	parsed.PresetFormation = isPresetFormationContent(content)
	parsed.RecommMode = recommendedModeForDifficulty(parsed.Difficulty, parsed.HasDifficulty, parsed.PresetFormation)
	if opers, ok := content["opers"].([]any); ok {
		for _, raw := range opers {
			if len(parsed.Operators) >= 30 {
				break
			}
			record, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			name, _ := stringField(record, "name")
			if name == "" {
				continue
			}
			parsed.Operators = append(parsed.Operators, name)
			detail := CopilotOperatorDetail{Name: name}
			if group, ok := stringField(record, "group"); ok {
				detail.Group = group
			}
			if requirements, ok := record["requirements"].(map[string]any); ok {
				if elite, ok := intField(requirements, "elite"); ok {
					detail.Elite = &elite
				}
				if level, ok := intField(requirements, "level"); ok {
					detail.Level = &level
				}
				if skill, ok := intField(requirements, "skill_level"); ok {
					detail.SkillLevel = &skill
				}
				if module, exists := requirements["module"]; exists && module != nil {
					switch typed := module.(type) {
					case string:
						if strings.TrimSpace(typed) != "" {
							value := strings.TrimSpace(typed)
							detail.Module = &value
						}
					default:
						if number, ok := intValue(module); ok {
							value := strconv.Itoa(number)
							detail.Module = &value
						}
					}
				}
			}
			parsed.OperatorDetails = append(parsed.OperatorDetails, detail)
		}
	}
	if groups, ok := content["groups"].([]any); ok {
		seen := map[string]struct{}{}
		for _, raw := range groups {
			record, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			name, _ := stringField(record, "name")
			if name == "" {
				continue
			}
			if _, exists := seen[name]; exists {
				continue
			}
			seen[name] = struct{}{}
			parsed.GroupNames = append(parsed.GroupNames, name)
		}
	}
	return parsed
}

func isPresetFormationContent(content map[string]any) bool {
	if content == nil {
		return false
	}
	opers, _ := content["opers"].([]any)
	groups, _ := content["groups"].([]any)
	stageName, _ := stringField(content, "stage_name")
	if len(opers) > 0 || len(groups) > 0 {
		return false
	}
	lower := strings.ToLower(stageName)
	index := strings.LastIndex(lower, "_s")
	if index < 0 || index+2 >= len(lower) {
		return false
	}
	rest := lower[index+2:]
	if rest == "" {
		return false
	}
	for _, ch := range rest {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

func recommendedModeForDifficulty(difficulty int, hasDifficulty, preset bool) string {
	if preset {
		return "normal"
	}
	if !hasDifficulty {
		return ""
	}
	switch difficulty {
	case 0, 1:
		return "normal"
	case 2:
		return "raid"
	case 3:
		return "both"
	}
	return ""
}

func normalizeCopilotStageID(value string) string {
	return strings.TrimSpace(copilotStageSuffixPattern.ReplaceAllString(strings.TrimSpace(value), ""))
}

func normalizeCopilotStageCode(value string) string {
	return strings.TrimSpace(copilotStageCodeSuffixPattern.ReplaceAllString(strings.TrimSpace(value), ""))
}

func navigationStageFromContent(parsed parsedCopilotContent) string {
	if match := copilotTitleStagePattern.FindString(parsed.Title); match != "" {
		return match
	}
	if parsed.Title != "" {
		return parsed.Title
	}
	return parsed.StageName
}

func lookupLocalStage(stages []GameDataStage, input string) (GameDataStage, bool) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return GameDataStage{}, false
	}
	for _, stage := range stages {
		if strings.EqualFold(stage.StageID, raw) {
			return stage, true
		}
	}
	normalizedCode := strings.ToUpper(normalizeCopilotStageCode(raw))
	for _, stage := range stages {
		if stage.Code != "" && strings.ToUpper(normalizeCopilotStageCode(stage.Code)) == normalizedCode {
			return stage, true
		}
	}
	return GameDataStage{}, false
}

func resolveImportStageCode(content parsedCopilotContent, stageID string, stages []GameDataStage) string {
	if stage, ok := lookupLocalStage(stages, stageID); ok && stage.Code != "" {
		return stage.Code
	}
	if match := copilotTitleStagePattern.FindString(content.Title); match != "" {
		return match
	}
	return stageID
}

func matchLocalStage(stages []GameDataStage, input string) (GameDataStage, string) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return GameDataStage{}, "missing"
	}
	upper := strings.ToUpper(raw)
	for _, stage := range stages {
		if strings.EqualFold(stage.StageID, raw) {
			return stage, "matched"
		}
	}
	normalizedCode := strings.ToUpper(normalizeCopilotStageCode(raw))
	var matches []GameDataStage
	for _, stage := range stages {
		if stage.Code != "" && strings.ToUpper(normalizeCopilotStageCode(stage.Code)) == normalizedCode {
			matches = append(matches, stage)
		}
	}
	if len(matches) == 1 {
		return matches[0], "matched"
	}
	if len(matches) > 1 {
		return matches[0], "ambiguous"
	}
	if copilotInternalStagePattern.MatchString(raw) {
		return GameDataStage{StageID: normalizeCopilotStageID(raw)}, "matched"
	}
	_ = upper
	return GameDataStage{}, "missing"
}

func resolveContentStage(content parsedCopilotContent, stages []GameDataStage) (string, string, *int) {
	stageID := normalizeCopilotStageID(content.StageName)
	if stageID != "" {
		if stage, status := matchLocalStage(stages, stageID); status == "matched" {
			code := stage.Code
			if code == "" {
				code = navigationStageFromContent(content)
			}
			return code, stageID, stage.APCost
		}
	}
	fallback := navigationStageFromContent(content)
	if fallback == "" {
		fallback = stageID
	}
	return fallback, stageID, nil
}

func (s *CopilotService) loadStages(ctx context.Context) []GameDataStage {
	if s.catalog == nil {
		return nil
	}
	stages, err := s.catalog.StageCatalog(ctx)
	if err != nil {
		return nil
	}
	return stages
}
