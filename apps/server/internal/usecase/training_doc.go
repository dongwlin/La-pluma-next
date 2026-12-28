package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

func defaultTrainingSettings() map[string]any {
	return map[string]any{
		"autoSwitch": true, "notifyOnComplete": true, "useMedicine": 0, "useStone": 0,
	}
}

func normalizeTrainingSettings(input map[string]any) map[string]any {
	settings := defaultTrainingSettings()
	for key, value := range input {
		if key == "notify" {
			continue
		}
		settings[key] = value
	}
	if raw, exists := input["notify"]; exists {
		if _, has := input["notifyOnComplete"]; !has {
			if flag, ok := raw.(bool); ok {
				settings["notifyOnComplete"] = flag
			}
		}
	}
	for _, key := range []string{"autoSwitch", "notifyOnComplete"} {
		if value, ok := settings[key].(bool); !ok {
			settings[key] = true
			_ = value
		}
	}
	for _, key := range []string{"useMedicine", "useStone"} {
		if value, ok := intValue(settings[key]); ok {
			settings[key] = value
		} else {
			settings[key] = 0
		}
	}
	return settings
}

func normalizeTrainingQueue(raw []any, nowISO string) ([]map[string]any, *fault.Error) {
	queue := make([]map[string]any, 0, len(raw))
	seen := map[string]struct{}{}
	for index, entry := range raw {
		record, ok := entry.(map[string]any)
		if !ok {
			return nil, fault.Validation("/queue/"+itoa(index), "validation.invalid_argument", "队列条目必须是对象")
		}
		operatorID, _ := stringField(record, "operatorId")
		if operatorID == "" {
			return nil, fault.Validation("/queue/"+itoa(index)+"/operatorId", "validation.invalid_argument", "operatorId 必须是非空字符串")
		}
		if _, exists := seen[operatorID]; exists {
			return nil, fault.Validation("/queue/"+itoa(index)+"/operatorId", "validation.invalid_argument", "养成队列不能重复包含同一干员")
		}
		seen[operatorID] = struct{}{}
		item := make(map[string]any, len(record)+4)
		for key, value := range record {
			item[key] = value
		}
		item["operatorId"] = operatorID
		currentElite := 0
		if value, exists := record["currentElite"]; exists && value != nil {
			parsed, ok := intValue(value)
			if !ok || parsed < 0 {
				return nil, fault.Validation("/queue/"+itoa(index)+"/currentElite", "validation.invalid_argument", "currentElite 必须是非负整数")
			}
			currentElite = parsed
		}
		targetElite := 2
		if value, exists := record["targetElite"]; exists && value != nil {
			parsed, ok := intValue(value)
			if !ok || parsed < 1 || parsed > 2 {
				return nil, fault.Validation("/queue/"+itoa(index)+"/targetElite", "validation.invalid_argument", "targetElite 必须是 1 或 2")
			}
			targetElite = parsed
		}
		item["currentElite"] = currentElite
		item["targetElite"] = targetElite
		priority := index + 1
		if value, exists := record["priority"]; exists && value != nil {
			if parsed, ok := intValue(value); ok && parsed > 0 {
				priority = parsed
			}
		}
		item["priority"] = priority
		if _, exists := record["status"]; !exists {
			item["status"] = "pending"
		}
		if _, exists := record["addedAt"]; !exists {
			item["addedAt"] = nowISO
		}
		queue = append(queue, item)
	}
	return queue, nil
}

func trainingQueueRevision(queue []map[string]any) string {
	canonical := make([]map[string]any, 0, len(queue))
	for _, item := range queue {
		operatorID, _ := stringField(item, "operatorId")
		currentElite, _ := intField(item, "currentElite")
		targetElite, _ := intField(item, "targetElite")
		canonical = append(canonical, map[string]any{
			"operatorId": operatorID, "currentElite": currentElite, "targetElite": targetElite,
		})
	}
	data, _ := json.Marshal(canonical)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (s *TrainingService) loadTrainingRoot(ctx context.Context) (map[string]any, int64, bool, error) {
	record, found, err := s.settings.GetSetting(ctx, "training")
	if err != nil {
		return nil, 0, false, err
	}
	doc := map[string]any{"profiles": map[string]any{}}
	revision := int64(0)
	if found {
		revision = record.Revision
		if err := json.Unmarshal(record.DocumentJSON, &doc); err != nil {
			return nil, 0, false, err
		}
		if doc == nil {
			doc = map[string]any{"profiles": map[string]any{}}
		}
	}
	if _, ok := doc["profiles"].(map[string]any); !ok {
		doc["profiles"] = map[string]any{}
	}
	return doc, revision, found, nil
}

func trainingProfileDoc(root map[string]any, profileID, nowISO string) map[string]any {
	profiles, _ := root["profiles"].(map[string]any)
	if profiles == nil {
		profiles = map[string]any{}
		root["profiles"] = profiles
	}
	existing, ok := profiles[profileID].(map[string]any)
	if !ok || existing == nil {
		return map[string]any{
			"queue": []any{}, "settings": defaultTrainingSettings(), "lastUpdated": nowISO,
		}
	}
	doc := make(map[string]any, len(existing)+3)
	for key, value := range existing {
		doc[key] = value
	}
	rawQueue, _ := doc["queue"].([]any)
	queue, queueErr := normalizeTrainingQueue(rawQueue, nowISO)
	if queueErr == nil {
		asAny := make([]any, len(queue))
		for index, item := range queue {
			asAny[index] = item
		}
		doc["queue"] = asAny
	} else {
		doc["queue"] = []any{}
	}
	settingsMap, _ := doc["settings"].(map[string]any)
	doc["settings"] = normalizeTrainingSettings(settingsMap)
	if _, ok := doc["lastUpdated"].(string); !ok {
		doc["lastUpdated"] = nowISO
	}
	return doc
}

func trainingDocQueue(doc map[string]any) []map[string]any {
	raw, _ := doc["queue"].([]any)
	queue, _ := normalizeTrainingQueue(raw, "")
	if queue == nil {
		queue = []map[string]any{}
	}
	return queue
}

func trainingDocSettings(doc map[string]any) map[string]any {
	raw, _ := doc["settings"].(map[string]any)
	return normalizeTrainingSettings(raw)
}

func (s *TrainingService) updateTrainingDoc(ctx context.Context, profileID string, mutate func(doc map[string]any) *fault.Error) *fault.Error {
	now := s.clock.Now()
	nowISO := isoMillis(now.UnixMilli())
	for attempt := 0; attempt < 4; attempt++ {
		root, revision, found, err := s.loadTrainingRoot(ctx)
		if err != nil {
			return fault.Internal("读取训练队列失败")
		}
		profileDoc := trainingProfileDoc(root, profileID, nowISO)
		if mutateErr := mutate(profileDoc); mutateErr != nil {
			return mutateErr
		}
		profileDoc["lastUpdated"] = nowISO
		profiles, _ := root["profiles"].(map[string]any)
		if profiles == nil {
			profiles = map[string]any{}
			root["profiles"] = profiles
		}
		profiles[profileID] = profileDoc
		encoded, err := json.Marshal(root)
		if err != nil {
			return fault.Internal("保存训练队列失败")
		}
		var expected *int64
		if found {
			value := revision
			expected = &value
		}
		if _, putErr := s.settings.PutSetting(ctx, "training", encoded, expected, now.UnixMilli()); putErr != nil {
			if errors.Is(putErr, ErrRevisionConflict) {
				continue
			}
			return fault.Internal("保存训练队列失败")
		}
		return nil
	}
	return fault.Conflict("training.revision_conflict", "训练队列已被更新", "并发更新冲突，请重试")
}

func (s *TrainingService) commitProfileAndTrainingDoc(ctx context.Context, updated *profile.Profile, mutate func(doc map[string]any) *fault.Error) *fault.Error {
	now := s.clock.Now()
	nowISO := isoMillis(now.UnixMilli())
	if transactor, ok := s.profiles.(ProfileSettingTransaction); ok {
		for attempt := 0; attempt < 4; attempt++ {
			root, revision, found, err := s.loadTrainingRoot(ctx)
			if err != nil {
				return fault.Internal("读取训练队列失败")
			}
			profileDoc := trainingProfileDoc(root, updated.ID, nowISO)
			if mutateErr := mutate(profileDoc); mutateErr != nil {
				return mutateErr
			}
			profileDoc["lastUpdated"] = nowISO
			profiles, _ := root["profiles"].(map[string]any)
			if profiles == nil {
				profiles = map[string]any{}
				root["profiles"] = profiles
			}
			profiles[updated.ID] = profileDoc
			encoded, marshalErr := json.Marshal(root)
			if marshalErr != nil {
				return fault.Internal("保存训练队列失败")
			}
			var expected *int64
			if found {
				value := revision
				expected = &value
			}
			putErr := transactor.UpdateProfileAndSetting(ctx, updated, "training", encoded, expected, now.UnixMilli())
			if putErr == nil {
				return nil
			}
			if errors.Is(putErr, ErrRevisionConflict) {
				continue
			}
			if errors.Is(putErr, ErrNotFound) {
				return fault.NotFound("profile.not_found", "配置不存在", "未找到指定执行配置")
			}
			if errors.Is(putErr, ErrConflict) {
				return fault.Conflict("profile.name_conflict", "配置名称已存在", "配置名称必须唯一")
			}
			return fault.Internal("更新任务流程失败")
		}
		return fault.Conflict("training.revision_conflict", "训练队列已被更新", "并发更新冲突，请重试")
	}
	existing, _ := s.profiles.GetProfile(ctx, updated.ID)
	if err := s.profiles.UpdateProfile(ctx, updated); err != nil {
		if errors.Is(err, ErrNotFound) {
			return fault.NotFound("profile.not_found", "配置不存在", "未找到指定执行配置")
		}
		if errors.Is(err, ErrConflict) {
			return fault.Conflict("profile.name_conflict", "配置名称已存在", "配置名称必须唯一")
		}
		return fault.Internal("更新任务流程失败")
	}
	if docErr := s.updateTrainingDoc(ctx, updated.ID, mutate); docErr != nil {
		if existing != nil {
			_ = s.profiles.UpdateProfile(ctx, existing)
		}
		return docErr
	}
	return nil
}
