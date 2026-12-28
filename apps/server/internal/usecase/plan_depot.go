package usecase

import (
	"context"
	"encoding/json"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/task"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

func (s *PlanService) expandDepotMaintain(ctx context.Context, profileItem profile.Profile, entry profile.TaskFlowEntry, clientType, skipReason string) ([]RunStepSnapshot, *fault.Error) {
	params, ok := decodeParamsMap(entry.Params)
	if !ok {
		return nil, pseudoParamError(entry.ID, "", "参数必须是对象")
	}
	spec, _, paramErr := parseDepotMaintainSpec(entry.ID, params)
	if paramErr != nil {
		return nil, paramErr
	}
	normalizedParams, _ := json.Marshal(params)
	if skipReason == "" && s.data != nil {
		if view, activityErr := s.data.Activity(ctx, profileItem.ID, clientType); activityErr == nil {
			if spec.SkipDuringActivity && view.Status == "active" {
				skipReason = "activity_active"
			} else if spec.SkipDuringResourceCollection && view.ResourceCollection.Open {
				skipReason = "resource_collection_active"
			}
		} else if s.logger != nil {
			s.logger.Warn("depot maintain activity check failed", "profileId", profileItem.ID, "entry", entry.ID)
		}
	}
	if skipReason != "" {
		return []RunStepSnapshot{{
			Name: entry.Name, Type: entry.Type, Params: normalizedParams,
			Required: entry.IsRequired(), SourceTaskKey: entry.ID, ProfileID: profileItem.ID,
			SkipReason: skipReason,
		}}, nil
	}
	if !spec.UpdateDepot && len(spec.PlanList) == 0 {
		return []RunStepSnapshot{{
			Name: entry.Name, Type: entry.Type, Params: normalizedParams,
			Required: entry.IsRequired(), SourceTaskKey: entry.ID, ProfileID: profileItem.ID,
			SkipReason: "no_plan",
		}}, nil
	}
	if spec.UpdateDepot {
		dynamicJSON, _ := json.Marshal(dynamicExpansion{Kind: "depot_maintain", ClientType: clientType, DepotMaintain: &spec})
		depotParams, _ := json.Marshal(map[string]any{"enable": true})
		return []RunStepSnapshot{{
			Name: entry.Name, Type: string(task.TypeDepot), Params: depotParams,
			Required: entry.IsRequired(), SourceTaskKey: entry.ID, ProfileID: profileItem.ID,
			DailyOnce: entry.DailyOnce, Dynamic: dynamicJSON,
		}}, nil
	}
	warn := func(code string, fields map[string]any) {
		if s.logger == nil {
			return
		}
		fields["entry"] = entry.ID
		s.logger.Warn(code, "fields", fields)
	}
	steps, validCount, buildErr := buildDepotMaintainFightSteps(
		ctx, s.data, profileItem.ID, clientType, entry.Name, entry.ID, entry.IsRequired(), spec, warn,
	)
	if buildErr != nil {
		return nil, buildErr
	}
	if len(steps) == 0 {
		reason := "no_plan"
		if validCount > 0 {
			reason = "inventory_enough"
		}
		return []RunStepSnapshot{{
			Name: entry.Name, Type: entry.Type, Params: normalizedParams,
			Required: entry.IsRequired(), SourceTaskKey: entry.ID, ProfileID: profileItem.ID,
			SkipReason: reason,
		}}, nil
	}
	if entry.DailyOnce {
		for index := range steps {
			steps[index].DailyOnce = true
		}
	}
	return steps, nil
}
