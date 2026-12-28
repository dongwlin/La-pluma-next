package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

type ProblemError struct {
	Pointer string `json:"pointer"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type Problem struct {
	Type      string         `json:"type" format:"uri"`
	Title     string         `json:"title"`
	Status    int            `json:"status"`
	Detail    string         `json:"detail,omitempty"`
	Instance  string         `json:"instance,omitempty" format:"uri"`
	Code      string         `json:"code"`
	RequestID string         `json:"requestId,omitempty"`
	Retryable bool           `json:"retryable"`
	Errors    []ProblemError `json:"errors,omitempty"`
	Details   map[string]any `json:"details,omitempty"`
}

func (p *Problem) Error() string {
	if p.Detail != "" {
		return p.Detail
	}
	return p.Title
}

func (p *Problem) GetStatus() int {
	return p.Status
}

func (p *Problem) ContentType(contentType string) string {
	if contentType == "application/json" {
		return "application/problem+json"
	}
	return contentType
}

func problemType(code string) string {
	slug := strings.NewReplacer(".", "-", "_", "-").Replace(code)
	return "https://la-pluma.local/problems/" + slug
}

func ProblemFromFault(item *fault.Error) *Problem {
	if item == nil {
		return newProblem(nil, http.StatusInternalServerError, "", nil)
	}
	problem := &Problem{
		Type: problemType(item.Code), Title: item.Title, Status: item.Status,
		Detail: item.Detail, Code: item.Code, Retryable: item.Retryable,
		Details: item.Details,
	}
	for _, field := range item.Errors {
		problem.Errors = append(problem.Errors, ProblemError{
			Pointer: field.Pointer, Code: field.Code, Message: field.Message,
		})
	}
	return problem
}

var statusCodes = map[int]string{
	http.StatusBadRequest:            "request.bad_request",
	http.StatusUnauthorized:          "auth.unauthorized",
	http.StatusForbidden:             "auth.forbidden",
	http.StatusNotFound:              "request.not_found",
	http.StatusMethodNotAllowed:      "request.method_not_allowed",
	http.StatusRequestTimeout:        "request.timeout",
	http.StatusConflict:              "request.conflict",
	http.StatusRequestEntityTooLarge: "request.body_too_large",
	http.StatusUnprocessableEntity:   "validation.invalid_argument",
	http.StatusTooManyRequests:       "request.rate_limited",
	http.StatusServiceUnavailable:    "internal.unavailable",
	http.StatusInternalServerError:   "internal",
}

var statusTitles = map[int]string{
	http.StatusBadRequest:            "请求格式错误",
	http.StatusUnauthorized:          "未认证",
	http.StatusForbidden:             "权限不足",
	http.StatusNotFound:              "资源不存在",
	http.StatusMethodNotAllowed:      "方法不支持",
	http.StatusRequestTimeout:        "请求超时",
	http.StatusConflict:              "请求冲突",
	http.StatusRequestEntityTooLarge: "请求体过大",
	http.StatusUnprocessableEntity:   "请求参数不合法",
	http.StatusTooManyRequests:       "请求过于频繁",
	http.StatusServiceUnavailable:    "服务暂不可用",
	http.StatusInternalServerError:   "内部错误",
}

func newProblem(ctx huma.Context, status int, message string, errs ...error) *Problem {
	code, ok := statusCodes[status]
	if !ok {
		if status >= 500 {
			code = "internal"
		} else {
			code = "request.invalid"
		}
	}
	title, ok := statusTitles[status]
	if !ok {
		title = http.StatusText(status)
	}
	detail := staticDetail(status, message)
	problem := &Problem{
		Type: problemType(code), Title: title, Status: status, Detail: detail,
		Code: code, Retryable: status == http.StatusTooManyRequests,
	}
	for _, item := range errs {
		var detailErr *huma.ErrorDetail
		if errors.As(item, &detailErr) {
			problem.Errors = append(problem.Errors, sanitizeDetail(detailErr))
			continue
		}
		var faultErr *fault.Error
		if errors.As(item, &faultErr) {
			problem.Status = faultErr.Status
			problem.Code = faultErr.Code
			problem.Type = problemType(faultErr.Code)
			problem.Title = faultErr.Title
			problem.Detail = faultErr.Detail
			problem.Retryable = faultErr.Retryable
			problem.Details = faultErr.Details
			for _, field := range faultErr.Errors {
				problem.Errors = append(problem.Errors, ProblemError{
					Pointer: field.Pointer, Code: field.Code, Message: field.Message,
				})
			}
		}
	}
	if ctx != nil {
		if requestID, ok := ctx.Context().Value(requestIDKey).(string); ok && requestID != "" {
			problem.RequestID = requestID
		}
		problem.Instance = ctx.URL().Path
	}
	return problem
}

func staticDetail(status int, message string) string {
	switch status {
	case http.StatusUnprocessableEntity:
		return "请求参数不合法"
	case http.StatusInternalServerError:
		return "内部错误"
	default:
		if strings.TrimSpace(message) == "" {
			return http.StatusText(status)
		}
		if len(message) > 200 {
			return message[:200]
		}
		return message
	}
}

func sanitizeDetail(detail *huma.ErrorDetail) ProblemError {
	pointer := detailPointer(detail.Location)
	message := detail.Message
	code := "validation.invalid_argument"
	staticMessage := "字段值不符合约束"
	lower := strings.ToLower(message)
	switch {
	case strings.Contains(lower, "one of") || strings.Contains(lower, "enum"):
		code = "validation.invalid_enum"
		staticMessage = "必须是允许的枚举值"
	case strings.Contains(lower, "duration"):
		code = "validation.invalid_duration"
		staticMessage = "必须是合法的 duration"
	case strings.Contains(lower, "required"):
		code = "validation.required"
		staticMessage = "字段缺失或为空"
	case strings.Contains(lower, "expected"):
		code = "validation.invalid_type"
		staticMessage = "类型不匹配"
	}
	return ProblemError{Pointer: pointer, Code: code, Message: staticMessage}
}

func detailPointer(location string) string {
	loc := strings.TrimSpace(location)
	if loc == "" {
		return "/"
	}
	if loc == "body" {
		return "/"
	}
	loc = strings.TrimPrefix(loc, "body.")
	loc = strings.TrimPrefix(loc, "body/")
	parts := strings.Split(loc, ".")
	escaped := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		escaped = append(escaped, strings.ReplaceAll(strings.ReplaceAll(part, "~", "~0"), "/", "~1"))
	}
	if len(escaped) == 0 {
		return "/"
	}
	return "/" + strings.Join(escaped, "/")
}

func enrichProblem(ctx huma.Context, _ string, value any) (any, error) {
	problem, ok := value.(*Problem)
	if !ok {
		return value, nil
	}
	if requestID, ok := ctx.Context().Value(requestIDKey).(string); ok && requestID != "" {
		if problem.RequestID == "" {
			problem.RequestID = requestID
		}
	}
	if problem.Instance == "" {
		problem.Instance = ctx.URL().Path
	}
	return problem, nil
}

func installProblemFactory() {
	huma.NewError = func(status int, message string, errs ...error) huma.StatusError {
		return newProblem(nil, status, message, errs...)
	}
	huma.NewErrorWithContext = func(ctx huma.Context, status int, message string, errs ...error) huma.StatusError {
		return newProblem(ctx, status, message, errs...)
	}
}

func problemFromError(err error) *Problem {
	var problem *Problem
	if errors.As(err, &problem) {
		return problem
	}
	var faultErr *fault.Error
	if errors.As(err, &faultErr) {
		return ProblemFromFault(faultErr)
	}
	return newProblem(nil, http.StatusInternalServerError, "", nil)
}

func requestIDFromContext(ctx context.Context) string {
	value, _ := ctx.Value(requestIDKey).(string)
	return value
}
