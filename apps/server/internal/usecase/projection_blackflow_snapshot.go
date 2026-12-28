package usecase

import (
	"strconv"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
)

func (s *blackFlowState) node(id *string, name, nodeType *string) *run.BlackFlowNode {
	if id == nil || *id == "" {
		return nil
	}
	identity := s.identities[*id]
	if name == nil {
		name = identity.name
	}
	if nodeType == nil {
		nodeType = identity.nodeType
	}
	return &run.BlackFlowNode{ID: *id, Name: cloneStringPtr(name), Type: cloneStringPtr(nodeType)}
}

func (s *blackFlowState) snapshot() *run.BlackFlowProgress {
	if !s.observed {
		return nil
	}
	progress := &run.BlackFlowProgress{
		Observed: true, Floor: cloneIntPtr(s.floor), FloorAt: isoPtrTime(s.floorAtMs),
		CurrentNode: s.node(s.currentNode, nil, nil), CurrentNodeAt: isoPtrTime(s.currentNodeAtMs),
		Milestones: []run.BlackFlowMilestone{}, UpdatedAt: isoPtrTime(s.updatedAtMs),
	}
	if s.actionPoints != nil {
		progress.ActionPoints = &run.BlackFlowActionPoints{
			Before: cloneIntPtr(s.actionPoints.before), After: cloneIntPtr(s.actionPoints.after),
			At: isoPtrTime(s.actionPoints.atMs),
		}
	}
	if s.lastRoute != nil {
		route := &run.BlackFlowRoute{
			At: isoPtrTime(s.lastRoute.atMs), Floor: cloneIntPtr(s.lastRoute.floor),
			Target: s.node(s.lastRoute.targetID, nil, nil), Landing: s.node(s.lastRoute.landingID, nil, nil),
			Movement:           cloneStringPtr(s.lastRoute.movement),
			ActionPointsBefore: cloneIntPtr(s.lastRoute.actionPointsBefore),
			ActionPointsAfter:  cloneIntPtr(s.lastRoute.actionPointsAfter),
			ExactCost:          cloneIntPtr(s.lastRoute.exactCost), PredictedCost: cloneIntPtr(s.lastRoute.predictedCost),
			SafetyMargin: cloneIntPtr(s.lastRoute.safetyMargin), ReasonCategory: cloneStringPtr(s.lastRoute.reasonCategory),
			DecisiveMilestones: cloneStringSlice(s.lastRoute.decisiveMilestoneIDs),
			UsesInferredEdge:   s.lastRoute.usesInferredEdge,
			Arrived:            s.lastRoute.arrived,
		}
		progress.LastRoute = route
	}
	if s.lastResolution != nil {
		progress.LastNodeResolution = &run.BlackFlowResolution{
			At: isoPtrTime(s.lastResolution.atMs), Floor: cloneIntPtr(s.lastResolution.floor),
			Node:      s.node(s.lastResolution.nodeID, s.lastResolution.eventName, s.lastResolution.nodeType),
			EventName: cloneStringPtr(s.lastResolution.eventName),
			Progress:  cloneStringPtr(s.lastResolution.progress),
		}
	}
	start := 0
	if len(s.milestones) > 5 {
		start = len(s.milestones) - 5
	}
	for index := len(s.milestones) - 1; index >= start; index-- {
		item := s.milestones[index]
		progress.Milestones = append(progress.Milestones, run.BlackFlowMilestone{
			ID: item.id, Floor: cloneIntPtr(item.floor), Progress: cloneIntPtr(item.progress),
			Status: item.status, At: isoPtrTime(item.atMs),
		})
	}
	if s.strategy != nil {
		progress.Strategy = &run.BlackFlowStrategy{
			At: isoPtrTime(s.strategy.atMs), Profile: cloneStringPtr(s.strategy.profile),
			Outcome: cloneStringPtr(s.strategy.outcome), TerminationReason: cloneStringPtr(s.strategy.terminationReason),
			NextAction: cloneStringPtr(s.strategy.nextAction), Succeeded: cloneBoolPtr(s.strategy.succeeded),
			CultivatedAnimals:     cloneIntPtr(s.strategy.cultivatedAnimals),
			CultivationTarget:     cloneStringPtr(s.strategy.cultivationTarget),
			CultivatedAnimalTypes: cloneStringSlice(s.strategy.cultivatedAnimalTypes),
		}
	}
	if len(s.warnings) > 0 {
		progress.Warnings = make([]run.BlackFlowWarning, 0, len(s.warnings))
		for _, item := range s.warnings {
			progress.Warnings = append(progress.Warnings, run.BlackFlowWarning{
				At: isoAt(item.atMs), Code: item.code, Message: cloneStringPtr(item.message),
			})
		}
	}
	return progress
}

func parseObservationSequence(value *string) *int {
	if value == nil || !strings.HasPrefix(*value, "BF-O") {
		return nil
	}
	n, err := strconv.Atoi(strings.TrimPrefix(*value, "BF-O"))
	if err != nil {
		return nil
	}
	return &n
}

func parseDecisionSequence(value string) (int, bool) {
	end := len(value)
	for end > 0 && value[end-1] >= '0' && value[end-1] <= '9' {
		end--
	}
	if end == len(value) || end == 0 {
		return 0, false
	}
	if value[end-1] != '-' && value[end-1] != '_' {
		return 0, false
	}
	n, err := strconv.Atoi(value[end:])
	if err != nil {
		return 0, false
	}
	return n, true
}

func nodeIDField(details map[string]any, key string) *string {
	value, exists := details[key]
	if !exists || value == nil {
		return nil
	}
	switch typed := value.(type) {
	case string:
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" {
			return nil
		}
		return &trimmed
	default:
		if n, ok := intValue(value); ok && n >= 0 {
			text := strconv.Itoa(n)
			return &text
		}
	}
	return nil
}

func intFieldPtr(details map[string]any, key string) *int {
	value, ok := intField(details, key)
	if !ok {
		return nil
	}
	return &value
}

func boolPtrFromField(details map[string]any, key string) *bool {
	value, ok := boolField(details, key)
	if !ok {
		return nil
	}
	return &value
}

func firstIntPtr(values ...*int) *int {
	for _, value := range values {
		if value != nil {
			return cloneIntPtr(value)
		}
	}
	return nil
}

func firstInt64Ptr(values ...*int64) *int64 {
	for _, value := range values {
		if value != nil {
			copied := *value
			return &copied
		}
	}
	return nil
}

func int64Ptr(value int64) *int64 {
	return &value
}

func isoPtrTime(ms *int64) *string {
	if ms == nil {
		return nil
	}
	return isoPtrAt(*ms)
}

func equalPtrString(left, right *string) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}
