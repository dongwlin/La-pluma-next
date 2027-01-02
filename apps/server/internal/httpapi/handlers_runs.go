package httpapi

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

type CreateRunBody struct {
	ProfileID                string                          `json:"profileId,omitempty"`
	Steps                    []usecase.StepInput             `json:"steps"`
	OnFailure                string                          `json:"onFailure,omitempty" enum:"stop,continue"`
	PauseAfterEach           bool                            `json:"pauseAfterEach,omitempty"`
	AllowResourceConsumption bool                            `json:"allowResourceConsumption,omitempty"`
	DryRun                   bool                            `json:"dryRun,omitempty"`
	CopilotProgress          *usecase.CopilotProgressContext `json:"copilotProgress,omitempty"`
}

type createRunInput struct {
	IdempotencyKey string `header:"Idempotency-Key"`
	Body           CreateRunBody
}

type createRunOutput struct {
	Status   int    `internal:"true"`
	Location string `header:"Location"`
	Replayed string `header:"Idempotency-Replayed"`
	Body     json.RawMessage
}

func (a *API) handleCreateRun(ctx context.Context, in *createRunInput) (*createRunOutput, error) {
	principal := principalFromContext(ctx)
	result, serviceErr := a.deps.RunService.CreateRun(ctx, usecase.CreateRunInput{
		TokenID: principal.TokenID, TokenRole: string(principal.Role),
		IdempotencyKey: in.IdempotencyKey, ProfileID: in.Body.ProfileID,
		Steps: in.Body.Steps, OnFailure: in.Body.OnFailure,
		PauseAfterEach:           in.Body.PauseAfterEach,
		AllowResourceConsumption: in.Body.AllowResourceConsumption, DryRun: in.Body.DryRun,
		CopilotProgress: in.Body.CopilotProgress,
	})
	if serviceErr != nil {
		return nil, ProblemFromFault(serviceErr)
	}
	output := &createRunOutput{}
	if result.Preview != nil {
		encoded, err := json.Marshal(result.Preview)
		if err != nil {
			return nil, ProblemFromFault(fault.Internal("预览序列化失败"))
		}
		output.Status = http.StatusOK
		output.Body = encoded
		return output, nil
	}
	encoded, err := json.Marshal(result.Run)
	if err != nil {
		return nil, ProblemFromFault(fault.Internal("Run 序列化失败"))
	}
	output.Status = http.StatusAccepted
	output.Location = "/api/runs/" + result.Run.ID
	if result.Replayed {
		output.Replayed = "true"
	}
	output.Body = encoded
	return output, nil
}

type listRunsInput struct {
	State  string `query:"state"`
	Cursor string `query:"cursor"`
	Limit  int    `query:"limit"`
}

type listRunsOutput struct {
	Body usecase.RunListPage
}

func (a *API) handleListRuns(ctx context.Context, in *listRunsInput) (*listRunsOutput, error) {
	page, err := a.deps.RunService.ListRuns(ctx, in.State, in.Cursor, in.Limit)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &listRunsOutput{Body: page}, nil
}

type getRunInput struct {
	RunID string `path:"runId"`
}

type getRunOutput struct {
	Body usecase.RunView
}

func (a *API) handleGetRun(ctx context.Context, in *getRunInput) (*getRunOutput, error) {
	view, err := a.deps.RunService.GetRun(ctx, in.RunID)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &getRunOutput{Body: view}, nil
}

type StopRunBody struct {
	Mode string `json:"mode,omitempty" enum:"now,afterCombat"`
}

type stopRunInput struct {
	RunID string       `path:"runId"`
	Body  *StopRunBody `required:"false"`
}

type StopRunResponse struct {
	usecase.RunView
	AlreadyStopping bool `json:"alreadyStopping,omitempty"`
	AlreadyTerminal bool `json:"alreadyTerminal,omitempty"`
}

type stopRunOutput struct {
	Body StopRunResponse
}

func (a *API) handleStopRun(ctx context.Context, in *stopRunInput) (*stopRunOutput, error) {
	mode := ""
	if in.Body != nil {
		mode = in.Body.Mode
	}
	view, result, err := a.deps.RunService.StopRun(ctx, in.RunID, mode)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &stopRunOutput{Body: StopRunResponse{
		RunView: view, AlreadyStopping: result.AlreadyStopping, AlreadyTerminal: result.AlreadyTerminal,
	}}, nil
}

type continueRunInput struct {
	RunID string `path:"runId"`
}

type continueRunOutput struct {
	Body usecase.RunView
}

func (a *API) handleContinueRun(ctx context.Context, in *continueRunInput) (*continueRunOutput, error) {
	view, err := a.deps.RunService.ContinueRun(ctx, in.RunID)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &continueRunOutput{Body: view}, nil
}

type skipRunInput struct {
	RunID string `path:"runId"`
}

type skipRunOutput struct {
	Body usecase.RunView
}

func (a *API) handleSkipRun(ctx context.Context, in *skipRunInput) (*skipRunOutput, error) {
	view, err := a.deps.RunService.SkipRun(ctx, in.RunID)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &skipRunOutput{Body: view}, nil
}

type runEventsInput struct {
	RunID  string `path:"runId"`
	Cursor string `query:"cursor"`
	Limit  int    `query:"limit"`
}

type runEventsOutput struct {
	Body usecase.RunEventPage
}

func (a *API) handleRunEvents(ctx context.Context, in *runEventsInput) (*runEventsOutput, error) {
	page, err := a.deps.RunService.RunEvents(ctx, in.RunID, in.Cursor, in.Limit)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &runEventsOutput{Body: page}, nil
}

type logsInput struct {
	RunID      string `query:"runId"`
	Level      string `query:"level"`
	Visibility string `query:"visibility"`
	Source     string `query:"source"`
	Kind       string `query:"kind"`
	TaskChain  string `query:"taskchain"`
	SubTask    string `query:"subtask"`
	ProfileID  string `query:"profileId"`
	Keyword    string `query:"keyword"`
	From       int64  `query:"from"`
	To         int64  `query:"to"`
	BeforeSeq  uint64 `query:"beforeSeq"`
	Cursor     string `query:"cursor"`
	Limit      int    `query:"limit"`
}

type logsOutput struct {
	Body usecase.LogPage
}

func (a *API) handleLogs(ctx context.Context, in *logsInput) (*logsOutput, error) {
	page, err := a.deps.LogsService.Query(ctx, usecase.LogQuery{
		RunID: in.RunID, Level: in.Level, Visibility: in.Visibility, Source: in.Source, Kind: in.Kind,
		TaskChain: in.TaskChain, SubTask: in.SubTask,
		ProfileID: in.ProfileID, Keyword: in.Keyword, SinceMs: in.From, UntilMs: in.To,
		BeforeSeq: in.BeforeSeq, Cursor: in.Cursor, Limit: in.Limit,
	})
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &logsOutput{Body: page}, nil
}
