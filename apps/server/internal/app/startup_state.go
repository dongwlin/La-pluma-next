package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

const startupStateFile = "startup-state.json"
const startupCrashLoopLimit = 3
const startupStableAfter = 60 * time.Second

type startupState struct {
	Attempts  int    `json:"attempts"`
	UpdatedAt string `json:"updatedAt,omitempty"`
	LastError string `json:"lastError,omitempty"`
}

func readStartupState(dataDir string) startupState {
	data, err := os.ReadFile(filepath.Join(dataDir, startupStateFile))
	if err != nil {
		return startupState{}
	}
	var state startupState
	if json.Unmarshal(data, &state) != nil || state.Attempts < 0 {
		return startupState{}
	}
	return state
}

func writeStartupState(dataDir string, state startupState) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dataDir, startupStateFile)
	temp := path + ".tmp"
	if err := os.WriteFile(temp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(temp, path)
}

func recordStartupAttempt(dataDir string, now time.Time) (startupState, bool, error) {
	state := readStartupState(dataDir)
	if state.Attempts >= startupCrashLoopLimit {
		return state, true, nil
	}
	state.Attempts++
	state.UpdatedAt = now.UTC().Format(time.RFC3339Nano)
	if err := writeStartupState(dataDir, state); err != nil {
		return state, false, err
	}
	return state, false, nil
}

func recordStartupFailure(dataDir string, runErr error) {
	if runErr == nil {
		return
	}
	state := readStartupState(dataDir)
	state.LastError = runErr.Error()
	state.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	_ = writeStartupState(dataDir, state)
}

func clearStartupState(dataDir string) {
	if err := os.Remove(filepath.Join(dataDir, startupStateFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return
	}
}

func scheduleStartupReset(dataDir string) func() {
	done := make(chan struct{})
	go func() {
		timer := time.NewTimer(startupStableAfter)
		defer timer.Stop()
		select {
		case <-timer.C:
			clearStartupState(dataDir)
		case <-done:
		}
	}()
	return func() {
		close(done)
	}
}
