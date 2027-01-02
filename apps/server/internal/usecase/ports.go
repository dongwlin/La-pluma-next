package usecase

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/plan"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

var (
	ErrNotFound         = errors.New("not found")
	ErrConflict         = errors.New("conflict")
	ErrStateConflict    = errors.New("run state conflict")
	ErrRevisionConflict = errors.New("setting revision conflict")
	ErrCoreUnavailable  = errors.New("core unavailable")
)

type CoreEvent struct {
	Type      string
	What      string
	TaskChain string
	TaskID    int64
	Details   json.RawMessage
	Raw       json.RawMessage
	AtMs      int64
}

type CoreConnection struct {
	ADBPath         string
	Address         string
	Config          string
	Preset          string
	ClientType      string
	InstanceOptions map[string]any
}

type CoreState struct {
	Available bool
	Version   string
	Connected bool
	Poisoned  bool
}

type CoreFault struct {
	Reason string
	Error  string
}

type CorePort interface {
	Available() bool
	EnsureConnection(ctx context.Context, connection CoreConnection) error
	StartTask(ctx context.Context, taskType string, params json.RawMessage) error
	Stop(ctx context.Context) error
	WaitIdle(ctx context.Context) error
	Events() <-chan CoreEvent
	Faults() <-chan CoreFault
	State() CoreState
	Close(ctx context.Context) error
}

type DeviceProbe struct {
	State   string
	Message string
	Devices string
}

type DiscoveredDevice struct {
	Address string `json:"address"`
	State   string `json:"state"`
	Details string `json:"details,omitempty"`
	ADBPath string `json:"adbPath,omitempty"`
	Source  string `json:"source"`
}

type DeviceDiscoveryRequest struct {
	ADBPath    string
	Address    string
	Preset     string
	ClientType string
}

type DeviceDiscoveryResult struct {
	Success bool               `json:"success"`
	Devices []DiscoveredDevice `json:"devices"`
	Message string             `json:"message,omitempty"`
}

type DeviceProbePort interface {
	Probe(ctx context.Context, adbPath, address string) (DeviceProbe, error)
	Screenshot(ctx context.Context, adbPath, address string) ([]byte, error)
	Discover(ctx context.Context, adbPath string) ([]DiscoveredDevice, error)
}

type ADBPathResolver interface {
	ResolveADBPath(value string) (string, error)
}

type DeviceRuntimeRequest struct {
	Preset     string
	ClientType string
	ADBPath    string
	Address    string
}

type DeviceRuntimeStatus struct {
	Address string
	Running bool
	Detail  string
}

type DeviceRuntimePort interface {
	Prepare(ctx context.Context, request DeviceRuntimeRequest) (DeviceRuntimeStatus, error)
	Status(ctx context.Context, request DeviceRuntimeRequest) (DeviceRuntimeStatus, error)
	Stop(ctx context.Context, request DeviceRuntimeRequest) error
	Discover(ctx context.Context, request DeviceRuntimeRequest) ([]DiscoveredDevice, error)
}

type ActiveRunInterrupter interface {
	InterruptActive(ctx context.Context, source, reason string)
}

type IdempotencyRecord struct {
	Scope       string
	Key         string
	RunID       string
	InputHash   string
	CreatedAtMs int64
}

type EventWrite struct {
	Type        string
	PayloadJSON json.RawMessage
	AtMs        int64
}

type RunUpdate struct {
	RunID           string
	FromState       string
	ToState         string
	StartedAtMs     *int64
	FinishedAtMs    *int64
	UpdatedAtMs     int64
	ResultJSON      *json.RawMessage
	ResultRef       *json.RawMessage
	ErrorJSON       *json.RawMessage
	RecoveryJSON    *json.RawMessage
	ProgressJSON    *json.RawMessage
	StopIntent      *string
	ClearStopIntent bool
	StartIntent     *bool
	Events          []EventWrite
}

type RunListFilter struct {
	Active        bool
	Terminal      bool
	AfterSequence int64
	Limit         int
}

type RecoveredRun struct {
	ID            string
	PreviousState string
}

type RunRepository interface {
	FindIdempotency(ctx context.Context, scope, key string) (IdempotencyRecord, bool, error)
	DeviceBusy(ctx context.Context, deviceKey string) (bool, error)
	CreateRun(ctx context.Context, item *run.Run, idem *IdempotencyRecord, initialEvents []EventWrite) error
	GetRun(ctx context.Context, id string) (*run.Run, error)
	ListRuns(ctx context.Context, filter RunListFilter) ([]*run.Run, bool, error)
	UpdateRun(ctx context.Context, update RunUpdate) (int64, error)
	AppendEvents(ctx context.Context, runID string, events []EventWrite, progressJSON *json.RawMessage, updatedAtMs int64) (int64, error)
	ListEvents(ctx context.Context, runID string, afterSeq int64, limit int) ([]run.Event, error)
	RecoverInterrupted(ctx context.Context, nowMs int64) ([]RecoveredRun, error)
}

type SettingRecord struct {
	Namespace    string
	Revision     int64
	DocumentJSON json.RawMessage
	UpdatedAtMs  int64
}

type SettingsRepository interface {
	GetSetting(ctx context.Context, namespace string) (SettingRecord, bool, error)
	PutSetting(ctx context.Context, namespace string, document json.RawMessage, expectedRevision *int64, nowMs int64) (SettingRecord, error)
}

type ProfileImportCandidate struct {
	Name string `json:"name"`
}

type LegacyProfileRecord struct {
	Connection      profile.Connection
	InstanceOptions map[string]any
}

type LegacyProfileSource interface {
	ListCandidates() ([]ProfileImportCandidate, error)
	ReadCandidate(name string) (LegacyProfileRecord, error)
}

type ProfileRepository interface {
	ListProfiles(ctx context.Context) ([]profile.Profile, error)
	GetProfile(ctx context.Context, id string) (*profile.Profile, error)
	CreateProfile(ctx context.Context, item *profile.Profile) error
	UpdateProfile(ctx context.Context, item *profile.Profile) error
	DeleteProfile(ctx context.Context, id string, deleteData bool) ([]string, error)
	SetActiveProfile(ctx context.Context, id string, nowMs int64) error
	ProfileNameExists(ctx context.Context, name, excludeID string) (bool, error)
	HasActiveRunForProfile(ctx context.Context, id string) (bool, error)
	CountProfiles(ctx context.Context) (int, error)
	ActiveProfile(ctx context.Context) (*profile.Profile, error)
}

type ProfileSettingTransaction interface {
	UpdateProfileAndSetting(ctx context.Context, item *profile.Profile, namespace string, document json.RawMessage, expectedRevision *int64, nowMs int64) error
}

type PlanRepository interface {
	FindIdempotency(ctx context.Context, scope, key string) (IdempotencyRecord, bool, error)
	ListPlans(ctx context.Context) ([]plan.Plan, error)
	GetPlan(ctx context.Context, id string) (*plan.Plan, error)
	CreatePlan(ctx context.Context, item *plan.Plan) error
	UpdatePlan(ctx context.Context, item *plan.Plan) error
	UpdatePlanWithSchedule(ctx context.Context, item *plan.Plan, schedule *plan.Schedule) error
	DeletePlan(ctx context.Context, id string) error
	HasActiveRunForPlan(ctx context.Context, id string) (bool, error)
	PutPlanSchedule(ctx context.Context, planID string, schedule plan.Schedule) error
	UpdatePlanScheduleRegistration(ctx context.Context, planID string, registeredAtMs *int64, lastError *string) error
}

type ScheduleSyncer interface {
	ReconcilePlan(ctx context.Context, planID string)
	ReconcileAll(ctx context.Context)
}

type ProfileScheduleSyncer interface {
	ReconcileProfile(ctx context.Context, profileID string) (bool, bool, string)
}

type TaskParamResolver interface {
	Resolve(taskType string, params json.RawMessage) (json.RawMessage, error)
}

type LogFileInfo struct {
	RunID       string
	Filename    string
	SizeBytes   int64
	UpdatedAtMs int64
}

type LogFileStore interface {
	Append(record logging.Record) error
	QueryRun(runID string, afterSeq uint64, limit int) ([]logging.Record, bool, error)
	ListFiles() ([]LogFileInfo, error)
	Prune(nowMs int64, maxAgeMs int64, maxBytes int64) (int, int64, error)
}

type SnapshotRecord struct {
	ProfileID    string
	Kind         string
	CapturedAtMs int64
	PayloadJSON  json.RawMessage
	SHA256       string
}

type RecognitionRepository interface {
	GetSnapshot(ctx context.Context, profileID, kind string) (*SnapshotRecord, bool, error)
	PutSnapshot(ctx context.Context, record SnapshotRecord) error
}

type DropItem struct {
	Name   string `json:"name"`
	Count  int    `json:"count"`
	ItemID string `json:"itemId,omitempty"`
}

type DropRecord struct {
	ID           int64
	ProfileID    string
	BusinessDate string
	OccurredAtMs int64
	Stage        string
	Times        int
	Sanity       *int
	SanityBefore *int
	MaxSanity    *int
	Medicine     float64
	Stone        float64
	Source       string
	Mode         string
	Items        []DropItem
	RecordKey    *string
}

type DropFilter struct {
	ProfileID string
	FromDate  string
	ToDate    string
	Stage     string
	Item      string
	AfterID   int64
	Limit     int
}

type DropRepository interface {
	InsertDropRecord(ctx context.Context, item DropRecord) error
	ListDropRecords(ctx context.Context, filter DropFilter) ([]DropRecord, bool, error)
}

type CopilotProgressRepository interface {
	ListCopilotProgress(ctx context.Context, profileID, setID string) (map[string]int64, error)
	SaveCopilotProgress(ctx context.Context, profileID, setID, entryKey string, completedAtMs int64) error
	ResetCopilotProgress(ctx context.Context, profileID, setID string) error
}
