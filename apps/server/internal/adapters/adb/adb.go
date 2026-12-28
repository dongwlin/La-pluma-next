package adb

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

const (
	probeTimeout      = 5 * time.Second
	screenshotTimeout = 15 * time.Second
	maxScreenshotSize = 64 << 20
)

var pngMagic = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

type Adapter struct{}

func New() *Adapter {
	return &Adapter{}
}

func (a *Adapter) Probe(ctx context.Context, adbPath, address string) (usecase.DeviceProbe, error) {
	if strings.TrimSpace(adbPath) == "" || strings.TrimSpace(address) == "" {
		return usecase.DeviceProbe{State: "invalid"}, errors.New("adb path and address are required")
	}
	callCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	command := exec.CommandContext(callCtx, adbPath, "-s", address, "get-state")
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	state := strings.TrimSpace(stdout.String())
	message := strings.TrimSpace(stderr.String())
	if err != nil {
		if callCtx.Err() != nil {
			return usecase.DeviceProbe{State: "timeout", Message: callCtx.Err().Error()},
				fmt.Errorf("adb probe timed out: %w", callCtx.Err())
		}
		classified := classifyProbeFailure(state, message)
		if message == "" {
			message = err.Error()
		}
		return usecase.DeviceProbe{State: classified, Message: message}, fmt.Errorf("adb probe failed: %s", classified)
	}
	if state != "device" {
		return usecase.DeviceProbe{State: classifyProbeFailure(state, message), Message: message},
			fmt.Errorf("adb device state is %q", state)
	}
	return usecase.DeviceProbe{State: "device", Message: message}, nil
}

func classifyProbeFailure(state, message string) string {
	combined := strings.ToLower(state + " " + message)
	switch {
	case strings.Contains(combined, "unauthorized"):
		return "unauthorized"
	case strings.Contains(combined, "offline"):
		return "offline"
	case strings.Contains(combined, "no permissions"):
		return "permission_denied"
	case state != "":
		return state
	default:
		return "unavailable"
	}
}

func (a *Adapter) Screenshot(ctx context.Context, adbPath, address string) ([]byte, error) {
	if strings.TrimSpace(adbPath) == "" || strings.TrimSpace(address) == "" {
		return nil, errors.New("adb path and address are required")
	}
	callCtx, cancel := context.WithTimeout(ctx, screenshotTimeout)
	defer cancel()
	command := exec.CommandContext(callCtx, adbPath, "-s", address, "exec-out", "screencap", "-p")
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		if callCtx.Err() != nil {
			return nil, fmt.Errorf("adb screencap timed out: %w", callCtx.Err())
		}
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = err.Error()
		}
		return nil, fmt.Errorf("adb screencap failed: %s", message)
	}
	data := stdout.Bytes()
	if len(data) > maxScreenshotSize {
		return nil, fmt.Errorf("adb screencap exceeded %d bytes", maxScreenshotSize)
	}
	if len(data) < len(pngMagic) || !bytes.Equal(data[:len(pngMagic)], pngMagic) {
		return nil, errors.New("adb screencap did not return PNG data")
	}
	return append([]byte(nil), data...), nil
}
