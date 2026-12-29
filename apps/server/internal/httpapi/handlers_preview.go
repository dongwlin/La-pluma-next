package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

type devicePreviewGetInput struct {
	ProfileID string `query:"profileId"`
}

type devicePreviewGetOutput struct {
	Body usecase.PreviewState
}

func (a *API) handleDevicePreviewGet(ctx context.Context, in *devicePreviewGetInput) (*devicePreviewGetOutput, error) {
	return &devicePreviewGetOutput{Body: a.deps.PreviewService.Status(ctx, in.ProfileID)}, nil
}

type previewSessionCreateBody struct {
	ProfileID     string                            `json:"profileId,omitempty"`
	DeviceID      string                            `json:"deviceId,omitempty"`
	Offer         usecase.PreviewSessionDescription `json:"offer"`
	ScrcpyOptions *usecase.PreviewScrcpyOptions     `json:"scrcpyOptions,omitempty"`
}

type previewSessionCreateInput struct {
	Body previewSessionCreateBody
}

type previewSessionCreateOutput struct {
	Body usecase.PreviewSessionAnswer
}

func requestHostFromContext(ctx context.Context) string {
	host, _ := ctx.Value(requestHostKey).(string)
	return host
}

func (a *API) handlePreviewSessionCreate(ctx context.Context, in *previewSessionCreateInput) (*previewSessionCreateOutput, error) {
	if !strings.EqualFold(strings.TrimSpace(in.Body.Offer.Type), "offer") {
		return nil, ProblemFromFault(fault.Validation("/offer/type", "validation.invalid_argument", "offer.type 必须是 offer"))
	}
	options := usecase.PreviewScrcpyOptions{}
	if in.Body.ScrcpyOptions != nil {
		options = *in.Body.ScrcpyOptions
	}
	answer, err := a.deps.PreviewService.OpenSession(
		ctx, in.Body.ProfileID, in.Body.DeviceID, in.Body.Offer.SDP, requestHostFromContext(ctx), options,
	)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &previewSessionCreateOutput{Body: answer}, nil
}

type previewSessionDeleteInput struct {
	SessionID string `path:"sessionId"`
}

type previewSessionDeleteOutput struct{}

func (a *API) handlePreviewSessionDelete(ctx context.Context, in *previewSessionDeleteInput) (*previewSessionDeleteOutput, error) {
	if err := a.deps.PreviewService.CloseSession(in.SessionID); err != nil {
		return nil, ProblemFromFault(err)
	}
	return &previewSessionDeleteOutput{}, nil
}

func (a *API) handleLegacySignaling(w http.ResponseWriter, r *http.Request) {
	a.writeWebNotFound(w, r)
}
