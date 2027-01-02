package usecase

import (
	"context"
	"regexp"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

var copilotProgressEntryKeyPattern = regexp.MustCompile(`^\d+:\d+:(normal|raid)$`)

func normalizeCopilotProgressContext(input *CopilotProgressContext, stepCount int) (*CopilotProgressContext, *fault.Error) {
	if input == nil {
		return nil, nil
	}
	setID, ok := normalizeCopilotNumericID(input.SetID)
	if !ok {
		return nil, fault.Validation("/copilotProgress/setId", "validation.invalid_argument", "copilotProgress.setId 必须是非空数字作业集 id")
	}
	if len(input.Entries) == 0 {
		return nil, fault.Validation("/copilotProgress/entries", "validation.invalid_argument", "copilotProgress.entries 不能为空")
	}
	normalized := &CopilotProgressContext{SetID: setID, Entries: make([]CopilotProgressEntry, 0, len(input.Entries))}
	seen := make(map[int]struct{}, len(input.Entries))
	for index, entry := range input.Entries {
		pointer := "/copilotProgress/entries/" + itoa(index)
		if entry.StepIndex < 0 || entry.StepIndex >= stepCount {
			return nil, fault.Validation(pointer+"/stepIndex", "validation.invalid_argument", "stepIndex 必须在 steps 范围内")
		}
		if _, duplicate := seen[entry.StepIndex]; duplicate {
			return nil, fault.Validation(pointer+"/stepIndex", "validation.invalid_argument", "stepIndex 不能重复")
		}
		if !copilotProgressEntryKeyPattern.MatchString(entry.EntryKey) {
			return nil, fault.Validation(pointer+"/entryKey", "validation.invalid_argument", "entryKey 必须是 itemIndex:copilotId:normal|raid")
		}
		seen[entry.StepIndex] = struct{}{}
		normalized.Entries = append(normalized.Entries, CopilotProgressEntry{StepIndex: entry.StepIndex, EntryKey: entry.EntryKey})
	}
	return normalized, nil
}

func (s *RunService) recordCopilotProgress(ctx context.Context, runID string, snapshot RunInputSnapshot, steps []run.Step, index int, completedAtMs int64) {
	if s.progress == nil || snapshot.CopilotProgress == nil || index < 0 || index >= len(steps) {
		return
	}
	var entry *CopilotProgressEntry
	for i := range snapshot.CopilotProgress.Entries {
		if snapshot.CopilotProgress.Entries[i].StepIndex == index {
			entry = &snapshot.CopilotProgress.Entries[i]
			break
		}
	}
	if entry == nil {
		return
	}
	setID := strings.TrimSpace(snapshot.CopilotProgress.SetID)
	profileID := stepProfileID(snapshot, steps[index], index)
	if setID == "" || profileID == "" {
		return
	}
	if err := s.progress.SaveCopilotProgress(ctx, profileID, setID, entry.EntryKey, completedAtMs); err != nil {
		s.appendLog(ctx, logging.Record{
			Ts: completedAtMs, Level: "error", Visibility: logging.VisibilityUser,
			Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID, StepIndex: &index,
			Summary: "保存作业进度失败",
			Data: map[string]any{
				"error": err.Error(), "profileId": profileID, "setId": setID, "entryKey": entry.EntryKey,
			},
			Raw: err.Error(),
		})
	}
}
