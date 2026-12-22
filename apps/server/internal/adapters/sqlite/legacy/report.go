package legacy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

type Report struct {
	mu                 sync.Mutex
	SchemaVersion      int               `json:"schemaVersion"`
	FromVersion        int               `json:"fromVersion"`
	ToVersion          int               `json:"toVersion"`
	StartedAtMs        int64             `json:"startedAtMs"`
	FinishedAtMs       int64             `json:"finishedAtMs"`
	Backup             BackupReport      `json:"backup"`
	Steps              []StepReport      `json:"steps"`
	Warnings           []string          `json:"warnings"`
	FieldDrops         []FieldDrop       `json:"fieldDrops"`
	Conflicts          []Conflict        `json:"conflicts"`
	LegacyOperationIDs map[string]string `json:"legacyOperationIds"`
	IDMappings         IDMappings        `json:"idMappings"`
	ZeroRowInputs      []string          `json:"zeroRowInputs"`
	QuarantineFiles    []string          `json:"quarantineFiles"`
	SourceRevision     *int64            `json:"sourceRevision,omitempty"`
}

type BackupReport struct {
	StateDB     *string           `json:"stateDb"`
	LegacyFiles []LegacyFileEntry `json:"legacyFiles"`
	Checksums   map[string]string `json:"checksums"`
}

type LegacyFileEntry struct {
	Path   string `json:"path"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type StepReport struct {
	Version int          `json:"version"`
	Files   []FileReport `json:"files"`
}

type FileReport struct {
	Path        string         `json:"path"`
	SHA256      string         `json:"sha256,omitempty"`
	Rows        map[string]int `json:"rows"`
	Skipped     []string       `json:"skipped"`
	Quarantined []string       `json:"quarantined"`
}

type FieldDrop struct {
	Source string `json:"source"`
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

type Conflict struct {
	Kind    string `json:"kind"`
	Kept    string `json:"kept"`
	Dropped string `json:"dropped"`
	Reason  string `json:"reason"`
}

type IDMappings struct {
	RunIDs            map[string]string `json:"runIds"`
	Sequences         map[string]string `json:"sequences"`
	TerminalSequences map[string]string `json:"terminalSequences"`
}

func NewReport(startedAtMs int64) *Report {
	return &Report{
		SchemaVersion:      1,
		FromVersion:        0,
		ToVersion:          6,
		StartedAtMs:        startedAtMs,
		FinishedAtMs:       startedAtMs,
		Backup:             BackupReport{Checksums: map[string]string{}},
		Steps:              []StepReport{},
		Warnings:           []string{},
		FieldDrops:         []FieldDrop{},
		Conflicts:          []Conflict{},
		LegacyOperationIDs: map[string]string{},
		IDMappings: IDMappings{
			RunIDs:            map[string]string{},
			Sequences:         map[string]string{},
			TerminalSequences: map[string]string{},
		},
		ZeroRowInputs:   []string{},
		QuarantineFiles: []string{},
	}
}

func (r *Report) step(version int) *StepReport {
	for i := range r.Steps {
		if r.Steps[i].Version == version {
			return &r.Steps[i]
		}
	}
	r.Steps = append(r.Steps, StepReport{Version: version, Files: []FileReport{}})
	return &r.Steps[len(r.Steps)-1]
}

func (r *Report) AddFile(version int, file FileReport) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if file.Rows == nil {
		file.Rows = map[string]int{}
	}
	if file.Skipped == nil {
		file.Skipped = []string{}
	}
	if file.Quarantined == nil {
		file.Quarantined = []string{}
	}
	step := r.step(version)
	step.Files = append(step.Files, file)
}

func (r *Report) Warn(format string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Warnings = append(r.Warnings, format)
}

func (r *Report) Drop(source, field, reason string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.FieldDrops = append(r.FieldDrops, FieldDrop{Source: source, Field: field, Reason: reason})
}

func (r *Report) Conflict(conflict Conflict) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Conflicts = append(r.Conflicts, conflict)
}

func (r *Report) Quarantine(path string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.QuarantineFiles = append(r.QuarantineFiles, path)
}

func (r *Report) ZeroRow(path string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ZeroRowInputs = append(r.ZeroRowInputs, path)
}

func (r *Report) Write(path string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o600)
}
