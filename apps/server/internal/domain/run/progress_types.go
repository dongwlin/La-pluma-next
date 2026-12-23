package run

import "encoding/json"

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

type FightDrop struct {
	ItemID string `json:"itemId,omitempty"`
	Name   string `json:"name"`
	Count  int    `json:"count"`
}

type FightObserved struct {
	StageDrops        bool `json:"stageDrops"`
	FightTimes        bool `json:"fightTimes"`
	SanityBeforeStage bool `json:"sanityBeforeStage"`
}

type FightStageProgress struct {
	Stage        string         `json:"stage"`
	State        StepState      `json:"state"`
	Times        int            `json:"times"`
	Battles      int            `json:"battles"`
	Sanity       *int           `json:"sanity,omitempty"`
	SanityBefore *int           `json:"sanityBefore"`
	SanityAfter  *int           `json:"sanityAfter"`
	MaxSanity    *int           `json:"maxSanity,omitempty"`
	Drops        []FightDrop    `json:"drops"`
	Observed     *FightObserved `json:"observed,omitempty"`
	DurationMs   *int64         `json:"durationMs,omitempty"`
}

type FightTotals struct {
	Battles       int  `json:"battles"`
	SanitySpent   int  `json:"sanitySpent"`
	Medicine      int  `json:"medicine"`
	Stone         int  `json:"stone"`
	SanityUnknown bool `json:"sanityUnknown,omitempty"`
}

type FightProgress struct {
	CurrentStage int                  `json:"currentStage"`
	TotalStages  int                  `json:"totalStages"`
	Stages       []FightStageProgress `json:"stages"`
	Totals       FightTotals          `json:"totals"`
}

type RoguelikeInvestmentProgress struct {
	Rounds       int   `json:"rounds"`
	Count        *int  `json:"count"`
	Total        *int  `json:"total"`
	Deposit      *int  `json:"deposit"`
	Full         *bool `json:"full"`
	ReachedLimit bool  `json:"reachedLimit,omitempty"`
}

type RoguelikeCombatProgress struct {
	InCombat  bool    `json:"inCombat"`
	Stage     *string `json:"stage"`
	StartedAt *string `json:"startedAt,omitempty"`
	EndedAt   *string `json:"endedAt,omitempty"`
}

type RoguelikeEventEntry struct {
	At     string  `json:"at"`
	Type   string  `json:"type"`
	Name   string  `json:"name"`
	Option *string `json:"option,omitempty"`
}

type RoguelikeRunEntry struct {
	Index   int     `json:"index"`
	Result  string  `json:"result"`
	Floor   *int    `json:"floor"`
	Score   *int    `json:"score"`
	EndedAt *string `json:"endedAt,omitempty"`
}

type RoguelikeSettlementProgress struct {
	GamePass   *bool   `json:"gamePass"`
	Floor      *int    `json:"floor"`
	Steps      *int    `json:"steps"`
	Combat     *int    `json:"combat,omitempty"`
	Recruit    *int    `json:"recruit,omitempty"`
	Collection *int    `json:"collection,omitempty"`
	Boss       *int    `json:"boss,omitempty"`
	Emergency  *int    `json:"emergency,omitempty"`
	Difficulty *int    `json:"difficulty,omitempty"`
	Score      *int    `json:"score"`
	Exp        *int    `json:"exp,omitempty"`
	Skill      *string `json:"skill,omitempty"`
}

type BlackFlowNode struct {
	ID   string  `json:"id"`
	Name *string `json:"name"`
	Type *string `json:"type"`
}

type BlackFlowActionPoints struct {
	Before *int    `json:"before"`
	After  *int    `json:"after"`
	At     *string `json:"at"`
}

type BlackFlowRoute struct {
	At                 *string        `json:"at"`
	Floor              *int           `json:"floor"`
	Target             *BlackFlowNode `json:"target"`
	Landing            *BlackFlowNode `json:"landing"`
	Movement           *string        `json:"movement"`
	ActionPointsBefore *int           `json:"actionPointsBefore"`
	ActionPointsAfter  *int           `json:"actionPointsAfter"`
	ExactCost          *int           `json:"exactCost"`
	PredictedCost      *int           `json:"predictedCost"`
	SafetyMargin       *int           `json:"safetyMargin,omitempty"`
	ReasonCategory     *string        `json:"reasonCategory,omitempty"`
	DecisiveMilestones []string       `json:"decisiveMilestoneIds,omitempty"`
	UsesInferredEdge   bool           `json:"usesInferredEdge,omitempty"`
	Arrived            bool           `json:"arrived"`
}

type BlackFlowResolution struct {
	At        *string        `json:"at"`
	Floor     *int           `json:"floor"`
	Node      *BlackFlowNode `json:"node"`
	EventName *string        `json:"eventName"`
	Progress  *string        `json:"progress"`
}

type BlackFlowMilestone struct {
	ID       string  `json:"id"`
	Floor    *int    `json:"floor"`
	Progress *int    `json:"progress"`
	Status   string  `json:"status"`
	At       *string `json:"at"`
}

type BlackFlowStrategy struct {
	At                    *string  `json:"at"`
	Profile               *string  `json:"profile"`
	Outcome               *string  `json:"outcome"`
	TerminationReason     *string  `json:"terminationReason"`
	NextAction            *string  `json:"nextAction"`
	Succeeded             *bool    `json:"succeeded"`
	CultivatedAnimals     *int     `json:"cultivatedAnimals,omitempty"`
	CultivationTarget     *string  `json:"cultivationTarget,omitempty"`
	CultivatedAnimalTypes []string `json:"cultivatedAnimalTypes,omitempty"`
}

type BlackFlowWarning struct {
	At      string  `json:"at"`
	Code    string  `json:"code"`
	Message *string `json:"message,omitempty"`
}

type BlackFlowProgress struct {
	Observed           bool                   `json:"observed"`
	Floor              *int                   `json:"floor"`
	FloorAt            *string                `json:"floorAt"`
	CurrentNode        *BlackFlowNode         `json:"currentNode"`
	CurrentNodeAt      *string                `json:"currentNodeAt"`
	ActionPoints       *BlackFlowActionPoints `json:"actionPoints"`
	LastRoute          *BlackFlowRoute        `json:"lastRoute"`
	LastNodeResolution *BlackFlowResolution   `json:"lastNodeResolution"`
	Milestones         []BlackFlowMilestone   `json:"milestones"`
	Strategy           *BlackFlowStrategy     `json:"strategy"`
	Warnings           []BlackFlowWarning     `json:"warnings,omitempty"`
	UpdatedAt          *string                `json:"updatedAt"`
}

type RoguelikeProgress struct {
	Theme        string                       `json:"theme"`
	Mode         *int                         `json:"mode"`
	Observed     bool                         `json:"observed"`
	Degraded     bool                         `json:"degraded"`
	CurrentFloor *int                         `json:"currentFloor"`
	CurrentNode  *string                      `json:"currentNode"`
	Squad        any                          `json:"squad"`
	Operators    any                          `json:"operators"`
	Collectibles any                          `json:"collectibles"`
	Investment   *RoguelikeInvestmentProgress `json:"investment"`
	Combat       *RoguelikeCombatProgress     `json:"combat"`
	RecentEvents []RoguelikeEventEntry        `json:"recentEvents"`
	RecentRuns   []RoguelikeRunEntry          `json:"recentRuns"`
	Settlement   *RoguelikeSettlementProgress `json:"settlement"`
	Blackflow    *BlackFlowProgress           `json:"blackflow,omitempty"`
}

type ReclamationProgress struct {
	Theme         string                `json:"theme"`
	Mode          *int                  `json:"mode"`
	Phase         string                `json:"phase"`
	Observed      bool                  `json:"observed"`
	CurrentAction *string               `json:"currentAction"`
	CurrentNode   *string               `json:"currentNode"`
	Events        []RoguelikeEventEntry `json:"events"`
}

type CopilotItemProgress struct {
	StepIndex int     `json:"stepIndex,omitempty"`
	ItemIndex int     `json:"itemIndex"`
	Key       string  `json:"key"`
	Filename  string  `json:"filename"`
	Stage     *string `json:"stage"`
	Status    string  `json:"status"`
	Error     *string `json:"error,omitempty"`
}

type CopilotProgress struct {
	Items       []CopilotItemProgress `json:"items"`
	CurrentItem *int                  `json:"currentItem"`
	Action      *string               `json:"action,omitempty"`
	Target      *string               `json:"target,omitempty"`
	ActionCount int                   `json:"actionCount"`
}

type OperProgressPlan struct {
	Role         string `json:"role,omitempty"`
	Name         string `json:"name"`
	Elite        *int   `json:"elite,omitempty"`
	SkillLevel   *int   `json:"skillLevel,omitempty"`
	SkillMastery []int  `json:"skillMastery,omitempty"`
}

type OperProgressDetail struct {
	At           string `json:"at"`
	Role         string `json:"role,omitempty"`
	Name         string `json:"name,omitempty"`
	Result       string `json:"result,omitempty"`
	ResultDetail string `json:"resultDetail,omitempty"`
	Elite        *int   `json:"elite,omitempty"`
	SkillLevel   *int   `json:"skillLevel,omitempty"`
	SkillMastery []int  `json:"skillMastery,omitempty"`
}

type OperProgressSummary struct {
	At       string             `json:"at,omitempty"`
	Finished []OperProgressPlan `json:"finished"`
	Success  int                `json:"success"`
	Failed   int                `json:"failed"`
	Skipped  int                `json:"skipped"`
}

type OperProgress struct {
	Observed bool                 `json:"observed"`
	Details  []OperProgressDetail `json:"details"`
	Summary  *OperProgressSummary `json:"summary"`
}

type SwitchThemeProgress struct {
	Observed      bool     `json:"observed"`
	Status        string   `json:"status"`
	Themes        []string `json:"themes"`
	CurrentAction *string  `json:"currentAction,omitempty"`
	Skipped       bool     `json:"skipped"`
	NotFound      []string `json:"notFound"`
}

type Progress struct {
	PlanID              string               `json:"planId,omitempty"`
	CurrentProfileIndex *int                 `json:"currentProfileIndex,omitempty"`
	TotalProfiles       int                  `json:"totalProfiles,omitempty"`
	Profiles            []ProfileProgress    `json:"profiles,omitempty"`
	CurrentStep         int                  `json:"currentStep"`
	TotalSteps          int                  `json:"totalSteps"`
	CurrentType         string               `json:"currentType,omitempty"`
	Steps               []StepProgress       `json:"steps"`
	StopIntent          string               `json:"stopIntent,omitempty"`
	Degraded            bool                 `json:"degraded,omitempty"`
	CurrentStage        json.RawMessage      `json:"currentStage,omitempty"`
	Fight               *FightProgress       `json:"fight,omitempty"`
	Roguelike           *RoguelikeProgress   `json:"roguelike,omitempty"`
	Reclamation         *ReclamationProgress `json:"reclamation,omitempty"`
	Copilot             *CopilotProgress     `json:"copilot,omitempty"`
	OperProgress        *OperProgress        `json:"operProgress,omitempty"`
	SwitchTheme         *SwitchThemeProgress `json:"switchTheme,omitempty"`
}
