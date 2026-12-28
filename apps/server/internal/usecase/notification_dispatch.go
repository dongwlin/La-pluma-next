package usecase

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

type NotificationChannelOutcome struct {
	Channel string `json:"channel"`
	Success bool   `json:"success"`
}

type NotificationChannelFailure struct {
	Channel string `json:"channel"`
	Error   string `json:"error"`
}

type NotificationDispatchResult struct {
	Success bool                         `json:"success"`
	Message string                       `json:"message"`
	Results []NotificationChannelOutcome `json:"results,omitempty"`
	Errors  []NotificationChannelFailure `json:"errors,omitempty"`
}

type NotificationSender interface {
	Send(ctx context.Context, message NotificationMessage) NotificationDispatchResult
}

func (s *NotificationService) Send(ctx context.Context, message NotificationMessage) NotificationDispatchResult {
	if s == nil {
		return NotificationDispatchResult{Success: true, Message: "通知功能未启用"}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	record, recordErr := s.Get(ctx)
	if recordErr != nil {
		s.logWarn("notification dispatch skipped: read config failed", "error", recordErr.Detail)
		return NotificationDispatchResult{Success: false, Message: "读取通知配置失败"}
	}
	document, ok := decodeNotificationDocument(record)
	if !ok {
		s.logWarn("notification dispatch skipped: config document corrupt")
		return NotificationDispatchResult{Success: false, Message: "通知配置损坏"}
	}
	if enabled, _ := document["enabled"].(bool); !enabled {
		s.logInfo("notification dispatch skipped: disabled")
		return NotificationDispatchResult{Success: true, Message: "通知功能未启用"}
	}
	channels, _ := document["channels"].(map[string]any)
	names := notificationDispatchChannelNames(channels)
	result := NotificationDispatchResult{Success: true}
	for _, name := range names {
		channelConfig, ok := channels[name].(map[string]any)
		if !ok {
			continue
		}
		if enabled, _ := channelConfig["enabled"].(bool); !enabled {
			continue
		}
		factory, registered := s.channelFactory(name)
		if !registered {
			failure := NotificationChannelFailure{Channel: name, Error: "通知渠道未注册"}
			result.Errors = append(result.Errors, failure)
			s.logWarn("notification channel factory missing", "channel", name)
			continue
		}
		channel, factoryErr := createNotificationChannel(factory, cloneNotificationMap(channelConfig))
		if factoryErr != nil {
			failure := NotificationChannelFailure{Channel: name, Error: channelErrorText(factoryErr)}
			result.Errors = append(result.Errors, failure)
			s.logWarn("notification channel init failed", "channel", name, "error", failure.Error)
			continue
		}
		payload := message
		if payload.Image != "" && !channel.CanSendImage() {
			payload.Image = ""
		}
		if sendErr := sendNotificationChannel(ctx, channel, payload); sendErr != nil {
			failure := NotificationChannelFailure{Channel: name, Error: channelErrorText(sendErr)}
			result.Errors = append(result.Errors, failure)
			s.logWarn("notification send failed", "channel", name, "error", failure.Error)
			continue
		}
		result.Results = append(result.Results, NotificationChannelOutcome{Channel: name, Success: true})
		s.logInfo("notification sent", "channel", name)
	}
	if len(result.Errors) > 0 {
		result.Success = false
		failed := make([]string, 0, len(result.Errors))
		for _, failure := range result.Errors {
			failed = append(failed, failure.Channel)
		}
		result.Message = "部分渠道发送失败: " + strings.Join(failed, ", ")
		return result
	}
	if len(result.Results) == 0 {
		result.Message = "没有已启用的通知渠道"
		return result
	}
	result.Message = fmt.Sprintf("通知已发送到 %d 个渠道", len(result.Results))
	return result
}

func notificationDispatchChannelNames(channels map[string]any) []string {
	names := make([]string, 0, len(notificationChannelNames)+len(channels))
	seen := make(map[string]struct{}, len(notificationChannelNames)+len(channels))
	for _, name := range notificationChannelNames {
		names = append(names, name)
		seen[name] = struct{}{}
	}
	extra := make([]string, 0)
	for name := range channels {
		if _, ok := seen[name]; !ok {
			extra = append(extra, name)
		}
	}
	sort.Strings(extra)
	return append(names, extra...)
}

func createNotificationChannel(factory NotificationChannelFactory, config map[string]any) (channel NotificationChannel, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			channel = nil
			err = fmt.Errorf("notification channel factory panic: %v", recovered)
		}
	}()
	return factory(config)
}

func sendNotificationChannel(ctx context.Context, channel NotificationChannel, message NotificationMessage) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("notification channel send panic: %v", recovered)
		}
	}()
	return channel.Send(ctx, message)
}

func channelErrorText(err error) string {
	if err == nil {
		return ""
	}
	text := strings.TrimSpace(err.Error())
	if text == "" {
		return "通知渠道发送失败"
	}
	return text
}

func (s *NotificationService) logInfo(message string, args ...any) {
	if s != nil && s.logger != nil {
		s.logger.Info(message, args...)
	}
}

func (s *NotificationService) logWarn(message string, args ...any) {
	if s != nil && s.logger != nil {
		s.logger.Warn(message, args...)
	}
}
