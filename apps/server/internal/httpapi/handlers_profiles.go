package httpapi

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

type ProfileListBody struct {
	Items []usecase.ProfileView `json:"items"`
}

type profilesListInput struct{}

type profilesListOutput struct {
	Body ProfileListBody
}

func (a *API) handleProfilesList(ctx context.Context, _ *profilesListInput) (*profilesListOutput, error) {
	items, err := a.deps.ProfileService.List(ctx)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	if items == nil {
		items = []usecase.ProfileView{}
	}
	return &profilesListOutput{Body: ProfileListBody{Items: items}}, nil
}

type ProfileCreateBody struct {
	Name            string                  `json:"name"`
	Connection      *usecase.ConnectionView `json:"connection,omitempty"`
	InstanceOptions map[string]any          `json:"instanceOptions,omitempty"`
	TaskFlow        any                     `json:"taskFlow,omitempty"`
}

type profileCreateInput struct {
	Body ProfileCreateBody
}

type profileCreateOutput struct {
	Location string `header:"Location"`
	Body     usecase.ProfileView
}

func rawFromAny(value any) json.RawMessage {
	if value == nil {
		return nil
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	return encoded
}

func (a *API) handleProfileCreate(ctx context.Context, in *profileCreateInput) (*profileCreateOutput, error) {
	view, err := a.deps.ProfileService.Create(ctx, usecase.ProfileCreateInput{
		Name: in.Body.Name, Connection: in.Body.Connection,
		InstanceOptions: in.Body.InstanceOptions, TaskFlow: rawFromAny(in.Body.TaskFlow),
	})
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &profileCreateOutput{Location: "/api/profiles/" + view.ID, Body: view}, nil
}

type profileGetInput struct {
	ProfileID string `path:"profileId"`
}

type profileGetOutput struct {
	Body usecase.ProfileView
}

func (a *API) handleProfileGet(ctx context.Context, in *profileGetInput) (*profileGetOutput, error) {
	view, err := a.deps.ProfileService.Get(ctx, in.ProfileID)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &profileGetOutput{Body: view}, nil
}

type ProfileUpdateBody struct {
	Name            *string                 `json:"name,omitempty"`
	Connection      *usecase.ConnectionView `json:"connection,omitempty"`
	InstanceOptions *map[string]any         `json:"instanceOptions,omitempty"`
	TaskFlow        any                     `json:"taskFlow,omitempty"`
}

type profileUpdateInput struct {
	ProfileID string `path:"profileId"`
	Body      ProfileUpdateBody
}

type profileUpdateOutput struct {
	Body usecase.ProfileView
}

func (a *API) handleProfileUpdate(ctx context.Context, in *profileUpdateInput) (*profileUpdateOutput, error) {
	var taskFlow *json.RawMessage
	if in.Body.TaskFlow != nil {
		raw := rawFromAny(in.Body.TaskFlow)
		taskFlow = &raw
	}
	view, err := a.deps.ProfileService.Update(ctx, in.ProfileID, usecase.ProfileUpdateInput{
		Name: in.Body.Name, Connection: in.Body.Connection,
		InstanceOptions: in.Body.InstanceOptions, TaskFlow: taskFlow,
	})
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &profileUpdateOutput{Body: view}, nil
}

type DeleteProfileBody struct {
	DeleteData        bool `json:"deleteData,omitempty"`
	ConfirmDeleteData bool `json:"confirmDeleteData,omitempty"`
}

type profileDeleteInput struct {
	ProfileID string             `path:"profileId"`
	Body      *DeleteProfileBody `required:"false"`
}

type profileDeleteOutput struct {
	Body usecase.DeleteProfileResult
}

func (a *API) handleProfileDelete(ctx context.Context, in *profileDeleteInput) (*profileDeleteOutput, error) {
	deleteData := false
	confirm := false
	if in.Body != nil {
		deleteData = in.Body.DeleteData
		confirm = in.Body.ConfirmDeleteData
	}
	result, err := a.deps.ProfileService.Delete(ctx, in.ProfileID, deleteData, confirm)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	if result.RemovedPlans == nil {
		result.RemovedPlans = []string{}
	}
	if result.PendingCleanup == nil {
		result.PendingCleanup = []string{}
	}
	return &profileDeleteOutput{Body: result}, nil
}

type profileActivateInput struct {
	ProfileID string `path:"profileId"`
}

type profileActivateOutput struct {
	Body usecase.ProfileView
}

func (a *API) handleProfileActivate(ctx context.Context, in *profileActivateInput) (*profileActivateOutput, error) {
	view, err := a.deps.ProfileService.Activate(ctx, in.ProfileID)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &profileActivateOutput{Body: view}, nil
}

type profileImportCandidatesOutput struct {
	Body usecase.ProfileImportCandidateList
}

type profileImportCandidatesInput struct{}

func (a *API) handleProfileImportCandidates(ctx context.Context, _ *profileImportCandidatesInput) (*profileImportCandidatesOutput, error) {
	items, err := a.deps.ProfileService.ListImportCandidates()
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &profileImportCandidatesOutput{Body: items}, nil
}

type ProfileImportBody struct {
	ProfileName string `json:"profileName"`
	Name        string `json:"name,omitempty"`
}

type profileImportInput struct {
	Body ProfileImportBody
}

type profileImportOutput struct {
	Location string `header:"Location"`
	Body     usecase.ProfileView
}

func (a *API) handleProfileImport(ctx context.Context, in *profileImportInput) (*profileImportOutput, error) {
	view, err := a.deps.ProfileService.ImportLegacy(ctx, in.Body.ProfileName, in.Body.Name)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &profileImportOutput{Location: "/api/profiles/" + view.ID, Body: view}, nil
}

type profileExecuteInput struct {
	ProfileID      string           `path:"profileId"`
	IdempotencyKey string           `header:"Idempotency-Key"`
	Body           *PlanExecuteBody `required:"false"`
}

type profileExecuteOutput struct {
	Status   int    `internal:"true"`
	Location string `header:"Location"`
	Replayed string `header:"Idempotency-Replayed"`
	Body     json.RawMessage
}

func (a *API) handleProfileExecute(ctx context.Context, in *profileExecuteInput) (*profileExecuteOutput, error) {
	principal := principalFromContext(ctx)
	allowResourceConsumption := false
	if in.Body != nil {
		allowResourceConsumption = in.Body.AllowResourceConsumption
	}
	result, err := a.deps.PlanService.ExecuteProfileTaskFlow(ctx, in.ProfileID, usecase.PlanExecuteInput{
		TokenID: principal.TokenID, TokenRole: string(principal.Role),
		IdempotencyKey:           in.IdempotencyKey,
		AllowResourceConsumption: allowResourceConsumption,
	})
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	encoded, marshalErr := json.Marshal(result.Run)
	if marshalErr != nil {
		return nil, ProblemFromFault(fault.Internal("Run 序列化失败"))
	}
	output := &profileExecuteOutput{Status: http.StatusAccepted, Location: "/api/runs/" + result.Run.ID, Body: encoded}
	if result.Replayed {
		output.Replayed = "true"
	}
	return output, nil
}
