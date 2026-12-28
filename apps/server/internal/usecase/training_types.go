package usecase

import (
	"context"
)

type TrainingReference interface {
	GameDataCatalog
	OperatorMaterialsDocument(ctx context.Context) ([]byte, bool, error)
	MaterialFormulasDocument(ctx context.Context) ([]byte, bool, error)
	MaterialsDocument(ctx context.Context) ([]byte, bool, error)
	PenguinDropDataDocument(ctx context.Context) ([]byte, bool, error)
}

type OperatorCatalog interface {
	ListOperators(ctx context.Context) []OperatorView
}

type TrainingMaterialRequirement struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type TrainingElitePlan struct {
	LMD       int                           `json:"lmd,omitempty"`
	Materials []TrainingMaterialRequirement `json:"materials,omitempty"`
	Chips     []TrainingMaterialRequirement `json:"chips,omitempty"`
}

type OperatorMaterialData struct {
	ID         string             `json:"id,omitempty"`
	Name       string             `json:"name"`
	Rarity     int                `json:"rarity,omitempty"`
	Profession string             `json:"profession,omitempty"`
	Elite1     *TrainingElitePlan `json:"elite1,omitempty"`
	Elite2     *TrainingElitePlan `json:"elite2,omitempty"`
}

type TrainingMaterialNeed struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Needed      int    `json:"needed"`
	Have        int    `json:"have"`
	StillNeeded int    `json:"stillNeeded"`
}

type LMDRequirement struct {
	Needed      int `json:"needed"`
	Have        int `json:"have"`
	StillNeeded int `json:"stillNeeded"`
}

type TrainingMaterialCalculation struct {
	Materials  []TrainingMaterialNeed
	LMD        LMDRequirement
	IsComplete bool
}

type TrainingFlowSync struct {
	Status         string  `json:"status"`
	FlowName       string  `json:"flowName"`
	TaskName       string  `json:"taskName"`
	Mode           string  `json:"mode,omitempty"`
	SyncedRevision *string `json:"syncedRevision,omitempty"`
	Error          *string `json:"error,omitempty"`
}

type TrainingQueueItemView struct {
	OperatorID   string                 `json:"operatorId"`
	CurrentElite int                    `json:"currentElite"`
	TargetElite  int                    `json:"targetElite"`
	Priority     int                    `json:"priority,omitempty"`
	Status       string                 `json:"status,omitempty"`
	AddedAt      string                 `json:"addedAt,omitempty"`
	Operator     map[string]any         `json:"operator"`
	Materials    []TrainingMaterialNeed `json:"materials"`
	LMD          LMDRequirement         `json:"lmd"`
	Progress     int                    `json:"progress"`
	IsComplete   bool                   `json:"isComplete"`
	Extra        map[string]any         `json:"-"`
}

type TrainingQueueSnapshot struct {
	ProfileID   string                  `json:"profileId"`
	Revision    string                  `json:"revision"`
	Queue       []TrainingQueueItemView `json:"queue"`
	Settings    map[string]any          `json:"settings"`
	LastUpdated string                  `json:"lastUpdated"`
	GameDate    string                  `json:"gameDate"`
	ClientType  string                  `json:"clientType"`
	FlowSync    TrainingFlowSync        `json:"flowSync"`
}

type TrainingOperatorRecognitionSummary struct {
	Status       string   `json:"status"`
	RecognizedAt *string  `json:"recognizedAt"`
	Total        int      `json:"total"`
	Owned        int      `json:"owned"`
	Unknown      int      `json:"unknown"`
	Missing      []string `json:"missing"`
}

type TrainingOperatorCandidate struct {
	ID              string                        `json:"id"`
	Name            string                        `json:"name"`
	Rarity          int                           `json:"rarity"`
	Profession      string                        `json:"profession"`
	Position        string                        `json:"position,omitempty"`
	CurrentElite    int                           `json:"currentElite"`
	CurrentLevel    int                           `json:"currentLevel"`
	TargetElite     int                           `json:"targetElite"`
	Owned           bool                          `json:"owned"`
	Ownership       string                        `json:"ownership"`
	Potential       int                           `json:"potential"`
	HasMaterialData bool                          `json:"hasMaterialData"`
	Materials       map[string]*TrainingElitePlan `json:"materials"`
	CanTrain        bool                          `json:"canTrain"`
	DisabledReason  *string                       `json:"disabledReason"`
	TrainingStatus  string                        `json:"trainingStatus"`
}

type TrainingOperatorList struct {
	ProfileID   string                             `json:"profileId"`
	Operators   []TrainingOperatorCandidate        `json:"operators"`
	Count       int                                `json:"count"`
	Recognition TrainingOperatorRecognitionSummary `json:"recognition"`
}

type TrainingPlanStageMaterial struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type TrainingPlanStage struct {
	Stage        string                      `json:"stage"`
	StageID      string                      `json:"stageId,omitempty"`
	APCost       int                         `json:"apCost"`
	SanityPerRun int                         `json:"sanityPerRun"`
	DataSource   string                      `json:"dataSource"`
	Materials    []TrainingPlanStageMaterial `json:"materials"`
	TotalTimes   int                         `json:"totalTimes"`
	Sanity       int                         `json:"sanity"`
	IsOpen       bool                        `json:"isOpen"`
}

type TrainingMaterialHierarchyEntry struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	IconID      string `json:"iconId,omitempty"`
	Needed      int    `json:"needed"`
	Have        int    `json:"have"`
	StillNeeded int    `json:"stillNeeded"`
	Children    []any  `json:"children"`
}

type TrainingPlanOperator struct {
	ID           string                 `json:"id"`
	Name         string                 `json:"name"`
	Rarity       int                    `json:"rarity,omitempty"`
	CurrentElite int                    `json:"currentElite"`
	TargetElite  int                    `json:"targetElite"`
	Materials    []TrainingMaterialNeed `json:"materials"`
}

type TrainingPlanSummary struct {
	BacklogCount              int    `json:"backlogCount"`
	OpenStageCount            int    `json:"openStageCount"`
	ClosedStageCount          int    `json:"closedStageCount"`
	GameDate                  string `json:"gameDate"`
	ClientType                string `json:"clientType"`
	TodayOpenResourceStages   []any  `json:"todayOpenResourceStages"`
	TodayClosedResourceStages []any  `json:"todayClosedResourceStages"`
}

type TrainingPlan struct {
	ProfileID         string                           `json:"profileId"`
	QueueRevision     string                           `json:"queueRevision"`
	Mode              string                           `json:"mode"`
	ClientType        string                           `json:"clientType,omitempty"`
	GameDate          string                           `json:"gameDate,omitempty"`
	Operators         []TrainingPlanOperator           `json:"operators"`
	Materials         []TrainingMaterialNeed           `json:"materials,omitempty"`
	MaterialHierarchy []TrainingMaterialHierarchyEntry `json:"materialHierarchy"`
	Stages            []TrainingPlanStage              `json:"stages"`
	OpenStages        []TrainingPlanStage              `json:"openStages"`
	ClosedStages      []TrainingPlanStage              `json:"closedStages"`
	TotalSanity       int                              `json:"totalSanity"`
	EstimatedTime     int                              `json:"estimatedTime,omitempty"`
	Warnings          []string                         `json:"warnings"`
	DropDataInfo      map[string]any                   `json:"dropDataInfo,omitempty"`
	Summary           *TrainingPlanSummary             `json:"summary,omitempty"`
}

type TrainingScheduleSync struct {
	Attempted bool    `json:"attempted"`
	Success   bool    `json:"success"`
	Message   *string `json:"message"`
}

type TrainingApplyResult struct {
	Success       bool                 `json:"success"`
	ProfileID     string               `json:"profileId"`
	StageCount    int                  `json:"stageCount"`
	TotalStages   int                  `json:"totalStages"`
	HasFallback   bool                 `json:"hasFallback"`
	QueueUpdated  bool                 `json:"queueUpdated"`
	QueueRevision string               `json:"queueRevision"`
	FlowName      string               `json:"flowName"`
	TaskName      string               `json:"taskName"`
	FlowSync      TrainingFlowSync     `json:"flowSync"`
	ScheduleSync  TrainingScheduleSync `json:"scheduleSync"`
	Profile       *ProfileView         `json:"profile,omitempty"`
	Warnings      []string             `json:"warnings,omitempty"`
}

type TrainingSyncResult struct {
	Success       bool                 `json:"success,omitempty"`
	StageCount    int                  `json:"stageCount,omitempty"`
	TotalStages   int                  `json:"totalStages,omitempty"`
	HasFallback   bool                 `json:"hasFallback,omitempty"`
	QueueUpdated  bool                 `json:"queueUpdated"`
	QueueRevision string               `json:"queueRevision"`
	FlowName      string               `json:"flowName,omitempty"`
	TaskName      string               `json:"taskName,omitempty"`
	FlowSync      TrainingFlowSync     `json:"flowSync"`
	ScheduleSync  TrainingScheduleSync `json:"scheduleSync"`
	Warnings      []string             `json:"warnings,omitempty"`
}
