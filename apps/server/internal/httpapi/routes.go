package httpapi

import (
	"net/http"
	"reflect"

	"github.com/danielgtaylor/huma/v2"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/config"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

func (a *API) registerOperations() error {
	operations := []struct {
		cfg operationConfig
		run func() error
	}{}
	_ = operations
	if err := registerOp(a, operationConfig{
		OperationID: "version-get", Method: http.MethodGet, Path: "/api/version",
		Summary: "获取构建与 API 版本", Role: "", Safety: "read", Idempotency: "none",
	}, a.handleVersion); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "task-types-list", Method: http.MethodGet, Path: "/api/task-types",
		Summary: "列出 Core 任务目录与参数 schema", Role: "", Safety: "read", Idempotency: "none",
	}, a.handleTaskTypes); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "task-types-get", Method: http.MethodGet, Path: "/api/task-types/{type}",
		Summary: "获取单个任务类型定义", Role: "", Safety: "read", Idempotency: "none",
	}, a.handleTaskType); err != nil {
		return err
	}

	runResponse := a.predefinedResponse("已受理的 Run", a.responseSchema(usecase.RunView{}, "Run"))
	previewResponse := a.predefinedResponse("dryRun 预览", a.responseSchema(usecase.PlanPreview{}, "PlanPreview"))
	if err := registerOp(a, operationConfig{
		OperationID: "runs-create", Method: http.MethodPost, Path: "/api/runs",
		Summary: "创建单 profile Run", Role: config.RoleExecute, Safety: "device",
		Idempotency: "required", DefaultStatus: http.StatusAccepted,
		Errors: []int{http.StatusBadRequest, http.StatusConflict, http.StatusUnprocessableEntity},
		PredefinedResponses: map[string]*huma.Response{
			"200": previewResponse,
			"202": runResponse,
		},
	}, a.handleCreateRun); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "runs-list", Method: http.MethodGet, Path: "/api/runs",
		Summary: "列出 Run", Role: config.RoleRead, Safety: "read", Idempotency: "none",
	}, a.handleListRuns); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "runs-get", Method: http.MethodGet, Path: "/api/runs/{runId}",
		Summary: "读取 Run 资源", Role: config.RoleRead, Safety: "read", Idempotency: "none",
	}, a.handleGetRun); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "runs-stop", Method: http.MethodPost, Path: "/api/runs/{runId}/stop",
		Summary: "停止 Run", Role: config.RoleExecute, Safety: "device", Idempotency: "idempotent",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity},
	}, a.handleStopRun); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "runs-continue", Method: http.MethodPost, Path: "/api/runs/{runId}/continue",
		Summary: "继续 paused Run", Role: config.RoleExecute, Safety: "device", Idempotency: "idempotent",
		Errors: []int{http.StatusNotFound, http.StatusConflict},
	}, a.handleContinueRun); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "runs-skip", Method: http.MethodPost, Path: "/api/runs/{runId}/skip",
		Summary: "跳过 paused Run 的下一项", Role: config.RoleExecute, Safety: "device", Idempotency: "idempotent",
		Errors: []int{http.StatusNotFound, http.StatusConflict},
	}, a.handleSkipRun); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "runs-events-list", Method: http.MethodGet, Path: "/api/runs/{runId}/events",
		Summary: "读取 Run 增量事件", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusNotFound},
	}, a.handleRunEvents); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "data-operators-list", Method: http.MethodGet, Path: "/api/data/operators",
		Summary: "列出只读干员目录", Role: config.RoleRead, Safety: "read", Idempotency: "none",
	}, a.handleOperatorsList); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "logs-list", Method: http.MethodGet, Path: "/api/logs",
		Summary: "查询结构化日志", Role: config.RoleRead, Safety: "read", Idempotency: "none",
	}, a.handleLogs); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "device-get", Method: http.MethodGet, Path: "/api/device",
		Summary: "读取设备状态与 Core 状态", Role: config.RoleRead, Safety: "read", Idempotency: "none",
	}, a.handleDeviceGet); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "device-reconcile", Method: http.MethodPost, Path: "/api/device/reconcile",
		Summary: "对账设备（ADB 探活与截图）", Role: config.RoleExecute, Safety: "device", Idempotency: "idempotent",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusServiceUnavailable},
	}, a.handleDeviceReconcile); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "device-connect", Method: http.MethodPost, Path: "/api/device/connect",
		Summary: "连接当前设备", Role: config.RoleExecute, Safety: "device", Idempotency: "idempotent",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusServiceUnavailable},
	}, a.handleDeviceConnect); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "device-screenshot", Method: http.MethodGet, Path: "/api/device/screenshot",
		Summary: "获取设备当前截图 PNG", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusServiceUnavailable},
	}, a.handleDeviceScreenshot); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "config-get", Method: http.MethodGet, Path: "/api/config/{namespace}",
		Summary: "读取配置 namespace", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusNotFound},
	}, a.handleConfigGet); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "config-put", Method: http.MethodPut, Path: "/api/config/{namespace}",
		Summary: "保存配置 namespace", Role: config.RoleAdmin, Safety: "admin", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity},
	}, a.handleConfigPut); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "profiles-list", Method: http.MethodGet, Path: "/api/profiles",
		Summary: "列出执行配置", Role: config.RoleRead, Safety: "read", Idempotency: "none",
	}, a.handleProfilesList); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "profiles-create", Method: http.MethodPost, Path: "/api/profiles",
		Summary: "创建执行配置", Role: config.RoleAdmin, Safety: "admin", Idempotency: "none",
		DefaultStatus: http.StatusCreated, Errors: []int{http.StatusBadRequest, http.StatusConflict, http.StatusUnprocessableEntity},
	}, a.handleProfileCreate); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "profiles-get", Method: http.MethodGet, Path: "/api/profiles/{profileId}",
		Summary: "读取执行配置", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusNotFound},
	}, a.handleProfileGet); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "profiles-put", Method: http.MethodPut, Path: "/api/profiles/{profileId}",
		Summary: "更新执行配置", Role: config.RoleAdmin, Safety: "admin", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity},
	}, a.handleProfileUpdate); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "profiles-delete", Method: http.MethodDelete, Path: "/api/profiles/{profileId}",
		Summary: "删除执行配置", Role: config.RoleAdmin, Safety: "admin", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict},
	}, a.handleProfileDelete); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "profiles-activate", Method: http.MethodPost, Path: "/api/profiles/{profileId}/activate",
		Summary: "切换激活执行配置", Role: config.RoleAdmin, Safety: "admin", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound},
	}, a.handleProfileActivate); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "plans-list", Method: http.MethodGet, Path: "/api/plans",
		Summary: "列出执行计划", Role: config.RoleRead, Safety: "read", Idempotency: "none",
	}, a.handlePlansList); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "plans-create", Method: http.MethodPost, Path: "/api/plans",
		Summary: "创建执行计划", Role: config.RoleAdmin, Safety: "admin", Idempotency: "none",
		DefaultStatus: http.StatusCreated, Errors: []int{http.StatusBadRequest, http.StatusUnprocessableEntity},
	}, a.handlePlanCreate); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "plans-get", Method: http.MethodGet, Path: "/api/plans/{planId}",
		Summary: "读取执行计划", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusNotFound},
	}, a.handlePlanGet); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "plans-put", Method: http.MethodPut, Path: "/api/plans/{planId}",
		Summary: "更新执行计划", Role: config.RoleAdmin, Safety: "admin", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity},
	}, a.handlePlanUpdate); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "plans-delete", Method: http.MethodDelete, Path: "/api/plans/{planId}",
		Summary: "删除执行计划", Role: config.RoleAdmin, Safety: "admin", Idempotency: "none",
		DefaultStatus: http.StatusNoContent, Errors: []int{http.StatusNotFound, http.StatusConflict},
	}, a.handlePlanDelete); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "plans-execute", Method: http.MethodPost, Path: "/api/plans/{planId}/execute",
		Summary: "执行计划并创建链式 Run", Role: config.RoleExecute, Safety: "device",
		Idempotency: "required", DefaultStatus: http.StatusAccepted,
		Errors:              []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity},
		PredefinedResponses: map[string]*huma.Response{"202": runResponse},
	}, a.handlePlanExecute); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "plans-schedule-get", Method: http.MethodGet, Path: "/api/plans/{planId}/schedule",
		Summary: "读取计划定时", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusNotFound},
	}, a.handlePlanScheduleGet); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "plans-schedule-put", Method: http.MethodPut, Path: "/api/plans/{planId}/schedule",
		Summary: "保存计划定时", Role: config.RoleAdmin, Safety: "admin", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity},
	}, a.handlePlanSchedulePut); err != nil {
		return err
	}
	return nil
}

var _ = reflect.TypeOf
