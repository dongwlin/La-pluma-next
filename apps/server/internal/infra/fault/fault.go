package fault

import (
	"fmt"
	"net/http"
)

type FieldError struct {
	Pointer string `json:"pointer"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type Error struct {
	Status    int
	Code      string
	Title     string
	Detail    string
	Retryable bool
	Errors    []FieldError
	Details   map[string]any
	Cause     error
}

func (e *Error) Error() string {
	if e.Detail != "" {
		return e.Detail
	}
	if e.Title != "" {
		return e.Title
	}
	return e.Code
}

func (e *Error) Unwrap() error {
	return e.Cause
}

func New(status int, code, title, detail string) *Error {
	return &Error{Status: status, Code: code, Title: title, Detail: detail}
}

func BadRequest(code, title, detail string) *Error {
	return New(http.StatusBadRequest, code, title, detail)
}

func Unauthorized(code, title, detail string) *Error {
	return New(http.StatusUnauthorized, code, title, detail)
}

func Forbidden(code, title, detail string) *Error {
	return New(http.StatusForbidden, code, title, detail)
}

func NotFound(code, title, detail string) *Error {
	return New(http.StatusNotFound, code, title, detail)
}

func Conflict(code, title, detail string) *Error {
	err := New(http.StatusConflict, code, title, detail)
	err.Retryable = false
	return err
}

func Unprocessable(code, title, detail string) *Error {
	return New(http.StatusUnprocessableEntity, code, title, detail)
}

func Unavailable(code, title, detail string) *Error {
	return New(http.StatusServiceUnavailable, code, title, detail)
}

func Internal(detail string) *Error {
	return New(http.StatusInternalServerError, "internal", "内部错误", "")
}

func WithFields(err *Error, fields ...FieldError) *Error {
	err.Errors = append(err.Errors, fields...)
	return err
}

func Validation(pointer, code, message string) *Error {
	return WithFields(Unprocessable("validation.invalid_argument", "请求参数不合法", "请求校验失败"), FieldError{
		Pointer: pointer,
		Code:    code,
		Message: message,
	})
}

func Wrap(err *Error, cause error) *Error {
	err.Cause = cause
	return err
}

func (e *Error) WithDetail(format string, args ...any) *Error {
	e.Detail = fmt.Sprintf(format, args...)
	return e
}

func (e *Error) WithDetails(details map[string]any) *Error {
	e.Details = details
	return e
}
