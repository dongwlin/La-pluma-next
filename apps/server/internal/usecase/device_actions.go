package usecase

import (
	"context"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

func (s *DeviceService) StartAutoReconcile(ctx context.Context) {
	s.autoMu.Lock()
	if s.autoRunning {
		s.autoMu.Unlock()
		return
	}
	s.autoRunning = true
	s.autoMu.Unlock()
	go func() {
		defer func() {
			s.autoMu.Lock()
			s.autoRunning = false
			s.autoMu.Unlock()
		}()
		for {
			if s.Reconciled() {
				return
			}
			if _, itemErr := s.reconcile(ctx, "", nil, true); itemErr == nil {
				return
			}
			if ctx.Err() != nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
		}
	}()
}

func (s *DeviceService) Reconcile(ctx context.Context, profileID string, confirm *bool) (DeviceView, *fault.Error) {
	return s.reconcile(ctx, profileID, confirm, false)
}

func (s *DeviceService) reconcile(ctx context.Context, profileID string, confirm *bool, quiet bool) (DeviceView, *fault.Error) {
	s.mu.Lock()
	maintenance := s.maintenance
	s.mu.Unlock()
	if maintenance {
		return DeviceView{}, fault.Unavailable("device.maintenance", "设备维护中", "组件更新期间暂不可对账")
	}
	if confirm != nil && !*confirm {
		return DeviceView{}, fault.Validation("/confirm", "validation.invalid_argument", "设备对账需要用户确认")
	}
	item, profileErr := s.profileFor(ctx, profileID, strings.TrimSpace(profileID) != "")
	if profileErr != nil {
		return DeviceView{}, profileErr
	}
	conn, _ := effectiveProfile(item, s.defaults)
	preset := profile.RuntimePreset(conn.Preset)
	if preset != profile.PresetPlayCover {
		resolved, resolveErr := s.resolveADBConnection(conn)
		if resolveErr != nil {
			s.recordLastError("device.reconcile_failed", "ADB 可执行文件路径不可用")
			if !quiet && s.logger != nil {
				s.logger.Warn("device reconcile adb path resolution failed", "error", resolveErr.Error())
			}
			return DeviceView{}, fault.Unavailable("device.reconcile_failed", "设备对账失败", "ADB 可执行文件不存在或不可执行")
		}
		conn = resolved
	}
	conn, runtimeDetail, runtimeErr := s.ensureReconcileRuntime(ctx, conn, preset)
	if runtimeErr != nil {
		s.recordLastError("device.reconcile_failed", runtimeDetail)
		if !quiet && s.logger != nil {
			s.logger.Warn("device reconcile runtime failed", "preset", preset, "address", conn.Address, "error", runtimeErr.Error())
		}
		return DeviceView{}, fault.Unavailable("device.reconcile_failed", "设备对账失败", runtimeDetail)
	}
	if preset != profile.PresetPlayCover {
		probe, probeErr := s.probe.Probe(ctx, conn.ADBPath, conn.Address)
		if probeErr != nil || probe.State != "device" {
			s.recordLastError("device.reconcile_failed", "ADB 探活未发现可执行设备")
			if !quiet && s.logger != nil {
				s.logger.Warn("device reconcile probe failed", "state", probe.State, "address", conn.Address)
			}
			return DeviceView{}, fault.Unavailable("device.reconcile_failed", "设备对账失败", "ADB 探活未发现可执行设备")
		}
		if _, shotErr := s.probe.Screenshot(ctx, conn.ADBPath, conn.Address); shotErr != nil {
			s.recordLastError("device.reconcile_failed", "设备截图失败")
			if !quiet && s.logger != nil {
				s.logger.Warn("device reconcile screenshot failed", "state", probe.State, "address", conn.Address)
			}
			return DeviceView{}, fault.Unavailable("device.reconcile_failed", "设备对账失败", "设备截图失败")
		}
	}
	now := clock.NowMillis(s.clock)
	deviceKey := connectionDeviceKey(conn, s.defaults)
	s.mu.Lock()
	s.address = conn.Address
	s.adbPath = conn.ADBPath
	s.config = conn.Config
	s.clientType = conn.ClientType
	s.deviceKey = deviceKey
	if item != nil {
		s.profileID = item.ID
	}
	s.state = DeviceStateIdle
	s.reconciledAt = &now
	s.lastError = nil
	cachedCore := s.coreState
	s.mu.Unlock()
	if s.logger != nil {
		s.logger.Info("device reconciled", "deviceKey", deviceKey, "address", conn.Address)
	}
	s.notifyReady()
	return s.buildView(conn, DeviceStateIdle, deviceKey, now, nil, cachedCore), nil
}

func (s *DeviceService) recordLastError(code, message string) {
	s.mu.Lock()
	s.lastError = &DeviceErrorView{Code: code, Message: message}
	s.mu.Unlock()
}

func (s *DeviceService) Connect(ctx context.Context, profileID string) (DeviceView, *fault.Error) {
	s.mu.Lock()
	maintenance := s.maintenance
	s.mu.Unlock()
	if maintenance {
		return DeviceView{}, fault.Unavailable("device.maintenance", "设备维护中", "组件更新期间暂不可连接")
	}
	item, profileErr := s.profileFor(ctx, profileID, strings.TrimSpace(profileID) != "")
	if profileErr != nil {
		return DeviceView{}, profileErr
	}
	conn, options := effectiveProfile(item, s.defaults)
	if status, ok := s.runtimeStatus(ctx, conn); ok && status.Address != "" {
		conn.Address = status.Address
	}
	resolved, resolveErr := s.resolveADBConnection(conn)
	if resolveErr != nil {
		s.recordLastError("device.connect_failed", "ADB 可执行文件路径不可用")
		if s.logger != nil {
			s.logger.Warn("device connect adb path resolution failed", "error", resolveErr.Error())
		}
		return DeviceView{}, fault.Unavailable("device.connect_failed", "设备连接失败", "ADB 可执行文件不存在或不可执行")
	}
	conn = resolved
	if err := s.core.EnsureConnection(ctx, coreConnectionFor(conn, options)); err != nil {
		s.recordLastError("device.connect_failed", "Core 未能连接当前设备")
		if s.logger != nil {
			s.logger.Warn("device connect failed", "address", conn.Address)
		}
		return DeviceView{}, fault.Unavailable("device.connect_failed", "设备连接失败", "Core 未能连接当前设备")
	}
	now := clock.NowMillis(s.clock)
	deviceKey := connectionDeviceKey(conn, s.defaults)
	s.mu.Lock()
	s.address = conn.Address
	s.adbPath = conn.ADBPath
	s.config = conn.Config
	s.clientType = conn.ClientType
	s.deviceKey = deviceKey
	if item != nil {
		s.profileID = item.ID
	}
	s.state = DeviceStateIdle
	s.reconciledAt = &now
	s.lastError = nil
	coreState := s.core.State()
	s.coreState = coreState
	s.mu.Unlock()
	s.notifyReady()
	return s.buildView(conn, DeviceStateIdle, deviceKey, now, nil, coreState), nil
}

func (s *DeviceService) PreviewConnection(ctx context.Context, profileID string) (string, string, *fault.Error) {
	item, profileErr := s.profileFor(ctx, profileID, strings.TrimSpace(profileID) != "")
	if profileErr != nil {
		return "", "", profileErr
	}
	conn, _ := effectiveProfile(item, s.defaults)
	if profile.RuntimePreset(conn.Preset) == profile.PresetPlayCover {
		return "", "", fault.Unavailable("device.preview_unsupported", "设备预览不可用", "PlayCover 预设不支持 ADB 设备预览")
	}
	if profile.RuntimePreset(conn.Preset) == profile.PresetWaydroid {
		if status, ok := s.runtimeStatus(ctx, conn); ok && status.Running && status.Address != "" {
			conn.Address = status.Address
		}
	}
	resolved, resolveErr := s.resolveADBConnection(conn)
	if resolveErr != nil {
		return "", "", fault.Unavailable("device.connection_missing", "缺少设备连接信息", "ADB 可执行文件不存在或不可执行")
	}
	adbPath := strings.TrimSpace(resolved.ADBPath)
	address := strings.TrimSpace(resolved.Address)
	if adbPath == "" || address == "" {
		return "", "", fault.Unavailable("device.connection_missing", "缺少设备连接信息", "请先在执行配置中填写 ADB 路径与设备地址")
	}
	return adbPath, address, nil
}

func (s *DeviceService) Screenshot(ctx context.Context, profileID string) ([]byte, *fault.Error) {
	item, profileErr := s.profileFor(ctx, profileID, strings.TrimSpace(profileID) != "")
	if profileErr != nil {
		return nil, profileErr
	}
	conn, _ := effectiveProfile(item, s.defaults)
	if profile.RuntimePreset(conn.Preset) == profile.PresetPlayCover {
		return nil, fault.Unavailable("device.screenshot_failed", "设备截图失败", "PlayCover 预设不支持 ADB 截图")
	}
	if profile.RuntimePreset(conn.Preset) == profile.PresetWaydroid {
		if status, ok := s.runtimeStatus(ctx, conn); ok && status.Running && status.Address != "" {
			conn.Address = status.Address
		}
	}
	resolved, resolveErr := s.resolveADBConnection(conn)
	if resolveErr != nil {
		if s.logger != nil {
			s.logger.Warn("device screenshot adb path resolution failed", "error", resolveErr.Error())
		}
		return nil, fault.Unavailable("device.screenshot_failed", "设备截图失败", "ADB 可执行文件不存在或不可执行")
	}
	data, err := s.probe.Screenshot(ctx, resolved.ADBPath, resolved.Address)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("device screenshot failed", "address", resolved.Address)
		}
		return nil, fault.Unavailable("device.screenshot_failed", "设备截图失败", "ADB 未能返回有效截图")
	}
	return data, nil
}

func (s *DeviceService) ActiveProfileID(ctx context.Context) (string, *fault.Error) {
	item, profileErr := s.profileFor(ctx, "", false)
	if profileErr != nil {
		return "", profileErr
	}
	if item == nil {
		return "", nil
	}
	return item.ID, nil
}
