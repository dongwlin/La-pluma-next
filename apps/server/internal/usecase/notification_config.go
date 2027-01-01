package usecase

import (
	"encoding/json"
	"net/textproto"
	"net/url"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

var notificationChannelNames = []string{"feishu", "telegram", "webhook", "bark"}

func defaultWebhookChannel() map[string]any {
	return map[string]any{
		"enabled": false, "url": "", "method": "POST", "secret": "", "headers": map[string]any{},
	}
}

func defaultBarkChannel() map[string]any {
	return map[string]any{
		"enabled": false, "serverUrl": "https://api.day.app", "deviceKey": "", "group": "La Pluma Next", "sound": "", "level": "",
	}
}

func DefaultNotificationDocument() map[string]any {
	return map[string]any{
		"enabled": false,
		"channels": map[string]any{
			"feishu": map[string]any{
				"enabled": false, "appId": "", "appSecret": "", "chatId": "", "openId": "", "msgType": "text",
			},
			"telegram": map[string]any{
				"enabled": false, "botToken": "", "chatId": "",
			},
			"webhook": defaultWebhookChannel(),
			"bark":    defaultBarkChannel(),
		},
	}
}

func cloneNotificationMap(source map[string]any) map[string]any {
	out := make(map[string]any, len(source))
	for key, value := range source {
		if nested, ok := value.(map[string]any); ok {
			out[key] = cloneNotificationMap(nested)
			continue
		}
		out[key] = value
	}
	return out
}

func NormalizeNotificationDocument(raw map[string]any) (map[string]any, *fault.Error) {
	document := cloneNotificationMap(raw)
	if value, exists := document["enabled"]; !exists || value == nil {
		document["enabled"] = false
	} else if _, ok := value.(bool); !ok {
		return nil, fault.Validation("/enabled", "validation.invalid_argument", "enabled 必须是布尔值")
	}
	channels := map[string]any{}
	if value, exists := document["channels"]; exists && value != nil {
		parsed, ok := value.(map[string]any)
		if !ok {
			return nil, fault.Validation("/channels", "validation.invalid_argument", "channels 必须是对象")
		}
		channels = cloneNotificationMap(parsed)
	}
	for name, rawChannel := range channels {
		channel, ok := rawChannel.(map[string]any)
		if !ok {
			return nil, fault.Validation("/channels/"+name, "validation.invalid_argument", "通知渠道必须是对象")
		}
		if enabled, exists := channel["enabled"]; !exists || enabled == nil {
			channel["enabled"] = false
		} else if _, ok := enabled.(bool); !ok {
			return nil, fault.Validation("/channels/"+name+"/enabled", "validation.invalid_argument", "enabled 必须是布尔值")
		}
		if name == "feishu" {
			if err := normalizeFeishuChannel(channel, "/channels/feishu"); err != nil {
				return nil, err
			}
		}
		if name == "telegram" {
			if err := normalizeTelegramChannel(channel, "/channels/telegram"); err != nil {
				return nil, err
			}
		}
		if name == "webhook" {
			if err := normalizeWebhookChannel(channel, "/channels/webhook"); err != nil {
				return nil, err
			}
		}
		if name == "bark" {
			if err := normalizeBarkChannel(channel, "/channels/bark"); err != nil {
				return nil, err
			}
		}
		channels[name] = channel
	}
	if _, exists := channels["feishu"]; !exists {
		channel := map[string]any{
			"enabled": false, "appId": "", "appSecret": "", "chatId": "", "openId": "", "msgType": "text",
		}
		channels["feishu"] = channel
	}
	if _, exists := channels["telegram"]; !exists {
		channels["telegram"] = map[string]any{"enabled": false, "botToken": "", "chatId": ""}
	}
	if _, exists := channels["webhook"]; !exists {
		channels["webhook"] = defaultWebhookChannel()
	}
	if _, exists := channels["bark"]; !exists {
		channels["bark"] = defaultBarkChannel()
	}
	document["channels"] = channels
	return document, nil
}

func normalizeFeishuChannel(channel map[string]any, basePath string) *fault.Error {
	for _, key := range []string{"appId", "appSecret", "chatId", "openId"} {
		value, exists := channel[key]
		if !exists || value == nil {
			channel[key] = ""
			continue
		}
		if _, ok := value.(string); !ok {
			return fault.Validation(basePath+"/"+key, "validation.invalid_argument", key+" 必须是字符串")
		}
	}
	if value, exists := channel["msgType"]; !exists || value == nil || value == "" {
		channel["msgType"] = "text"
	} else if text, ok := value.(string); !ok {
		return fault.Validation(basePath+"/msgType", "validation.invalid_argument", "msgType 必须是字符串")
	} else if text != "text" && text != "interactive" && text != "image" {
		return fault.Validation(basePath+"/msgType", "validation.invalid_argument", "msgType 必须是 text、interactive 或 image")
	}
	return nil
}

func normalizeTelegramChannel(channel map[string]any, basePath string) *fault.Error {
	for _, key := range []string{"botToken", "chatId"} {
		value, exists := channel[key]
		if !exists || value == nil {
			channel[key] = ""
			continue
		}
		if _, ok := value.(string); !ok {
			return fault.Validation(basePath+"/"+key, "validation.invalid_argument", key+" 必须是字符串")
		}
	}
	return nil
}

func normalizeWebhookChannel(channel map[string]any, basePath string) *fault.Error {
	for _, key := range []string{"url", "secret"} {
		value, exists := channel[key]
		if !exists || value == nil {
			channel[key] = ""
			continue
		}
		if _, ok := value.(string); !ok {
			return fault.Validation(basePath+"/"+key, "validation.invalid_argument", key+" 必须是字符串")
		}
	}
	methodValue, exists := channel["method"]
	if !exists || methodValue == nil {
		channel["method"] = "POST"
	} else {
		method, ok := methodValue.(string)
		if !ok {
			return fault.Validation(basePath+"/method", "validation.invalid_argument", "method 必须是字符串")
		}
		method = strings.ToUpper(strings.TrimSpace(method))
		if method == "" {
			method = "POST"
		}
		if method != "POST" && method != "PUT" {
			return fault.Validation(basePath+"/method", "validation.invalid_argument", "method 必须是 POST 或 PUT")
		}
		channel["method"] = method
	}
	rawHeaders, exists := channel["headers"]
	if !exists || rawHeaders == nil {
		channel["headers"] = map[string]any{}
		return nil
	}
	headers, err := normalizeWebhookHeaders(rawHeaders, basePath)
	if err != nil {
		return err
	}
	channel["headers"] = headers
	return nil
}

func normalizeWebhookHeaders(rawHeaders any, basePath string) (map[string]any, *fault.Error) {
	headers := map[string]any{}
	seen := map[string]struct{}{}
	addHeader := func(key, value string) *fault.Error {
		normalizedKey := strings.TrimSpace(key)
		if normalizedKey == "" {
			return nil
		}
		canonicalKey := textproto.CanonicalMIMEHeaderKey(normalizedKey)
		lowerKey := strings.ToLower(canonicalKey)
		if _, duplicate := seen[lowerKey]; duplicate {
			return fault.Validation(basePath+"/headers", "validation.invalid_argument", "headers 不能包含重复的请求头名称")
		}
		seen[lowerKey] = struct{}{}
		headers[canonicalKey] = value
		return nil
	}
	switch typed := rawHeaders.(type) {
	case map[string]any:
		for key, value := range typed {
			text, ok := value.(string)
			if !ok {
				return nil, fault.Validation(basePath+"/headers/"+key, "validation.invalid_argument", "请求头值必须是字符串")
			}
			if err := addHeader(key, text); err != nil {
				return nil, err
			}
		}
	case map[string]string:
		for key, value := range typed {
			if err := addHeader(key, value); err != nil {
				return nil, err
			}
		}
	default:
		return nil, fault.Validation(basePath+"/headers", "validation.invalid_argument", "headers 必须是对象")
	}
	return headers, nil
}

func normalizeBarkChannel(channel map[string]any, basePath string) *fault.Error {
	serverURLValue, exists := channel["serverUrl"]
	if !exists || serverURLValue == nil {
		channel["serverUrl"] = "https://api.day.app"
	} else if text, ok := serverURLValue.(string); !ok {
		return fault.Validation(basePath+"/serverUrl", "validation.invalid_argument", "serverUrl 必须是字符串")
	} else {
		channel["serverUrl"] = strings.TrimRight(strings.TrimSpace(text), "/")
	}
	deviceKeyValue, exists := channel["deviceKey"]
	if !exists || deviceKeyValue == nil {
		channel["deviceKey"] = ""
	} else if _, ok := deviceKeyValue.(string); !ok {
		return fault.Validation(basePath+"/deviceKey", "validation.invalid_argument", "deviceKey 必须是字符串")
	}
	groupValue, exists := channel["group"]
	if !exists || groupValue == nil {
		channel["group"] = "La Pluma Next"
	} else if text, ok := groupValue.(string); !ok {
		return fault.Validation(basePath+"/group", "validation.invalid_argument", "group 必须是字符串")
	} else {
		channel["group"] = strings.TrimSpace(text)
	}
	soundValue, exists := channel["sound"]
	if !exists || soundValue == nil {
		channel["sound"] = ""
	} else if text, ok := soundValue.(string); !ok {
		return fault.Validation(basePath+"/sound", "validation.invalid_argument", "sound 必须是字符串")
	} else {
		channel["sound"] = strings.TrimSpace(text)
	}
	levelValue, exists := channel["level"]
	if !exists || levelValue == nil {
		channel["level"] = ""
	} else if text, ok := levelValue.(string); !ok {
		return fault.Validation(basePath+"/level", "validation.invalid_argument", "level 必须是字符串")
	} else {
		level := strings.TrimSpace(text)
		if level != "" && level != "active" && level != "timeSensitive" && level != "passive" {
			return fault.Validation(basePath+"/level", "validation.invalid_argument", "level 必须是 active、timeSensitive 或 passive")
		}
		channel["level"] = level
	}
	return nil
}

func ValidateNotificationChannelForTest(name string, config map[string]any) *fault.Error {
	if name == "feishu" {
		if value, ok := config["authMode"]; ok && value != nil {
			if text, ok := value.(string); ok && strings.TrimSpace(text) != "" && text != "app" && text != "tenant" {
				return fault.Validation("/config/authMode", "validation.invalid_argument", "飞书仅支持企业自建应用，不支持 webhook")
			}
		}
		for _, key := range []string{"appId", "appSecret"} {
			text, _ := config[key].(string)
			if strings.TrimSpace(text) == "" {
				return fault.Validation("/config/"+key, "validation.invalid_argument", "缺少飞书 "+key)
			}
		}
		chatID, _ := config["chatId"].(string)
		openID, _ := config["openId"].(string)
		if strings.TrimSpace(chatID) == "" && strings.TrimSpace(openID) == "" {
			return fault.Validation("/config/chatId", "validation.invalid_argument", "缺少飞书 chatId 或 openId")
		}
		msgType, _ := config["msgType"].(string)
		if msgType != "" && msgType != "text" && msgType != "interactive" && msgType != "image" {
			return fault.Validation("/config/msgType", "validation.invalid_argument", "msgType 必须是 text、interactive 或 image")
		}
		return nil
	}
	if name == "telegram" {
		for _, key := range []string{"botToken", "chatId"} {
			text, _ := config[key].(string)
			if strings.TrimSpace(text) == "" {
				return fault.Validation("/config/"+key, "validation.invalid_argument", "缺少 Telegram "+key)
			}
		}
		return nil
	}
	if name == "webhook" {
		urlValue, _ := config["url"].(string)
		if strings.TrimSpace(urlValue) == "" {
			return fault.Validation("/config/url", "validation.invalid_argument", "缺少 Webhook URL")
		}
		if !isValidHTTPURL(urlValue) {
			return fault.Validation("/config/url", "validation.invalid_argument", "Webhook URL 必须是合法的 http:// 或 https:// 地址")
		}
		method, _ := config["method"].(string)
		method = strings.ToUpper(strings.TrimSpace(method))
		if method != "" && method != "POST" && method != "PUT" {
			return fault.Validation("/config/method", "validation.invalid_argument", "method 必须是 POST 或 PUT")
		}
		return nil
	}
	if name == "bark" {
		deviceKey, _ := config["deviceKey"].(string)
		if strings.TrimSpace(deviceKey) == "" {
			return fault.Validation("/config/deviceKey", "validation.invalid_argument", "缺少 Bark deviceKey")
		}
		if raw, exists := config["serverUrl"]; exists && raw != nil {
			serverURL, ok := raw.(string)
			if !ok {
				return fault.Validation("/config/serverUrl", "validation.invalid_argument", "serverUrl 必须是字符串")
			}
			if strings.TrimSpace(serverURL) != "" && !isValidHTTPURL(serverURL) {
				return fault.Validation("/config/serverUrl", "validation.invalid_argument", "Bark 服务端地址必须是合法的 http:// 或 https:// 地址")
			}
		}
		level, _ := config["level"].(string)
		level = strings.TrimSpace(level)
		if level != "" && level != "active" && level != "timeSensitive" && level != "passive" {
			return fault.Validation("/config/level", "validation.invalid_argument", "level 必须是 active、timeSensitive 或 passive")
		}
		return nil
	}
	return fault.Validation("/channel", "validation.invalid_argument", "未知的通知渠道")
}

func isValidHTTPURL(value string) bool {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil {
		return false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}
	return parsed.Host != ""
}

func decodeNotificationDocument(record SettingRecord) (map[string]any, bool) {
	if len(strings.TrimSpace(string(record.DocumentJSON))) == 0 {
		return DefaultNotificationDocument(), true
	}
	var raw map[string]any
	if err := json.Unmarshal(record.DocumentJSON, &raw); err != nil || raw == nil {
		return nil, false
	}
	return raw, true
}
