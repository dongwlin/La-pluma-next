package httpapi

import (
	"context"
	"encoding/json"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

type ConfigResource struct {
	Namespace string         `json:"namespace"`
	Revision  int64          `json:"revision"`
	Document  map[string]any `json:"document"`
	UpdatedAt string         `json:"updatedAt"`
}

func configResource(record usecase.SettingRecord) ConfigResource {
	document := map[string]any{}
	_ = json.Unmarshal(record.DocumentJSON, &document)
	if document == nil {
		document = map[string]any{}
	}
	return ConfigResource{
		Namespace: record.Namespace, Revision: record.Revision, Document: document,
		UpdatedAt: time.UnixMilli(record.UpdatedAtMs).UTC().Format(time.RFC3339Nano),
	}
}

type configGetInput struct {
	Namespace string `path:"namespace"`
}

type configGetOutput struct {
	Body ConfigResource
}

func (a *API) handleConfigGet(ctx context.Context, in *configGetInput) (*configGetOutput, error) {
	record, err := a.deps.ConfigService.Get(ctx, in.Namespace)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &configGetOutput{Body: configResource(record)}, nil
}

type ConfigPutBody struct {
	Revision *int64         `json:"revision,omitempty"`
	Document map[string]any `json:"document"`
}

type configPutInput struct {
	Namespace string `path:"namespace"`
	Body      ConfigPutBody
}

type configPutOutput struct {
	Body ConfigResource
}

func (a *API) handleConfigPut(ctx context.Context, in *configPutInput) (*configPutOutput, error) {
	if in.Body.Document == nil {
		return nil, ProblemFromFault(fault.Validation("/document", "validation.invalid_argument", "document 必须是 JSON 对象"))
	}
	encoded, err := json.Marshal(in.Body.Document)
	if err != nil {
		return nil, ProblemFromFault(fault.Internal("配置序列化失败"))
	}
	record, serviceErr := a.deps.ConfigService.Put(ctx, in.Namespace, encoded, in.Body.Revision, time.Now().UnixMilli())
	if serviceErr != nil {
		return nil, ProblemFromFault(serviceErr)
	}
	return &configPutOutput{Body: configResource(record)}, nil
}
