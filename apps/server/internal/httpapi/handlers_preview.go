package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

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

type previewTicketBody struct {
	DeviceID string `json:"deviceId,omitempty"`
}

type previewTicketInput struct {
	Body *previewTicketBody `required:"false"`
}

type previewTicketOutput struct {
	Body usecase.PreviewTicket
}

func (a *API) handlePreviewTicket(ctx context.Context, in *previewTicketInput) (*previewTicketOutput, error) {
	deviceID := ""
	if in.Body != nil {
		deviceID = strings.TrimSpace(in.Body.DeviceID)
	}
	ticket, err := a.deps.PreviewService.IssueTicket(ctx, deviceID)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &previewTicketOutput{Body: ticket}, nil
}

func (a *API) handleSignalingLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	deviceID := strings.TrimSpace(r.URL.Query().Get("deviceId"))
	ticket, err := a.deps.PreviewService.IssueTicket(r.Context(), deviceID)
	if err != nil {
		writeProblem(w, ProblemFromFault(err))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(ticket)
}

func (a *API) handleSignalingConnect(w http.ResponseWriter, r *http.Request) {
	if a.deps.SignalingHandler == nil {
		http.NotFound(w, r)
		return
	}
	a.deps.SignalingHandler.ServeHTTP(w, r)
}
