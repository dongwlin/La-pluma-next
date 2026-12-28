package usecase

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

const (
	DeviceStateUnknown = "unknown"
	DeviceStateIdle    = "idle"
)

type DeviceCoreView struct {
	Available bool   `json:"available"`
	Version   string `json:"version,omitempty"`
	Connected bool   `json:"connected"`
	Poisoned  bool   `json:"poisoned"`
}

type DeviceErrorView struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type DeviceView struct {
	DeviceKey    string           `json:"deviceKey"`
	State        string           `json:"state"`
	Address      string           `json:"address"`
	ADBPath      string           `json:"adbPath"`
	Config       string           `json:"config"`
	ClientType   string           `json:"clientType"`
	Connected    bool             `json:"connected"`
	Core         DeviceCoreView   `json:"core"`
	ReconciledAt *string          `json:"reconciledAt,omitempty"`
	LastError    *DeviceErrorView `json:"lastError,omitempty"`
}

type DeviceService struct {
	core      CorePort
	probe     DeviceProbePort
	resolver  ADBPathResolver
	runtime   DeviceRuntimePort
	profiles  ProfileRepository
	clock     clock.Clock
	logger    *slog.Logger
	defaults  profile.Connection
	interrupt ActiveRunInterrupter
	readyHook func()

	mu           sync.Mutex
	state        string
	address      string
	adbPath      string
	config       string
	clientType   string
	deviceKey    string
	profileID    string
	reconciledAt *int64
	lastError    *DeviceErrorView
	coreState    CoreState
	started      bool
	maintenance  bool
	autoMu       sync.Mutex
	autoRunning  bool
}

func NewDeviceService(core CorePort, probe DeviceProbePort, profiles ProfileRepository, c clock.Clock, logger *slog.Logger, defaults profile.Connection) *DeviceService {
	resolver, _ := probe.(ADBPathResolver)
	return &DeviceService{
		core: core, probe: probe, resolver: resolver, profiles: profiles, clock: c, logger: logger,
		defaults: defaults, state: DeviceStateUnknown, coreState: core.State(),
	}
}

func (s *DeviceService) SetInterrupter(interrupter ActiveRunInterrupter) {
	s.mu.Lock()
	s.interrupt = interrupter
	s.mu.Unlock()
}

func (s *DeviceService) SetRuntime(runtime DeviceRuntimePort) {
	s.mu.Lock()
	s.runtime = runtime
	s.mu.Unlock()
}

func (s *DeviceService) SetReadyHook(hook func()) {
	s.mu.Lock()
	s.readyHook = hook
	s.mu.Unlock()
}

func (s *DeviceService) notifyReady() {
	s.mu.Lock()
	hook := s.readyHook
	s.mu.Unlock()
	if hook != nil {
		hook()
	}
}

func (s *DeviceService) Start(ctx context.Context) {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.started = true
	s.mu.Unlock()
	go func() {
		faults := s.core.Faults()
		for {
			select {
			case <-ctx.Done():
				return
			case item, ok := <-faults:
				if !ok {
					return
				}
				s.handleCoreFault(item)
			}
		}
	}()
}

func (s *DeviceService) handleCoreFault(item CoreFault) {
	message := strings.TrimSpace(item.Error)
	if len(message) > 256 {
		message = message[:256]
	}
	code := "execution.core_fault"
	if item.Reason == "session_fault" {
		code = "execution.core_fault"
	}
	s.mu.Lock()
	s.state = DeviceStateUnknown
	s.lastError = &DeviceErrorView{Code: code, Message: message}
	s.coreState.Available = false
	s.coreState.Poisoned = true
	s.coreState.Connected = false
	interrupter := s.interrupt
	address := s.address
	s.mu.Unlock()
	if s.logger != nil {
		s.logger.Warn("core session fault; device marked unknown", "address", address)
	}
	if interrupter != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		interrupter.InterruptActive(ctx, "engine_poisoned", message)
	}
}

func (s *DeviceService) Reconciled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state == DeviceStateIdle && !s.maintenance
}

func (s *DeviceService) BeginMaintenance() {
	s.mu.Lock()
	s.maintenance = true
	s.state = DeviceStateUnknown
	s.reconciledAt = nil
	s.mu.Unlock()
}

func (s *DeviceService) EndMaintenance(ctx context.Context) {
	s.mu.Lock()
	s.maintenance = false
	s.mu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	s.StartAutoReconcile(ctx)
}

func (s *DeviceService) profileFor(ctx context.Context, profileID string, required bool) (*profile.Profile, *fault.Error) {
	if strings.TrimSpace(profileID) == "" {
		active, err := s.profiles.ActiveProfile(ctx)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				if !required {
					return nil, nil
				}
				return nil, fault.BadRequest("validation.invalid_argument", "缺少执行配置", "未设置激活配置")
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

func effectiveProfile(item *profile.Profile, defaults profile.Connection) (profile.Connection, map[string]any) {
	options := map[string]any{}
	if item == nil {
		return resolvePresetConnection(defaults, defaults), options
	}
	if item.InstanceOptions != nil {
		options = item.InstanceOptions
	}
	return resolvePresetConnection(item.Connection, defaults), options
}

func fillConnectionDefaults(conn profile.Connection, defaults profile.Connection) profile.Connection {
	if strings.TrimSpace(conn.ADBPath) == "" {
		conn.ADBPath = defaults.ADBPath
	}
	if strings.TrimSpace(conn.Address) == "" {
		conn.Address = defaults.Address
	}
	if strings.TrimSpace(conn.Config) == "" {
		conn.Config = defaults.Config
	}
	if strings.TrimSpace(conn.ClientType) == "" {
		conn.ClientType = defaults.ClientType
	}
	if strings.TrimSpace(conn.ClientType) == "" {
		conn.ClientType = "Official"
	}
	return conn
}

func (s *DeviceService) resolveADBConnection(conn profile.Connection) (profile.Connection, error) {
	preset := profile.RuntimePreset(conn.Preset)
	if preset == profile.PresetPlayCover {
		conn.ADBPath = ""
		return conn, nil
	}
	value := strings.TrimSpace(conn.ADBPath)
	if value == "" && preset == profile.PresetWaydroid {
		value = "adb"
	}
	if value == "" {
		return conn, errors.New("adb path is required")
	}
	if s.resolver == nil {
		conn.ADBPath = value
		return conn, nil
	}
	resolved, err := s.resolver.ResolveADBPath(value)
	if err != nil {
		return conn, err
	}
	conn.ADBPath = resolved
	return conn, nil
}

func coreConnectionFor(conn profile.Connection, options map[string]any) CoreConnection {
	adbPath := conn.ADBPath
	preset := profile.RuntimePreset(conn.Preset)
	if preset == profile.PresetPlayCover {
		adbPath = ""
	}
	return CoreConnection{
		ADBPath: adbPath, Address: conn.Address, Config: conn.Config,
		Preset: preset, ClientType: conn.ClientType, InstanceOptions: options,
	}
}

func (s *DeviceService) buildView(conn profile.Connection, state, deviceKey string, reconciledAt int64, lastError *DeviceErrorView, coreState CoreState) DeviceView {
	view := DeviceView{
		DeviceKey: deviceKey, State: state,
		Address: conn.Address, ADBPath: conn.ADBPath, Config: conn.Config, ClientType: conn.ClientType,
		Connected: coreState.Connected,
		Core: DeviceCoreView{
			Available: coreState.Available, Version: coreState.Version,
			Connected: coreState.Connected, Poisoned: coreState.Poisoned,
		},
		LastError: lastError,
	}
	if deviceKey == "" {
		view.DeviceKey = connectionDeviceKey(conn, s.defaults)
	}
	if reconciledAt > 0 {
		text := isoMillis(reconciledAt)
		view.ReconciledAt = &text
	}
	return view
}

func (s *DeviceService) View(ctx context.Context) (DeviceView, *fault.Error) {
	item, profileErr := s.profileFor(ctx, "", false)
	if profileErr != nil {
		return DeviceView{}, profileErr
	}
	conn, _ := effectiveProfile(item, s.defaults)
	s.mu.Lock()
	state := s.state
	deviceKey := s.deviceKey
	if deviceKey == "" {
		deviceKey = connectionDeviceKey(conn, s.defaults)
	}
	var reconciled int64
	if s.reconciledAt != nil {
		reconciled = *s.reconciledAt
	}
	var lastErr *DeviceErrorView
	if s.lastError != nil {
		copied := *s.lastError
		lastErr = &copied
	}
	s.mu.Unlock()
	currentCore := s.core.State()
	s.mu.Lock()
	s.coreState = currentCore
	s.mu.Unlock()
	return s.buildView(conn, state, deviceKey, reconciled, lastErr, currentCore), nil
}

func (s *RunService) rawConnectionFor(ctx context.Context, snapshot RunInputSnapshot, targetProfileID string) (profile.Connection, map[string]any) {
	if snapshot.PlanID == "" && snapshot.Connection != nil {
		return *snapshot.Connection, snapshot.InstanceOptions
	}
	if strings.TrimSpace(targetProfileID) == "" {
		targetProfileID = snapshot.ProfileID
	}
	for _, profileItem := range snapshot.Profiles {
		if profileItem.ProfileID == targetProfileID && profileItem.Connection != nil {
			return *profileItem.Connection, profileItem.InstanceOptions
		}
	}
	if targetProfileID != "" && s.profiles != nil {
		if item, err := s.profiles.GetProfile(ctx, targetProfileID); err == nil && item != nil {
			return item.Connection, item.InstanceOptions
		}
	}
	if snapshot.Connection != nil {
		return *snapshot.Connection, snapshot.InstanceOptions
	}
	return profile.Connection{}, snapshot.InstanceOptions
}

func (s *RunService) connectionForProfile(ctx context.Context, snapshot RunInputSnapshot, targetProfileID string) CoreConnection {
	conn, options := s.rawConnectionFor(ctx, snapshot, targetProfileID)
	resolved := resolvePresetConnection(conn, s.defaults)
	return coreConnectionFor(resolved, options)
}
