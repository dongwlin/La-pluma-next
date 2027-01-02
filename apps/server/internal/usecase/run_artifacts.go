package usecase

import (
	"context"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

func (s *RunService) captureProjection(ctx context.Context, runID string, snapshot RunInputSnapshot, waiter *coreWaiter, steps []run.Step, index int, state run.StepState, errInfo *run.ErrorInfo, finishedAt int64) {
	if waiter == nil || waiter.projector == nil || index < 0 || index >= len(steps) {
		return
	}
	waiter.projector.Finalize(state, errInfo, finishedAt)
	steps[index].Progress = waiter.projector.StepProgress()
	steps[index].Data = waiter.projector.StepData()
	if state != run.StepSucceeded || s.data == nil {
		return
	}
	artifact := waiter.projector.Artifact()
	if artifact == nil {
		return
	}
	profileID := stepProfileID(snapshot, steps[index], index)
	if profileID == "" {
		return
	}
	connection := s.connectionForProfile(ctx, snapshot, profileID)
	clientType := connection.ClientType
	if clientType == "" {
		clientType = "Official"
	}
	if recordErr := s.data.RecordArtifact(ctx, profileID, artifact, runID+":"+itoa(index), clientType, finishedAt); recordErr != nil {
		s.appendLog(ctx, logging.Record{
			Ts: finishedAt, Level: "error", Visibility: logging.VisibilityUser,
			Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID, StepIndex: &index,
			Summary: "记录步骤产物失败",
			Data: stepLogFieldsForStep(snapshot, steps[index], index, map[string]any{
				"kind": artifact.Kind, "error": recordErr.Error(),
			}),
			Raw: recordErr.Error(),
		})
	}
}
