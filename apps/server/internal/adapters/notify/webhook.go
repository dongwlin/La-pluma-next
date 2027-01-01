package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

const (
	webhookTimestampHeader = "X-LPN-Timestamp"
	webhookSignatureHeader = "X-LPN-Signature-256"
)

type webhookChannel struct {
	url     string
	method  string
	secret  string
	headers map[string]string
	client  *http.Client
}

type webhookPayload struct {
	Title     string         `json:"title"`
	Content   string         `json:"content"`
	Level     string         `json:"level"`
	Text      string         `json:"text"`
	Timestamp string         `json:"timestamp"`
	Data      map[string]any `json:"data,omitempty"`
}

func NewWebhookChannelFactory() usecase.NotificationChannelFactory {
	return func(config map[string]any) (usecase.NotificationChannel, error) {
		return &webhookChannel{
			url:     configString(config, "url"),
			method:  normalizeWebhookMethod(configString(config, "method")),
			secret:  configString(config, "secret"),
			headers: webhookHeaders(config),
			client: &http.Client{
				Timeout:       20 * time.Second,
				CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			},
		}, nil
	}
}

func (c *webhookChannel) CanSendImage() bool {
	return false
}

func (c *webhookChannel) Test(ctx context.Context) error {
	message := usecase.NotificationMessage{
		Title: "测试通知", Content: "La Pluma Next 通知系统测试成功！", Level: "info",
	}
	return c.Send(ctx, message)
}

func (c *webhookChannel) Send(ctx context.Context, message usecase.NotificationMessage) error {
	if c.url == "" {
		return &usecase.NotificationChannelError{Kind: "config", Message: "缺少 Webhook URL"}
	}
	if !isHTTPURL(c.url) {
		return &usecase.NotificationChannelError{Kind: "config", Message: "Webhook URL 必须是合法的 http:// 或 https:// 地址"}
	}
	if c.method != http.MethodPost && c.method != http.MethodPut {
		return &usecase.NotificationChannelError{Kind: "config", Message: "Webhook method 必须是 POST 或 PUT"}
	}
	now := time.Now()
	body, err := json.Marshal(webhookPayload{
		Title:     message.Title,
		Content:   message.Content,
		Level:     webhookMessageLevel(message.Level),
		Text:      usecase.FormatNotificationText(message, now),
		Timestamp: now.Format(time.RFC3339),
		Data:      message.Data,
	})
	if err != nil {
		return &usecase.NotificationChannelError{Kind: "internal", Message: "构造 Webhook 请求失败"}
	}
	return c.requestWithRetry(ctx, body, now.Unix())
}

func (c *webhookChannel) requestWithRetry(ctx context.Context, body []byte, timestamp int64) error {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		err, retryable := c.requestOnce(ctx, body, timestamp)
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

func (c *webhookChannel) requestOnce(ctx context.Context, body []byte, timestamp int64) (error, bool) {
	request, err := http.NewRequestWithContext(ctx, c.method, c.url, bytes.NewReader(body))
	if err != nil {
		return &usecase.NotificationChannelError{Kind: "config", Message: "Webhook URL 无效"}, false
	}
	for key, value := range c.headers {
		if isReservedWebhookHeader(key) {
			continue
		}
		request.Header.Set(key, value)
	}
	request.Header.Set("Content-Type", "application/json")
	if c.secret != "" {
		request.Header.Set(webhookTimestampHeader, strconv.FormatInt(timestamp, 10))
		request.Header.Set(webhookSignatureHeader, c.signature(timestamp, body))
	}
	response, err := c.client.Do(request)
	if err != nil {
		return &usecase.NotificationChannelError{Kind: "upstream", Message: "Webhook 接口不可达，请检查网络"}, true
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64*1024))
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return nil, false
	}
	if response.StatusCode == http.StatusTooManyRequests {
		return &usecase.NotificationChannelError{Kind: "upstream", Message: "Webhook 请求频率受限，请稍后重试"}, true
	}
	if response.StatusCode >= 500 {
		return &usecase.NotificationChannelError{Kind: "upstream", Message: fmt.Sprintf("Webhook 服务端错误（HTTP %d）", response.StatusCode)}, true
	}
	if response.StatusCode >= 400 {
		return &usecase.NotificationChannelError{Kind: "config", Message: fmt.Sprintf("Webhook 请求被拒绝（HTTP %d），请检查 URL 或配置", response.StatusCode)}, false
	}
	return &usecase.NotificationChannelError{Kind: "config", Message: fmt.Sprintf("Webhook 返回异常状态（HTTP %d）", response.StatusCode)}, false
}

func (c *webhookChannel) signature(timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(c.secret))
	_, _ = mac.Write([]byte(strconv.FormatInt(timestamp, 10) + "." + string(body)))
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func normalizeWebhookMethod(raw string) string {
	method := strings.ToUpper(strings.TrimSpace(raw))
	if method == "" {
		return http.MethodPost
	}
	return method
}

func webhookHeaders(config map[string]any) map[string]string {
	headers := map[string]string{}
	switch raw := config["headers"].(type) {
	case map[string]string:
		for key, value := range raw {
			if normalizedKey := strings.TrimSpace(key); normalizedKey != "" {
				headers[normalizedKey] = value
			}
		}
	case map[string]any:
		for key, value := range raw {
			text, ok := value.(string)
			if !ok {
				continue
			}
			if normalizedKey := strings.TrimSpace(key); normalizedKey != "" {
				headers[normalizedKey] = text
			}
		}
	}
	return headers
}

func isReservedWebhookHeader(key string) bool {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "content-type", strings.ToLower(webhookTimestampHeader), strings.ToLower(webhookSignatureHeader):
		return true
	default:
		return false
	}
}

func webhookMessageLevel(level string) string {
	switch level {
	case "success", "warning", "error":
		return level
	default:
		return "info"
	}
}

func isHTTPURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}
	return parsed.Host != ""
}
