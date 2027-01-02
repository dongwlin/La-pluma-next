package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/task"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

const (
	playCoverDefaultAddress = "127.0.0.1:1717"
	runtimeStopTimeout      = 15 * time.Second
)

func playCoverAddress(address string, defaults profile.Connection) string {
	trimmed := strings.TrimSpace(address)
	if trimmed == "" || strings.EqualFold(trimmed, strings.TrimSpace(defaults.Address)) || isGenericADBAddress(trimmed) {
		return playCoverDefaultAddress
	}
	return trimmed
}

func isGenericADBAddress(address string) bool {
	switch strings.ToLower(strings.TrimSpace(address)) {
	case "127.0.0.1:16384", "127.0.0.1:5555", "emulator-5554":
		return true
	default:
		return false
	}
}

func resolvePresetConnection(conn profile.Connection, defaults profile.Connection) profile.Connection {
	resolved := fillConnectionDefaults(conn, defaults)
	resolved.RuntimeStop = profile.NormalizeRuntimeStop(resolved.RuntimeStop)
	resolved.RuntimeStart = profile.NormalizeRuntimeStart(resolved.RuntimeStart)
	switch profile.RuntimePreset(resolved.Preset) {
	case profile.PresetWaydroid:
		resolved.Config = "Waydroid"
	case profile.PresetPlayCover:
		resolved.Address = playCoverAddress(conn.Address, defaults)
	}
	return resolved
}

func runtimeRequestFor(conn profile.Connection, defaults profile.Connection) DeviceRuntimeRequest {
	resolved := resolvePresetConnection(conn, defaults)
	return DeviceRuntimeRequest{
		Preset: profile.RuntimePreset(resolved.Preset), ClientType: resolved.ClientType,
		ADBPath: resolved.ADBPath, Address: resolved.Address,
	}
}

func connectionDeviceKey(conn profile.Connection, defaults profile.Connection) string {
	resolved := resolvePresetConnection(conn, defaults)
	if profile.RuntimePreset(resolved.Preset) == profile.PresetWaydroid {
		return deriveDeviceKey("waydroid")
	}
	return deriveDeviceKey(resolved.Address)
}

func (s *RunService) connectionDeviceKey(conn profile.Connection) string {
	return connectionDeviceKey(conn, s.defaults)
}

func (s *DeviceService) runtimeAdapter() DeviceRuntimePort {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runtime
}

func (s *DeviceService) ensureReconcileRuntime(ctx context.Context, conn profile.Connection, preset string) (profile.Connection, string, error) {
	if preset == "" {
		return conn, "", nil
	}
	status, ok := s.runtimeStatus(ctx, conn)
	if !ok || !status.Running {
		if profile.NormalizeRuntimeStart(conn.RuntimeStart) == profile.RuntimeStartAuto {
			runtime := s.runtimeAdapter()
			if runtime == nil {
				return conn, "设备运行时适配器不可用", errors.New("device runtime adapter is unavailable")
			}
			prepared, err := runtime.Prepare(ctx, runtimeRequestFor(conn, s.defaults))
			if err != nil {
				detail := "设备运行时启动失败"
				switch preset {
				case profile.PresetPlayCover:
					detail = "PlayCover 运行时启动失败"
				case profile.PresetWaydroid:
					detail = "Waydroid 运行时启动失败"
				}
				return conn, detail, err
			}
			status = prepared
			ok = true
		}
	}
	if preset == profile.PresetPlayCover {
		if !ok || !status.Running {
			return conn, "PlayCover 运行时未就绪", errors.New("PlayCover runtime is not ready")
		}
		if strings.TrimSpace(status.Address) != "" {
			conn.Address = status.Address
		}
		return conn, "", nil
	}
	if preset == profile.PresetWaydroid && ok && status.Running && strings.TrimSpace(status.Address) != "" {
		conn.Address = status.Address
	}
	return conn, "", nil
}

func (s *DeviceService) runtimeStatus(ctx context.Context, conn profile.Connection) (DeviceRuntimeStatus, bool) {
	preset := profile.RuntimePreset(conn.Preset)
	if preset == "" {
		return DeviceRuntimeStatus{}, false
	}
	s.mu.Lock()
	runtime := s.runtime
	s.mu.Unlock()
	if runtime == nil {
		return DeviceRuntimeStatus{}, false
	}
	status, err := runtime.Status(ctx, DeviceRuntimeRequest{
		Preset: preset, ClientType: conn.ClientType, ADBPath: conn.ADBPath, Address: conn.Address,
	})
	if err != nil {
		return DeviceRuntimeStatus{}, false
	}
	return status, true
}

func (s *RunService) SetDeviceRuntime(runtime DeviceRuntimePort) {
	s.runtime = runtime
}

func (s *RunService) SetConnectionDefaults(defaults profile.Connection) {
	s.defaults = defaults
}

func (s *RunService) resolveExecutionADBPath(value, preset string) (string, error) {
	preset = profile.RuntimePreset(preset)
	if preset == profile.PresetPlayCover {
		return "", nil
	}
	trimmed := strings.TrimSpace(value)
	if trimmed == "" && preset == profile.PresetWaydroid {
		trimmed = "adb"
	}
	if trimmed == "" {
		return "", fmt.Errorf("%w: adb path is required", errADBPathUnavailable)
	}
	if s.adb == nil {
		return trimmed, nil
	}
	resolved, err := s.adb.ResolveADBPath(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: %v", errADBPathUnavailable, err)
	}
	return resolved, nil
}

func (s *RunService) prepareExecutionConnection(ctx context.Context, connection CoreConnection) (CoreConnection, error) {
	adbPath, err := s.resolveExecutionADBPath(connection.ADBPath, connection.Preset)
	if err != nil {
		return connection, err
	}
	connection.ADBPath = adbPath
	if profile.RuntimePreset(connection.Preset) == "" {
		return connection, nil
	}
	if s.runtime == nil {
		return connection, errors.New("device runtime adapter is unavailable")
	}
	status, err := s.runtime.Prepare(ctx, DeviceRuntimeRequest{
		Preset: connection.Preset, ClientType: connection.ClientType,
		ADBPath: connection.ADBPath, Address: connection.Address,
	})
	if err != nil {
		return connection, err
	}
	switch profile.RuntimePreset(connection.Preset) {
	case profile.PresetWaydroid:
		connection.Preset = profile.PresetWaydroid
		connection.Config = "Waydroid"
		if strings.TrimSpace(status.Address) != "" {
			connection.Address = status.Address
		}
	case profile.PresetPlayCover:
		connection.Preset = profile.PresetPlayCover
		connection.ADBPath = ""
		if strings.TrimSpace(status.Address) != "" {
			connection.Address = status.Address
		}
	}
	return connection, nil
}

func (s *RunService) stopRuntimeAfterCloseDown(ctx context.Context, runID string, snapshot RunInputSnapshot, step run.Step) {
	if step.Type != string(task.TypeCloseDown) {
		return
	}
	raw, _ := s.rawConnectionFor(ctx, snapshot, step.ProfileID)
	resolved := resolvePresetConnection(raw, s.defaults)
	if resolved.RuntimeStop != profile.RuntimeStopOnCloseDown {
		return
	}
	preset := profile.RuntimePreset(resolved.Preset)
	if preset == "" || s.runtime == nil {
		return
	}
	request := runtimeRequestFor(raw, s.defaults)
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), runtimeStopTimeout)
	defer cancel()
	if err := s.runtime.Stop(stopCtx, request); err != nil {
		if s.logger != nil {
			s.logger.Warn("device runtime stop failed", "runId", runID, "profileId", step.ProfileID, "preset", preset, "error", err.Error())
		}
		fields := map[string]any{"preset": preset, "error": err.Error()}
		if step.ProfileID != "" {
			fields["profileId"] = step.ProfileID
		}
		index := step.Index
		s.appendLog(ctx, logging.Record{
			Ts: clock.NowMillis(s.clock), Level: "warn", Visibility: logging.VisibilityUser,
			Source: "system", Kind: "connection", Tone: logging.ToneWarn, RunID: runID,
			StepIndex: &index, Summary: "停止设备运行时失败", Data: fields, Raw: err.Error(),
		})
	}
}
