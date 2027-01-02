package usecase

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

const runResultInlineLimit = 1 << 20

type resultRefDocument struct {
	Path   string `json:"path"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

func (s *RunService) SetDataDir(dataDir string) {
	s.dataDir = dataDir
}

func (s *RunService) terminalResultPayload(ctx context.Context, runID string, snapshot RunInputSnapshot, steps []run.Step, completion run.Completion, target run.State, info *run.ErrorInfo, startedAt *int64, now int64) (*json.RawMessage, *json.RawMessage) {
	result := buildTerminalResult(snapshot, steps, completion, target, info, startedAt, now)
	raw, ref, err := s.prepareResultPayload(ctx, runID, result, now)
	if err != nil {
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "error", Visibility: logging.VisibilityUser,
			Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
			Summary: "序列化任务结果失败", Data: map[string]any{"error": err.Error()}, Raw: err.Error(),
		})
		fallback, fallbackErr := json.Marshal(stripStepResultData(result))
		if fallbackErr != nil {
			fallback, _ = json.Marshal(run.Result{
				Completion: completion,
				Summary:    run.Summary{TotalProfiles: len(snapshot.Profiles)},
			})
		}
		return rawMessagePtr(fallback), nil
	}
	return raw, ref
}

func (s *RunService) prepareResultPayload(ctx context.Context, runID string, result run.Result, now int64) (*json.RawMessage, *json.RawMessage, error) {
	raw, err := json.Marshal(result)
	if err != nil {
		return nil, nil, err
	}
	if len(raw) <= runResultInlineLimit {
		return rawMessagePtr(raw), nil, nil
	}
	ref, err := s.writeExternalResult(runID, raw)
	if err != nil {
		s.appendLog(ctx, logging.Record{
			Ts: now, Level: "error", Visibility: logging.VisibilityUser,
			Source: "system", Kind: "system", Tone: logging.ToneError, RunID: runID,
			Summary: "写入外部任务结果失败", Data: map[string]any{"error": err.Error()}, Raw: err.Error(),
		})
		return rawMessagePtr(raw), nil, nil
	}
	return nil, rawMessagePtr(ref), nil
}

func (s *RunService) writeExternalResult(runID string, payload []byte) (json.RawMessage, error) {
	return writeExternalResultFile(s.dataDir, runID, payload)
}

func writeExternalResultFile(dataDir, runID string, payload []byte) (json.RawMessage, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, errors.New("data directory unavailable")
	}
	if !safeResultRunID(runID) {
		return nil, errors.New("unsafe run id")
	}
	dir := filepath.Join(dataDir, "results")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	writer := gzip.NewWriter(&buf)
	if _, err := writer.Write(payload); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	compressed := buf.Bytes()
	target := filepath.Join(dir, runID+".json.gz")
	temp, err := os.CreateTemp(dir, "."+runID+"-*.tmp")
	if err != nil {
		return nil, err
	}
	tempName := temp.Name()
	cleanup := func() {
		_ = temp.Close()
		_ = os.Remove(tempName)
	}
	if err := temp.Chmod(0o600); err != nil {
		cleanup()
		return nil, err
	}
	if _, err := temp.Write(compressed); err != nil {
		cleanup()
		return nil, err
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempName)
		return nil, err
	}
	if err := os.Rename(tempName, target); err != nil {
		_ = os.Remove(tempName)
		return nil, err
	}
	sum := sha256.Sum256(compressed)
	ref := resultRefDocument{
		Path: "results/" + runID + ".json.gz", Bytes: int64(len(compressed)),
		SHA256: hex.EncodeToString(sum[:]),
	}
	encoded, err := json.Marshal(ref)
	if err != nil {
		return nil, err
	}
	return encoded, nil
}

func (s *RunService) readExternalResult(runID string, rawRef json.RawMessage) (*run.Result, error) {
	return readExternalResultFile(s.dataDir, runID, rawRef)
}

func readExternalResultFile(dataDir, runID string, rawRef json.RawMessage) (*run.Result, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, errors.New("data directory unavailable")
	}
	if !safeResultRunID(runID) {
		return nil, errors.New("unsafe run id")
	}
	var ref resultRefDocument
	if err := json.Unmarshal(rawRef, &ref); err != nil {
		return nil, err
	}
	expectedPath := "results/" + runID + ".json.gz"
	if filepath.ToSlash(filepath.Clean(ref.Path)) != expectedPath {
		return nil, errors.New("invalid result reference path")
	}
	path := filepath.Join(dataDir, "results", runID+".json.gz")
	compressed, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if ref.Bytes > 0 && int64(len(compressed)) != ref.Bytes {
		return nil, errors.New("result reference size mismatch")
	}
	if ref.SHA256 != "" {
		sum := sha256.Sum256(compressed)
		if !strings.EqualFold(hex.EncodeToString(sum[:]), ref.SHA256) {
			return nil, errors.New("result reference checksum mismatch")
		}
	}
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	payload, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}
	var result run.Result
	if err := json.Unmarshal(payload, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func safeResultRunID(runID string) bool {
	if runID == "" || runID == "." || runID == ".." {
		return false
	}
	if strings.ContainsAny(runID, "/\\\x00") {
		return false
	}
	return !strings.Contains(runID, "..")
}

func buildStoredResult(inputJSON, progressJSON json.RawMessage, target run.State, info *run.ErrorInfo, startedAt *int64, finishedAt int64) (run.Result, bool) {
	snapshot, err := parseSnapshot(inputJSON)
	if err != nil {
		return run.Result{}, false
	}
	steps := initializeSteps(snapshot)
	if len(progressJSON) > 0 {
		var parsed executionSnapshot
		if json.Unmarshal(progressJSON, &parsed) == nil && len(parsed.Steps) >= len(snapshot.Steps) {
			steps = parsed.Steps
			for index := range steps {
				steps[index].Index = index
				if steps[index].State == "" {
					steps[index].State = run.StepNotStarted
				}
				if steps[index].ProfileID == "" && index < len(snapshot.Steps) {
					steps[index].ProfileID = snapshot.Steps[index].ProfileID
				}
				if steps[index].ProfileID == "" {
					steps[index].ProfileID = snapshot.ProfileID
				}
			}
		}
	}
	result := buildTerminalResult(snapshot, steps, run.CompletionNone, target, info, startedAt, finishedAt)
	return result, true
}

func StoredTerminalResultPayload(dataDir, runID string, inputJSON, progressJSON json.RawMessage, target run.State, info *run.ErrorInfo, startedAt *int64, finishedAt int64) (*json.RawMessage, *json.RawMessage) {
	result, ok := buildStoredResult(inputJSON, progressJSON, target, info, startedAt, finishedAt)
	if !ok {
		return nil, nil
	}
	raw, err := json.Marshal(result)
	if err != nil {
		fallback, fallbackErr := json.Marshal(stripStepResultData(result))
		if fallbackErr != nil {
			return nil, nil
		}
		return rawMessagePtr(fallback), nil
	}
	if len(raw) <= runResultInlineLimit {
		return rawMessagePtr(raw), nil
	}
	ref, err := writeExternalResultFile(dataDir, runID, raw)
	if err != nil {
		return rawMessagePtr(raw), nil
	}
	return nil, rawMessagePtr(ref)
}
