package emulator

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

const (
	playCoverDefaultAddress = "127.0.0.1:1717"
	playCoverProbeTimeout   = 500 * time.Millisecond
	playCoverReadyTimeout   = 60 * time.Second
	playCoverPollInterval   = 500 * time.Millisecond
	playCoverCommandTimeout = 15 * time.Second
	playCoverStopTimeout    = 10 * time.Second
)

var playCoverBundleIDs = map[string]string{
	"official": "com.hypergryph.arknights",
	"txwy":     "tw.txwy.ios.arknights",
	"yostaren": "com.YoStarEN.Arknights",
	"yostarjp": "com.YoStarJP.Arknights",
	"yostarkr": "com.YoStarKR.Arknights",
}

func playCoverBundleID(clientType string) (string, error) {
	trimmed := strings.TrimSpace(clientType)
	if trimmed == "" {
		trimmed = "Official"
	}
	normalized := strings.ToLower(trimmed)
	if normalized == "bilibili" {
		return "", errors.New("PlayCover: Bilibili client is not available on the App Store")
	}
	bundle, ok := playCoverBundleIDs[normalized]
	if !ok {
		return "", fmt.Errorf("PlayCover: unsupported client type %q", trimmed)
	}
	return bundle, nil
}

func playCoverAddress(request usecase.DeviceRuntimeRequest) string {
	address := strings.TrimSpace(request.Address)
	if profile.RuntimePreset(request.Preset) != profile.PresetPlayCover {
		return playCoverDefaultAddress
	}
	if address == "" || address == "127.0.0.1:16384" || address == "127.0.0.1:5555" || address == "emulator-5554" {
		return playCoverDefaultAddress
	}
	return address
}

func probePlayCover(address string) bool {
	conn, err := net.DialTimeout("tcp", address, playCoverProbeTimeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func playCoverAppPath(bundleID string) string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, "Library", "Containers", "io.playcover.PlayCover", "Applications", bundleID+".app")
}

func launchPlayCover(ctx context.Context, bundleID string) error {
	callCtx, cancel := context.WithTimeout(ctx, playCoverCommandTimeout)
	defer cancel()
	appPath := playCoverAppPath(bundleID)
	var firstErr error
	if appPath != "" {
		command := exec.CommandContext(callCtx, "open", "-a", appPath)
		if output, err := command.CombinedOutput(); err == nil {
			return nil
		} else {
			firstErr = fmt.Errorf("open -a failed: %w (%s)", err, strings.TrimSpace(string(output)))
		}
	}
	command := exec.CommandContext(callCtx, "open", "-b", bundleID)
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("open -b failed: %w (%s); %v", err, strings.TrimSpace(string(output)), firstErr)
	}
	return nil
}

func waitPlayCoverReady(ctx context.Context, address string) error {
	deadline := time.Now().Add(playCoverReadyTimeout)
	for {
		if probePlayCover(address) {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("PlayCover game did not become ready")
		}
		timer := time.NewTimer(playCoverPollInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func preparePlayCover(ctx context.Context, request usecase.DeviceRuntimeRequest) (usecase.DeviceRuntimeStatus, error) {
	bundleID, err := playCoverBundleID(request.ClientType)
	if err != nil {
		return usecase.DeviceRuntimeStatus{}, err
	}
	address := playCoverAddress(request)
	if probePlayCover(address) {
		return usecase.DeviceRuntimeStatus{Address: address, Running: true, Detail: "PlayCover game running"}, nil
	}
	if err := launchPlayCover(ctx, bundleID); err != nil {
		return usecase.DeviceRuntimeStatus{}, err
	}
	if err := waitPlayCoverReady(ctx, address); err != nil {
		return usecase.DeviceRuntimeStatus{}, err
	}
	return usecase.DeviceRuntimeStatus{Address: address, Running: true, Detail: "PlayCover game running"}, nil
}

func statusPlayCover(request usecase.DeviceRuntimeRequest) usecase.DeviceRuntimeStatus {
	address := playCoverAddress(request)
	if probePlayCover(address) {
		return usecase.DeviceRuntimeStatus{Address: address, Running: true, Detail: "PlayCover game running"}
	}
	return usecase.DeviceRuntimeStatus{Address: address, Running: false, Detail: "PlayCover game is not running"}
}

func stopPlayCover(ctx context.Context, request usecase.DeviceRuntimeRequest) error {
	bundleID, err := playCoverBundleID(request.ClientType)
	if err != nil {
		return err
	}
	address := playCoverAddress(request)
	if !probePlayCover(address) {
		return nil
	}
	callCtx, cancel := context.WithTimeout(ctx, playCoverStopTimeout)
	defer cancel()
	script := fmt.Sprintf("tell application id %q to quit", bundleID)
	command := exec.CommandContext(callCtx, "osascript", "-e", script)
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("PlayCover quit failed: %w (%s)", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func discoverPlayCover(request usecase.DeviceRuntimeRequest) (usecase.DiscoveredDevice, bool) {
	bundleID, err := playCoverBundleID(request.ClientType)
	if err != nil {
		return usecase.DiscoveredDevice{}, false
	}
	address := playCoverAddress(request)
	running := probePlayCover(address)
	appPath := playCoverAppPath(bundleID)
	installed := false
	if appPath != "" {
		if info, statErr := os.Stat(appPath); statErr == nil && info.IsDir() {
			installed = true
		}
	}
	state := "candidate"
	detail := "PlayCover 游戏未运行（执行前自动启动）"
	if running {
		state = "device"
		detail = "PlayCover 游戏运行中"
	} else if !installed {
		detail = "PlayCover 未找到游戏 App（执行前自动启动可能失败）"
	}
	return usecase.DiscoveredDevice{
		Address: address, State: state, Details: detail, Source: "playcover",
	}, true
}
