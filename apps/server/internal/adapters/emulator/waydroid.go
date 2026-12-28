package emulator

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

const (
	waydroidStatusTimeout = 10 * time.Second
	waydroidStartTimeout  = 60 * time.Second
	waydroidStopTimeout   = 15 * time.Second
	waydroidPollInterval  = 500 * time.Millisecond
	waydroidReadyTimeout  = 30 * time.Second
	waydroidAdbTimeout    = 60 * time.Second
	waydroidAdbProbe      = 5 * time.Second
	waydroidDefaultPort   = "5555"
)

type waydroidStatus struct {
	Running bool
	Address string
}

func runWaydroid(ctx context.Context, timeout time.Duration, args ...string) (string, error) {
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	command := exec.CommandContext(callCtx, "waydroid", args...)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		if callCtx.Err() != nil {
			return "", fmt.Errorf("waydroid %s timed out: %w", strings.Join(args, " "), callCtx.Err())
		}
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = err.Error()
		}
		return "", fmt.Errorf("waydroid %s failed: %s", strings.Join(args, " "), message)
	}
	return strings.TrimSpace(stdout.String()), nil
}

func parseWaydroidStatus(output string) waydroidStatus {
	var status waydroidStatus
	for _, line := range strings.Split(output, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "Session":
			status.Running = strings.TrimSpace(value) == "RUNNING"
		case "IP address":
			ip := strings.TrimSpace(value)
			if ip != "" {
				status.Address = net.JoinHostPort(ip, waydroidDefaultPort)
			}
		}
	}
	return status
}

func readWaydroidStatus(ctx context.Context) (waydroidStatus, error) {
	output, err := runWaydroid(ctx, waydroidStatusTimeout, "status")
	if err != nil {
		return waydroidStatus{}, err
	}
	return parseWaydroidStatus(output), nil
}

func startWaydroidSession(ctx context.Context) error {
	if _, err := exec.LookPath("waydroid"); err != nil {
		return fmt.Errorf("waydroid CLI not found: %w", err)
	}
	command := exec.Command("waydroid", "session", "start")
	if err := command.Start(); err != nil {
		return fmt.Errorf("waydroid session start failed: %w", err)
	}
	waitCh := make(chan error, 1)
	go func() { waitCh <- command.Wait() }()
	timer := time.NewTimer(waydroidStartTimeout)
	defer timer.Stop()
	ticker := time.NewTicker(waydroidPollInterval)
	defer ticker.Stop()
	exited := false
	for {
		select {
		case <-ctx.Done():
			if !exited && command.Process != nil {
				_ = command.Process.Kill()
			}
			return ctx.Err()
		case <-timer.C:
			if !exited && command.Process != nil {
				_ = command.Process.Kill()
			}
			return errors.New("waydroid session start timed out")
		case waitErr := <-waitCh:
			exited = true
			waitCh = nil
			if waitErr != nil {
				return fmt.Errorf("waydroid session start exited: %w", waitErr)
			}
		case <-ticker.C:
			status, err := readWaydroidStatus(ctx)
			if err == nil && status.Running && status.Address != "" {
				return nil
			}
		}
	}
}

func waitWaydroidReady(ctx context.Context) (waydroidStatus, error) {
	deadline := time.Now().Add(waydroidReadyTimeout)
	for {
		status, err := readWaydroidStatus(ctx)
		if err == nil && status.Running && status.Address != "" {
			return status, nil
		}
		if time.Now().After(deadline) {
			if err != nil {
				return waydroidStatus{}, err
			}
			return waydroidStatus{}, errors.New("waydroid session did not provide an ADB address")
		}
		timer := time.NewTimer(waydroidPollInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return waydroidStatus{}, ctx.Err()
		case <-timer.C:
		}
	}
}

func waitWaydroidAdb(ctx context.Context, adbPath, address string) error {
	path := strings.TrimSpace(adbPath)
	if path == "" {
		path = "adb"
	}
	if _, err := exec.LookPath(path); err != nil {
		return fmt.Errorf("adb CLI not found: %w", err)
	}
	probe := func() (bool, error) {
		callCtx, cancel := context.WithTimeout(ctx, waydroidAdbProbe)
		output, err := exec.CommandContext(callCtx, path, "-s", address, "get-state").Output()
		cancel()
		if err != nil {
			return false, err
		}
		state := strings.TrimSpace(string(output))
		if state == "device" {
			return true, nil
		}
		return false, fmt.Errorf("adb device state is %q", state)
	}
	connect := func() error {
		callCtx, cancel := context.WithTimeout(ctx, waydroidAdbProbe)
		output, err := exec.CommandContext(callCtx, path, "connect", address).CombinedOutput()
		cancel()
		if err != nil {
			return fmt.Errorf("adb connect failed: %w (%s)", err, strings.TrimSpace(string(output)))
		}
		return nil
	}
	deadline := time.Now().Add(waydroidAdbTimeout)
	var lastErr error
	for {
		if ok, err := probe(); ok {
			return nil
		} else if err != nil {
			lastErr = err
		}
		if err := connect(); err != nil {
			lastErr = err
		}
		if ok, err := probe(); ok {
			return nil
		} else if err != nil {
			lastErr = err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("waydroid ADB did not become ready: %w", lastErr)
		}
		timer := time.NewTimer(waydroidPollInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func prepareWaydroid(ctx context.Context, request usecase.DeviceRuntimeRequest) (usecase.DeviceRuntimeStatus, error) {
	status, err := readWaydroidStatus(ctx)
	if err != nil {
		return usecase.DeviceRuntimeStatus{}, err
	}
	if !status.Running {
		if err := startWaydroidSession(ctx); err != nil {
			return usecase.DeviceRuntimeStatus{}, err
		}
	}
	ready, err := waitWaydroidReady(ctx)
	if err != nil {
		return usecase.DeviceRuntimeStatus{}, err
	}
	if err := waitWaydroidAdb(ctx, request.ADBPath, ready.Address); err != nil {
		return usecase.DeviceRuntimeStatus{}, err
	}
	return usecase.DeviceRuntimeStatus{Address: ready.Address, Running: true, Detail: "Waydroid session running"}, nil
}

func statusWaydroid(ctx context.Context) (usecase.DeviceRuntimeStatus, error) {
	if _, err := exec.LookPath("waydroid"); err != nil {
		return usecase.DeviceRuntimeStatus{}, fmt.Errorf("waydroid CLI not found: %w", err)
	}
	status, err := readWaydroidStatus(ctx)
	if err != nil {
		return usecase.DeviceRuntimeStatus{}, err
	}
	if !status.Running || status.Address == "" {
		return usecase.DeviceRuntimeStatus{Running: false, Detail: "Waydroid session is not ready"}, nil
	}
	return usecase.DeviceRuntimeStatus{Address: status.Address, Running: true, Detail: "Waydroid session running"}, nil
}

func stopWaydroid(ctx context.Context) error {
	status, err := readWaydroidStatus(ctx)
	if err != nil {
		return err
	}
	if !status.Running {
		return nil
	}
	_, err = runWaydroid(ctx, waydroidStopTimeout, "session", "stop")
	return err
}

func discoverWaydroid(ctx context.Context) (usecase.DiscoveredDevice, bool) {
	if _, err := exec.LookPath("waydroid"); err != nil {
		return usecase.DiscoveredDevice{}, false
	}
	status, err := readWaydroidStatus(ctx)
	if err != nil {
		return usecase.DiscoveredDevice{}, false
	}
	if status.Running && status.Address != "" {
		return usecase.DiscoveredDevice{
			Address: status.Address, State: "device", Details: "Waydroid 会话运行中", Source: "waydroid",
		}, true
	}
	detail := "Waydroid 会话未运行（执行前自动启动）"
	if status.Running {
		detail = "Waydroid 会话正在启动"
	}
	return usecase.DiscoveredDevice{
		Address: "waydroid", State: "candidate", Details: detail, Source: "waydroid",
	}, true
}
