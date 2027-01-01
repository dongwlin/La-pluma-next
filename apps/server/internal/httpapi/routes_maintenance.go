package httpapi

import (
	"net/http"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/config"
)

func registerMaintenanceOperations(a *API) error {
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
	if err := registerOp(a, operationConfig{
		OperationID: "maintenance-reference-refresh", Method: http.MethodPost, Path: "/api/maintenance/reference/refresh",
		Summary: "强制刷新参考数据缓存", Role: config.RoleAdmin, Safety: "admin", Idempotency: "none",
		DefaultStatus: http.StatusOK,
		Errors:        []int{http.StatusInternalServerError},
	}, a.handleMaintenanceReferenceRefresh); err != nil {
		return err
	}
	return nil
}
