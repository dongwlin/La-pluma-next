package paths

import (
	"os"
	"path/filepath"
)

type Paths struct {
	DataDir         string
	StateDB         string
	ResultsDir      string
	QuarantineDir   string
	LogsDir         string
	MigrationReport string
	ProfilesDir     string
	UserConfigsDir  string
	CaseSensitive   bool
}

func New(dataDir string) Paths {
	return Paths{
		DataDir:         dataDir,
		StateDB:         filepath.Join(dataDir, "state.db"),
		ResultsDir:      filepath.Join(dataDir, "results"),
		QuarantineDir:   filepath.Join(dataDir, "quarantine"),
		LogsDir:         filepath.Join(dataDir, "logs"),
		MigrationReport: filepath.Join(dataDir, "migration-report.json"),
		ProfilesDir:     filepath.Join(dataDir, "profiles"),
		UserConfigsDir:  filepath.Join(dataDir, "user-configs"),
	}
}

func (p Paths) EnsureDirs() error {
	for _, dir := range []string{p.DataDir, p.ResultsDir, p.QuarantineDir, p.LogsDir, p.ProfilesDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return nil
}
