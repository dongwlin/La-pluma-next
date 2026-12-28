package run

type TaskResultSummary struct {
	TaskID string `json:"taskId"`
	Task   string `json:"task"`
	Status string `json:"status"`
}

type ActionSummary struct {
	Index                int              `json:"index"`
	TaskID               string           `json:"taskId"`
	Task                 string           `json:"task"`
	Action               string           `json:"action"`
	Status               string           `json:"status"`
	Message              string           `json:"message"`
	Observed             *bool            `json:"observed,omitempty"`
	Stage                string           `json:"stage,omitempty"`
	Times                int              `json:"times,omitempty"`
	DropCount            int              `json:"dropCount,omitempty"`
	Drops                string           `json:"drops,omitempty"`
	SanityDepleted       bool             `json:"sanityDepleted,omitempty"`
	ConfiguredFacilities []string         `json:"configuredFacilities,omitempty"`
	Details              []map[string]any `json:"details,omitempty"`
	NotFound             []string         `json:"notFound,omitempty"`
}

type ErrorSummary struct {
	Task  string `json:"task"`
	Error string `json:"error"`
}

type TaskDetailSummary struct {
	Task  string `json:"task"`
	Stage string `json:"stage,omitempty"`
	Times string `json:"times,omitempty"`
	Drops string `json:"drops,omitempty"`
}

type ReportSummary struct {
	Provider string `json:"provider"`
	Stage    string `json:"stage,omitempty"`
	Status   string `json:"status"`
	Message  string `json:"message"`
}

type ExecutionSummary struct {
	SuccessCount int                 `json:"successCount"`
	FailedCount  int                 `json:"failedCount"`
	SkippedCount int                 `json:"skippedCount"`
	DurationMs   int64               `json:"durationMs"`
	Summaries    []TaskDetailSummary `json:"summaries"`
	Reports      []ReportSummary     `json:"reports"`
	Actions      []ActionSummary     `json:"actions"`
	Errors       []ErrorSummary      `json:"errors"`
	Warnings     []string            `json:"warnings"`
	TaskResults  []TaskResultSummary `json:"taskResults"`
}

type ChainProfileSummary struct {
	ProfileID   string            `json:"profileId"`
	ProfileName string            `json:"profileName"`
	Status      string            `json:"status"`
	Message     string            `json:"message,omitempty"`
	Summary     *ExecutionSummary `json:"summary"`
}

type Summary struct {
	Total        int `json:"total"`
	Succeeded    int `json:"succeeded"`
	Failed       int `json:"failed"`
	Skipped      int `json:"skipped"`
	StoppedCount int `json:"stoppedCount,omitempty"`
	Unknown      int `json:"unknown"`
	ExecutionSummary
	PlanID            string                `json:"planId,omitempty"`
	PlanName          string                `json:"planName,omitempty"`
	TotalProfiles     int                   `json:"totalProfiles"`
	SucceededProfiles int                   `json:"succeededProfiles"`
	FailedProfiles    int                   `json:"failedProfiles"`
	PendingProfiles   int                   `json:"pendingProfiles"`
	Stopped           bool                  `json:"stopped"`
	Profiles          []ChainProfileSummary `json:"profiles,omitempty"`
}
