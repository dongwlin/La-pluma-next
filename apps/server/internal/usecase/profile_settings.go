package usecase

import (
	"context"
	"encoding/json"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
)

func (s *ProfileService) cleanupProfileSettings(ctx context.Context, profileID string) []string {
	pending := make([]string, 0)
	if s.settings == nil {
		return pending
	}
	for _, namespace := range []string{"training", "daily_task_marks"} {
		for attempt := 0; attempt < 3; attempt++ {
			record, found, err := s.settings.GetSetting(ctx, namespace)
			if err != nil {
				s.logWarn("read profile setting for cleanup failed", "profileId", profileID, "namespace", namespace, "error", err.Error())
				pending = append(pending, namespace+"/profiles/"+profileID)
				break
			}
			if !found {
				break
			}
			var document map[string]any
			if err := json.Unmarshal(record.DocumentJSON, &document); err != nil {
				s.logWarn("decode profile setting for cleanup failed", "profileId", profileID, "namespace", namespace, "error", err.Error())
				pending = append(pending, namespace+"/profiles/"+profileID)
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
				s.logWarn("encode profile setting for cleanup failed", "profileId", profileID, "namespace", namespace, "error", err.Error())
				pending = append(pending, namespace+"/profiles/"+profileID)
				break
			}
			revision := record.Revision
			_, putErr := s.settings.PutSetting(ctx, namespace, encoded, &revision, clock.NowMillis(s.clock))
			if putErr == nil {
				break
			}
			if putErr == ErrRevisionConflict && attempt < 2 {
				continue
			}
			s.logWarn("save profile setting cleanup failed", "profileId", profileID, "namespace", namespace, "error", putErr.Error())
			pending = append(pending, namespace+"/profiles/"+profileID)
			break
		}
	}
	return pending
}
