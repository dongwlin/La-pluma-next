package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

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

func sanitizeReferenceRequestError(err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("上游请求超时")
	}
	var timeout interface{ Timeout() bool }
	if errors.As(err, &timeout) && timeout.Timeout() {
		return errors.New("上游请求超时")
	}
	return errors.New("上游请求失败")
}

func (s *ReferenceStore) fetchReferenceRaw(ctx context.Context, url string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, sanitizeReferenceRequestError(err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "lpn-server")
	response, err := s.referenceHTTP.Do(request)
	if err != nil {
		return nil, sanitizeReferenceRequestError(err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("上游返回 HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxReferenceResponseBytes+1))
	if err != nil {
		return nil, sanitizeReferenceRequestError(err)
	}
	if len(body) > maxReferenceResponseBytes {
		return nil, errors.New("上游响应超过大小上限")
	}
	if len(body) == 0 {
		return nil, errors.New("上游响应为空")
	}
	return body, nil
}
