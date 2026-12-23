package notify

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/id"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
	lark "github.com/larksuite/oapi-sdk-go/v3"
	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
)

type feishuChannel struct {
	appID     string
	appSecret string
	chatID    string
	openID    string
	msgType   string
	authMode  string
	baseURL   string
}

func NewFeishuChannelFactory(baseURL string) usecase.NotificationChannelFactory {
	return func(config map[string]any) (usecase.NotificationChannel, error) {
		return &feishuChannel{
			appID: configString(config, "appId"), appSecret: configString(config, "appSecret"),
			chatID: configString(config, "chatId"), openID: configString(config, "openId"),
			msgType: configString(config, "msgType"), authMode: configString(config, "authMode"),
			baseURL: strings.TrimSpace(baseURL),
		}, nil
	}
}

func (c *feishuChannel) CanSendImage() bool {
	return c.appID != "" && c.appSecret != "" && (c.chatID != "" || c.openID != "")
}

func (c *feishuChannel) Test(ctx context.Context) error {
	message := usecase.NotificationMessage{
		Title: "测试通知", Content: "La Pluma Next 通知系统测试成功！", Level: "info",
	}
	return c.send(ctx, message, "text")
}

func (c *feishuChannel) Send(ctx context.Context, message usecase.NotificationMessage) error {
	msgType := c.msgType
	if msgType == "" {
		msgType = "text"
	}
	return c.send(ctx, message, msgType)
}

func (c *feishuChannel) send(ctx context.Context, message usecase.NotificationMessage, msgType string) error {
	if c.appID == "" || c.appSecret == "" {
		return &usecase.NotificationChannelError{Kind: "config", Message: "缺少飞书 appId 或 appSecret"}
	}
	if c.authMode != "" && c.authMode != "app" && c.authMode != "tenant" {
		return &usecase.NotificationChannelError{Kind: "config", Message: "飞书仅支持企业自建应用，不支持 webhook"}
	}
	receiveType, receiveID := "chat_id", c.chatID
	if receiveID == "" {
		receiveType, receiveID = "open_id", c.openID
	}
	if receiveID == "" {
		return &usecase.NotificationChannelError{Kind: "config", Message: "缺少飞书 chatId 或 openId"}
	}
	text := usecase.FormatNotificationText(message, time.Now())
	content, configErr := c.messageContent(ctx, msgType, text, message.Image)
	if configErr != nil {
		return configErr
	}
	options := []lark.ClientOptionFunc{}
	if c.baseURL != "" {
		options = append(options, lark.WithOpenBaseUrl(c.baseURL))
	}
	client := lark.NewClient(c.appID, c.appSecret, options...)
	request := larkim.NewCreateMessageReqBuilder().
		ReceiveIdType(receiveType).
		Body(larkim.NewCreateMessageReqBodyBuilder().
			ReceiveId(receiveID).
			MsgType(msgType).
			Content(content).
			Uuid(id.NewV4()).
			Build()).
		Build()
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		resp, err := client.Im.V1.Message.Create(ctx, request)
		if err == nil && resp != nil && resp.Success() {
			return nil
		}
		if err == nil && resp == nil {
			lastErr = &usecase.NotificationChannelError{Kind: "upstream", Message: "飞书接口返回空响应"}
		} else if err != nil {
			lastErr = &usecase.NotificationChannelError{Kind: "upstream", Message: "飞书接口不可达，请检查网络或开放平台配置"}
		} else {
			lastErr = classifyFeishuError(resp.Code, resp.Msg)
		}
		if !feishuRetryable(err, lastErr) {
			return lastErr
		}
		if attempt < 2 {
			if waitErr := sleepContext(ctx, time.Duration(300*(1<<attempt))*time.Millisecond); waitErr != nil {
				return waitErr
			}
		}
	}
	return lastErr
}

func (c *feishuChannel) messageContent(ctx context.Context, msgType, text, imageBase64 string) (string, error) {
	switch msgType {
	case "text":
		payload, _ := json.Marshal(map[string]any{"text": text})
		return string(payload), nil
	case "interactive":
		payload, _ := json.Marshal(map[string]any{
			"config":   map[string]any{"wide_screen_mode": true},
			"elements": []any{map[string]any{"tag": "markdown", "content": text}},
		})
		return string(payload), nil
	case "image":
		if strings.TrimSpace(imageBase64) == "" {
			return "", &usecase.NotificationChannelError{Kind: "config", Message: "图片通知缺少图片内容"}
		}
		data, err := decodeImageBase64(imageBase64)
		if err != nil {
			return "", &usecase.NotificationChannelError{Kind: "config", Message: "图片内容不是有效的 base64"}
		}
		options := []lark.ClientOptionFunc{}
		if c.baseURL != "" {
			options = append(options, lark.WithOpenBaseUrl(c.baseURL))
		}
		client := lark.NewClient(c.appID, c.appSecret, options...)
		imageType := "message"
		request := larkim.NewCreateImageReqBuilder().Body(&larkim.CreateImageReqBody{
			ImageType: &imageType, Image: bytes.NewReader(data),
		}).Build()
		resp, err := client.Im.V1.Image.Create(ctx, request)
		if err != nil {
			return "", &usecase.NotificationChannelError{Kind: "upstream", Message: "飞书图片上传失败，请检查网络或开放平台配置"}
		}
		if resp == nil || !resp.Success() || resp.Data == nil || resp.Data.ImageKey == nil || *resp.Data.ImageKey == "" {
			code := 0
			if resp != nil {
				code = resp.Code
			}
			return "", classifyFeishuError(code, "")
		}
		payload, _ := json.Marshal(map[string]any{"image_key": *resp.Data.ImageKey})
		return string(payload), nil
	default:
		return "", &usecase.NotificationChannelError{Kind: "config", Message: "飞书 msgType 必须是 text、interactive 或 image"}
	}
}

func classifyFeishuError(code int, message string) error {
	lower := strings.ToLower(message)
	switch {
	case code == 99991672 || code == 99991679 || strings.Contains(lower, "permission") || strings.Contains(lower, "scope"):
		return &usecase.NotificationChannelError{
			Kind:    "permission",
			Message: "飞书应用权限不足，请开启机器人能力并授予 im:message:send_as_bot，并将机器人加入目标群",
		}
	case code == 230002 || strings.Contains(lower, "chat not found") || strings.Contains(lower, "not in the chat"):
		return &usecase.NotificationChannelError{
			Kind: "config", Message: "飞书 chatId/openId 无效或机器人未加入目标群",
		}
	case strings.Contains(lower, "token") || code == 99991663 || code == 99991664:
		return &usecase.NotificationChannelError{
			Kind: "config", Message: "飞书应用凭据无效或令牌获取失败，请检查 appId/appSecret",
		}
	case code == 99991400 || strings.Contains(lower, "frequency") || strings.Contains(lower, "limit"):
		return &usecase.NotificationChannelError{Kind: "upstream", Message: "飞书发送频率受限，请稍后重试"}
	}
	if code != 0 {
		return &usecase.NotificationChannelError{Kind: "upstream", Message: fmt.Sprintf("飞书发送失败（code %d）", code)}
	}
	return &usecase.NotificationChannelError{Kind: "upstream", Message: "飞书发送失败"}
}

func feishuRetryable(transportErr error, channelErr error) bool {
	if transportErr != nil {
		return true
	}
	if channelErr == nil {
		return false
	}
	return strings.Contains(channelErr.Error(), "频率受限") || strings.Contains(channelErr.Error(), "空响应")
}

func configString(config map[string]any, key string) string {
	value, _ := config[key].(string)
	return strings.TrimSpace(value)
}

func decodeImageBase64(raw string) ([]byte, error) {
	value := strings.TrimSpace(raw)
	if index := strings.Index(value, ","); strings.HasPrefix(value, "data:") && index >= 0 {
		value = value[index+1:]
	}
	return base64.StdEncoding.DecodeString(value)
}

func sleepContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
