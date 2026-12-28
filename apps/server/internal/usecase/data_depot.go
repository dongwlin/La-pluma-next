package usecase

import (
	"context"
	"encoding/json"
	"strings"
)

type materialFormulaCatalog interface {
	MaterialFormulasDocument(ctx context.Context) ([]byte, bool, error)
}

func (s *DataService) DepotCounts(ctx context.Context, profileID string) map[string]int {
	result := map[string]int{}
	if s.snapshots == nil {
		return result
	}
	record, found, err := s.snapshots.GetSnapshot(ctx, profileID, "depot")
	if err != nil || !found || record == nil {
		return result
	}
	var payload map[string]any
	if json.Unmarshal(record.PayloadJSON, &payload) != nil {
		return result
	}
	if rawCounts, ok := payload["counts"].(map[string]any); ok {
		for id, raw := range rawCounts {
			if count, ok := intValue(raw); ok && count >= 0 {
				result[id] = count
			}
		}
		return result
	}
	items, _ := payload["items"].([]any)
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		id, _ := stringField(item, "id")
		if id == "" {
			continue
		}
		if count, ok := intField(item, "count"); ok && count >= 0 {
			result[id] = count
		}
	}
	return result
}

func (s *DataService) DualChipConversion(ctx context.Context, dropID string, counts map[string]int) int {
	dropID = strings.TrimSpace(dropID)
	if dropID == "" || len(counts) == 0 || s.catalog == nil {
		return 0
	}
	source, ok := s.catalog.(materialFormulaCatalog)
	if !ok {
		return 0
	}
	data, found, err := source.MaterialFormulasDocument(ctx)
	if err != nil || !found {
		return 0
	}
	formulas := parseMaterialFormulasDocument(data)
	conversion := 0
	for productID, formula := range formulas {
		materialCount := formula[dropID]
		if materialCount <= 0 || formula["32001"] <= 0 {
			continue
		}
		if owned := counts[productID]; owned > 0 {
			conversion += owned * materialCount
		}
	}
	return conversion
}

func (s *DataService) StageOpen(ctx context.Context, profileID, clientTypeOverride, stage string) bool {
	stage = strings.TrimSpace(stage)
	if stage == "" {
		return false
	}
	clientType := strings.TrimSpace(clientTypeOverride)
	if clientType == "" {
		profileItem, profileErr := lookupProfile(ctx, s.profiles, profileID)
		if profileErr != nil {
			return false
		}
		clientType = profileClientType(profileItem, s.defaultType)
	}
	normalized := normalizeActivityClient(clientType)
	allOpen := false
	if activity, activityErr := s.activityForClient(ctx, normalized); activityErr == nil {
		allOpen = activity.ResourceCollection.Open
	}
	return stageOpenForClient(stage, s.clock.Now(), normalized, allOpen)
}
