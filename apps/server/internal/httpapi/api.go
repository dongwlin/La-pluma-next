package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"sync"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/config"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
	"github.com/go-chi/chi/v5"
)

type Dependencies struct {
	Config              config.Config
	RunService          *usecase.RunService
	ProfileService      *usecase.ProfileService
	PlanService         *usecase.PlanService
	DeviceService       *usecase.DeviceService
	ConfigService       *usecase.ConfigService
	LogsService         *usecase.LogsService
	AssetService        *usecase.AssetService
	DataService         *usecase.DataService
	TrainingService     *usecase.TrainingService
	CopilotService      *usecase.CopilotService
	InfrastService      *usecase.InfrastService
	NotificationService *usecase.NotificationService
	MaintenanceService  *usecase.MaintenanceService
	PreviewService      *usecase.PreviewService
	SignalingHandler    http.Handler
	TaskCatalog         *usecase.TaskCatalog
	Logger              *slog.Logger
	Build               string
	Readiness           func() bool
}

type API struct {
	handler  http.Handler
	huma     huma.API
	registry *routeRegistry
	deps     Dependencies
	opIDs    map[string]struct{}
	opCount  int
	webOnce  sync.Once
	web      *webBundle
}

func New(deps Dependencies) (*API, error) {
	installProblemFactory()
	router := chi.NewRouter()
	registry := &routeRegistry{}
	instance := &API{registry: registry, deps: deps, opIDs: map[string]struct{}{}}

	router.Use(requestIDMiddleware)
	router.Use(accessLogMiddleware(deps.Logger))
	router.Use(recoverMiddleware(deps.Logger))
	router.Use(securityHeadersMiddleware)
	router.Use(corsMiddleware(deps.Config.CORSOrigins))
	router.Use(hostBoundaryMiddleware(deps.Config))
	router.Use(signalingGuardMiddleware(deps.Config))
	router.Use(authMiddleware(deps.Config, registry))
	router.Use(rateLimitMiddleware(newRateLimiter(600, 10)))

	cfg := huma.DefaultConfig("La Pluma Next API", "1")
	cfg.Info.Description = "La Pluma Next control-plane API"
	cfg.OpenAPIPath = ""
	cfg.DocsPath = ""
	cfg.SchemasPath = ""
	cfg.CreateHooks = nil
	cfg.Transformers = []huma.Transformer{enrichProblem}
	api := humachi.New(router, cfg)
	instance.huma = api

	router.Get("/health", instance.healthHandler)
	router.Get("/readiness", instance.readinessHandler)
	router.Get("/api/openapi.json", instance.openapiHandler)
	router.Get("/game-assets/{kind}/{file}", instance.handleGameAsset)
	router.Post("/webrtc-signaling/api/login", instance.handleSignalingLogin)
	router.Get("/webrtc-signaling/connect_client", instance.handleSignalingConnect)
	registry.add(routeRule{Method: http.MethodGet, Path: "/api/openapi.json", Role: "", OperationID: "openapi-get"})
	registry.add(routeRule{Method: http.MethodPost, Path: "/webrtc-signaling/api/login", Role: config.RoleRead, OperationID: "preview-signaling-login"})

	router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeProblem(w, &Problem{
			Type: problemType("request.not_found"), Title: "资源不存在", Status: http.StatusNotFound,
			Detail: "端点不存在", Code: "request.not_found",
			RequestID: requestIDFromContext(r.Context()), Instance: r.URL.Path, Retryable: false,
		})
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeProblem(w, &Problem{
			Type: problemType("request.method_not_allowed"), Title: "方法不支持", Status: http.StatusMethodNotAllowed,
			Detail: "该路径不支持此 HTTP 方法", Code: "request.method_not_allowed",
			RequestID: requestIDFromContext(r.Context()), Instance: r.URL.Path, Retryable: false,
		})
	})

	if err := instance.registerOperations(); err != nil {
		return nil, err
	}
	router.Get("/*", instance.serveWeb)
	router.Head("/*", instance.serveWeb)
	if err := instance.selfCheck(router); err != nil {
		return nil, err
	}
	instance.handler = router
	return instance, nil
}

func (a *API) Handler() http.Handler {
	return a.handler
}

func (a *API) OpenAPI() *huma.OpenAPI {
	return a.huma.OpenAPI()
}

func (a *API) healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func (a *API) readinessHandler(w http.ResponseWriter, r *http.Request) {
	ready := true
	if a.deps.Readiness != nil {
		ready = a.deps.Readiness()
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if !ready {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"status":"not_ready"}`))
		return
	}
	_, _ = w.Write([]byte(`{"status":"ready"}`))
}

func (a *API) openapiHandler(w http.ResponseWriter, r *http.Request) {
	data, err := json.Marshal(a.huma.OpenAPI())
	if err != nil {
		writeProblem(w, &Problem{
			Type: problemType("internal"), Title: "内部错误", Status: http.StatusInternalServerError,
			Detail: "OpenAPI 生成失败", Code: "internal",
			RequestID: requestIDFromContext(r.Context()), Instance: r.URL.Path,
		})
		return
	}
	w.Header().Set("Content-Type", "application/openapi+json")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}

type operationConfig struct {
	OperationID         string
	Method              string
	Path                string
	Summary             string
	Role                config.Role
	Safety              string
	Idempotency         string
	DefaultStatus       int
	PredefinedResponses map[string]*huma.Response
	Errors              []int
}

func (a *API) makeOperation(cfg operationConfig) huma.Operation {
	extensions := map[string]any{
		"x-lpn-role":        string(cfg.Role),
		"x-lpn-safety":      cfg.Safety,
		"x-lpn-idempotency": cfg.Idempotency,
	}
	operation := huma.Operation{
		OperationID: cfg.OperationID, Method: cfg.Method, Path: cfg.Path, Summary: cfg.Summary,
		DefaultStatus: cfg.DefaultStatus, Extensions: extensions, Errors: cfg.Errors,
		Responses: cfg.PredefinedResponses,
	}
	return operation
}

func registerOp[I any, O any](a *API, cfg operationConfig, handler func(context.Context, *I) (*O, error)) error {
	if _, exists := a.opIDs[cfg.OperationID]; exists {
		return fmt.Errorf("duplicate operationId %q", cfg.OperationID)
	}
	if cfg.Method == "" || cfg.Path == "" || cfg.OperationID == "" {
		return fmt.Errorf("operation %q is incomplete", cfg.OperationID)
	}
	operation := a.makeOperation(cfg)
	huma.Register(a.huma, operation, handler)
	a.opIDs[cfg.OperationID] = struct{}{}
	a.opCount++
	a.registry.add(routeRule{Method: cfg.Method, Path: cfg.Path, Role: cfg.Role, OperationID: cfg.OperationID})
	return nil
}

func (a *API) responseSchema(value any, hint string) *huma.Schema {
	return a.huma.OpenAPI().Components.Schemas.Schema(reflect.TypeOf(value), true, hint)
}

func (a *API) predefinedResponse(statusDescription string, schema *huma.Schema) *huma.Response {
	return &huma.Response{
		Description: statusDescription,
		Content: map[string]*huma.MediaType{
			"application/json": {Schema: schema},
		},
	}
}

func (a *API) selfCheck(router chi.Router) error {
	seen := map[string]struct{}{}
	openAPICount := 0
	for path, item := range a.huma.OpenAPI().Paths {
		methods := []struct {
			method string
			op     *huma.Operation
		}{
			{http.MethodGet, item.Get}, {http.MethodPost, item.Post}, {http.MethodPut, item.Put},
			{http.MethodPatch, item.Patch}, {http.MethodDelete, item.Delete}, {http.MethodHead, item.Head},
			{http.MethodOptions, item.Options}, {http.MethodTrace, item.Trace},
		}
		for _, entry := range methods {
			if entry.op == nil {
				continue
			}
			openAPICount++
			if entry.op.OperationID == "" {
				return fmt.Errorf("operation missing operationId at %s %s", entry.method, path)
			}
			if _, dup := seen[entry.op.OperationID]; dup {
				return fmt.Errorf("duplicate operationId %q", entry.op.OperationID)
			}
			seen[entry.op.OperationID] = struct{}{}
			role, _ := entry.op.Extensions["x-lpn-role"].(string)
			switch role {
			case string(config.RoleAdmin), string(config.RoleExecute), string(config.RoleRead), "":
			default:
				return fmt.Errorf("operation %s has invalid role %q", entry.op.OperationID, role)
			}
		}
	}
	if openAPICount != a.opCount {
		return fmt.Errorf("OpenAPI operation count %d does not match registered count %d", openAPICount, a.opCount)
	}
	if len(seen) != a.opCount {
		return fmt.Errorf("operationId uniqueness check failed: %d unique of %d", len(seen), a.opCount)
	}
	chiRoutes := map[string]struct{}{}
	err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		key := method + " " + strings.TrimSuffix(route, "/")
		if route == "/" {
			key = method + " /"
		}
		chiRoutes[key] = struct{}{}
		return nil
	})
	if err != nil {
		return err
	}
	for _, rule := range a.registry.rules {
		key := rule.Method + " " + strings.TrimSuffix(rule.Path, "/")
		if _, exists := chiRoutes[key]; !exists {
			return fmt.Errorf("registered operation route missing from chi router: %s", key)
		}
	}
	return nil
}
