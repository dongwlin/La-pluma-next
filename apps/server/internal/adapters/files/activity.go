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
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

const (
	activityRefreshInterval     = 10 * time.Minute
	activityRetryBackoff        = time.Minute
	activityRequestTimeout      = 10 * time.Second
	maxActivityDocumentBytes    = 4 << 20
	activitySourceRemote        = "maa"
	activitySourceLocal         = "local"
	activityStaleFailureMessage = "在线刷新活动表失败，正在使用缓存"
	activityFetchFailureMessage = "在线获取活动表失败"
	activityURLMissingMessage   = "未配置活动表获取地址"
)

type activityCache struct {
	data              []byte
	updatedAt         int64
	fetchedAt         time.Time
	lastAttemptAt     time.Time
	lastAttemptFailed bool
	failureMessage    string
	etag              string
}

type activityFetchResult struct {
	data        []byte
	updatedAt   int64
	etag        string
	notModified bool
}

func (s *ReferenceStore) ActivityDocument(ctx context.Context) (usecase.ActivityDocumentResult, error) {
	data, updatedAt, found, err := s.readLocalActivity()
	if err != nil {
		return usecase.ActivityDocumentResult{}, err
	}
	if found {
		return usecase.ActivityDocumentResult{Data: data, UpdatedAt: updatedAt, Source: activitySourceLocal}, nil
	}
	return s.remoteActivityDocument(ctx), nil
}

func (s *ReferenceStore) readLocalActivity() ([]byte, int64, bool, error) {
	candidates := []string{}
	candidates = append(candidates, s.resourceCandidates(
		filepath.Join("gui", "StageActivityV2.json"),
		filepath.Join("resource", "gui", "StageActivityV2.json"),
		"StageActivityV2.json",
	)...)
	if s.dataDir != "" {
		candidates = append(candidates,
			filepath.Join(s.dataDir, "StageActivityV2.json"),
			filepath.Join(s.dataDir, "gui", "StageActivityV2.json"),
			filepath.Join(s.dataDir, "reference", "StageActivityV2.json"),
			filepath.Join(s.dataDir, "reference", "gui", "StageActivityV2.json"),
			filepath.Join(s.dataDir, "maa", "gui", "StageActivityV2.json"),
			filepath.Join(s.dataDir, "maa", "cache", "gui", "StageActivityV2.json"),
		)
	}
	data, _, updatedAt, found, err := s.readFirst(candidates)
	if err != nil || !found {
		return nil, 0, found, err
	}
	return data, updatedAt, true, nil
}

func (s *ReferenceStore) remoteActivityDocument(ctx context.Context) usecase.ActivityDocumentResult {
	if s.activityURL == "" {
		return usecase.ActivityDocumentResult{Source: activitySourceRemote, FailureMessage: activityURLMissingMessage}
	}
	s.activityMu.Lock()
	defer s.activityMu.Unlock()
	s.loadActivityCache()
	now := time.Now()
	cached := len(s.activity.data) > 0
	if cached && now.Sub(s.activity.fetchedAt) < activityRefreshInterval {
		return s.cachedActivityResult(false)
	}
	if s.activity.lastAttemptFailed && now.Sub(s.activity.lastAttemptAt) < activityRetryBackoff {
		if cached {
			return s.cachedActivityResult(true)
		}
		return usecase.ActivityDocumentResult{Source: activitySourceRemote, FailureMessage: s.activity.failureMessage}
	}
	result, err := s.fetchActivityDocument(ctx, s.activity.etag)
	s.activity.lastAttemptAt = now
	if err != nil {
		s.activity.lastAttemptFailed = true
		if cached {
			s.activity.failureMessage = activityStaleFailureMessage
			return s.cachedActivityResult(true)
		}
		s.activity.failureMessage = activityFetchFailureMessage
		return usecase.ActivityDocumentResult{Source: activitySourceRemote, FailureMessage: activityFetchFailureMessage}
	}
	if result.notModified {
		if !cached {
			s.activity.lastAttemptFailed = true
			s.activity.failureMessage = activityFetchFailureMessage
			return usecase.ActivityDocumentResult{Source: activitySourceRemote, FailureMessage: activityFetchFailureMessage}
		}
		s.activity.fetchedAt = now
		s.activity.lastAttemptFailed = false
		s.activity.failureMessage = ""
		return s.cachedActivityResult(false)
	}
	s.activity.data = result.data
	s.activity.updatedAt = result.updatedAt
	s.activity.fetchedAt = now
	s.activity.etag = result.etag
	s.activity.lastAttemptFailed = false
	s.activity.failureMessage = ""
	s.writeActivityCache(result.data)
	return usecase.ActivityDocumentResult{Data: result.data, UpdatedAt: result.updatedAt, Source: activitySourceRemote}
}

func (s *ReferenceStore) cachedActivityResult(stale bool) usecase.ActivityDocumentResult {
	result := usecase.ActivityDocumentResult{
		Data: s.activity.data, UpdatedAt: s.activity.updatedAt, Source: activitySourceRemote,
	}
	if stale {
		result.Stale = true
		result.FailureMessage = s.activity.failureMessage
		if result.FailureMessage == "" {
			result.FailureMessage = activityStaleFailureMessage
		}
	}
	return result
}

func (s *ReferenceStore) loadActivityCache() {
	if s.activityInit {
		return
	}
	s.activityInit = true
	path := s.activityCachePath()
	if path == "" {
		return
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil || !validActivityDocument(data) {
		return
	}
	s.activity.data = data
	s.activity.updatedAt = info.ModTime().UnixMilli()
	s.activity.fetchedAt = info.ModTime()
}

func (s *ReferenceStore) activityCachePath() string {
	if strings.TrimSpace(s.dataDir) == "" {
		return ""
	}
	return filepath.Join(s.dataDir, "cache", "StageActivityV2.json")
}

func (s *ReferenceStore) fetchActivityDocument(ctx context.Context, etag string) (activityFetchResult, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.activityURL, nil)
	if err != nil {
		return activityFetchResult{}, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "lpn-server")
	if etag != "" {
		request.Header.Set("If-None-Match", etag)
	}
	response, err := s.activityHTTP.Do(request)
	if err != nil {
		return activityFetchResult{}, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotModified {
		return activityFetchResult{notModified: true}, nil
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return activityFetchResult{}, fmt.Errorf("activity endpoint returned http %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxActivityDocumentBytes+1))
	if err != nil {
		return activityFetchResult{}, err
	}
	if len(body) > maxActivityDocumentBytes || !validActivityDocument(body) {
		return activityFetchResult{}, errors.New("activity document is invalid")
	}
	return activityFetchResult{
		data: body, updatedAt: time.Now().UnixMilli(), etag: strings.TrimSpace(response.Header.Get("ETag")),
	}, nil
}

func validActivityDocument(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	var document map[string]json.RawMessage
	if json.Unmarshal(data, &document) != nil {
		return false
	}
	return len(document) > 0
}

func (s *ReferenceStore) writeActivityCache(data []byte) {
	path := s.activityCachePath()
	if path == "" {
		return
	}
	dir := filepath.Dir(path)
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	temp, err := os.CreateTemp(dir, ".StageActivityV2-*")
	if err != nil {
		return
	}
	tempPath := temp.Name()
	defer func() { _ = os.Remove(tempPath) }()
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return
	}
	_ = temp.Chmod(0o644)
	if temp.Sync() != nil {
		_ = temp.Close()
		return
	}
	if temp.Close() != nil {
		return
	}
	_ = os.Rename(tempPath, path)
}
