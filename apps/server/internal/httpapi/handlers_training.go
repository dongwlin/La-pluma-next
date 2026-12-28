package httpapi

import (
	"context"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

type trainingOperatorsInput struct {
	ProfileID   string `query:"profileId"`
	Rarity      int    `query:"rarity"`
	Profession  string `query:"profession"`
	Owned       string `query:"owned"`
	NeedsElite2 bool   `query:"needsElite2"`
	Status      string `query:"status"`
}

type trainingOperatorsOutput struct {
	Body usecase.TrainingOperatorList
}

func (a *API) handleTrainingOperators(ctx context.Context, in *trainingOperatorsInput) (*trainingOperatorsOutput, error) {
	filters := usecase.TrainingOperatorFilters{
		Rarity: in.Rarity, Profession: strings.TrimSpace(in.Profession),
		NeedsElite2: in.NeedsElite2, Status: strings.TrimSpace(in.Status),
	}
	if strings.TrimSpace(in.Owned) != "" {
		value := strings.ToLower(strings.TrimSpace(in.Owned))
		if value != "true" && value != "false" {
			return nil, ProblemFromFault(fault.Validation("/owned", "validation.invalid_argument", "owned 必须是布尔值"))
		}
		flag := value == "true"
		filters.Owned = &flag
	}
	result, err := a.deps.TrainingService.ListOperators(ctx, in.ProfileID, filters)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &trainingOperatorsOutput{Body: result}, nil
}

type trainingQueueGetInput struct {
	ProfileID string `query:"profileId"`
}

type trainingQueueGetOutput struct {
	Body usecase.TrainingQueueSnapshot
}

func (a *API) handleTrainingQueueGet(ctx context.Context, in *trainingQueueGetInput) (*trainingQueueGetOutput, error) {
	snapshot, err := a.deps.TrainingService.GetQueue(ctx, in.ProfileID)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &trainingQueueGetOutput{Body: snapshot}, nil
}

type TrainingQueuePutBody struct {
	ProfileID string            `json:"profileId,omitempty"`
	Revision  *string           `json:"revision,omitempty"`
	Queue     *[]map[string]any `json:"queue,omitempty"`
	Settings  map[string]any    `json:"settings,omitempty"`
}

type trainingQueuePutInput struct {
	ProfileID string `query:"profileId"`
	Body      TrainingQueuePutBody
}

type trainingQueuePutOutput struct {
	Body usecase.TrainingQueueSnapshot
}

func (a *API) handleTrainingQueuePut(ctx context.Context, in *trainingQueuePutInput) (*trainingQueuePutOutput, error) {
	profileID := strings.TrimSpace(in.Body.ProfileID)
	if profileID == "" {
		profileID = in.ProfileID
	}
	input := usecase.TrainingQueueUpdateInput{
		ProfileID: profileID, HasQueue: in.Body.Queue != nil,
		HasSettings: in.Body.Settings != nil, Settings: in.Body.Settings,
	}
	if in.Body.Queue != nil {
		input.Queue = *in.Body.Queue
	}
	if in.Body.Revision != nil {
		input.HasRevision = true
		input.Revision = *in.Body.Revision
	}
	snapshot, err := a.deps.TrainingService.UpdateQueue(ctx, input)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &trainingQueuePutOutput{Body: snapshot}, nil
}

type TrainingPlanBody struct {
	ProfileID  string `json:"profileId,omitempty"`
	Mode       string `json:"mode,omitempty"`
	ClientType string `json:"clientType,omitempty"`
}

type trainingPlanInput struct {
	ProfileID string `query:"profileId"`
	Body      TrainingPlanBody
}

type trainingPlanOutput struct {
	Body usecase.TrainingPlan
}

func (a *API) handleTrainingPlan(ctx context.Context, in *trainingPlanInput) (*trainingPlanOutput, error) {
	profileID := strings.TrimSpace(in.Body.ProfileID)
	if profileID == "" {
		profileID = in.ProfileID
	}
	plan, err := a.deps.TrainingService.GeneratePlan(ctx, profileID, in.Body.Mode, in.Body.ClientType)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &trainingPlanOutput{Body: plan}, nil
}

type TrainingApplyBody struct {
	ProfileID string         `json:"profileId,omitempty"`
	Plan      map[string]any `json:"plan"`
	Settings  map[string]any `json:"settings,omitempty"`
}

type trainingApplyInput struct {
	ProfileID string `query:"profileId"`
	Body      TrainingApplyBody
}

type trainingApplyOutput struct {
	Body usecase.TrainingApplyResult
}

func (a *API) handleTrainingApply(ctx context.Context, in *trainingApplyInput) (*trainingApplyOutput, error) {
	profileID := strings.TrimSpace(in.Body.ProfileID)
	if profileID == "" {
		profileID = in.ProfileID
	}
	result, err := a.deps.TrainingService.ApplyPlan(ctx, usecase.TrainingApplyInput{
		ProfileID: profileID, Plan: in.Body.Plan, Settings: in.Body.Settings,
		HasSettings: in.Body.Settings != nil,
	})
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &trainingApplyOutput{Body: result}, nil
}

type TrainingSyncBody struct {
	ProfileID string `json:"profileId,omitempty"`
}

type trainingSyncInput struct {
	ProfileID string            `query:"profileId"`
	Body      *TrainingSyncBody `required:"false"`
}

type trainingSyncOutput struct {
	Body usecase.TrainingSyncResult
}

func (a *API) handleTrainingSync(ctx context.Context, in *trainingSyncInput) (*trainingSyncOutput, error) {
	profileID := strings.TrimSpace(in.ProfileID)
	if in.Body != nil && strings.TrimSpace(in.Body.ProfileID) != "" {
		profileID = strings.TrimSpace(in.Body.ProfileID)
	}
	result, err := a.deps.TrainingService.SyncTrainingFlow(ctx, profileID)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &trainingSyncOutput{Body: result}, nil
}
