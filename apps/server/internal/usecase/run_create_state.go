package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/id"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

type createParams struct {
	tokenID        string
	idempotencyKey string
	scope          string
	profileID      *string
	planID         *string
	deviceKey      string
	operationID    string
	snapshot       RunInputSnapshot
	trigger        map[string]any
}

func (s *RunService) createFromSnapshot(ctx context.Context, params createParams) (CreateRunResult, *fault.Error) {
	inputJSON, err := json.Marshal(params.snapshot)
	if err != nil {
		return CreateRunResult{}, fault.Internal("序列化 Run 输入失败")
	}
	inputHash := canonicalHash(params.snapshot)
	s.createMu.Lock()
	defer s.createMu.Unlock()
	if existing, found, lookupErr := s.repo.FindIdempotency(ctx, params.scope, params.idempotencyKey); lookupErr != nil {
		return CreateRunResult{}, fault.Internal("读取幂等记录失败")
	} else if found {
		if existing.InputHash != inputHash {
			return CreateRunResult{}, fault.Conflict("run.idempotency_conflict", "幂等键冲突", "相同 Idempotency-Key 使用了不同的请求体")
		}
		item, getErr := s.repo.GetRun(ctx, existing.RunID)
		if getErr != nil {
			if errors.Is(getErr, ErrNotFound) {
				return CreateRunResult{}, fault.NotFound("run.not_found", "Run 不存在", "幂等键对应的 Run 已不可用")
			}
			return CreateRunResult{}, fault.Internal("读取幂等 Run 失败")
		}
		view, viewErr := s.projectRun(*item)
		if viewErr != nil {
			return CreateRunResult{}, viewErr
		}
		return CreateRunResult{Run: &view, Replayed: true}, nil
	}
	s.mu.Lock()
	draining := s.draining
	maintenance := s.maintenance
	s.mu.Unlock()
	if draining {
		return CreateRunResult{}, fault.Unavailable("run.shutting_down", "服务正在关闭", "当前不接受新的 Run")
	}
	if maintenance {
		return CreateRunResult{}, fault.Unavailable("maintenance.update_in_progress", "组件更新中", "当前不接受新的 Run")
	}
	busy, busyErr := s.repo.DeviceBusy(ctx, params.deviceKey)
	if busyErr != nil {
		return CreateRunResult{}, fault.Internal("检查设备占用失败")
	}
	if busy {
		return CreateRunResult{}, fault.Conflict("execution.busy", "设备正在执行其他任务", "同一设备已有活动 Run")
	}
	runID, idErr := id.NewV7()
	if idErr != nil {
		return CreateRunResult{}, fault.Internal("生成 Run 标识失败")
	}
	now := clock.NowMillis(s.clock)
	var triggerRaw json.RawMessage
	if params.trigger != nil {
		triggerRaw, _ = json.Marshal(params.trigger)
	}
	steps := initializeSteps(params.snapshot)
	execSnapshot := executionSnapshot{
		Progress: buildProgress(params.snapshot, steps, string(run.StateQueued), ""),
		Steps:    steps,
	}
	progressJSON, err := json.Marshal(execSnapshot)
	if err != nil {
		return CreateRunResult{}, fault.Internal("序列化进度失败")
	}
	eventPayload, _ := json.Marshal(map[string]any{"state": string(run.StateQueued)})
	updatedAt := now
	item := &run.Run{
		ID: runID, OperationID: params.operationID, State: run.StateQueued,
		DeviceKey: params.deviceKey, ProfileID: params.profileID, PlanID: params.planID,
		InputJSON: inputJSON, InputHash: inputHash, ProgressJSON: progressJSON,
		CreatedAtMs: now, UpdatedAtMs: &updatedAt, Revision: 1, TriggerJSON: triggerRaw,
	}
	idem := &IdempotencyRecord{
		Scope: params.scope, Key: params.idempotencyKey, RunID: runID,
		InputHash: inputHash, CreatedAtMs: now,
	}
	if err := s.repo.CreateRun(ctx, item, idem, []EventWrite{{Type: run.EventState, PayloadJSON: eventPayload, AtMs: now}}); err != nil {
		if errors.Is(err, ErrConflict) {
			return CreateRunResult{}, fault.Conflict("run.idempotency_conflict", "幂等键冲突", "相同 Idempotency-Key 已经创建了 Run")
		}
		return CreateRunResult{}, fault.Internal("创建 Run 失败")
	}
	createdFields := map[string]any{
		"profileId": nullableStringValue(params.profileID), "operationId": params.operationID,
		"deviceKey": params.deviceKey,
	}
	if params.profileID != nil {
		if name := profileNameForID(params.snapshot, *params.profileID); name != "" {
			createdFields["profileName"] = name
		}
	}
	if params.snapshot.PlanID != "" {
		createdFields["planId"] = params.snapshot.PlanID
	}
	s.appendLog(ctx, logging.Record{
		Ts: now, Level: "info", Visibility: logging.VisibilityUser,
		Source: "run", Kind: "milestone", Tone: logging.ToneInfo, RunID: runID,
		Summary: "任务已创建", Data: createdFields,
	})
	s.enqueue(runID)
	view, viewErr := s.projectRun(*item)
	if viewErr != nil {
		return CreateRunResult{}, viewErr
	}
	return CreateRunResult{Run: &view}, nil
}

func nullableStringValue(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func initializeSteps(snapshot RunInputSnapshot) []run.Step {
	steps := make([]run.Step, 0, len(snapshot.Steps))
	for index, def := range snapshot.Steps {
		state := run.StepNotStarted
		reason := ""
		if def.SkipReason != "" {
			state = run.StepSkipped
			reason = def.SkipReason
		}
		profileID := def.ProfileID
		if profileID == "" {
			profileID = snapshot.ProfileID
		}
		steps = append(steps, run.Step{
			Index: index, Name: def.Name, Type: def.Type, Params: def.Params,
			Required: def.Required, State: state, Reason: reason, SourceTaskKey: def.SourceTaskKey,
			ProfileID: profileID, MarkKey: def.MarkKey, MarkPeriod: def.MarkPeriod,
			MarkToken: def.MarkToken, DailyOnce: def.DailyOnce, Dynamic: def.Dynamic,
			Smart: def.Smart, Pinned: def.Pinned, TrainingOperators: def.TrainingOperators,
		})
	}
	return steps
}

func (s *RunService) parseExecutionSnapshot(item run.Run, snapshot RunInputSnapshot) (executionSnapshot, *fault.Error) {
	if len(item.ProgressJSON) > 0 {
		var parsed executionSnapshot
		if err := json.Unmarshal(item.ProgressJSON, &parsed); err != nil || len(parsed.Steps) < len(snapshot.Steps) {
			return executionSnapshot{}, fault.Internal("读取步骤状态失败")
		}
		for i := range parsed.Steps {
			parsed.Steps[i].Index = i
			if parsed.Steps[i].State == "" {
				parsed.Steps[i].State = run.StepNotStarted
			}
			if parsed.Steps[i].ProfileID == "" && i < len(snapshot.Steps) {
				parsed.Steps[i].ProfileID = snapshot.Steps[i].ProfileID
			}
			if parsed.Steps[i].ProfileID == "" {
				parsed.Steps[i].ProfileID = snapshot.ProfileID
			}
		}
		return parsed, nil
	}
	steps := initializeSteps(snapshot)
	return executionSnapshot{
		Progress: buildProgress(snapshot, steps, string(item.State), ""),
		Steps:    steps,
	}, nil
}

func parseSnapshot(raw json.RawMessage) (RunInputSnapshot, error) {
	var snapshot RunInputSnapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return snapshot, err
	}
	return snapshot, nil
}

func (s *RunService) projectRun(item run.Run) (RunView, *fault.Error) {
	snapshot, err := parseSnapshot(item.InputJSON)
	if err != nil {
		return RunView{}, fault.Internal("Run 输入快照损坏")
	}
	execSnapshot, execErr := s.parseExecutionSnapshot(item, snapshot)
	if execErr != nil {
		return RunView{}, execErr
	}
	view := RunView{
		ID: item.ID, OperationID: item.OperationID, State: string(item.State),
		ProfileID: item.ProfileID, PlanID: item.PlanID, DeviceKey: item.DeviceKey,
		CreatedAt: isoMillis(item.CreatedAtMs), StartedAt: isoPtr(item.StartedAtMs),
		FinishedAt: isoPtr(item.FinishedAtMs), Revision: item.Revision,
		Links: RunLinks{Self: "/api/runs/" + item.ID, Stop: "/api/runs/" + item.ID + "/stop"},
	}
	view.Plan = buildPlanProjection(snapshot)
	if item.State.Active() {
		progress := execSnapshot.Progress
		view.Progress = &progress
	} else if len(item.ResultJSON) > 0 {
		var result run.Result
		if err := json.Unmarshal(item.ResultJSON, &result); err == nil {
			view.Result = &result
		}
	} else if len(item.ResultRef) > 0 {
		result, loadErr := s.readExternalResult(item.ID, item.ResultRef)
		if loadErr != nil {
			s.appendLog(context.Background(), logging.Record{
				Ts: clock.NowMillis(s.clock), Level: "error", Visibility: logging.VisibilityUser,
				Source: "system", Kind: "system", Tone: logging.ToneError, RunID: item.ID,
				Summary: "读取任务结果失败", Data: map[string]any{"error": loadErr.Error()}, Raw: loadErr.Error(),
			})
			return RunView{}, fault.Internal("Run 结果读取失败")
		}
		view.Result = result
	}
	if len(item.ErrorJSON) > 0 {
		var errView RunErrorView
		if err := json.Unmarshal(item.ErrorJSON, &errView); err == nil {
			view.Error = &errView
		}
	}
	if len(item.RecoveryJSON) > 0 {
		var recovery RecoveryView
		if err := json.Unmarshal(item.RecoveryJSON, &recovery); err == nil {
			view.Recovery = &recovery
		}
	}
	return view, nil
}

func buildPlanProjection(snapshot RunInputSnapshot) *run.PlanSnapshot {
	steps := make([]run.StepDefinition, 0, len(snapshot.Steps))
	for _, step := range snapshot.Steps {
		steps = append(steps, run.StepDefinition{
			Name: step.Name, Type: step.Type, Params: step.Params,
			Required: step.Required, SourceTaskKey: step.SourceTaskKey,
			Smart: step.Smart, Pinned: step.Pinned, TrainingOperators: step.TrainingOperators,
		})
	}
	return &run.PlanSnapshot{Steps: steps, OnFailure: run.NormalizeFailurePolicy(snapshot.OnFailure)}
}

func (s *RunService) GetRun(ctx context.Context, runID string) (RunView, *fault.Error) {
	item, err := s.repo.GetRun(ctx, runID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return RunView{}, fault.NotFound("run.not_found", "Run 不存在", "未找到指定 Run")
		}
		return RunView{}, fault.Internal("读取 Run 失败")
	}
	return s.projectRun(*item)
}

func (s *RunService) ListRuns(ctx context.Context, state, cursor string, limit int) (RunListPage, *fault.Error) {
	if limit == 0 {
		limit = 50
	}
	if limit < 1 || limit > 200 {
		return RunListPage{}, fault.Validation("/limit", "validation.invalid_argument", "limit 必须在 1 至 200 之间")
	}
	filter := RunListFilter{Limit: limit}
	switch state {
	case "active":
		filter.Active = true
	case "terminal":
		filter.Terminal = true
	case "":
	default:
		return RunListPage{}, fault.Validation("/state", "validation.invalid_argument", "state 必须是 active 或 terminal")
	}
	after, ok := decodeSequenceCursor(cursor)
	if !ok {
		return RunListPage{}, fault.Validation("/cursor", "validation.invalid_argument", "cursor 不合法")
	}
	filter.AfterSequence = after
	items, hasMore, err := s.repo.ListRuns(ctx, filter)
	if err != nil {
		return RunListPage{}, fault.Internal("读取 Run 列表失败")
	}
	views := make([]RunView, 0, len(items))
	for _, item := range items {
		view, viewErr := s.projectRun(*item)
		if viewErr != nil {
			return RunListPage{}, viewErr
		}
		views = append(views, view)
	}
	page := RunListPage{Items: views}
	if hasMore && len(items) > 0 {
		next := encodeSequenceCursor(items[len(items)-1].Sequence)
		page.NextCursor = &next
	}
	return page, nil
}

func (s *RunService) RunEvents(ctx context.Context, runID, cursor string, limit int) (RunEventPage, *fault.Error) {
	if _, err := s.repo.GetRun(ctx, runID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return RunEventPage{}, fault.NotFound("run.not_found", "Run 不存在", "未找到指定 Run")
		}
		return RunEventPage{}, fault.Internal("读取 Run 失败")
	}
	if limit == 0 {
		limit = 200
	}
	if limit < 1 || limit > 1000 {
		return RunEventPage{}, fault.Validation("/limit", "validation.invalid_argument", "limit 必须在 1 至 1000 之间")
	}
	after, ok := decodeSeqCursor(cursor)
	if !ok {
		return RunEventPage{}, fault.Validation("/cursor", "validation.invalid_argument", "cursor 不合法")
	}
	events, err := s.repo.ListEvents(ctx, runID, after, limit)
	if err != nil {
		return RunEventPage{}, fault.Internal("读取事件失败")
	}
	views := make([]RunEventView, 0, len(events))
	nextSeq := after
	for _, event := range events {
		views = append(views, RunEventView{
			Seq: event.Seq, At: isoMillis(event.AtMs), Type: event.Type, Payload: event.PayloadJSON,
		})
		if event.Seq > nextSeq {
			nextSeq = event.Seq
		}
	}
	return RunEventPage{Items: views, NextCursor: encodeSeqCursor(nextSeq)}, nil
}
