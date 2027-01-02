package files

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

type LogStore struct {
	dir     string
	mu      sync.Mutex
	appends uint64
}

func NewLogStore(dir string) (*LogStore, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("files: log directory is required")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &LogStore{dir: dir}, nil
}

func (s *LogStore) filePath(runID string) string {
	return filepath.Join(s.dir, safeFileName(runID)+".jsonl")
}

func safeFileName(value string) string {
	if value != "" && len(value) <= 128 {
		valid := true
		for _, ch := range value {
			if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' || ch == '.' {
				continue
			}
			valid = false
			break
		}
		if valid && !strings.Contains(value, "..") {
			return value
		}
	}
	sum := sha256.Sum256([]byte(value))
	return "sha256-" + hex.EncodeToString(sum[:16])
}

func (s *LogStore) Append(record logging.Record) error {
	if strings.TrimSpace(record.RunID) == "" {
		return nil
	}
	line, err := json.Marshal(record)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	s.mu.Lock()
	defer s.mu.Unlock()
	file, err := os.OpenFile(s.filePath(record.RunID), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(line)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	s.appends++
	if s.appends%256 == 0 {
		_, _, _ = s.pruneLocked(time.Now().UnixMilli(), usecase.DefaultLogMaxAgeMs, usecase.DefaultLogMaxBytes)
	}
	return nil
}

func (s *LogStore) QueryRun(runID string, afterSeq uint64, limit int) ([]logging.Record, bool, error) {
	file, err := os.Open(s.filePath(runID))
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer file.Close()
	records := make([]logging.Record, 0)
	tail := afterSeq == 0 && limit > 0
	ring := make([]logging.Record, 0, limit)
	next := 0
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var record logging.Record
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			continue
		}
		if record.Seq <= afterSeq {
			continue
		}
		if tail {
			if len(ring) < limit {
				ring = append(ring, record)
			} else {
				ring[next] = record
				next = (next + 1) % limit
			}
			continue
		}
		records = append(records, record)
		if limit > 0 && len(records) >= limit {
			break
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, true, err
	}
	if tail {
		if next == 0 {
			return ring, true, nil
		}
		ordered := make([]logging.Record, 0, len(ring))
		ordered = append(ordered, ring[next:]...)
		ordered = append(ordered, ring[:next]...)
		return ordered, true, nil
	}
	return records, true, nil
}

func (s *LogStore) ListFiles() ([]usecase.LogFileInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	items := make([]usecase.LogFileInfo, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".jsonl") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		name := entry.Name()
		items = append(items, usecase.LogFileInfo{
			RunID:       strings.TrimSuffix(name, ".jsonl"),
			Filename:    name,
			SizeBytes:   info.Size(),
			UpdatedAtMs: info.ModTime().UnixMilli(),
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].UpdatedAtMs != items[j].UpdatedAtMs {
			return items[i].UpdatedAtMs > items[j].UpdatedAtMs
		}
		return items[i].Filename < items[j].Filename
	})
	return items, nil
}

func (s *LogStore) Prune(nowMs int64, maxAgeMs int64, maxBytes int64) (int, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pruneLocked(nowMs, maxAgeMs, maxBytes)
}

func (s *LogStore) pruneLocked(nowMs, maxAgeMs, maxBytes int64) (int, int64, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return 0, 0, err
	}
	type fileEntry struct {
		path    string
		size    int64
		modTime int64
	}
	files := make([]fileEntry, 0, len(entries))
	cutoff := nowMs - maxAgeMs
	removedFiles := 0
	freedBytes := int64(0)
	var firstErr error
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".jsonl") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		modTime := info.ModTime().UnixMilli()
		path := filepath.Join(s.dir, entry.Name())
		if maxAgeMs > 0 && modTime < cutoff {
			if err := os.Remove(path); err == nil {
				removedFiles++
				freedBytes += info.Size()
				continue
			} else if firstErr == nil {
				firstErr = err
			}
		}
		files = append(files, fileEntry{path: path, size: info.Size(), modTime: modTime})
	}
	if maxBytes <= 0 {
		return removedFiles, freedBytes, firstErr
	}
	total := int64(0)
	for _, file := range files {
		total += file.size
	}
	if total <= maxBytes {
		return removedFiles, freedBytes, firstErr
	}
	sort.SliceStable(files, func(i, j int) bool {
		if files[i].modTime != files[j].modTime {
			return files[i].modTime < files[j].modTime
		}
		return files[i].path < files[j].path
	})
	for _, file := range files {
		if total <= maxBytes {
			break
		}
		if err := os.Remove(file.path); err == nil {
			total -= file.size
			removedFiles++
			freedBytes += file.size
		} else if firstErr == nil {
			firstErr = err
		}
	}
	return removedFiles, freedBytes, firstErr
}
