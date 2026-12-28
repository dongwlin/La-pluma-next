package prts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

const (
	defaultHTTPTimeout    = 15 * time.Second
	defaultMaxRetries     = 2
	defaultRetryBaseDelay = 500 * time.Millisecond
)

type Client struct {
	baseURL        string
	http           *http.Client
	maxRetries     int
	retryBaseDelay time.Duration
}

func NewClient(baseURL string) *Client {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		trimmed = "https://prts.maa.plus"
	}
	return &Client{
		baseURL:        trimmed,
		http:           &http.Client{Timeout: defaultHTTPTimeout},
		maxRetries:     defaultMaxRetries,
		retryBaseDelay: defaultRetryBaseDelay,
	}
}

func (c *Client) get(ctx context.Context, path string, query url.Values) (map[string]any, error) {
	body, err := c.fetch(ctx, path, query)
	if err != nil {
		return nil, err
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, errors.New("prts: response is not a JSON object")
	}
	return payload, nil
}

func (c *Client) fetch(ctx context.Context, path string, query url.Values) ([]byte, error) {
	target := c.baseURL + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			if err := waitRetry(ctx, retryDelay(c.retryBaseDelay, attempt-1)); err != nil {
				return nil, err
			}
		}
		body, retryable, err := c.attempt(ctx, target)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retryable || ctx.Err() != nil || attempt == c.maxRetries {
			break
		}
	}
	return nil, lastErr
}

func (c *Client) attempt(ctx context.Context, target string) ([]byte, bool, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, false, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "La-Pluma-Next")
	response, err := c.http.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, false, err
		}
		return nil, true, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		statusErr := fmt.Errorf("prts: http %d", response.StatusCode)
		return nil, retryableHTTPStatus(response.StatusCode), statusErr
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		if ctx.Err() != nil {
			return nil, false, err
		}
		return nil, true, err
	}
	return body, false, nil
}

func retryableHTTPStatus(status int) bool {
	switch status {
	case http.StatusRequestTimeout, http.StatusTooManyRequests,
		http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

func retryDelay(base time.Duration, retryIndex int) time.Duration {
	delay := base
	for i := 0; i < retryIndex; i++ {
		delay *= 2
	}
	return delay
}

func waitRetry(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (c *Client) Query(ctx context.Context, params map[string]string) (map[string]any, error) {
	query := url.Values{}
	for key, value := range params {
		if strings.TrimSpace(value) != "" {
			query.Set(key, value)
		}
	}
	return c.get(ctx, "/copilot/query", query)
}

func (c *Client) Copilot(ctx context.Context, id string) (map[string]any, error) {
	return c.get(ctx, "/copilot/get/"+url.PathEscape(id), nil)
}

func (c *Client) Set(ctx context.Context, id string) (map[string]any, error) {
	return c.get(ctx, "/set/get", url.Values{"id": []string{id}})
}

func (c *Client) Levels(ctx context.Context) (any, error) {
	body, err := c.fetch(ctx, "/arknights/level", nil)
	if err != nil {
		return nil, err
	}
	var payload any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, errors.New("prts: response is not valid JSON")
	}
	return payload, nil
}

var _ usecase.PRTSClient = (*Client)(nil)
var _ usecase.PRTSLevelsClient = (*Client)(nil)
