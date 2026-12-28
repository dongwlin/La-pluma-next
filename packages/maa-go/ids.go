package maa

// TaskID identifies a task accepted by Session.AppendTask. The zero value is
// the native rejection value and is never returned with a nil error.
type TaskID int32

// AsyncID identifies an asynchronous submission and is the only key used to
// associate its completion.
type AsyncID int32

// MessageID identifies the kind of a callback message.
type MessageID int32

const (
	MessageInternalError     MessageID = 0
	MessageInitFailed        MessageID = 1
	MessageConnectionInfo    MessageID = 2
	MessageAllTasksCompleted MessageID = 3
	MessageAsyncCallInfo     MessageID = 4
	MessageDestroyed         MessageID = 5

	MessageTaskChainError     MessageID = 10000
	MessageTaskChainStart     MessageID = 10001
	MessageTaskChainCompleted MessageID = 10002
	MessageTaskChainExtraInfo MessageID = 10003
	MessageTaskChainStopped   MessageID = 10004

	MessageSubTaskError     MessageID = 20000
	MessageSubTaskStart     MessageID = 20001
	MessageSubTaskCompleted MessageID = 20002
	MessageSubTaskExtraInfo MessageID = 20003
	MessageSubTaskStopped   MessageID = 20004

	MessageReportRequest MessageID = 30000
)
