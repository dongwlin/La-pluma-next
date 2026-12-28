package usecase

import (
	"context"
	"fmt"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

type DeviceDiscoverInput struct {
	ProfileID  string
	ADBPath    string
	Address    string
	Preset     string
	ClientType string
}

func (s *DeviceService) Discover(ctx context.Context, input DeviceDiscoverInput) (DeviceDiscoveryResult, *fault.Error) {
	item, profileErr := s.profileFor(ctx, input.ProfileID, strings.TrimSpace(input.ProfileID) != "")
	if profileErr != nil {
		return DeviceDiscoveryResult{}, profileErr
	}
	conn, _ := effectiveProfile(item, s.defaults)
	if value := strings.TrimSpace(input.ADBPath); value != "" {
		conn.ADBPath = value
	}
	if value := strings.TrimSpace(input.Address); value != "" {
		conn.Address = value
	}
	if value := strings.TrimSpace(input.Preset); value != "" {
		conn.Preset = value
	}
	if value := strings.TrimSpace(input.ClientType); value != "" {
		conn.ClientType = value
	}
	resolved := resolvePresetConnection(conn, s.defaults)
	devices := []DiscoveredDevice{}
	warnings := []string{}
	probePath := ""
	if profile.RuntimePreset(resolved.Preset) == profile.PresetPlayCover {
		trimmed := strings.TrimSpace(resolved.ADBPath)
		if trimmed != "" {
			if s.resolver == nil {
				probePath = trimmed
			} else if resolvedPath, resolveErr := s.resolver.ResolveADBPath(trimmed); resolveErr == nil {
				probePath = resolvedPath
			}
		}
	} else if resolvedADB, resolveErr := s.resolveADBConnection(resolved); resolveErr == nil {
		probePath = resolvedADB.ADBPath
	} else {
		warnings = append(warnings, "ADB 可执行文件不可用")
	}
	probeDevices, probeErr := s.probe.Discover(ctx, probePath)
	devices = append(devices, probeDevices...)
	if probeErr != nil && probePath != "" {
		warnings = append(warnings, "ADB 设备查询失败")
	}
	s.mu.Lock()
	runtime := s.runtime
	s.mu.Unlock()
	if runtime != nil {
		runtimeDevices, runtimeErr := runtime.Discover(ctx, DeviceRuntimeRequest{
			Preset: profile.RuntimePreset(resolved.Preset), ClientType: resolved.ClientType,
			ADBPath: resolved.ADBPath, Address: resolved.Address,
		})
		if runtimeErr != nil {
			warnings = append(warnings, "运行时探测失败")
		} else {
			devices = mergeDiscoveredDevices(devices, runtimeDevices)
		}
	}
	message := fmt.Sprintf("已发现 %d 台设备", len(devices))
	if len(devices) == 0 {
		message = "未发现可用设备"
	}
	if len(warnings) > 0 {
		message += "；" + strings.Join(warnings, "；")
	}
	return DeviceDiscoveryResult{Success: true, Devices: devices, Message: message}, nil
}

func mergeDiscoveredDevices(base, extra []DiscoveredDevice) []DiscoveredDevice {
	out := append([]DiscoveredDevice{}, base...)
	index := map[string]int{}
	for i, item := range out {
		index[item.Address] = i
	}
	for _, item := range extra {
		position, exists := index[item.Address]
		if !exists {
			index[item.Address] = len(out)
			out = append(out, item)
			continue
		}
		existing := out[position]
		if existing.State == "device" && item.State != "device" {
			continue
		}
		if item.ADBPath == "" {
			item.ADBPath = existing.ADBPath
		}
		out[position] = item
	}
	return out
}
