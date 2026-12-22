package httpapi

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

type ScheduleBody struct {
	Enabled     bool     `json:"enabled"`
	Times       []string `json:"times"`
	PausedTimes []string `json:"pausedTimes"`
}

func (b ScheduleBody) domain() usecase.PlanSchedule {
	return usecase.PlanSchedule{Enabled: b.Enabled, Times: b.Times, PausedTimes: b.PausedTimes}
}

type PlanListBody struct {
	Items []usecase.PlanView `json:"items"`
}

type plansListInput struct{}

type plansListOutput struct {
	Body PlanListBody
}

func (a *API) handlePlansList(ctx context.Context, _ *plansListInput) (*plansListOutput, error) {
	items, err := a.deps.PlanService.List(ctx)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	if items == nil {
		items = []usecase.PlanView{}
	}
	return &plansListOutput{Body: PlanListBody{Items: items}}, nil
}

type PlanCreateBody struct {
	Name              string        `json:"name"`
	ProfileIDs        []string      `json:"profileIds"`
	FailurePolicy     string        `json:"failurePolicy,omitempty" enum:"stop,continue"`
	Schedule          *ScheduleBody `json:"schedule,omitempty"`
	TimezoneProfileID *string       `json:"timezoneProfileId,omitempty"`
}

type planCreateInput struct {
	Body PlanCreateBody
}

type planCreateOutput struct {
	Location string `header:"Location"`
	Body     usecase.PlanView
}

func (a *API) handlePlanCreate(ctx context.Context, in *planCreateInput) (*planCreateOutput, error) {
	var schedule *usecase.PlanSchedule
	if in.Body.Schedule != nil {
		domainSchedule := in.Body.Schedule.domain()
		schedule = &domainSchedule
	}
	view, err := a.deps.PlanService.Create(ctx, usecase.PlanCreateInput{
		Name: in.Body.Name, ProfileIDs: in.Body.ProfileIDs,
		FailurePolicy: in.Body.FailurePolicy, Schedule: schedule,
		TimezoneProfileID: in.Body.TimezoneProfileID,
	})
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &planCreateOutput{Location: "/api/plans/" + view.ID, Body: view}, nil
}

type planGetInput struct {
	PlanID string `path:"planId"`
}

type planGetOutput struct {
	Body usecase.PlanView
}

func (a *API) handlePlanGet(ctx context.Context, in *planGetInput) (*planGetOutput, error) {
	view, err := a.deps.PlanService.Get(ctx, in.PlanID)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &planGetOutput{Body: view}, nil
}

type PlanUpdateBody struct {
	Name              *string       `json:"name,omitempty"`
	ProfileIDs        *[]string     `json:"profileIds,omitempty"`
	FailurePolicy     *string       `json:"failurePolicy,omitempty" enum:"stop,continue"`
	Schedule          *ScheduleBody `json:"schedule,omitempty"`
	TimezoneProfileID *string       `json:"timezoneProfileId,omitempty"`
}

type planUpdateInput struct {
	PlanID string `path:"planId"`
	Body   PlanUpdateBody
}

type planUpdateOutput struct {
	Body usecase.PlanView
}

func (a *API) handlePlanUpdate(ctx context.Context, in *planUpdateInput) (*planUpdateOutput, error) {
	var schedule *usecase.PlanSchedule
	if in.Body.Schedule != nil {
		domainSchedule := in.Body.Schedule.domain()
		schedule = &domainSchedule
	}
	view, err := a.deps.PlanService.Update(ctx, in.PlanID, usecase.PlanUpdateInput{
		Name: in.Body.Name, ProfileIDs: in.Body.ProfileIDs,
		FailurePolicy: in.Body.FailurePolicy, Schedule: schedule,
		TimezoneProfileID: in.Body.TimezoneProfileID,
	})
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &planUpdateOutput{Body: view}, nil
}

type planDeleteInput struct {
	PlanID string `path:"planId"`
}

type planDeleteOutput struct{}

func (a *API) handlePlanDelete(ctx context.Context, in *planDeleteInput) (*planDeleteOutput, error) {
	if err := a.deps.PlanService.Delete(ctx, in.PlanID); err != nil {
		return nil, ProblemFromFault(err)
	}
	return &planDeleteOutput{}, nil
}

type planExecuteInput struct {
	PlanID         string `path:"planId"`
	IdempotencyKey string `header:"Idempotency-Key"`
}

type planExecuteOutput struct {
	Status   int    `internal:"true"`
	Location string `header:"Location"`
	Replayed string `header:"Idempotency-Replayed"`
	Body     json.RawMessage
}

func (a *API) handlePlanExecute(ctx context.Context, in *planExecuteInput) (*planExecuteOutput, error) {
	principal := principalFromContext(ctx)
	result, err := a.deps.PlanService.Execute(ctx, in.PlanID, usecase.PlanExecuteInput{
		TokenID: principal.TokenID, TokenRole: string(principal.Role),
		IdempotencyKey: in.IdempotencyKey,
	})
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	encoded, marshalErr := json.Marshal(result.Run)
	if marshalErr != nil {
		return nil, ProblemFromFault(fault.Internal("Run 序列化失败"))
	}
	output := &planExecuteOutput{Status: http.StatusAccepted, Location: "/api/runs/" + result.Run.ID, Body: encoded}
	if result.Replayed {
		output.Replayed = "true"
	}
	return output, nil
}

type planScheduleGetInput struct {
	PlanID string `path:"planId"`
}

type planScheduleGetOutput struct {
	Body usecase.ScheduleView
}

func (a *API) handlePlanScheduleGet(ctx context.Context, in *planScheduleGetInput) (*planScheduleGetOutput, error) {
	view, err := a.deps.PlanService.GetSchedule(ctx, in.PlanID)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &planScheduleGetOutput{Body: view}, nil
}

type planSchedulePutInput struct {
	PlanID string `path:"planId"`
	Body   ScheduleBody
}

type planSchedulePutOutput struct {
	Body usecase.ScheduleView
}

func (a *API) handlePlanSchedulePut(ctx context.Context, in *planSchedulePutInput) (*planSchedulePutOutput, error) {
	view, err := a.deps.PlanService.PutSchedule(ctx, in.PlanID, in.Body.domain())
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &planSchedulePutOutput{Body: view}, nil
}
