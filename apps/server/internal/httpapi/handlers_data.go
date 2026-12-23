package httpapi

import (
	"context"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

type operatorListBody struct {
	Items []usecase.OperatorView `json:"items"`
}

type operatorsListInput struct{}

type operatorsListOutput struct {
	Body operatorListBody
}

func (a *API) handleOperatorsList(ctx context.Context, _ *operatorsListInput) (*operatorsListOutput, error) {
	items := a.deps.AssetService.ListOperators(ctx)
	if items == nil {
		items = []usecase.OperatorView{}
	}
	return &operatorsListOutput{Body: operatorListBody{Items: items}}, nil
}
