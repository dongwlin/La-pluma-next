package httpapi

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

type notificationsGetInput struct{}

type notificationsGetOutput struct {
	Body ConfigResource
}

func (a *API) handleNotificationsGet(ctx context.Context, _ *notificationsGetInput) (*notificationsGetOutput, error) {
	record, err := a.deps.NotificationService.Get(ctx)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &notificationsGetOutput{Body: configResource(record)}, nil
}

type notificationsPutInput struct {
	Body map[string]any
}

type notificationsPutOutput struct {
	Body ConfigResource
}

func (a *API) handleNotificationsPut(ctx context.Context, in *notificationsPutInput) (*notificationsPutOutput, error) {
	document := map[string]any{}
	var expectedRevision *int64
	if rawDocument, exists := in.Body["document"]; exists {
		parsed, ok := rawDocument.(map[string]any)
		if !ok {
			return nil, ProblemFromFault(fault.Validation("/document", "validation.invalid_argument", "document 必须是 JSON 对象"))
		}
		document = parsed
		if rawRevision, exists := in.Body["revision"]; exists && rawRevision != nil {
			if number, ok := jsonIntValue(rawRevision); ok {
				value := number
				expectedRevision = &value
			} else {
				return nil, ProblemFromFault(fault.Validation("/revision", "validation.invalid_argument", "revision 必须是整数"))
			}
		}
	} else {
		document = make(map[string]any, len(in.Body))
		for key, value := range in.Body {
			if key == "revision" {
				continue
			}
			document[key] = value
		}
		if rawRevision, exists := in.Body["revision"]; exists && rawRevision != nil {
			if number, ok := jsonIntValue(rawRevision); ok {
				value := number
				expectedRevision = &value
			} else {
				return nil, ProblemFromFault(fault.Validation("/revision", "validation.invalid_argument", "revision 必须是整数"))
			}
		}
	}
	if len(document) == 0 {
		return nil, ProblemFromFault(fault.Validation("/document", "validation.invalid_argument", "通知配置不能为空"))
	}
	record, err := a.deps.NotificationService.Put(ctx, document, expectedRevision, time.Now().UnixMilli())
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &notificationsPutOutput{Body: configResource(record)}, nil
}

type notificationsTestBody struct {
	Channel string         `json:"channel"`
	Config  map[string]any `json:"config,omitempty"`
}

type notificationsTestInput struct {
	Body notificationsTestBody
}

type notificationsTestOutput struct {
	Body usecase.NotificationTestResult
}

func (a *API) handleNotificationsTest(ctx context.Context, in *notificationsTestInput) (*notificationsTestOutput, error) {
	result, err := a.deps.NotificationService.Test(ctx, strings.TrimSpace(in.Body.Channel), in.Body.Config)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &notificationsTestOutput{Body: result}, nil
}

func jsonIntValue(value any) (int64, bool) {
	switch typed := value.(type) {
	case float64:
		if typed != float64(int64(typed)) {
			return 0, false
		}
		return int64(typed), true
	case int:
		return int64(typed), true
	case int64:
		return typed, true
	case json.Number:
		n, err := typed.Int64()
		return n, err == nil
	}
	return 0, false
}
