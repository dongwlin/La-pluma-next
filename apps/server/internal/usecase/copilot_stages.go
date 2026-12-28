package usecase

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

const (
	copilotStageCatalogTTL        = 30 * time.Minute
	copilotStageCatalogRetryDelay = time.Minute
)

func (s *CopilotService) Stages(ctx context.Context) ([]CopilotStageCatalogEntry, *fault.Error) {
	if s.prts == nil {
		return nil, copilotUpstreamError("读取关卡目录", errors.New("prts unavailable"))
	}
	s.stageMu.Lock()
	defer s.stageMu.Unlock()
	now := time.Now()
	if len(s.stageEntries) > 0 && now.Sub(s.stageFetchedAt) < copilotStageCatalogTTL {
		return cloneCopilotStageEntries(s.stageEntries), nil
	}
	levels, ok := s.prts.(PRTSLevelsClient)
	if !ok {
		return nil, copilotUpstreamError("读取关卡目录", errors.New("prts levels unavailable"))
	}
	payload, err := levels.Levels(ctx)
	entries := []CopilotStageCatalogEntry{}
	if err == nil {
		entries = parseCopilotStageCatalog(payload)
		if len(entries) == 0 {
			err = errors.New("empty stage catalog")
		}
	}
	if err != nil {
		if len(s.stageEntries) > 0 {
			s.stageFetchedAt = now.Add(-copilotStageCatalogTTL + copilotStageCatalogRetryDelay)
			return cloneCopilotStageEntries(s.stageEntries), nil
		}
		return nil, copilotUpstreamError("读取关卡目录", err)
	}
	s.stageEntries = entries
	s.stageFetchedAt = now
	return cloneCopilotStageEntries(entries), nil
}

func cloneCopilotStageEntries(entries []CopilotStageCatalogEntry) []CopilotStageCatalogEntry {
	out := make([]CopilotStageCatalogEntry, len(entries))
	copy(out, entries)
	return out
}

func parseCopilotStageCatalog(payload any) []CopilotStageCatalogEntry {
	var list []any
	switch typed := payload.(type) {
	case []any:
		list = typed
	case map[string]any:
		if data, ok := typed["data"].([]any); ok {
			list = data
		}
	}
	seen := map[string]struct{}{}
	entries := make([]CopilotStageCatalogEntry, 0, len(list))
	for _, raw := range list {
		record, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		stageID, _ := stringField(record, "stage_id")
		stageID = normalizeCatalogStageID(stageID)
		if stageID == "" {
			continue
		}
		if _, duplicate := seen[stageID]; duplicate {
			continue
		}
		seen[stageID] = struct{}{}
		code, _ := stringField(record, "cat_three")
		name, _ := stringField(record, "name")
		category, _ := stringField(record, "cat_one")
		zone, _ := stringField(record, "cat_two")
		entries = append(entries, CopilotStageCatalogEntry{
			StageID: stageID, Code: strings.TrimSpace(code), Name: strings.TrimSpace(name),
			Category: strings.TrimSpace(category), Zone: strings.TrimSpace(zone),
		})
	}
	return entries
}

func normalizeCatalogStageID(value string) string {
	trimmed := strings.TrimSpace(value)
	trimmed = strings.ReplaceAll(trimmed, "#f#", "")
	trimmed = strings.ReplaceAll(trimmed, "#n#", "")
	return strings.TrimSpace(trimmed)
}
