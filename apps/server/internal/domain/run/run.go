package run

import (
	"encoding/json"
	"errors"
)

type State string

const (
	StateQueued      State = "queued"
	StateRunning     State = "running"
	StatePaused      State = "paused"
	StateStopping    State = "stopping"
	StateSucceeded   State = "succeeded"
	StateFailed      State = "failed"
	StateStopped     State = "stopped"
	StateInterrupted State = "interrupted"
)

type StepState string

const (
	StepNotStarted StepState = "not_started"
	StepRunning    StepState = "running"
	StepSucceeded  StepState = "succeeded"
	StepFailed     StepState = "failed"
	StepSkipped    StepState = "skipped"
	StepStopped    StepState = "stopped"
	StepUnknown    StepState = "unknown"
)

type Completion string

const (
	CompletionComplete Completion = "complete"
	CompletionPartial  Completion = "partial"
	CompletionNone     Completion = "none"
)

type FailurePolicy string

const (
	FailureStop     FailurePolicy = "stop"
	FailureContinue FailurePolicy = "continue"
)

const (
	OperationRunTask       = "run_task"
	OperationRunDailyChain = "run_daily_chain"
)

const (
	EventState           = "state"
	EventStep            = "step"
	EventProgress        = "progress"
	EventTerminal        = "terminal"
	EventGap             = "event_gap"
	EventEventsTruncated = "events_truncated"
)

const (
	RecoveryServerRestart  = "server_restart"
	RecoveryMigration      = "migration"
	RecoveryEnginePoisoned = "engine_poisoned"
	RecoveryCrash          = "crash"
)

var (
	ErrInvalidTransition = errors.New("invalid run state transition")
	ErrTerminalImmutable = errors.New("terminal run state is immutable")
	ErrInvalidStepState  = errors.New("invalid step state transition")
)

func (s State) Terminal() bool {
	switch s {
	case StateSucceeded, StateFailed, StateStopped, StateInterrupted:
		return true
	}
	return false
}

func (s State) Active() bool {
	return !s.Terminal()
}

func ValidState(s State) bool {
	switch s {
	case StateQueued, StateRunning, StatePaused, StateStopping, StateSucceeded, StateFailed, StateStopped, StateInterrupted:
		return true
	}
	return false
}

func ValidStepState(s StepState) bool {
	switch s {
	case StepNotStarted, StepRunning, StepSucceeded, StepFailed, StepSkipped, StepStopped, StepUnknown:
		return true
	}
	return false
}

func (s StepState) Terminal() bool {
	switch s {
	case StepSucceeded, StepFailed, StepSkipped, StepStopped, StepUnknown:
		return true
	}
	return false
}

func (f FailurePolicy) Valid() bool {
	return f == FailureStop || f == FailureContinue
}

func NormalizeFailurePolicy(value string) FailurePolicy {
	if value == "continue" {
		return FailureContinue
	}
	return FailureStop
}

func Transition(from, to State) error {
	if from.Terminal() {
		if from == to {
			return nil
		}
		return ErrTerminalImmutable
	}
	allowed := map[State]map[State]bool{
		StateQueued: {
			StateRunning:     true,
			StateStopped:     true,
			StateInterrupted: true,
		},
		StateRunning: {
			StateRunning:     true,
			StatePaused:      true,
			StateStopping:    true,
			StateSucceeded:   true,
			StateFailed:      true,
			StateInterrupted: true,
		},
		StatePaused: {
			StateQueued:      true,
			StateStopped:     true,
			StateInterrupted: true,
		},
		StateStopping: {
			StateStopped:     true,
			StateInterrupted: true,
		},
	}
	if allowed[from][to] {
		return nil
	}
	return ErrInvalidTransition
}

func TransitionStep(from, to StepState) error {
	if !ValidStepState(from) || !ValidStepState(to) {
		return ErrInvalidStepState
	}
	if from.Terminal() {
		if from == to {
			return nil
		}
		return ErrInvalidStepState
	}
	if from == StepNotStarted && (to == StepRunning || to == StepSucceeded || to == StepFailed || to == StepSkipped || to == StepStopped || to == StepUnknown) {
		return nil
	}
	if from == StepRunning && (to == StepSucceeded || to == StepFailed || to == StepStopped || to == StepUnknown) {
		return nil
	}
	return ErrInvalidStepState
}

type StepDefinition struct {
	Name          string          `json:"name,omitempty"`
	Type          string          `json:"type"`
	Params        json.RawMessage `json:"params,omitempty"`
	Required      bool            `json:"required"`
	SourceTaskKey string          `json:"sourceTaskKey,omitempty"`
}

type PlanSnapshot struct {
	Steps     []StepDefinition `json:"steps"`
	OnFailure FailurePolicy    `json:"onFailure"`
}

type ErrorInfo struct {
	Code       string         `json:"code"`
	Message    string         `json:"message"`
	Details    map[string]any `json:"details,omitempty"`
	Retryable  bool           `json:"retryable"`
	StatusCode int            `json:"statusCode,omitempty"`
}

type Recovery struct {
	Source        string `json:"source"`
	PreviousState string `json:"previousState,omitempty"`
	DeviceState   string `json:"deviceState"`
}

type Step struct {
	Index         int             `json:"index"`
	Name          string          `json:"name,omitempty"`
	Type          string          `json:"type"`
	Params        json.RawMessage `json:"params,omitempty"`
	Required      bool            `json:"required"`
	State         StepState       `json:"state"`
	Reason        string          `json:"reason,omitempty"`
	Error         *ErrorInfo      `json:"error,omitempty"`
	Data          json.RawMessage `json:"data,omitempty"`
	SourceTaskKey string          `json:"sourceTaskKey,omitempty"`
	StartedAtMs   *int64          `json:"-"`
	FinishedAtMs  *int64          `json:"-"`
}

func (s Step) Terminal() bool {
	return s.State.Terminal()
}

func (s Step) Failed() bool {
	return s.State == StepFailed || s.State == StepUnknown
}

type StepResult struct {
	Index         int             `json:"index"`
	State         StepState       `json:"state"`
	Type          string          `json:"type"`
	Required      bool            `json:"required"`
	Data          json.RawMessage `json:"data,omitempty"`
	Error         *ErrorInfo      `json:"error,omitempty"`
	Reason        string          `json:"reason,omitempty"`
	SourceTaskKey string          `json:"sourceTaskKey,omitempty"`
	StartedAt     *string         `json:"startedAt,omitempty"`
	FinishedAt    *string         `json:"finishedAt,omitempty"`
}

type Summary struct {
	Total     int `json:"total"`
	Succeeded int `json:"succeeded"`
	Failed    int `json:"failed"`
	Skipped   int `json:"skipped"`
	Stopped   int `json:"stopped"`
	Unknown   int `json:"unknown"`
}

type Result struct {
	Completion Completion   `json:"completion"`
	Steps      []StepResult `json:"steps"`
	Summary    Summary      `json:"summary"`
}

type ProfileProgress struct {
	ProfileID   string `json:"profileId"`
	ProfileName string `json:"profileName,omitempty"`
	Status      string `json:"status"`
}

type StepProgress struct {
	Index    int             `json:"index"`
	Type     string          `json:"type"`
	State    StepState       `json:"state"`
	Progress json.RawMessage `json:"progress,omitempty"`
}

type Progress struct {
	PlanID              string            `json:"planId,omitempty"`
	CurrentProfileIndex *int              `json:"currentProfileIndex,omitempty"`
	TotalProfiles       int               `json:"totalProfiles,omitempty"`
	Profiles            []ProfileProgress `json:"profiles,omitempty"`
	CurrentStep         int               `json:"currentStep"`
	TotalSteps          int               `json:"totalSteps"`
	CurrentType         string            `json:"currentType,omitempty"`
	Steps               []StepProgress    `json:"steps"`
	StopIntent          string            `json:"stopIntent,omitempty"`
	Degraded            bool              `json:"degraded,omitempty"`
	CurrentStage        json.RawMessage   `json:"currentStage,omitempty"`
}

type Run struct {
	ID               string
	OperationID      string
	State            State
	DeviceKey        string
	ProfileID        *string
	PlanID           *string
	InputJSON        json.RawMessage
	InputHash        string
	ResultJSON       json.RawMessage
	ResultRef        json.RawMessage
	ErrorJSON        json.RawMessage
	ProgressJSON     json.RawMessage
	Sequence         int64
	TerminalSequence *int64
	CreatedAtMs      int64
	StartedAtMs      *int64
	UpdatedAtMs      *int64
	FinishedAtMs     *int64
	Revision         int64
	StartIntent      bool
	StopIntent       *string
	RecoveryJSON     json.RawMessage
	TriggerJSON      json.RawMessage
	Plan             json.RawMessage
	Steps            []Step
	Events           []Event
}

type Event struct {
	RunID       string          `json:"-"`
	Seq         int64           `json:"seq"`
	AtMs        int64           `json:"at"`
	Type        string          `json:"type"`
	PayloadJSON json.RawMessage `json:"payload,omitempty"`
}

func Summarize(steps []Step) Summary {
	summary := Summary{Total: len(steps)}
	for _, step := range steps {
		switch step.State {
		case StepSucceeded:
			summary.Succeeded++
		case StepFailed:
			summary.Failed++
		case StepSkipped:
			summary.Skipped++
		case StepStopped:
			summary.Stopped++
		case StepUnknown:
			summary.Unknown++
			summary.Failed++
		}
	}
	return summary
}

func CompletionOf(steps []Step) Completion {
	if len(steps) == 0 {
		return CompletionNone
	}
	anyDone := false
	partial := false
	for _, step := range steps {
		switch step.State {
		case StepSucceeded:
			anyDone = true
		case StepSkipped:
			partial = true
			anyDone = true
		case StepFailed, StepUnknown:
			summary := Summarize([]Step{step})
			if step.Required {
				if summary.Failed > 0 {
					return CompletionNone
				}
			} else {
				partial = true
				anyDone = true
			}
		case StepStopped:
			return CompletionNone
		}
	}
	if !anyDone {
		return CompletionNone
	}
	if partial {
		return CompletionPartial
	}
	return CompletionComplete
}

func Outcome(steps []Step) (State, Completion) {
	if len(steps) == 0 {
		return StateSucceeded, CompletionComplete
	}
	requiredFailed := false
	optionalFailed := false
	stopped := false
	unknownRequired := false
	for _, step := range steps {
		if step.State == StepStopped {
			stopped = true
		}
		if step.State == StepFailed || step.State == StepUnknown {
			if step.Required {
				requiredFailed = true
				if step.State == StepUnknown {
					unknownRequired = true
				}
			} else {
				optionalFailed = true
			}
		}
	}
	if stopped {
		return StateStopped, CompletionNone
	}
	if unknownRequired {
		return StateInterrupted, CompletionNone
	}
	if requiredFailed {
		return StateFailed, CompletionNone
	}
	if optionalFailed {
		return StateSucceeded, CompletionPartial
	}
	completion := CompletionComplete
	for _, step := range steps {
		if step.State == StepSkipped {
			completion = CompletionPartial
		}
	}
	if completion == CompletionComplete {
		for _, step := range steps {
			if step.State != StepSucceeded {
				return StateSucceeded, CompletionNone
			}
		}
	}
	return StateSucceeded, completion
}

func BuildResult(steps []Step, completion Completion) Result {
	results := make([]StepResult, 0, len(steps))
	for _, step := range steps {
		results = append(results, StepResult{
			Index:         step.Index,
			State:         step.State,
			Type:          step.Type,
			Required:      step.Required,
			Data:          step.Data,
			Error:         step.Error,
			Reason:        step.Reason,
			SourceTaskKey: step.SourceTaskKey,
		})
	}
	return Result{
		Completion: completion,
		Steps:      results,
		Summary:    Summarize(steps),
	}
}
