package files

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

const (
	referenceCacheTTL         = 24 * time.Hour
	referenceRetryBackoff     = 5 * time.Minute
	referenceRequestTimeout   = 60 * time.Second
	maxReferenceResponseBytes = 64 << 20

	referenceGroupGameData = "gamedata"
	referenceGroupPenguin  = "penguin"
)

var (
	referenceGameDataFiles = []string{"operator-materials.json", "material-formulas.json", "materials.json"}
	referencePenguinFiles  = []string{"penguin-drop-data.json"}
)

type referenceGroup struct {
	name  string
	files []string

	fetchMu sync.Mutex

	mu                sync.RWMutex
	loaded            bool
	docs              map[string][]byte
	updatedAt         time.Time
	lastAttemptAt     time.Time
	lastAttemptFailed bool
	lastError         string
	refreshing        bool
}

func referenceFilesForGroup(name string) []string {
	if name == referenceGroupPenguin {
		return referencePenguinFiles
	}
	return referenceGameDataFiles
}

func referenceGroupLabel(name string) string {
	if name == referenceGroupPenguin {
		return "企鹅物流"
	}
	return "GameData"
}

func (s *ReferenceStore) referenceCacheDir() string {
	if strings.TrimSpace(s.dataDir) == "" {
		return ""
	}
	return filepath.Join(s.dataDir, "cache", "reference")
}

func (s *ReferenceStore) loadReferenceGroup(group *referenceGroup) {
	group.mu.RLock()
	loaded := group.loaded
	group.mu.RUnlock()
	if loaded {
		return
	}
	group.mu.Lock()
	defer group.mu.Unlock()
	if group.loaded {
		return
	}
	group.loaded = true
	group.docs = map[string][]byte{}
	dir := s.referenceCacheDir()
	if dir == "" {
		return
	}
	for _, name := range group.files {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil || !validReferenceDocument(name, data) {
			continue
		}
		group.docs[name] = data
		if info.ModTime().After(group.updatedAt) {
			group.updatedAt = info.ModTime()
		}
	}
}

func (s *ReferenceStore) referenceSnapshot(group *referenceGroup, name string, now time.Time) ([]byte, bool, bool, bool) {
	group.mu.RLock()
	defer group.mu.RUnlock()
	data, found := group.docs[name]
	complete := len(group.files) > 0
	for _, file := range group.files {
		if _, exists := group.docs[file]; !exists {
			complete = false
			break
		}
	}
	fresh := complete && !group.updatedAt.IsZero() && now.Sub(group.updatedAt) < referenceCacheTTL
	backoff := group.lastAttemptFailed && !group.lastAttemptAt.IsZero() &&
		now.Sub(group.lastAttemptAt) < referenceRetryBackoff
	return data, found, fresh, backoff
}

func (s *ReferenceStore) referenceDocument(ctx context.Context, group *referenceGroup, name string) ([]byte, bool, error) {
	s.loadReferenceGroup(group)
	data, found, fresh, backoff := s.referenceSnapshot(group, name, time.Now())
	if found && fresh {
		return data, true, nil
	}
	if backoff {
		return data, found, nil
	}
	group.fetchMu.Lock()
	defer group.fetchMu.Unlock()
	data, found, fresh, backoff = s.referenceSnapshot(group, name, time.Now())
	if found && fresh {
		return data, true, nil
	}
	if backoff {
		return data, found, nil
	}
	if ctx.Err() != nil {
		return data, found, nil
	}
	if err := s.refreshReferenceGroup(ctx, group); err != nil {
		return data, found, nil
	}
	data, found, _, _ = s.referenceSnapshot(group, name, time.Now())
	return data, found, nil
}

func (s *ReferenceStore) refreshReferenceGroup(ctx context.Context, group *referenceGroup) error {
	attemptAt := time.Now()
	group.mu.Lock()
	group.refreshing = true
	group.lastAttemptAt = attemptAt
	group.mu.Unlock()
	docs, err := s.fetchGroupDocuments(ctx, group.name)
	if err == nil {
		err = s.writeReferenceDocuments(docs)
	}
	if err != nil {
		callerCanceled := errors.Is(ctx.Err(), context.Canceled)
		group.mu.Lock()
		group.refreshing = false
		if !callerCanceled {
			group.lastAttemptFailed = true
			group.lastError = err.Error()
		}
		group.mu.Unlock()
		return err
	}
	completedAt := time.Now()
	group.mu.Lock()
	group.docs = docs
	group.updatedAt = completedAt
	group.loaded = true
	group.lastAttemptFailed = false
	group.lastAttemptAt = completedAt
	group.lastError = ""
	group.refreshing = false
	group.mu.Unlock()
	return nil
}

func (s *ReferenceStore) fetchGroupDocuments(ctx context.Context, name string) (map[string][]byte, error) {
	var (
		docs map[string][]byte
		err  error
	)
	switch name {
	case referenceGroupGameData:
		docs, err = s.fetchGameDataDocuments(ctx)
	case referenceGroupPenguin:
		docs, err = s.fetchPenguinDocuments(ctx)
	default:
		return nil, fmt.Errorf("未知参考数据分组: %s", name)
	}
	if err != nil {
		return nil, fmt.Errorf("%s 参考数据在线获取失败: %w", referenceGroupLabel(name), err)
	}
	if validationErr := validateReferenceDocuments(name, docs); validationErr != nil {
		return nil, fmt.Errorf("%s 参考数据转换结果无效: %w", referenceGroupLabel(name), validationErr)
	}
	return docs, nil
}

func referenceURL(base, path string) string {
	trimmed := strings.TrimSpace(base)
	if trimmed == "" {
		return ""
	}
	return strings.TrimRight(trimmed, "/") + "/" + strings.TrimLeft(strings.TrimSpace(path), "/")
}

type referenceFetchRequest struct {
	key string
	url string
}

func (s *ReferenceStore) fetchReferenceBatch(ctx context.Context, requests []referenceFetchRequest) (map[string][]byte, error) {
	fetchCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		firstErr error
	)
	results := make(map[string][]byte, len(requests))
	for _, request := range requests {
		wg.Add(1)
		go func(request referenceFetchRequest) {
			defer wg.Done()
			data, err := s.fetchReferenceRaw(fetchCtx, request.url)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				cancel()
				return
			}
			results[request.key] = data
		}(request)
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	return results, nil
}

func (s *ReferenceStore) fetchGameDataDocuments(ctx context.Context) (map[string][]byte, error) {
	if s.gameDataBaseURL == "" {
		return nil, errors.New("未配置 GameData 上游地址")
	}
	docs, err := s.fetchReferenceBatch(ctx, []referenceFetchRequest{
		{"character_table.json", referenceURL(s.gameDataBaseURL, "character_table.json")},
		{"item_table.json", referenceURL(s.gameDataBaseURL, "item_table.json")},
		{"building_data.json", referenceURL(s.gameDataBaseURL, "building_data.json")},
	})
	if err != nil {
		return nil, err
	}
	return buildGameDataReferenceDocuments(
		docs["character_table.json"], docs["item_table.json"], docs["building_data.json"],
	)
}

func (s *ReferenceStore) fetchPenguinDocuments(ctx context.Context) (map[string][]byte, error) {
	if s.penguinBaseURL == "" {
		return nil, errors.New("未配置企鹅物流上游地址")
	}
	docs, err := s.fetchReferenceBatch(ctx, []referenceFetchRequest{
		{"stages", referenceURL(s.penguinBaseURL, "stages")},
		{"zones", referenceURL(s.penguinBaseURL, "zones")},
		{"matrix", referenceURL(s.penguinBaseURL, "result/matrix?server=CN")},
	})
	if err != nil {
		return nil, err
	}
	return buildPenguinReferenceDocuments(docs["stages"], docs["zones"], docs["matrix"], time.Now())
}

func (s *ReferenceStore) fetchReferenceRaw(ctx context.Context, url string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "lpn-server")
	response, err := s.referenceHTTP.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("上游返回 HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxReferenceResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxReferenceResponseBytes {
		return nil, errors.New("上游响应超过大小上限")
	}
	if len(body) == 0 {
		return nil, errors.New("上游响应为空")
	}
	return body, nil
}

func (s *ReferenceStore) writeReferenceDocuments(docs map[string][]byte) error {
	dir := s.referenceCacheDir()
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	names := make([]string, 0, len(docs))
	for name := range docs {
		names = append(names, name)
	}
	sort.Strings(names)
	type stagedFile struct {
		tempPath   string
		targetPath string
	}
	staged := make([]stagedFile, 0, len(names))
	cleanup := func() {
		for _, file := range staged {
			_ = os.Remove(file.tempPath)
		}
	}
	for _, name := range names {
		temp, err := os.CreateTemp(dir, "."+name+"-*")
		if err != nil {
			cleanup()
			return err
		}
		tempPath := temp.Name()
		staged = append(staged, stagedFile{tempPath: tempPath, targetPath: filepath.Join(dir, name)})
		if _, err := temp.Write(docs[name]); err != nil {
			_ = temp.Close()
			cleanup()
			return err
		}
		if err := temp.Chmod(0o644); err != nil {
			_ = temp.Close()
			cleanup()
			return err
		}
		if err := temp.Sync(); err != nil {
			_ = temp.Close()
			cleanup()
			return err
		}
		if err := temp.Close(); err != nil {
			cleanup()
			return err
		}
	}
	for _, file := range staged {
		if err := os.Rename(file.tempPath, file.targetPath); err != nil {
			cleanup()
			return err
		}
	}
	return nil
}

func (s *ReferenceStore) ReferenceStatus() usecase.ReferenceDataStatus {
	s.loadReferenceGroup(&s.gamedata)
	s.loadReferenceGroup(&s.penguin)
	now := time.Now()
	gameData := referenceGroupStatus(&s.gamedata, now)
	penguin := referenceGroupStatus(&s.penguin, now)
	status := usecase.ReferenceStatusMissing
	switch {
	case gameData.Status == usecase.ReferenceStatusRefreshing || penguin.Status == usecase.ReferenceStatusRefreshing:
		status = usecase.ReferenceStatusRefreshing
	case gameData.Status == usecase.ReferenceStatusReady && penguin.Status == usecase.ReferenceStatusReady:
		status = usecase.ReferenceStatusReady
	case gameData.UpdatedAt != "" || penguin.UpdatedAt != "":
		status = usecase.ReferenceStatusStale
	}
	lastError := gameData.LastError
	if lastError == "" {
		lastError = penguin.LastError
	}
	return usecase.ReferenceDataStatus{
		Status: status, UpdatedAt: laterReferenceTime(gameData.UpdatedAt, penguin.UpdatedAt),
		LastError: lastError, GameData: gameData, Penguin: penguin,
	}
}

func referenceGroupStatus(group *referenceGroup, now time.Time) usecase.ReferenceGroupStatus {
	group.mu.RLock()
	defer group.mu.RUnlock()
	complete := len(group.files) > 0
	for _, name := range group.files {
		if _, exists := group.docs[name]; !exists {
			complete = false
			break
		}
	}
	status := usecase.ReferenceStatusMissing
	switch {
	case group.refreshing:
		status = usecase.ReferenceStatusRefreshing
	case !complete:
		status = usecase.ReferenceStatusMissing
	case group.lastAttemptFailed || now.Sub(group.updatedAt) >= referenceCacheTTL:
		status = usecase.ReferenceStatusStale
	default:
		status = usecase.ReferenceStatusReady
	}
	updatedAt := ""
	if !group.updatedAt.IsZero() {
		updatedAt = group.updatedAt.UTC().Format(time.RFC3339Nano)
	}
	return usecase.ReferenceGroupStatus{Status: status, UpdatedAt: updatedAt, LastError: group.lastError}
}

func laterReferenceTime(left, right string) string {
	leftTime, _ := time.Parse(time.RFC3339Nano, left)
	rightTime, _ := time.Parse(time.RFC3339Nano, right)
	if rightTime.After(leftTime) {
		return right
	}
	return left
}

func (s *ReferenceStore) RefreshReferenceData(ctx context.Context) usecase.ReferenceDataStatus {
	s.loadReferenceGroup(&s.gamedata)
	s.loadReferenceGroup(&s.penguin)
	s.refreshMu.Lock()
	if s.refreshDone != nil {
		done := s.refreshDone
		s.refreshMu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
		}
		return s.ReferenceStatus()
	}
	done := make(chan struct{})
	s.refreshDone = done
	s.refreshMu.Unlock()
	go func() {
		refreshCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 90*time.Second)
		startedAt := time.Now()
		var wg sync.WaitGroup
		for _, group := range []*referenceGroup{&s.gamedata, &s.penguin} {
			wg.Add(1)
			go func(target *referenceGroup) {
				defer wg.Done()
				s.forceRefreshReferenceGroup(refreshCtx, target, startedAt)
			}(group)
		}
		wg.Wait()
		cancel()
		s.refreshMu.Lock()
		s.refreshDone = nil
		close(done)
		s.refreshMu.Unlock()
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
	return s.ReferenceStatus()
}

func (s *ReferenceStore) forceRefreshReferenceGroup(ctx context.Context, group *referenceGroup, startedAt time.Time) {
	group.fetchMu.Lock()
	defer group.fetchMu.Unlock()
	group.mu.RLock()
	freshSinceStart := !group.updatedAt.IsZero() && group.updatedAt.After(startedAt) && !group.lastAttemptFailed
	group.mu.RUnlock()
	if freshSinceStart || ctx.Err() != nil {
		return
	}
	_ = s.refreshReferenceGroup(ctx, group)
}

func decodeReferencePayload(data []byte, target any) error {
	if err := json.Unmarshal(data, target); err != nil {
		return errors.New("上游数据格式无效")
	}
	return nil
}
