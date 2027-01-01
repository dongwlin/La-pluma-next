package httpapi

import (
	"context"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

type maintenanceDiagnosticsInput struct{}

type maintenanceDiagnosticsOutput struct {
	Body usecase.MaintenanceDiagnostics
}

func (a *API) handleMaintenanceDiagnostics(ctx context.Context, _ *maintenanceDiagnosticsInput) (*maintenanceDiagnosticsOutput, error) {
	view, err := a.deps.MaintenanceService.Diagnostics(ctx)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &maintenanceDiagnosticsOutput{Body: view}, nil
}

type MaintenanceCoreUpdateBody struct {
	Version string `json:"version,omitempty"`
	Channel string `json:"channel,omitempty"`
	SHA256  string `json:"sha256,omitempty"`
}

type maintenanceCoreUpdateInput struct {
	Body *MaintenanceCoreUpdateBody `required:"false"`
}

type maintenanceUpdateOutput struct {
	Location string `header:"Location"`
	Body     usecase.MaintenanceJobView
}

func (a *API) handleMaintenanceCoreUpdate(ctx context.Context, in *maintenanceCoreUpdateInput) (*maintenanceUpdateOutput, error) {
	input := usecase.CoreUpdateInput{}
	if in.Body != nil {
		input.Version = strings.TrimSpace(in.Body.Version)
		input.Channel = strings.TrimSpace(in.Body.Channel)
		input.SHA256 = strings.TrimSpace(in.Body.SHA256)
	}
	job, err := a.deps.MaintenanceService.StartCoreUpdate(ctx, input)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &maintenanceUpdateOutput{Location: "/api/maintenance/diagnostics", Body: job}, nil
}

type MaintenanceResourceUpdateBody struct {
	SHA256 string `json:"sha256,omitempty"`
}

type maintenanceResourceUpdateInput struct {
	Body *MaintenanceResourceUpdateBody `required:"false"`
}

func (a *API) handleMaintenanceResourceUpdate(ctx context.Context, in *maintenanceResourceUpdateInput) (*maintenanceUpdateOutput, error) {
	input := usecase.ResourceUpdateInput{}
	if in.Body != nil {
		input.SHA256 = strings.TrimSpace(in.Body.SHA256)
	}
	job, err := a.deps.MaintenanceService.StartResourceUpdate(ctx, input)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &maintenanceUpdateOutput{Location: "/api/maintenance/diagnostics", Body: job}, nil
}

type maintenanceCheckUpdateInput struct{}

type maintenanceCheckUpdateOutput struct {
	Body usecase.MaintenanceUpdateCheck
}

func (a *API) handleMaintenanceCheckUpdate(ctx context.Context, _ *maintenanceCheckUpdateInput) (*maintenanceCheckUpdateOutput, error) {
	return &maintenanceCheckUpdateOutput{Body: a.deps.MaintenanceService.CheckUpdate(ctx)}, nil
}

type maintenanceReferenceRefreshInput struct{}

type maintenanceReferenceRefreshOutput struct {
	Body usecase.ReferenceDataStatus
}

func (a *API) handleMaintenanceReferenceRefresh(ctx context.Context, _ *maintenanceReferenceRefreshInput) (*maintenanceReferenceRefreshOutput, error) {
	status, err := a.deps.MaintenanceService.RefreshReferenceData(ctx)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &maintenanceReferenceRefreshOutput{Body: status}, nil
}

type MaintenanceCancelBody struct {
	JobID string `json:"jobId,omitempty"`
}

type maintenanceCancelInput struct {
	Body *MaintenanceCancelBody `required:"false"`
}

func (a *API) handleMaintenanceCancel(_ context.Context, in *maintenanceCancelInput) (*maintenanceUpdateOutput, error) {
	jobID := ""
	if in.Body != nil {
		jobID = strings.TrimSpace(in.Body.JobID)
	}
	job, err := a.deps.MaintenanceService.CancelJob(jobID)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &maintenanceUpdateOutput{Location: "/api/maintenance/diagnostics", Body: job}, nil
}
