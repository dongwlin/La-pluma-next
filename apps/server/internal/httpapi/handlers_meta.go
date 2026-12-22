package httpapi

import (
	"context"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

type emptyInput struct{}

type VersionBody struct {
	Build      string `json:"build"`
	APIVersion string `json:"apiVersion"`
}

type versionOutput struct {
	Body VersionBody
}

type TaskTypesBody struct {
	Items []usecase.TaskInfo `json:"items"`
}

type taskTypesInput struct{}

type taskTypesOutput struct {
	Body TaskTypesBody
}

type taskTypeInput struct {
	Type string `path:"type"`
}

type taskTypeOutput struct {
	Body usecase.TaskInfo
}

func (a *API) handleVersion(ctx context.Context, _ *emptyInput) (*versionOutput, error) {
	build := a.deps.Build
	if build == "" {
		build = "dev"
	}
	return &versionOutput{Body: VersionBody{Build: build, APIVersion: "1"}}, nil
}

func (a *API) handleTaskTypes(ctx context.Context, _ *taskTypesInput) (*taskTypesOutput, error) {
	return &taskTypesOutput{Body: TaskTypesBody{Items: a.deps.TaskCatalog.List()}}, nil
}

func (a *API) handleTaskType(ctx context.Context, in *taskTypeInput) (*taskTypeOutput, error) {
	info, err := a.deps.TaskCatalog.Get(in.Type)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &taskTypeOutput{Body: info}, nil
}

var _ = fault.Validation
