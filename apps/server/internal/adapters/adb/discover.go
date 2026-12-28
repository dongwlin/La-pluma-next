package adb

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

const (
	adbDevicesTimeout     = 5 * time.Second
	localPortProbeTimeout = 300 * time.Millisecond
)

var localEmulatorAddresses = []string{
	"127.0.0.1:16384",
	"127.0.0.1:5555",
	"127.0.0.1:7555",
	"127.0.0.1:62001",
	"127.0.0.1:21503",
}

func (a *Adapter) Discover(ctx context.Context, adbPath string) ([]usecase.DiscoveredDevice, error) {
	devices := []usecase.DiscoveredDevice{}
	seen := map[string]bool{}
	var adbErr error
	path := strings.TrimSpace(adbPath)
	if path == "" {
		adbErr = fmt.Errorf("adb path is empty")
	} else {
		callCtx, cancel := context.WithTimeout(ctx, adbDevicesTimeout)
		output, err := exec.CommandContext(callCtx, path, "devices").Output()
		cancel()
		if err != nil {
			adbErr = fmt.Errorf("adb devices failed: %w", err)
		} else {
			for _, device := range parseADBDevices(string(output)) {
				devices = append(devices, device)
				seen[device.Address] = true
			}
		}
	}
	dialer := net.Dialer{Timeout: localPortProbeTimeout}
	for _, address := range localEmulatorAddresses {
		if seen[address] {
			continue
		}
		conn, err := dialer.DialContext(ctx, "tcp", address)
		if err != nil {
			continue
		}
		_ = conn.Close()
		devices = append(devices, usecase.DiscoveredDevice{
			Address: address, State: "candidate", Details: "本机模拟器端口可达", Source: "local-port",
		})
		seen[address] = true
	}
	return devices, adbErr
}

func parseADBDevices(output string) []usecase.DiscoveredDevice {
	devices := []usecase.DiscoveredDevice{}
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "List of devices") || strings.HasPrefix(trimmed, "*") {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) < 2 {
			continue
		}
		address, rawState := fields[0], fields[1]
		state := "unknown"
		details := "ADB 已识别设备"
		switch rawState {
		case "device":
			state = "device"
		case "offline":
			state = "offline"
			details = "ADB 状态：" + rawState
		case "unauthorized":
			state = "unauthorized"
			details = "ADB 状态：" + rawState
		default:
			details = "ADB 状态：" + rawState
		}
		devices = append(devices, usecase.DiscoveredDevice{
			Address: address, State: state, Details: details, Source: "adb",
		})
	}
	return devices
}
