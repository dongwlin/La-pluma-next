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

type depotGetInput struct {
	ProfileID string `query:"profileId"`
}

type depotGetOutput struct {
	Body usecase.DepotView
}

func (a *API) handleDepotGet(ctx context.Context, in *depotGetInput) (*depotGetOutput, error) {
	view, err := a.deps.DataService.Depot(ctx, in.ProfileID)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &depotGetOutput{Body: view}, nil
}

type operboxGetInput struct {
	ProfileID string `query:"profileId"`
}

type operboxGetOutput struct {
	Body usecase.OperBoxView
}

func (a *API) handleOperBoxGet(ctx context.Context, in *operboxGetInput) (*operboxGetOutput, error) {
	view, err := a.deps.DataService.OperBox(ctx, in.ProfileID)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &operboxGetOutput{Body: view}, nil
}

type dropsListInput struct {
	ProfileID string `query:"profileId"`
	From      string `query:"from"`
	To        string `query:"to"`
	Stage     string `query:"stage"`
	Item      string `query:"item"`
	Cursor    string `query:"cursor"`
	Limit     int    `query:"limit"`
}

type dropsListOutput struct {
	Body usecase.DropListPage
}

func (a *API) handleDropsList(ctx context.Context, in *dropsListInput) (*dropsListOutput, error) {
	page, err := a.deps.DataService.Drops(ctx, usecase.DropQuery{
		ProfileID: in.ProfileID, From: in.From, To: in.To, Stage: in.Stage,
		Item: in.Item, Cursor: in.Cursor, Limit: in.Limit,
	})
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &dropsListOutput{Body: page}, nil
}

type dropsStatsInput struct {
	ProfileID string `query:"profileId"`
	GroupBy   string `query:"groupBy"`
	From      string `query:"from"`
	To        string `query:"to"`
	Stage     string `query:"stage"`
	Item      string `query:"item"`
}

type dropsStatsOutput struct {
	Body usecase.DropStatsView
}

func (a *API) handleDropsStats(ctx context.Context, in *dropsStatsInput) (*dropsStatsOutput, error) {
	view, err := a.deps.DataService.DropStats(ctx, usecase.DropQuery{
		ProfileID: in.ProfileID, From: in.From, To: in.To, Stage: in.Stage, Item: in.Item,
	}, in.GroupBy)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &dropsStatsOutput{Body: view}, nil
}

type stagesOpenInput struct {
	ProfileID  string `query:"profileId"`
	ClientType string `query:"clientType"`
}

type stagesOpenOutput struct {
	Body usecase.OpenStagesView
}

func (a *API) handleStagesOpen(ctx context.Context, in *stagesOpenInput) (*stagesOpenOutput, error) {
	view, err := a.deps.DataService.OpenStages(ctx, in.ProfileID, in.ClientType)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &stagesOpenOutput{Body: view}, nil
}

type activityInput struct {
	ProfileID  string `query:"profileId"`
	ClientType string `query:"clientType"`
}

type activityOutput struct {
	Body usecase.ActivityView
}

func (a *API) handleActivity(ctx context.Context, in *activityInput) (*activityOutput, error) {
	view, err := a.deps.DataService.Activity(ctx, in.ProfileID, in.ClientType)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &activityOutput{Body: view}, nil
}

type minigamesInput struct {
	ProfileID  string `query:"profileId"`
	ClientType string `query:"clientType"`
}

type minigamesOutput struct {
	Body usecase.MiniGameCatalogView
}

func (a *API) handleMiniGames(ctx context.Context, in *minigamesInput) (*minigamesOutput, error) {
	view, err := a.deps.DataService.MiniGames(ctx, in.ProfileID, in.ClientType)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &minigamesOutput{Body: view}, nil
}
