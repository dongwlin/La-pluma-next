package maacore

import (
	"encoding/json"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
	"github.com/dongwlin/La-pluma-next/packages/maa-go"
)

var messageNames = map[maa.MessageID]string{
	maa.MessageInternalError:      "InternalError",
	maa.MessageInitFailed:         "InitFailed",
	maa.MessageConnectionInfo:     "ConnectionInfo",
	maa.MessageAllTasksCompleted:  "AllTasksCompleted",
	maa.MessageAsyncCallInfo:      "AsyncCallInfo",
	maa.MessageDestroyed:          "Destroyed",
	maa.MessageTaskChainError:     "TaskChainError",
	maa.MessageTaskChainStart:     "TaskChainStart",
	maa.MessageTaskChainCompleted: "TaskChainCompleted",
	maa.MessageTaskChainExtraInfo: "TaskChainExtraInfo",
	maa.MessageTaskChainStopped:   "TaskChainStopped",
	maa.MessageSubTaskError:       "SubTaskError",
	maa.MessageSubTaskStart:       "SubTaskStart",
	maa.MessageSubTaskCompleted:   "SubTaskCompleted",
	maa.MessageSubTaskExtraInfo:   "SubTaskExtraInfo",
	maa.MessageSubTaskStopped:     "SubTaskStopped",
	maa.MessageReportRequest:      "ReportRequest",
}

func messageName(id maa.MessageID) string {
	if name, ok := messageNames[id]; ok {
		return name
	}
	return "Unknown"
}

type eventEnvelope struct {
	What      string          `json:"what"`
	TaskChain string          `json:"taskchain"`
	TaskID    int64           `json:"taskid"`
	Details   json.RawMessage `json:"details"`
}

func convertEvent(event maa.Event) usecase.CoreEvent {
	raw := append(json.RawMessage(nil), event.JSON...)
	var envelope eventEnvelope
	_ = json.Unmarshal(event.JSON, &envelope)
	details := envelope.Details
	if len(details) > 0 {
		details = append(json.RawMessage(nil), details...)
	}
	return usecase.CoreEvent{
		Type:      messageName(event.MessageID),
		What:      envelope.What,
		TaskChain: envelope.TaskChain,
		TaskID:    envelope.TaskID,
		Details:   details,
		Raw:       raw,
		AtMs:      time.Now().UnixMilli(),
	}
}
