package httpapi

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/config"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

func (a *API) registerOperations() error {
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
		OperationID: "data-depot-get", Method: http.MethodGet, Path: "/api/data/depot",
		Summary: "读取仓库识别快照", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusInternalServerError},
	}, a.handleDepotGet); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "data-operbox-get", Method: http.MethodGet, Path: "/api/data/operbox",
		Summary: "读取干员识别快照", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusInternalServerError},
	}, a.handleOperBoxGet); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "data-drops-list", Method: http.MethodGet, Path: "/api/data/drops",
		Summary: "查询掉落记录", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, a.handleDropsList); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "data-drops-stats", Method: http.MethodGet, Path: "/api/data/drops/stats",
		Summary: "读取掉落统计", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, a.handleDropsStats); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "data-stages-open", Method: http.MethodGet, Path: "/api/data/stages/open",
		Summary: "读取今日开放资源关卡", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusInternalServerError},
	}, a.handleStagesOpen); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "data-activity-get", Method: http.MethodGet, Path: "/api/data/activity",
		Summary: "读取本地活动信息", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusInternalServerError},
	}, a.handleActivity); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "training-operators-list", Method: http.MethodGet, Path: "/api/training/operators",
		Summary: "列出养成候选干员", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, a.handleTrainingOperators); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "training-queue-get", Method: http.MethodGet, Path: "/api/training/queue",
		Summary: "读取训练队列与设置", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusInternalServerError},
	}, a.handleTrainingQueueGet); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "training-queue-put", Method: http.MethodPut, Path: "/api/training/queue",
		Summary: "保存训练队列与设置", Role: config.RoleAdmin, Safety: "admin", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity},
	}, a.handleTrainingQueuePut); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "training-sync", Method: http.MethodPost, Path: "/api/training/sync",
		Summary: "同步训练队列到任务流程", Role: config.RoleAdmin, Safety: "admin", Idempotency: "none",
		DefaultStatus: http.StatusOK,
		Errors:        []int{http.StatusBadRequest, http.StatusNotFound, http.StatusInternalServerError},
	}, a.handleTrainingSync); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "training-plan-create", Method: http.MethodPost, Path: "/api/training/plan",
		Summary: "生成养成刷取计划", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		DefaultStatus: http.StatusOK,
		Errors:        []int{http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, a.handleTrainingPlan); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "training-apply", Method: http.MethodPost, Path: "/api/training/apply",
		Summary: "应用养成计划到任务流程", Role: config.RoleAdmin, Safety: "admin", Idempotency: "none",
		DefaultStatus: http.StatusOK,
		Errors:        []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, a.handleTrainingApply); err != nil {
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
		OperationID: "device-discover", Method: http.MethodGet, Path: "/api/device/discover",
		Summary: "发现 ADB、本地端口与 Waydroid/PlayCover 设备", Role: config.RoleExecute, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity},
	}, a.handleDeviceDiscover); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "device-preview-get", Method: http.MethodGet, Path: "/api/device/preview",
		Summary: "读取简化预览状态与快照信息", Role: config.RoleRead, Safety: "read", Idempotency: "none",
	}, a.handleDevicePreviewGet); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "device-preview-session-create", Method: http.MethodPost, Path: "/api/device/preview/sessions",
		Summary: "建立实时预览 WebRTC 会话", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity, http.StatusServiceUnavailable},
	}, a.handlePreviewSessionCreate); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "device-preview-session-delete", Method: http.MethodDelete, Path: "/api/device/preview/sessions/{sessionId}",
		Summary: "关闭实时预览 WebRTC 会话", Role: config.RoleRead, Safety: "read", Idempotency: "idempotent",
		DefaultStatus: http.StatusNoContent, Errors: []int{http.StatusBadRequest, http.StatusUnprocessableEntity},
	}, a.handlePreviewSessionDelete); err != nil {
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
		OperationID: "profiles-execute", Method: http.MethodPost, Path: "/api/profiles/{profileId}/execute",
		Summary: "执行配置任务流程并创建 Run", Role: config.RoleExecute, Safety: "device",
		Idempotency: "required", DefaultStatus: http.StatusAccepted,
		Errors:              []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity},
		PredefinedResponses: map[string]*huma.Response{"202": runResponse},
	}, a.handleProfileExecute); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "profiles-import-candidates", Method: http.MethodGet, Path: "/api/profiles/import-candidates",
		Summary: "列出可导入的 MAA profile", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		DefaultStatus: http.StatusOK, Errors: []int{http.StatusInternalServerError},
	}, a.handleProfileImportCandidates); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "profiles-import", Method: http.MethodPost, Path: "/api/profiles/import",
		Summary: "导入既有 MAA profile", Role: config.RoleAdmin, Safety: "admin", Idempotency: "none",
		DefaultStatus: http.StatusCreated, Errors: []int{http.StatusBadRequest, http.StatusConflict, http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusServiceUnavailable, http.StatusInternalServerError},
	}, a.handleProfileImport); err != nil {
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
	if err := registerOp(a, operationConfig{
		OperationID: "copilots-search", Method: http.MethodGet, Path: "/api/copilots",
		Summary: "搜索作业站 Copilot 作业", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusBadGateway},
	}, a.handleCopilotsSearch); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "copilots-get", Method: http.MethodGet, Path: "/api/copilots/{id}",
		Summary: "读取 Copilot 作业详情", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusBadGateway},
	}, a.handleCopilotGet); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "copilot-sets-get", Method: http.MethodGet, Path: "/api/copilot-sets/{id}",
		Summary: "读取 Copilot 作业集与展开计划", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusBadGateway},
	}, a.handleCopilotSetGet); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "copilots-stages-list", Method: http.MethodGet, Path: "/api/copilots/stages",
		Summary: "读取 PRTS Copilot 关卡目录", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusUnprocessableEntity, http.StatusBadGateway},
	}, a.handleCopilotsStages); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "copilot-sets-reset-progress", Method: http.MethodPost, Path: "/api/copilot-sets/{id}/reset-progress",
		Summary: "重置 Copilot 作业集进度", Role: config.RoleAdmin, Safety: "admin", Idempotency: "idempotent",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, a.handleCopilotSetResetProgress); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "copilots-import", Method: http.MethodPost, Path: "/api/copilots/import",
		Summary: "导入本地 Copilot 作业文件", Role: config.RoleAdmin, Safety: "admin", Idempotency: "none",
		DefaultStatus: http.StatusOK,
		Errors:        []int{http.StatusBadRequest, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, a.handleCopilotImport); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "infrast-schedules-list", Method: http.MethodGet, Path: "/api/infrast/schedules",
		Summary: "列出基建排班文件", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusInternalServerError},
	}, a.handleInfrastSchedulesList); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "infrast-schedules-get", Method: http.MethodGet, Path: "/api/infrast/schedules/{name}",
		Summary: "读取基建排班文件", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusInternalServerError},
	}, a.handleInfrastScheduleGet); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "infrast-schedules-put", Method: http.MethodPut, Path: "/api/infrast/schedules/{name}",
		Summary: "保存基建排班文件", Role: config.RoleAdmin, Safety: "admin", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, a.handleInfrastSchedulePut); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "notifications-get", Method: http.MethodGet, Path: "/api/notifications",
		Summary: "读取通知渠道配置", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusInternalServerError},
	}, a.handleNotificationsGet); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "notifications-put", Method: http.MethodPut, Path: "/api/notifications",
		Summary: "保存通知渠道配置", Role: config.RoleAdmin, Safety: "admin", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusConflict, http.StatusUnprocessableEntity},
	}, a.handleNotificationsPut); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "notifications-test", Method: http.MethodPost, Path: "/api/notifications/test",
		Summary: "发送通知渠道测试消息", Role: config.RoleAdmin, Safety: "admin", Idempotency: "none",
		Errors: []int{http.StatusBadRequest, http.StatusUnprocessableEntity, http.StatusBadGateway},
	}, a.handleNotificationsTest); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "maintenance-diagnostics-get", Method: http.MethodGet, Path: "/api/maintenance/diagnostics",
		Summary: "读取维护任务与激活版本诊断", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		Errors: []int{http.StatusInternalServerError},
	}, a.handleMaintenanceDiagnostics); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "maintenance-core-update", Method: http.MethodPost, Path: "/api/maintenance/core-update",
		Summary: "触发 MaaCore 在线更新维护任务", Role: config.RoleAdmin, Safety: "admin", Idempotency: "none",
		DefaultStatus: http.StatusAccepted,
		Errors:        []int{http.StatusBadRequest, http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, a.handleMaintenanceCoreUpdate); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "maintenance-resource-update", Method: http.MethodPost, Path: "/api/maintenance/resource-update",
		Summary: "触发 MAA 资源在线更新维护任务", Role: config.RoleAdmin, Safety: "admin", Idempotency: "none",
		DefaultStatus: http.StatusAccepted,
		Errors:        []int{http.StatusBadRequest, http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, a.handleMaintenanceResourceUpdate); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "maintenance-update-check", Method: http.MethodPost, Path: "/api/maintenance/check-update",
		Summary: "检查 MaaCore 与游戏资源更新", Role: config.RoleRead, Safety: "read", Idempotency: "none",
		DefaultStatus: http.StatusOK,
	}, a.handleMaintenanceCheckUpdate); err != nil {
		return err
	}
	if err := registerOp(a, operationConfig{
		OperationID: "maintenance-update-cancel", Method: http.MethodPost, Path: "/api/maintenance/cancel",
		Summary: "取消进行中的维护任务", Role: config.RoleAdmin, Safety: "admin", Idempotency: "idempotent",
		DefaultStatus: http.StatusAccepted,
		Errors:        []int{http.StatusConflict},
	}, a.handleMaintenanceCancel); err != nil {
		return err
	}
	return nil
}
