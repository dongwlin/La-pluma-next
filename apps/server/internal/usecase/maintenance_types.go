package usecase

import "context"

const (
	MaintenanceStageQueued      = "queued"
	MaintenanceStageDownloading = "downloading"
	MaintenanceStageVerifying   = "verifying"
	MaintenanceStageExtracting  = "extracting"
	MaintenanceStageSwitching   = "switching"
	MaintenanceStageReloading   = "reloading"
	MaintenanceStageRestarting  = "restarting"
	MaintenanceStageSucceeded   = "succeeded"
	MaintenanceStageFailed      = "failed"
	MaintenanceStageCanceled    = "canceled"
)

func maintenanceStageInProgress(stage string) bool {
	switch stage {
	case MaintenanceStageQueued, MaintenanceStageDownloading, MaintenanceStageVerifying,
		MaintenanceStageExtracting, MaintenanceStageSwitching, MaintenanceStageReloading:
		return true
	}
	return false
}

func maintenanceStageCancelable(stage string) bool {
	switch stage {
	case MaintenanceStageQueued, MaintenanceStageDownloading, MaintenanceStageVerifying,
		MaintenanceStageExtracting:
		return true
	}
	return false
}

type MaintenanceJobError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type MaintenanceJobView struct {
	ID              string               `json:"id"`
	Kind            string               `json:"kind"`
	Trigger         string               `json:"trigger,omitempty"`
	Stage           string               `json:"stage"`
	Channel         string               `json:"channel,omitempty"`
	Version         string               `json:"version,omitempty"`
	PreviousVersion string               `json:"previousVersion,omitempty"`
	SHA256          string               `json:"sha256,omitempty"`
	RuntimeVersion  string               `json:"runtimeVersion,omitempty"`
	Error           *MaintenanceJobError `json:"error,omitempty"`
	ProgressPercent int                  `json:"progressPercent,omitempty" minimum:"0" maximum:"100"`
	StartedAt       string               `json:"startedAt,omitempty"`
	UpdatedAt       string               `json:"updatedAt,omitempty"`
	FinishedAt      string               `json:"finishedAt,omitempty"`
}

type MaintenanceActivePointer struct {
	Version     string `json:"version"`
	Path        string `json:"path"`
	SHA256      string `json:"sha256,omitempty"`
	ActivatedAt string `json:"activatedAt"`
}

type MaintenanceDiagnostics struct {
	Active          bool                      `json:"active"`
	LastJob         *MaintenanceJobView       `json:"lastJob"`
	CoreActive      *MaintenanceActivePointer `json:"coreActive"`
	ResourceActive  *MaintenanceActivePointer `json:"resourceActive"`
	ResourceReady   bool                      `json:"resourceReady"`
	ResourceVersion string                    `json:"resourceVersion,omitempty"`
	ReferenceData   ReferenceDataStatus       `json:"referenceData"`
}

type CoreUpdateInput struct {
	Channel string
	Version string
	SHA256  string
}

type ResourceUpdateInput struct {
	SHA256 string
}

type MaintenanceComponentCheck struct {
	CurrentVersion string `json:"currentVersion,omitempty"`
	LatestVersion  string `json:"latestVersion,omitempty"`
	Available      bool   `json:"available"`
	Error          string `json:"error,omitempty"`
}

type MaintenanceUpdateCheck struct {
	Core     MaintenanceComponentCheck `json:"core"`
	Resource MaintenanceComponentCheck `json:"resource"`
}

type MaintenanceProgressFunc func(percent int)

type CoreRelease struct {
	Version   string
	AssetName string
	URL       string
	Mirrors   []string
	Size      int64
}

type ResourcePrepared struct {
	Version   string
	SHA256    string
	StagedDir string
}

type MaintenancePort interface {
	ResolveCoreRelease(ctx context.Context, channel, version string) (CoreRelease, error)
	DownloadCoreArchive(ctx context.Context, release CoreRelease, destFile, expectedSHA256 string, progress MaintenanceProgressFunc) (string, error)
	ExtractCoreArchive(ctx context.Context, archivePath, destDir string) error
	VerifyCore(ctx context.Context, coreDir, resourceDir string) (string, error)
	PrepareResource(ctx context.Context, sourceConfig map[string]any, stagingParent, expectedSHA256 string, progress MaintenanceProgressFunc) (ResourcePrepared, error)
	CheckResourceVersion(ctx context.Context, sourceConfig map[string]any, currentVersion string) (string, error)
	ReadResourceVersion(root string) (string, error)
}

type MaintenanceReloadRequest struct {
	CoreDir      string
	ResourceRoot string
}

type MaintenanceReloader interface {
	Reload(ctx context.Context, request MaintenanceReloadRequest) error
}
