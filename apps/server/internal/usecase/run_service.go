package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/task"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

type queueEntry struct {
	runID    string
	admitSeq int64
}

type RunCompletionHook func(ctx context.Context, snapshot RunInputSnapshot, steps []run.Step, state run.State) error

type runHandle struct {
	stopCh chan string
	modeMu sync.Mutex
	mode   string
}

func newRunHandle() *runHandle {
	return &runHandle{stopCh: make(chan string, 4)}
}

func (h *runHandle) notify(mode string) {
	if mode == "" {
		return
	}
	h.modeMu.Lock()
	h.mode = mode
	h.modeMu.Unlock()
	select {
	case h.stopCh <- mode:
	default:
		select {
		case <-h.stopCh:
		default:
		}
		select {
		case h.stopCh <- mode:
		default:
		}
	}
}

func (h *runHandle) getMode() string {
	h.modeMu.Lock()
	defer h.modeMu.Unlock()
	return h.mode
}

type RunService struct {
	repo     RunRepository
	profiles ProfileRepository
	core     CorePort
	runtime  DeviceRuntimePort
	adb      ADBPathResolver
	defaults profile.Connection
	clock    clock.Clock
	logger   *slog.Logger
	logs     *LogsService
	settings SettingsRepository
	params   TaskParamResolver
	data     *DataService
	dataDir  string
	progress CopilotProgressRepository
	notifier NotificationSender

	mu          sync.Mutex
	queue       []queueEntry
	admitSeq    int64
	wake        chan struct{}
	closed      bool
	draining    bool
	maintenance bool
	executing   int
	ctx         context.Context
	cancel      context.CancelFunc
	wg          sync.WaitGroup
	started     bool

	handleMu sync.Mutex
	handles  map[string]*runHandle

	evalMu   sync.Mutex
	waiter   *coreWaiter
	waiterID string
	waiterAt int

	createMu sync.Mutex

	completionHook RunCompletionHook

	notifyMu     sync.Mutex
	notifiedRuns map[string]struct{}
	notifyOrder  []string
}

func NewRunService(repo RunRepository, profiles ProfileRepository, settings SettingsRepository, core CorePort, c clock.Clock, logger *slog.Logger, logs *LogsService) *RunService {
	return &RunService{
		repo: repo, profiles: profiles, settings: settings, core: core, clock: c, logger: logger, logs: logs,
		wake: make(chan struct{}, 1), handles: map[string]*runHandle{},
	}
}

func (s *RunService) storeSetting(ctx context.Context, namespace string) (SettingRecord, bool, error) {
	if s.settings == nil {
		return SettingRecord{}, false, nil
	}
	return s.settings.GetSetting(ctx, namespace)
}

func (s *RunService) saveSetting(ctx context.Context, namespace string, document json.RawMessage) (SettingRecord, error) {
	if s.settings == nil {
		return SettingRecord{}, nil
	}
	now := clock.NowMillis(s.clock)
	return s.settings.PutSetting(ctx, namespace, document, nil, now)
}

func (s *RunService) SetTaskParamResolver(resolver TaskParamResolver) {
	s.params = resolver
}

func (s *RunService) SetADBPathResolver(resolver ADBPathResolver) {
	s.adb = resolver
}

func (s *RunService) SetDataService(data *DataService) {
	s.data = data
}

func (s *RunService) SetCopilotProgress(progress CopilotProgressRepository) {
	s.progress = progress
}

func (s *RunService) SetCompletionHook(hook RunCompletionHook) {
	s.completionHook = hook
}

func (s *RunService) Start(ctx context.Context) {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.started = true
	s.ctx, s.cancel = context.WithCancel(ctx)
	s.wg.Add(2)
	s.mu.Unlock()
	go s.worker()
	go s.coreEventPump(s.ctx)
}

func (s *RunService) Close(ctx context.Context) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	cancel := s.cancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	waitDone := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(waitDone)
	}()
	select {
	case <-waitDone:
	case <-ctx.Done():
	}
}

func (s *RunService) RecoverStartup(ctx context.Context) ([]RecoveredRun, *fault.Error) {
	now := clock.NowMillis(s.clock)
	recovered, err := s.repo.RecoverInterrupted(ctx, now)
	if err != nil {
		return nil, fault.Internal("恢复未终态 Run 失败")
	}
	if s.logger != nil && len(recovered) > 0 {
		s.logger.Warn("recovered unfinished runs as interrupted", "count", len(recovered))
	}
	if len(recovered) > 0 && s.notifierPort() != nil {
		info := &run.ErrorInfo{Code: "execution.interrupted", Message: "服务重启前执行尚未结束，已标记为中断且不会自动续跑", Retryable: false}
		for _, recoveredItem := range recovered {
			item, getErr := s.repo.GetRun(ctx, recoveredItem.ID)
			if getErr != nil {
				continue
			}
			s.dispatchStoredRunNotification(*item, run.StateInterrupted, info, clock.NowMillis(s.clock))
		}
	}
	return recovered, nil
}

func (s *RunService) enqueue(runID string) {
	s.mu.Lock()
	s.admitSeq++
	s.queue = append(s.queue, queueEntry{runID: runID, admitSeq: s.admitSeq})
	s.mu.Unlock()
	s.notify()
}

func (s *RunService) notify() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *RunService) BeginMaintenance(ctx context.Context) (func(), error) {
	s.createMu.Lock()
	s.mu.Lock()
	s.maintenance = true
	s.mu.Unlock()
	s.createMu.Unlock()
	release := func() {
		s.mu.Lock()
		s.maintenance = false
		s.mu.Unlock()
		s.notify()
	}
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		s.mu.Lock()
		executing := s.executing
		s.mu.Unlock()
		if executing == 0 {
			return release, nil
		}
		select {
		case <-ctx.Done():
			release()
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}

func (s *RunService) registerHandle(runID string) *runHandle {
	handle := newRunHandle()
	s.handleMu.Lock()
	s.handles[runID] = handle
	s.handleMu.Unlock()
	return handle
}

func (s *RunService) unregisterHandle(runID string, handle *runHandle) {
	s.handleMu.Lock()
	if current, ok := s.handles[runID]; ok && current == handle {
		delete(s.handles, runID)
	}
	s.handleMu.Unlock()
}

func (s *RunService) signalStop(runID, mode string) {
	s.handleMu.Lock()
	handle := s.handles[runID]
	s.handleMu.Unlock()
	if handle != nil {
		handle.notify(mode)
	}
}

func deriveDeviceKey(address string) string {
	normalized := strings.ToLower(strings.TrimSpace(address))
	if normalized == "" {
		return ""
	}
	var builder strings.Builder
	previousDash := false
	for _, ch := range normalized {
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') {
			builder.WriteRune(ch)
			previousDash = false
		} else if !previousDash {
			builder.WriteByte('-')
			previousDash = true
		}
	}
	readable := strings.Trim(builder.String(), "-")
	if len(readable) > 48 {
		readable = readable[:48]
	}
	if readable == "" {
		readable = "device"
	}
	sum := sha256.Sum256([]byte(normalized))
	return readable + "-" + hex.EncodeToString(sum[:])[:12]
}

func idempotencyScope(parts ...string) string {
	return strings.Join(parts, "\x1f")
}

func (s *RunService) resolveProfile(ctx context.Context, profileID string) (*profile.Profile, *fault.Error) {
	if strings.TrimSpace(profileID) == "" {
		active, err := s.profiles.ActiveProfile(ctx)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return nil, fault.BadRequest("validation.invalid_argument", "缺少执行配置", "profileId 省略时需要有激活配置")
			}
			return nil, fault.Internal("读取执行配置失败")
		}
		return active, nil
	}
	normalized, idErr := profile.NormalizeID(profileID)
	if idErr != nil {
		return nil, fault.BadRequest("validation.invalid_argument", "配置 id 不合法", "profileId 必须是 UUIDv4")
	}
	item, err := s.profiles.GetProfile(ctx, normalized)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, fault.NotFound("profile.not_found", "配置不存在", "未找到指定执行配置")
		}
		return nil, fault.Internal("读取执行配置失败")
	}
	return item, nil
}

func prefixParamError(err *fault.Error, prefix string) *fault.Error {
	if err == nil {
		return nil
	}
	copied := *err
	copied.Errors = make([]fault.FieldError, 0, len(err.Errors))
	for _, field := range err.Errors {
		field.Pointer = prefix + field.Pointer
		copied.Errors = append(copied.Errors, field)
	}
	return &copied
}

func parseNormalizedParams(raw json.RawMessage) map[string]any {
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil
	}
	return result
}

func numericParam(params map[string]any, key string) int {
	value, exists := params[key]
	if !exists {
		return 0
	}
	switch typed := value.(type) {
	case float64:
		return int(typed)
	case json.Number:
		n, _ := typed.Int64()
		return int(n)
	}
	return 0
}

func (s *RunService) compileSteps(steps []StepInput, clientType string, allowResourceConsumption bool, role string) ([]RunStepSnapshot, int, int, *fault.Error) {
	if len(steps) < 1 || len(steps) > 32 {
		return nil, 0, 0, fault.Validation("/steps", "validation.invalid_argument", "steps 必须包含 1 至 32 项")
	}
	compiled := make([]RunStepSnapshot, 0, len(steps))
	totalMedicine := 0
	totalStone := 0
	for index, step := range steps {
		stepType := strings.TrimSpace(step.Type)
		if err := task.ValidateType(stepType); err != nil {
			return nil, 0, 0, fault.Validation("/steps/"+itoa(index)+"/type", "validation.invalid_argument", "任务类型不受支持")
		}
		if task.Type(stepType) == task.PseudoUserDataUpdate || task.Type(stepType) == task.PseudoDepotMaintain {
			return nil, 0, 0, fault.Validation("/steps/"+itoa(index)+"/type", "validation.invalid_argument", "伪任务不能直接提交到 /runs")
		}
		params := step.Params
		if len(strings.TrimSpace(string(params))) == 0 {
			params = json.RawMessage("{}")
		}
		compiledSteps, compileErr := CompileTaskSteps(stepType, params, clientType)
		if compileErr != nil {
			return nil, 0, 0, prefixParamError(compileErr, "/steps/"+itoa(index))
		}
		for _, normalizedStep := range compiledSteps {
			if stepType == string(task.TypeFight) {
				parsed := parseNormalizedParams(normalizedStep.Params)
				medicine := numericParam(parsed, "medicine")
				stone := numericParam(parsed, "stone")
				if medicine > 0 || stone > 0 {
					if !allowResourceConsumption {
						pointer := "/steps/" + itoa(index) + "/params/medicine"
						if stone > 0 {
							pointer = "/steps/" + itoa(index) + "/params/stone"
						}
						return nil, 0, 0, fault.Validation(pointer, "validation.resource_consumption_required", "消耗理智药或源石需要显式 allowResourceConsumption:true")
					}
					if role != string("admin") {
						return nil, 0, 0, fault.Forbidden("auth.forbidden", "权限不足", "资源消耗需要 admin token")
					}
					totalMedicine += medicine
					totalStone += stone
				}
			}
			compiled = append(compiled, RunStepSnapshot{
				Name: step.Name, Type: stepType, Params: normalizedStep.Params, Required: true,
				Smart: normalizedStep.Smart, Pinned: normalizedStep.Pinned, TrainingOperators: normalizedStep.TrainingOperators,
			})
		}
	}
	return compiled, totalMedicine, totalStone, nil
}

func itoa(value int) string {
	return formatInt(value)
}

func formatInt(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	var buf [20]byte
	i := len(buf)
	for value > 0 {
		i--
		buf[i] = byte('0' + value%10)
		value /= 10
	}
	if negative {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func (s *RunService) CreateRun(ctx context.Context, input CreateRunInput) (CreateRunResult, *fault.Error) {
	if !idempotencyKeyPattern.MatchString(input.IdempotencyKey) {
		return CreateRunResult{}, fault.BadRequest("validation.invalid_argument", "幂等键不合法", "Idempotency-Key 必须为 1 至 128 位的可见标识")
	}
	activeProfile, profileErr := s.resolveProfile(ctx, input.ProfileID)
	if profileErr != nil {
		return CreateRunResult{}, profileErr
	}
	clientType := activeProfile.Connection.ClientTypeOrDefault("Official")
	if input.OnFailure == "" {
		input.OnFailure = "stop"
	}
	if input.OnFailure != "stop" && input.OnFailure != "continue" {
		return CreateRunResult{}, fault.Validation("/onFailure", "validation.invalid_argument", "onFailure 必须是 stop 或 continue")
	}
	compiled, medicine, stone, compileErr := s.compileSteps(input.Steps, clientType, input.AllowResourceConsumption, input.TokenRole)
	if compileErr != nil {
		return CreateRunResult{}, compileErr
	}
	progressContext, progressErr := normalizeCopilotProgressContext(input.CopilotProgress, len(compiled))
	if progressErr != nil {
		return CreateRunResult{}, progressErr
	}
	if input.DryRun {
		steps := make([]PlanPreviewStep, 0, len(compiled))
		for _, step := range compiled {
			steps = append(steps, PlanPreviewStep{Name: step.Name, Type: step.Type, Params: step.Params})
		}
		preview := &PlanPreview{
			Steps: steps, Warnings: []PlanPreviewWarning{},
			Requirements: PlanPreviewRequirements{
				ConsumesResources: medicine > 0 || stone > 0, Medicine: medicine, Stone: stone,
			},
		}
		return CreateRunResult{Preview: preview}, nil
	}
	deviceKey := connectionDeviceKey(activeProfile.Connection, s.defaults)
	if deviceKey == "" {
		deviceKey = "unknown-device"
	}
	connectionSnapshot := activeProfile.Connection
	optionsSnapshot := activeProfile.InstanceOptions
	snapshot := RunInputSnapshot{
		ProfileID: activeProfile.ID, ProfileName: activeProfile.Name,
		Steps: compiled, OnFailure: input.OnFailure,
		PauseAfterEach: input.PauseAfterEach, AllowResourceConsumption: input.AllowResourceConsumption,
		Connection: &connectionSnapshot, InstanceOptions: optionsSnapshot,
		CopilotProgress: progressContext,
	}
	profileID := activeProfile.ID
	result, createErr := s.createFromSnapshot(ctx, createParams{
		tokenID: input.TokenID, idempotencyKey: input.IdempotencyKey,
		scope:     idempotencyScope(input.TokenID, "runs.create", activeProfile.ID),
		profileID: &profileID, planID: nil, deviceKey: deviceKey,
		operationID: run.OperationRunTask, snapshot: snapshot,
		trigger: map[string]any{"kind": "api", "tokenId": input.TokenID},
	})
	if createErr != nil {
		return CreateRunResult{}, createErr
	}
	if (medicine > 0 || stone > 0) && result.Run != nil {
		s.appendLog(ctx, logging.Record{
			Ts: clock.NowMillis(s.clock), Level: "warn", Source: "app", RunID: result.Run.ID,
			Msg: "resource consumption authorized", Fields: map[string]any{
				"profileId": activeProfile.ID, "medicine": medicine, "stone": stone, "tokenId": input.TokenID,
			},
		})
	}
	return result, nil
}
