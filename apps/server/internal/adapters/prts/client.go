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

type Client struct {
	baseURL string
	http    *http.Client
}

func NewClient(baseURL string) *Client {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		trimmed = "https://prts.maa.plus"
	}
	return &Client{baseURL: trimmed, http: &http.Client{Timeout: 15 * time.Second}}
}

func (c *Client) get(ctx context.Context, path string, query url.Values) (map[string]any, error) {
	target := c.baseURL + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "La-Pluma-Next")
	response, err := c.http.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("prts: http %d", response.StatusCode)
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, errors.New("prts: response is not a JSON object")
	}
	return payload, nil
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

var _ usecase.PRTSClient = (*Client)(nil)
