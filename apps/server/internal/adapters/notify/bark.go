package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

const defaultBarkServerURL = "https://api.day.app"

type barkChannel struct {
	deviceKey string
	serverURL string
	group     string
	sound     string
	level     string
	client    *http.Client
}

type barkResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func NewBarkChannelFactory(defaultServerURL string) usecase.NotificationChannelFactory {
	return func(config map[string]any) (usecase.NotificationChannel, error) {
		fallback := strings.TrimRight(strings.TrimSpace(defaultServerURL), "/")
		if fallback == "" {
			fallback = defaultBarkServerURL
		}
		serverURL := strings.TrimRight(configString(config, "serverUrl"), "/")
		if serverURL == "" {
			serverURL = fallback
		}
		return &barkChannel{
			deviceKey: configString(config, "deviceKey"),
			serverURL: serverURL,
			group:     configString(config, "group"),
			sound:     configString(config, "sound"),
			level:     configString(config, "level"),
			client: &http.Client{
				Timeout:       20 * time.Second,
				CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			},
		}, nil
	}
}

func (c *barkChannel) CanSendImage() bool {
	return false
}

func (c *barkChannel) Test(ctx context.Context) error {
	message := usecase.NotificationMessage{
		Title: "测试通知", Content: "La Pluma Next 通知系统测试成功！", Level: "info",
	}
	return c.Send(ctx, message)
}

func (c *barkChannel) Send(ctx context.Context, message usecase.NotificationMessage) error {
	if c.deviceKey == "" {
		return &usecase.NotificationChannelError{Kind: "config", Message: "缺少 Bark deviceKey"}
	}
	if !isHTTPURL(c.serverURL) {
		return &usecase.NotificationChannelError{Kind: "config", Message: "Bark 服务端地址必须是合法的 http:// 或 https:// 地址"}
	}
	if c.level != "" && c.level != "active" && c.level != "timeSensitive" && c.level != "passive" {
		return &usecase.NotificationChannelError{Kind: "config", Message: "Bark level 必须是 active、timeSensitive 或 passive"}
	}
	level := c.level
	if level == "" && message.Level == "error" {
		level = "timeSensitive"
	}
	body := message.Content
	if strings.TrimSpace(body) == "" {
		body = usecase.FormatNotificationText(message, time.Now())
	}
	payload := map[string]any{
		"device_key": c.deviceKey,
		"title":      message.Title,
		"body":       body,
	}
	if c.group != "" {
		payload["group"] = c.group
	}
	if c.sound != "" {
		payload["sound"] = c.sound
	}
	if level != "" {
		payload["level"] = level
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return &usecase.NotificationChannelError{Kind: "internal", Message: "构造 Bark 请求失败"}
	}
	return c.requestWithRetry(ctx, encoded)
}

func (c *barkChannel) requestWithRetry(ctx context.Context, payload []byte) error {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		err, retryable := c.requestOnce(ctx, payload)
		if err == nil {
			return nil
		}
		lastErr = err
		if !retryable || attempt == 2 {
			return lastErr
		}
		if waitErr := sleepContext(ctx, time.Duration(300*(1<<attempt))*time.Millisecond); waitErr != nil {
			return waitErr
		}
	}
	return lastErr
}

func (c *barkChannel) requestOnce(ctx context.Context, payload []byte) (error, bool) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.serverURL+"/push", bytes.NewReader(payload))
	if err != nil {
		return &usecase.NotificationChannelError{Kind: "config", Message: "Bark 服务端地址无效"}, false
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := c.client.Do(request)
	if err != nil {
		return &usecase.NotificationChannelError{Kind: "upstream", Message: "Bark 服务端不可达，请检查网络"}, true
	}
	defer response.Body.Close()
	body, readErr := io.ReadAll(io.LimitReader(response.Body, 64*1024))
	if response.StatusCode == http.StatusOK && readErr == nil {
		var parsed barkResponse
		if jsonErr := json.Unmarshal(body, &parsed); jsonErr == nil && parsed.Code == http.StatusOK {
			return nil, false
		}
	}
	return classifyBarkResponse(response.StatusCode, body, readErr)
}

func classifyBarkResponse(status int, body []byte, readErr error) (error, bool) {
	var parsed barkResponse
	parsedOK := readErr == nil && json.Unmarshal(body, &parsed) == nil
	if status == http.StatusOK {
		if !parsedOK || parsed.Code == 0 {
			return &usecase.NotificationChannelError{Kind: "upstream", Message: "Bark 响应无效"}, false
		}
		switch {
		case parsed.Code == http.StatusTooManyRequests:
			return &usecase.NotificationChannelError{Kind: "upstream", Message: "Bark 推送频率受限，请稍后重试"}, true
		case parsed.Code >= 500:
			return &usecase.NotificationChannelError{Kind: "upstream", Message: fmt.Sprintf("Bark 服务端错误（code %d）", parsed.Code)}, true
		case parsed.Code >= 400:
			return &usecase.NotificationChannelError{Kind: "config", Message: fmt.Sprintf("Bark 请求被拒绝（code %d），请检查 deviceKey 或服务端配置", parsed.Code)}, false
		default:
			return &usecase.NotificationChannelError{Kind: "upstream", Message: fmt.Sprintf("Bark 推送失败（code %d）", parsed.Code)}, false
		}
	}
	switch {
	case status == http.StatusTooManyRequests:
		return &usecase.NotificationChannelError{Kind: "upstream", Message: "Bark 推送频率受限，请稍后重试"}, true
	case status >= 500:
		return &usecase.NotificationChannelError{Kind: "upstream", Message: fmt.Sprintf("Bark 服务端错误（HTTP %d）", status)}, true
	case status >= 400:
		return &usecase.NotificationChannelError{Kind: "config", Message: fmt.Sprintf("Bark 请求被拒绝（HTTP %d），请检查 deviceKey 或服务端配置", status)}, false
	default:
		return &usecase.NotificationChannelError{Kind: "config", Message: fmt.Sprintf("Bark 返回异常状态（HTTP %d）", status)}, false
	}
}
