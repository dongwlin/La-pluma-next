package usecase

import (
	"context"
	"errors"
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

func (s *RunService) prepareExecutionConnection(ctx context.Context, connection CoreConnection) (CoreConnection, error) {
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
		if strings.TrimSpace(connection.ADBPath) == "" {
			connection.ADBPath = "adb"
		}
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
			Ts: clock.NowMillis(s.clock), Level: "warn", Source: "app", RunID: runID,
			StepIndex: &index, Msg: "device runtime stop failed", Fields: fields,
		})
	}
}
