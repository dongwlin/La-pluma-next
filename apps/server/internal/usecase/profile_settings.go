package usecase

import (
	"context"
	"encoding/json"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
)

func (s *ProfileService) cleanupProfileSettings(ctx context.Context, profileID string) {
	if s.settings == nil {
		return
	}
	for _, namespace := range []string{"training", "daily_task_marks"} {
		for attempt := 0; attempt < 3; attempt++ {
			record, found, err := s.settings.GetSetting(ctx, namespace)
			if err != nil || !found {
				break
			}
			var document map[string]any
			if err := json.Unmarshal(record.DocumentJSON, &document); err != nil {
				break
			}
			profilesMap, _ := document["profiles"].(map[string]any)
			if profilesMap == nil {
				break
			}
			if _, exists := profilesMap[profileID]; !exists {
				break
			}
			delete(profilesMap, profileID)
			encoded, err := json.Marshal(document)
			if err != nil {
				break
			}
			revision := record.Revision
			if _, err := s.settings.PutSetting(ctx, namespace, encoded, &revision, clock.NowMillis(s.clock)); err == nil {
				break
			} else if err != ErrRevisionConflict {
				break
			}
		}
	}
}
