package usecase

import (
	"fmt"
	"strings"
	"sync"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

type coreLogFormatter struct {
	mu          sync.Mutex
	taskStartAt map[int]int64
}

func (f *coreLogFormatter) Format(event CoreEvent, runID string, stepIndex *int, profileID string, nowMs int64) logging.Record {
	ts := event.AtMs
	if ts <= 0 {
		ts = nowMs
	}
	taskID := int(event.TaskID)
	rec := logging.Record{
		Ts:         ts,
		Level:      "debug",
		Visibility: logging.VisibilityDebug,
		Source:     "maa",
		Kind:       "raw",
		Tone:       logging.ToneMuted,
		RunID:      runID,
		TaskChain:  event.TaskChain,
		TaskID:     taskID,
		What:       event.Type,
	}
	if stepIndex != nil {
		copied := *stepIndex
		rec.StepIndex = &copied
	}
	details := parseDetails(event.Details)
	data := map[string]any{}
	if profileID != "" {
		data["profileId"] = profileID
	}

	switch event.Type {
	case "TaskChainStart":
		f.formatTaskChainStart(&rec, taskID, ts, event.TaskChain)
	case "TaskChainCompleted":
		f.formatTaskChainCompleted(&rec, data, taskID, ts, event.TaskChain)
	case "TaskChainError":
		f.formatTaskChainError(&rec, data, taskID, ts, event, details)
	case "TaskChainStopped":
		f.formatTaskChainStopped(&rec, data, taskID, ts, event.TaskChain)
	case "SubTaskExtraInfo":
		f.formatSubTaskExtraInfo(&rec, data, event, details)
	case "SubTaskStart":
		f.formatSubTaskStart(&rec, data, event, details)
	case "SubTaskCompleted", "SubTaskStopped", "AsyncCallInfo":
		f.formatDebugEvent(&rec, event)
	case "ConnectionInfo":
		formatConnectionInfo(&rec, data, event, details)
	case "InitFailed", "InternalError", "SubTaskError", "SessionFault", "CoreClosed":
		f.formatErrorEvent(&rec, data, event, details)
	default:
		f.formatDebugEvent(&rec, event)
	}

	if len(data) > 0 {
		rec.Data = data
	}
	return rec
}

func (f *coreLogFormatter) clearTaskStarts() {
	f.mu.Lock()
	f.taskStartAt = nil
	f.mu.Unlock()
}

func (f *coreLogFormatter) recordTaskStart(taskID int, ts int64) {
	f.mu.Lock()
	if f.taskStartAt == nil {
		f.taskStartAt = map[int]int64{}
	}
	f.taskStartAt[taskID] = ts
	f.mu.Unlock()
}

func (f *coreLogFormatter) popTaskElapsed(taskID int, ts int64) (int64, bool) {
	f.mu.Lock()
	startAt, ok := f.taskStartAt[taskID]
	if ok {
		delete(f.taskStartAt, taskID)
	}
	f.mu.Unlock()
	if !ok || ts < startAt {
		return 0, false
	}
	return ts - startAt, true
}

func (f *coreLogFormatter) formatTaskChainStart(rec *logging.Record, taskID int, ts int64, taskChain string) {
	f.recordTaskStart(taskID, ts)
	rec.Level = "info"
	rec.Visibility = logging.VisibilityUser
	rec.Kind = "section"
	rec.Tone = logging.ToneDefault
	rec.CardSplit = logging.CardSplitBefore
	rec.Summary = "开始任务：" + taskChainDisplayName(taskChain)
}

func (f *coreLogFormatter) formatTaskChainCompleted(rec *logging.Record, data map[string]any, taskID int, ts int64, taskChain string) {
	rec.Level = "info"
	rec.Visibility = logging.VisibilityUser
	rec.Kind = "milestone"
	rec.Tone = logging.ToneSuccess
	rec.CardSplit = logging.CardSplitAfter
	name := taskChainDisplayName(taskChain)
	if elapsed, ok := f.popTaskElapsed(taskID, ts); ok {
		data["elapsedMs"] = elapsed
		rec.Summary = fmt.Sprintf("完成任务：%s（耗时 %s）", name, formatElapsed(elapsed))
		return
	}
	rec.Summary = "完成任务：" + name
}

func (f *coreLogFormatter) formatTaskChainError(rec *logging.Record, data map[string]any, taskID int, ts int64, event CoreEvent, details map[string]any) {
	rec.Level = "error"
	rec.Visibility = logging.VisibilityUser
	rec.Kind = "milestone"
	rec.Tone = logging.ToneError
	rec.CardSplit = logging.CardSplitAfter
	if elapsed, ok := f.popTaskElapsed(taskID, ts); ok {
		data["elapsedMs"] = elapsed
	}
	rawErr := firstNonEmptyString(details, "error", "why", "message")
	if rawErr != "" {
		data["error"] = rawErr
	}
	name := taskChainDisplayName(event.TaskChain)
	reason := translateTaskChainError(rawErr)
	if reason != "" {
		rec.Summary = fmt.Sprintf("任务失败：%s（%s）", name, reason)
	} else {
		rec.Summary = "任务失败：" + name
	}
	rec.Raw = rawDetailForEvent(event)
}

func (f *coreLogFormatter) formatTaskChainStopped(rec *logging.Record, data map[string]any, taskID int, ts int64, taskChain string) {
	rec.Level = "warn"
	rec.Visibility = logging.VisibilityUser
	rec.Kind = "milestone"
	rec.Tone = logging.ToneWarn
	rec.CardSplit = logging.CardSplitAfter
	name := taskChainDisplayName(taskChain)
	if elapsed, ok := f.popTaskElapsed(taskID, ts); ok {
		data["elapsedMs"] = elapsed
		rec.Summary = fmt.Sprintf("任务已停止：%s（耗时 %s）", name, formatElapsed(elapsed))
		return
	}
	rec.Summary = "任务已停止：" + name
}

func (f *coreLogFormatter) formatSubTaskExtraInfo(rec *logging.Record, data map[string]any, event CoreEvent, details map[string]any) {
	rec.SubTask = event.What
	switch event.What {
	case "StageDrops":
		formatStageDrops(rec, data, details)
	case "FightTimes":
		formatFightTimes(rec, data, details)
	case "SanityBeforeStage":
		formatSanityBeforeStage(rec, data, details)
	case "RecruitTagsDetected":
		formatRecruitTagsDetected(rec, data, details)
	case "RecruitPreservedTag":
		formatRecruitPreservedTag(rec, data, details)
	case "RecruitResult":
		formatRecruitResult(rec, data, details)
	case "EnterFacility":
		formatEnterFacility(rec, data, details)
	case "CopilotAction":
		formatCopilotAction(rec, data, details)
	case "DepotInfo":
		formatDepotInfo(rec, data, details)
	case "OperBoxInfo":
		formatOperBoxInfo(rec, data, details)
	default:
		if isRoguelikeLogWhat(event.What) {
			formatRoguelikeEvent(rec, data, event.What, details)
			return
		}
		rec.Level = "debug"
		rec.Visibility = logging.VisibilityDebug
		rec.Kind = "raw"
		rec.Tone = logging.ToneMuted
		if event.What != "" {
			rec.Summary = "调试事件：" + event.What
		} else {
			rec.Summary = "调试事件：SubTaskExtraInfo"
		}
		rec.Raw = rawDetailForEvent(event)
	}
}

func (f *coreLogFormatter) formatSubTaskStart(rec *logging.Record, data map[string]any, event CoreEvent, details map[string]any) {
	taskName := event.What
	if t, ok := stringField(details, "task"); ok {
		taskName = t
	}
	rec.SubTask = taskName
	if spec, ok := subTaskStartWhitelist[taskName]; ok {
		rec.Level = spec.level
		rec.Visibility = logging.VisibilityUser
		rec.Kind = spec.kind
		rec.Tone = spec.tone
		rec.CardSplit = spec.cardSplit
		rec.Summary = spec.summary
		if taskName != "" {
			data["task"] = taskName
		}
		return
	}
	rec.Level = "debug"
	rec.Visibility = logging.VisibilityDebug
	rec.Kind = "raw"
	rec.Tone = logging.ToneMuted
	if taskName != "" {
		rec.Summary = "子任务开始：" + taskName
	} else {
		rec.Summary = "子任务开始"
	}
	rec.Raw = rawDetailForEvent(event)
}

func (f *coreLogFormatter) formatDebugEvent(rec *logging.Record, event CoreEvent) {
	rec.Level = "debug"
	rec.Visibility = logging.VisibilityDebug
	rec.Kind = "raw"
	rec.Tone = logging.ToneMuted
	if event.What != "" {
		rec.SubTask = event.What
		rec.Summary = fmt.Sprintf("%s：%s", event.Type, event.What)
	} else {
		rec.Summary = event.Type
	}
	rec.Raw = rawDetailForEvent(event)
}

func (f *coreLogFormatter) formatErrorEvent(rec *logging.Record, data map[string]any, event CoreEvent, details map[string]any) {
	detail := firstNonEmptyString(details, "error", "why", "message")
	raw := rawDetailForEvent(event)
	if event.Type == "SubTaskError" && event.What == "" && detail == "" && (raw == "" || raw == "{}") {
		rec.Level = "debug"
		rec.Visibility = logging.VisibilityDebug
		rec.Kind = "raw"
		rec.Tone = logging.ToneMuted
		rec.Summary = "子任务识别未命中或重试"
		return
	}
	rec.Level = "error"
	rec.Visibility = logging.VisibilityUser
	rec.Kind = "system"
	rec.Tone = logging.ToneError
	if event.Type == "SubTaskError" && event.What != "" {
		rec.SubTask = event.What
	}
	if detail != "" {
		data["error"] = detail
	}
	switch event.Type {
	case "InitFailed":
		rec.Summary = "Core 初始化失败"
	case "InternalError":
		rec.Summary = "Core 内部错误"
	case "SubTaskError":
		if event.What != "" {
			rec.Summary = "子任务出错：" + event.What
		} else {
			rec.Summary = "子任务出错"
		}
	case "SessionFault":
		f.clearTaskStarts()
		rec.Summary = "Core 会话发生故障"
	case "CoreClosed":
		f.clearTaskStarts()
		rec.Summary = "Core 事件通道已关闭"
	}
	if detail != "" {
		translated := translateTaskChainError(detail)
		if translated != "" {
			rec.Summary = rec.Summary + "（" + translated + "）"
		}
	}
	rec.Raw = raw
}

func rawDetailForEvent(event CoreEvent) string {
	switch {
	case len(event.Details) > 0:
		return strings.TrimSpace(string(event.Details))
	case len(event.Raw) > 0:
		return strings.TrimSpace(string(event.Raw))
	default:
		return ""
	}
}

func isGlobalCoreEvent(eventType string) bool {
	switch eventType {
	case "ConnectionInfo", "InitFailed", "InternalError", "SessionFault", "CoreClosed":
		return true
	default:
		return false
	}
}
