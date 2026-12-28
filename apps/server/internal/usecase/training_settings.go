package usecase

import (
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

func mergeTrainingSettings(current map[string]any, patch map[string]any) (map[string]any, *fault.Error) {
	merged := normalizeTrainingSettings(current)
	for key, value := range patch {
		switch key {
		case "autoSwitch", "notifyOnComplete":
			flag, ok := value.(bool)
			if !ok {
				return nil, fault.Validation("/settings/"+key, "validation.invalid_argument", key+" 必须是布尔值")
			}
			merged[key] = flag
		case "useMedicine", "useStone":
			number, ok := intValue(value)
			if !ok {
				return nil, fault.Validation("/settings/"+key, "validation.invalid_argument", key+" 必须是整数")
			}
			merged[key] = number
		case "notify":
			continue
		default:
			merged[key] = cloneJSONValue(value)
		}
	}
	return normalizeTrainingSettings(merged), nil
}

func validateTrainingSettingsPatch(patch map[string]any) *fault.Error {
	_, err := mergeTrainingSettings(defaultTrainingSettings(), patch)
	return err
}
