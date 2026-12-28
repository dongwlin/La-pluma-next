package httpapi

import (
	"context"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

type deviceGetInput struct{}

type deviceGetOutput struct {
	Body usecase.DeviceView
}

func (a *API) handleDeviceGet(ctx context.Context, _ *deviceGetInput) (*deviceGetOutput, error) {
	view, err := a.deps.DeviceService.View(ctx)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &deviceGetOutput{Body: view}, nil
}

type DeviceReconcileBody struct {
	ProfileID string `json:"profileId,omitempty"`
	Confirm   *bool  `json:"confirm,omitempty"`
}

type deviceReconcileInput struct {
	Body *DeviceReconcileBody `required:"false"`
}

type deviceReconcileOutput struct {
	Body usecase.DeviceView
}

func (a *API) handleDeviceReconcile(ctx context.Context, in *deviceReconcileInput) (*deviceReconcileOutput, error) {
	var profileID string
	var confirm *bool
	if in.Body != nil {
		profileID = in.Body.ProfileID
		confirm = in.Body.Confirm
	}
	view, err := a.deps.DeviceService.Reconcile(ctx, profileID, confirm)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &deviceReconcileOutput{Body: view}, nil
}

type DeviceConnectBody struct {
	ProfileID string `json:"profileId,omitempty"`
}

type deviceConnectInput struct {
	Body *DeviceConnectBody `required:"false"`
}

type deviceConnectOutput struct {
	Body usecase.DeviceView
}

func (a *API) handleDeviceConnect(ctx context.Context, in *deviceConnectInput) (*deviceConnectOutput, error) {
	var profileID string
	if in.Body != nil {
		profileID = in.Body.ProfileID
	}
	view, err := a.deps.DeviceService.Connect(ctx, profileID)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &deviceConnectOutput{Body: view}, nil
}

type deviceScreenshotInput struct {
	ProfileID string `query:"profileId"`
	Source    string `query:"source"`
}

type deviceScreenshotOutput struct {
	ContentType string `header:"Content-Type"`
	Body        []byte
}

type deviceDiscoverInput struct {
	ProfileID  string `query:"profileId"`
	ADBPath    string `query:"adbPath"`
	Address    string `query:"address"`
	Preset     string `query:"preset"`
	ClientType string `query:"clientType"`
}

type deviceDiscoverOutput struct {
	Body usecase.DeviceDiscoveryResult
}

func (a *API) handleDeviceDiscover(ctx context.Context, in *deviceDiscoverInput) (*deviceDiscoverOutput, error) {
	result, err := a.deps.DeviceService.Discover(ctx, usecase.DeviceDiscoverInput{
		ProfileID: in.ProfileID, ADBPath: in.ADBPath, Address: in.Address,
		Preset: in.Preset, ClientType: in.ClientType,
	})
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &deviceDiscoverOutput{Body: result}, nil
}

func (a *API) handleDeviceScreenshot(ctx context.Context, in *deviceScreenshotInput) (*deviceScreenshotOutput, error) {
	if in.Source == "preview" {
		data, err := a.deps.PreviewService.SnapshotFrame(ctx, in.ProfileID)
		if err != nil {
			return nil, ProblemFromFault(err)
		}
		return &deviceScreenshotOutput{ContentType: "image/png", Body: data}, nil
	}
	data, err := a.deps.DeviceService.Screenshot(ctx, in.ProfileID)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &deviceScreenshotOutput{ContentType: "image/png", Body: data}, nil
}
