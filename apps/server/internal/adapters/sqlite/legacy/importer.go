package legacy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/config"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/paths"
)

type Importer struct {
	Config            config.Config
	Paths             paths.Paths
	Legacy            config.LegacyPaths
	Report            *Report
	Clock             clock.Clock
	StartMs           int64
	QuarantineDir     string
	MarkerCleanupPath string
}

func NewImporter(cfg config.Config, p paths.Paths, report *Report, c clock.Clock) *Importer {
	now := clock.NowMillis(c)
	return &Importer{
		Config:        cfg,
		Paths:         p,
		Legacy:        cfg.Legacy,
		Report:        report,
		Clock:         c,
		StartMs:       now,
		QuarantineDir: p.QuarantineDir,
	}
}

func (im *Importer) userConfigsDir() string {
	return filepath.Join(im.Paths.DataDir, "user-configs")
}

func (im *Importer) profilesDataDir() string {
	return filepath.Join(im.Paths.DataDir, "profiles")
}

func (im *Importer) rootTrainingDir() string {
	if im.Legacy.TrainingDataDir != "" {
		return im.Legacy.TrainingDataDir
	}
	return im.Paths.DataDir
}

func (im *Importer) legacyAgentRunStore() string {
	if im.Legacy.AgentRunStore != "" {
		return im.Legacy.AgentRunStore
	}
	return filepath.Join(im.Paths.DataDir, "agent-runs.json")
}

func (im *Importer) legacyRootDropRecordsDir() string {
	if im.Legacy.DropRecordsDir != "" {
		return im.Legacy.DropRecordsDir
	}
	return filepath.Join(im.Paths.DataDir, "drop-records")
}

func (im *Importer) legacyCopilotProgressPath() string {
	if im.Legacy.CopilotProgressStore != "" {
		return im.Legacy.CopilotProgressStore
	}
	return filepath.Join(im.rootTrainingDir(), "copilot-progress.json")
}

func (im *Importer) legacyActivityCopilotProgressPath() string {
	if im.Legacy.ActivityCopilotProgressStore != "" {
		return im.Legacy.ActivityCopilotProgressStore
	}
	return filepath.Join(im.rootTrainingDir(), "activity-copilot-progress.json")
}

func (im *Importer) rootDepotPath() string {
	return filepath.Join(im.rootTrainingDir(), "depot.json")
}

func (im *Importer) rootOperBoxPath() string {
	return filepath.Join(im.rootTrainingDir(), "operbox.json")
}

func (im *Importer) maaConfigDir() string {
	return im.Config.MAAConfigDir
}

func (im *Importer) maaProfilesDir() string {
	if im.Config.MAAConfigDir == "" {
		return ""
	}
	return filepath.Join(im.Config.MAAConfigDir, "profiles")
}

func (im *Importer) maaCliConfigPath() string {
	if im.Config.MAAConfigDir == "" {
		return ""
	}
	return filepath.Join(im.Config.MAAConfigDir, "cli.toml")
}

func (im *Importer) defaultADBPath() string {
	if strings.TrimSpace(im.Config.ADBPath) != "" {
		return im.Config.ADBPath
	}
	return "/usr/bin/adb"
}

func (im *Importer) defaultADBAddress() string {
	if strings.TrimSpace(im.Config.ADBAddress) != "" {
		return im.Config.ADBAddress
	}
	return "127.0.0.1:16384"
}

func (im *Importer) defaultClientType() string {
	if strings.TrimSpace(im.Config.ClientType) != "" {
		return im.Config.ClientType
	}
	return "Official"
}

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func isUUIDv4(value string) bool {
	return uuidPattern.MatchString(value)
}

func writeJSONFile(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := canonicalBytes(value)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o600)
}

func canonicalObject(value map[string]any) (string, error) {
	data, err := canonicalBytes(value)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func jsonString(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return "null"
	}
	return string(data)
}
