package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

func (s *CopilotService) GetSet(ctx context.Context, rawID, raidInput, profileIDInput string) (CopilotSetView, *fault.Error) {
	if s.prts == nil {
		return CopilotSetView{}, copilotUpstreamError("读取作业集", errors.New("prts unavailable"))
	}
	setID, idErr := parseCopilotID(rawID)
	if idErr != nil {
		return CopilotSetView{}, idErr
	}
	raid := strings.TrimSpace(raidInput)
	if raid == "" {
		raid = "normal"
	}
	if raid != "normal" && raid != "raid" && raid != "both" && raid != "auto" {
		return CopilotSetView{}, fault.Validation("/raid", "validation.invalid_argument", "raid 必须是 normal、raid、both 或 auto")
	}
	profileID := strings.TrimSpace(profileIDInput)
	if profileID != "" {
		profileItem, profileErr := lookupProfile(ctx, s.profiles, profileID)
		if profileErr != nil {
			return CopilotSetView{}, profileErr
		}
		profileID = profileItem.ID
	} else if s.profiles != nil {
		if active, err := s.profiles.ActiveProfile(ctx); err == nil && active != nil {
			profileID = active.ID
		}
	}
	payload, err := s.prts.Set(ctx, setID)
	if err != nil {
		return CopilotSetView{}, copilotUpstreamError("读取作业集", err)
	}
	data, statusCode, message := copilotUpstreamData(payload)
	if statusCode != 200 {
		return CopilotSetView{}, copilotNotFoundError(message)
	}
	record, ok := data.(map[string]any)
	if !ok {
		return CopilotSetView{}, copilotNotFoundError("作业集内容格式无效")
	}
	rawIDs, _ := record["copilot_ids"].([]any)
	name, _ := stringField(record, "name")
	if name == "" {
		name = "作业集 " + setID
	}
	items := make([]CopilotSetItem, 0, len(rawIDs))
	contents := make([]parsedCopilotContent, 0, len(rawIDs))
	stages := s.loadStages(ctx)
	owned, hasOwned := s.ownedOperators(ctx, profileID)
	for _, raw := range rawIDs {
		copilotIDText := idText(raw)
		copilotID, _ := intValue(raw)
		if copilotIDText == "" {
			continue
		}
		copilotPayload, copilotErr := s.prts.Copilot(ctx, copilotIDText)
		if copilotErr != nil {
			return CopilotSetView{}, copilotUpstreamError("读取作业集条目", copilotErr)
		}
		itemData, itemCode, itemMessage := copilotUpstreamData(copilotPayload)
		if itemCode != 200 {
			return CopilotSetView{}, copilotNotFoundError(itemMessage)
		}
		itemRecord, _ := itemData.(map[string]any)
		content := parseCopilotContent(itemRecord)
		parsed := parseCopilotContentFields(content)
		stageCode, stageID, apCost := resolveContentStage(parsed, stages)
		item := CopilotSetItem{
			ID: copilotID, Name: parsed.StageName, Stage: stageCode, StageID: stageID, APCost: apCost,
			Details: parsed.Details, Operators: copilotOperatorSummary(parsed.OperatorDetails),
			OperatorDetails: parsed.OperatorDetails, GroupNames: parsed.GroupNames,
			PresetFormation: parsed.PresetFormation, SupportsRaid: !parsed.PresetFormation,
			RecommendedMode: parsed.RecommMode, URI: "prts://" + copilotIDText,
		}
		if item.Name == "" {
			item.Name = parsed.Title
		}
		if item.Name == "" {
			item.Name = "作业 #" + copilotIDText
		}
		if hasOwned {
			item.Match = resolveCopilotMatch(content, owned)
		}
		items = append(items, item)
		contents = append(contents, parsed)
	}
	progressMap := map[string]int64{}
	if profileID != "" && s.progress != nil {
		loaded, progressErr := s.progress.ListCopilotProgress(ctx, profileID, setID)
		if progressErr == nil && loaded != nil {
			progressMap = loaded
		}
	}
	entries := make([]CopilotSetEntry, 0)
	for itemIndex, item := range items {
		selectedModes := expandCopilotRaidModes(raid, item.RecommendedMode)
		completedModes := map[string]bool{}
		for _, mode := range selectedModes {
			if mode == "raid" && !item.SupportsRaid {
				continue
			}
			key := keyForCopilotEntry(itemIndex, item.ID, mode)
			completedAt, completed := progressMap[key]
			entry := CopilotSetEntry{
				Key: key, ItemIndex: itemIndex, CopilotID: item.ID, StageID: item.StageID,
				DisplayStage: item.Stage, APCost: item.APCost, Mode: mode,
				PresetFormation: item.PresetFormation, Completed: completed,
			}
			if completed {
				value := completedAt
				entry.CompletedAtMs = &value
				completedModes[mode] = true
			}
			entries = append(entries, entry)
		}
		if len(completedModes) > 0 {
			modes := make([]string, 0, len(completedModes))
			if completedModes["normal"] {
				modes = append(modes, "normal")
			}
			if completedModes["raid"] {
				modes = append(modes, "raid")
			}
			items[itemIndex].CompletedModes = modes
		}
		_ = contents
	}
	view := CopilotSetView{
		SetID: setID, Name: name, Raid: raid, Items: items, Entries: entries,
	}
	if profileID != "" {
		view.ProgressProfileID = profileID
	}
	return view, nil
}

func (s *CopilotService) ResetSetProgress(ctx context.Context, rawID, profileIDInput string) (CopilotSetProgressResetView, *fault.Error) {
	setID, idErr := parseCopilotID(rawID)
	if idErr != nil {
		return CopilotSetProgressResetView{}, idErr
	}
	if s.progress == nil {
		return CopilotSetProgressResetView{}, fault.Internal("作业进度存储不可用")
	}
	if s.profiles == nil {
		return CopilotSetProgressResetView{}, fault.Internal("执行配置读取不可用")
	}
	profileItem, profileErr := lookupProfile(ctx, s.profiles, profileIDInput)
	if profileErr != nil {
		return CopilotSetProgressResetView{}, profileErr
	}
	if err := s.progress.ResetCopilotProgress(ctx, profileItem.ID, setID); err != nil {
		return CopilotSetProgressResetView{}, fault.Internal("重置作业集进度失败")
	}
	return CopilotSetProgressResetView{SetID: setID, ProfileID: profileItem.ID}, nil
}

func keyForCopilotEntry(itemIndex, copilotID int, mode string) string {
	return formatInt(itemIndex) + ":" + formatInt(copilotID) + ":" + mode
}

func expandCopilotRaidModes(raid, recommended string) []string {
	switch raid {
	case "both":
		return []string{"normal", "raid"}
	case "raid":
		return []string{"raid"}
	case "auto":
		switch recommended {
		case "both":
			return []string{"normal", "raid"}
		case "raid":
			return []string{"raid"}
		default:
			return []string{"normal"}
		}
	default:
		return []string{"normal"}
	}
}

func (s *CopilotService) Import(ctx context.Context, nameInput, content string) (CopilotImportView, *fault.Error) {
	if len(content) > 2*1024*1024 {
		return CopilotImportView{}, fault.Validation("/content", "validation.invalid_argument", "作业文件内容不能超过 2 MiB")
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(content), &parsed); err != nil || parsed == nil {
		return CopilotImportView{}, fault.Validation("/content", "validation.invalid_argument", "作业文件不是有效的 JSON 对象")
	}
	stageName, _ := stringField(parsed, "stage_name")
	if stageName == "" {
		return CopilotImportView{}, fault.Validation("/content/stage_name", "validation.invalid_argument", "作业文件缺少有效的 stage_name")
	}
	name := sanitizeCopilotImportName(nameInput)
	if s.files == nil {
		return CopilotImportView{}, fault.Internal("作业文件保存不可用")
	}
	saved, err := s.files.SaveCopilotFile(ctx, name, content)
	if err != nil {
		return CopilotImportView{}, fault.Internal("保存作业文件失败")
	}
	stageID := normalizeCopilotStageID(stageName)
	stageCode := resolveImportStageCode(parseCopilotContentFields(parsed), stageID, s.loadStages(ctx))
	return CopilotImportView{
		ID: saved.ID, Name: saved.Name, Path: saved.Path, Bytes: saved.Bytes,
		StageID: stageID, Stage: stageCode,
	}, nil
}

func sanitizeCopilotImportName(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "copilot.json"
	}
	parts := strings.FieldsFunc(trimmed, func(r rune) bool { return r == '/' || r == '\\' })
	leaf := trimmed
	if len(parts) > 0 {
		leaf = parts[len(parts)-1]
	}
	var builder strings.Builder
	for _, ch := range leaf {
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') ||
			ch == '.' || ch == '_' || ch == '-' || ch > 0x7f {
			builder.WriteRune(ch)
		} else {
			builder.WriteByte('_')
		}
	}
	name := strings.Trim(builder.String(), "._-")
	if name == "" {
		name = "copilot"
	}
	lower := strings.ToLower(name)
	if !strings.HasSuffix(lower, ".json") {
		name += ".json"
	}
	return name
}
