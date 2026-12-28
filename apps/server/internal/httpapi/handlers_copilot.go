package httpapi

import (
	"context"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

type copilotsSearchInput struct {
	Query     string `query:"query"`
	Document  string `query:"document"`
	Stage     string `query:"stage"`
	Level     string `query:"level"`
	Operator  string `query:"operator"`
	OrderBy   string `query:"orderBy"`
	Page      int    `query:"page"`
	Limit     int    `query:"limit"`
	ProfileID string `query:"profileId"`
}

type copilotsSearchOutput struct {
	Body usecase.CopilotSearchResult
}

func (a *API) handleCopilotsSearch(ctx context.Context, in *copilotsSearchInput) (*copilotsSearchOutput, error) {
	query := strings.TrimSpace(in.Query)
	if query == "" {
		query = strings.TrimSpace(in.Document)
	}
	stage := strings.TrimSpace(in.Stage)
	if stage == "" {
		stage = strings.TrimSpace(in.Level)
	}
	result, err := a.deps.CopilotService.Search(ctx, usecase.CopilotSearchQuery{
		Query: query, Stage: stage, Operator: strings.TrimSpace(in.Operator),
		OrderBy: in.OrderBy, Page: in.Page, Limit: in.Limit, ProfileID: strings.TrimSpace(in.ProfileID),
	})
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &copilotsSearchOutput{Body: result}, nil
}

type copilotGetInput struct {
	ID        string `path:"id"`
	ProfileID string `query:"profileId"`
}

type copilotGetOutput struct {
	Body usecase.CopilotDetailView
}

func (a *API) handleCopilotGet(ctx context.Context, in *copilotGetInput) (*copilotGetOutput, error) {
	view, err := a.deps.CopilotService.Get(ctx, in.ID, strings.TrimSpace(in.ProfileID))
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &copilotGetOutput{Body: view}, nil
}

type copilotSetGetInput struct {
	ID        string `path:"id"`
	Raid      string `query:"raid"`
	ProfileID string `query:"profileId"`
}

type copilotSetGetOutput struct {
	Body usecase.CopilotSetView
}

func (a *API) handleCopilotSetGet(ctx context.Context, in *copilotSetGetInput) (*copilotSetGetOutput, error) {
	view, err := a.deps.CopilotService.GetSet(ctx, in.ID, in.Raid, in.ProfileID)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &copilotSetGetOutput{Body: view}, nil
}

type copilotsStagesInput struct{}

type copilotsStagesOutput struct {
	Body []usecase.CopilotStageCatalogEntry
}

func (a *API) handleCopilotsStages(ctx context.Context, _ *copilotsStagesInput) (*copilotsStagesOutput, error) {
	entries, err := a.deps.CopilotService.Stages(ctx)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &copilotsStagesOutput{Body: entries}, nil
}

type copilotSetResetProgressInput struct {
	ID        string `path:"id"`
	ProfileID string `query:"profileId"`
}

type copilotSetResetProgressOutput struct {
	Body usecase.CopilotSetProgressResetView
}

func (a *API) handleCopilotSetResetProgress(ctx context.Context, in *copilotSetResetProgressInput) (*copilotSetResetProgressOutput, error) {
	view, err := a.deps.CopilotService.ResetSetProgress(ctx, in.ID, strings.TrimSpace(in.ProfileID))
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &copilotSetResetProgressOutput{Body: view}, nil
}

type CopilotImportBody struct {
	Name    string `json:"name,omitempty"`
	Content string `json:"content"`
}

type copilotImportInput struct {
	Body CopilotImportBody
}

type copilotImportOutput struct {
	Body usecase.CopilotImportView
}

func (a *API) handleCopilotImport(ctx context.Context, in *copilotImportInput) (*copilotImportOutput, error) {
	if strings.TrimSpace(in.Body.Content) == "" {
		return nil, ProblemFromFault(fault.Validation("/content", "validation.invalid_argument", "content 必须是非空字符串"))
	}
	view, err := a.deps.CopilotService.Import(ctx, in.Body.Name, in.Body.Content)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &copilotImportOutput{Body: view}, nil
}

type infrastSchedulesListOutput struct {
	Body usecase.InfrastScheduleList
}

type infrastSchedulesListInput struct{}

func (a *API) handleInfrastSchedulesList(ctx context.Context, _ *infrastSchedulesListInput) (*infrastSchedulesListOutput, error) {
	list, err := a.deps.InfrastService.List(ctx)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &infrastSchedulesListOutput{Body: list}, nil
}

type infrastScheduleGetInput struct {
	Name string `path:"name"`
}

type infrastScheduleGetOutput struct {
	Body usecase.InfrastScheduleDocument
}

func (a *API) handleInfrastScheduleGet(ctx context.Context, in *infrastScheduleGetInput) (*infrastScheduleGetOutput, error) {
	view, err := a.deps.InfrastService.Get(ctx, in.Name)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &infrastScheduleGetOutput{Body: view}, nil
}

type infrastSchedulePutInput struct {
	Name string         `path:"name"`
	Body map[string]any `json:"body"`
}

type infrastSchedulePutOutput struct {
	Body usecase.InfrastScheduleDocument
}

func (a *API) handleInfrastSchedulePut(ctx context.Context, in *infrastSchedulePutInput) (*infrastSchedulePutOutput, error) {
	document := in.Body
	if wrapped, ok := document["document"].(map[string]any); ok {
		if _, hasPlans := document["plans"]; !hasPlans {
			document = wrapped
		}
	}
	view, err := a.deps.InfrastService.Put(ctx, in.Name, document)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &infrastSchedulePutOutput{Body: view}, nil
}
