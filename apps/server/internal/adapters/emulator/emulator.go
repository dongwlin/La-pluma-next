package emulator

import (
	"context"
	"errors"
	"runtime"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

type Adapter struct{}

func New() *Adapter {
	return &Adapter{}
}

func (a *Adapter) Prepare(ctx context.Context, request usecase.DeviceRuntimeRequest) (usecase.DeviceRuntimeStatus, error) {
	switch profile.RuntimePreset(request.Preset) {
	case profile.PresetWaydroid:
		if runtime.GOOS != "linux" {
			return usecase.DeviceRuntimeStatus{}, errors.New("emulator: Waydroid is only supported on Linux")
		}
		return prepareWaydroid(ctx, request)
	case profile.PresetPlayCover:
		if runtime.GOOS != "darwin" {
			return usecase.DeviceRuntimeStatus{}, errors.New("emulator: PlayCover is only supported on macOS")
		}
		return preparePlayCover(ctx, request)
	default:
		return usecase.DeviceRuntimeStatus{}, errors.New("emulator: unsupported runtime preset")
	}
}

func (a *Adapter) Status(ctx context.Context, request usecase.DeviceRuntimeRequest) (usecase.DeviceRuntimeStatus, error) {
	switch profile.RuntimePreset(request.Preset) {
	case profile.PresetWaydroid:
		if runtime.GOOS != "linux" {
			return usecase.DeviceRuntimeStatus{}, errors.New("emulator: Waydroid is only supported on Linux")
		}
		return statusWaydroid(ctx)
	case profile.PresetPlayCover:
		if runtime.GOOS != "darwin" {
			return usecase.DeviceRuntimeStatus{}, errors.New("emulator: PlayCover is only supported on macOS")
		}
		return statusPlayCover(request), nil
	default:
		return usecase.DeviceRuntimeStatus{}, errors.New("emulator: unsupported runtime preset")
	}
}

func (a *Adapter) Stop(ctx context.Context, request usecase.DeviceRuntimeRequest) error {
	switch profile.RuntimePreset(request.Preset) {
	case profile.PresetWaydroid:
		if runtime.GOOS != "linux" {
			return nil
		}
		return stopWaydroid(ctx)
	case profile.PresetPlayCover:
		if runtime.GOOS != "darwin" {
			return nil
		}
		return stopPlayCover(ctx, request)
	default:
		return nil
	}
}

func (a *Adapter) Discover(ctx context.Context, request usecase.DeviceRuntimeRequest) ([]usecase.DiscoveredDevice, error) {
	devices := []usecase.DiscoveredDevice{}
	if runtime.GOOS == "linux" {
		if item, ok := discoverWaydroid(ctx); ok {
			devices = append(devices, item)
		}
	}
	if runtime.GOOS == "darwin" {
		if item, ok := discoverPlayCover(request); ok {
			devices = append(devices, item)
		}
	}
	return devices, nil
}
