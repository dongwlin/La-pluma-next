package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

type telegramChannel struct {
	botToken string
	chatID   string
	baseURL  string
	client   *http.Client
}

func NewTelegramChannelFactory(baseURL string) usecase.NotificationChannelFactory {
	return func(config map[string]any) (usecase.NotificationChannel, error) {
		resolvedBase := strings.TrimRight(strings.TrimSpace(baseURL), "/")
		if resolvedBase == "" {
			resolvedBase = "https://api.telegram.org"
		}
		return &telegramChannel{
			botToken: configString(config, "botToken"), chatID: configString(config, "chatId"),
			baseURL: resolvedBase, client: &http.Client{Timeout: 20 * time.Second},
		}, nil
	}
}

func (c *telegramChannel) CanSendImage() bool {
	return c.botToken != "" && c.chatID != ""
}

func (c *telegramChannel) Test(ctx context.Context) error {
	message := usecase.NotificationMessage{
		Title: "测试通知", Content: "La Pluma Next 通知系统测试成功！", Level: "info",
	}
	return c.Send(ctx, message)
}

func (c *telegramChannel) Send(ctx context.Context, message usecase.NotificationMessage) error {
	if c.botToken == "" || c.chatID == "" {
		return &usecase.NotificationChannelError{Kind: "config", Message: "缺少 Telegram botToken 或 chatId"}
	}
	if strings.TrimSpace(message.Image) != "" {
		if err := c.sendPhoto(ctx, message); err == nil {
			return nil
		}
	}
	return c.sendMessage(ctx, message)
}

func (c *telegramChannel) sendMessage(ctx context.Context, message usecase.NotificationMessage) error {
	text := usecase.FormatNotificationText(message, time.Now())
	body, _ := json.Marshal(map[string]any{
		"chat_id": c.chatID, "text": text, "parse_mode": "Markdown",
	})
	return c.requestWithRetry(ctx, "sendMessage", "application/json", body)
}

func (c *telegramChannel) sendPhoto(ctx context.Context, message usecase.NotificationMessage) error {
	data, err := decodeImageBase64(message.Image)
	if err != nil {
		return &usecase.NotificationChannelError{Kind: "config", Message: "图片内容不是有效的 base64"}
	}
	if len(data) > 10*1024*1024 {
		return &usecase.NotificationChannelError{Kind: "config", Message: "图片超过 Telegram 10 MB 限制"}
	}
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	_ = writer.WriteField("chat_id", c.chatID)
	_ = writer.WriteField("caption", usecase.FormatNotificationText(message, time.Now()))
	_ = writer.WriteField("parse_mode", "Markdown")
	part, err := writer.CreateFormFile("photo", "screenshot.png")
	if err != nil {
		return &usecase.NotificationChannelError{Kind: "internal", Message: "构造 Telegram 图片请求失败"}
	}
	if _, err := part.Write(data); err != nil {
		return &usecase.NotificationChannelError{Kind: "internal", Message: "构造 Telegram 图片请求失败"}
	}
	_ = writer.Close()
	return c.requestWithRetry(ctx, "sendPhoto", writer.FormDataContentType(), buffer.Bytes())
}

func (c *telegramChannel) requestWithRetry(ctx context.Context, method, contentType string, payload []byte) error {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		err, retryable := c.requestOnce(ctx, method, contentType, bytes.NewReader(payload))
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

func (c *telegramChannel) requestOnce(ctx context.Context, method, contentType string, payload io.Reader) (error, bool) {
	url := c.baseURL + "/bot" + c.botToken + "/" + method
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, payload)
	if err != nil {
		return &usecase.NotificationChannelError{Kind: "upstream", Message: "构造 Telegram 请求失败"}, false
	}
	request.Header.Set("Content-Type", contentType)
	response, err := c.client.Do(request)
	if err != nil {
		return &usecase.NotificationChannelError{Kind: "upstream", Message: "Telegram 接口不可达，请检查网络"}, true
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 64*1024))
	var parsed struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
		ErrorCode   int    `json:"error_code"`
	}
	_ = json.Unmarshal(body, &parsed)
	if response.StatusCode == http.StatusOK && parsed.OK {
		return nil, false
	}
	return classifyTelegramError(response.StatusCode, parsed.ErrorCode, parsed.Description), response.StatusCode == http.StatusTooManyRequests
}

func classifyTelegramError(status, errorCode int, description string) error {
	lower := strings.ToLower(description)
	switch {
	case status == http.StatusTooManyRequests || errorCode == 429:
		return &usecase.NotificationChannelError{Kind: "upstream", Message: "Telegram 发送频率受限，请稍后重试"}
	case strings.Contains(lower, "chat not found") || strings.Contains(lower, "bot was blocked") || strings.Contains(lower, "user is deactivated") || strings.Contains(lower, "can't initiate"):
		return &usecase.NotificationChannelError{Kind: "config", Message: "Telegram chatId 无效或机器人无法向该会话发送消息"}
	case strings.Contains(lower, "unauthorized") || strings.Contains(lower, "not found") || errorCode == 401:
		return &usecase.NotificationChannelError{Kind: "config", Message: "Telegram botToken 无效"}
	case strings.Contains(lower, "too long") || strings.Contains(lower, "message is too long"):
		return &usecase.NotificationChannelError{Kind: "config", Message: "Telegram 消息内容过长"}
	}
	return &usecase.NotificationChannelError{Kind: "upstream", Message: "Telegram 发送失败"}
}
