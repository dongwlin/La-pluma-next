package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

type NotificationMessage struct {
	Title   string         `json:"title"`
	Content string         `json:"content"`
	Level   string         `json:"level,omitempty"`
	Data    map[string]any `json:"data,omitempty"`
	Image   string         `json:"image,omitempty"`
}

type NotificationChannel interface {
	Send(ctx context.Context, message NotificationMessage) error
	Test(ctx context.Context) error
	CanSendImage() bool
}

type NotificationChannelFactory func(config map[string]any) (NotificationChannel, error)

type NotificationChannelError struct {
	Kind    string
	Message string
}

func (e *NotificationChannelError) Error() string {
	return e.Message
}

type NotificationTestResult struct {
	Channel string `json:"channel"`
	Success bool   `json:"success"`
	Message string `json:"message"`
}

type NotificationService struct {
	store    SettingsRepository
	clock    clock.Clock
	logger   *slog.Logger
	mu       sync.RWMutex
	channels map[string]NotificationChannelFactory
}

func NewNotificationService(store SettingsRepository, c clock.Clock, logger *slog.Logger) *NotificationService {
	return &NotificationService{store: store, clock: c, logger: logger, channels: map[string]NotificationChannelFactory{}}
}

func (s *NotificationService) RegisterChannel(name string, factory NotificationChannelFactory) {
	s.mu.Lock()
	s.channels[name] = factory
	s.mu.Unlock()
}

func (s *NotificationService) channelFactory(name string) (NotificationChannelFactory, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	factory, ok := s.channels[name]
	return factory, ok
}

func (s *NotificationService) Get(ctx context.Context) (SettingRecord, *fault.Error) {
	record, found, err := s.store.GetSetting(ctx, "notifications")
	if err != nil {
		return SettingRecord{}, fault.Internal("读取通知配置失败")
	}
	if !found {
		document, _ := json.Marshal(DefaultNotificationDocument())
		return SettingRecord{
			Namespace: "notifications", Revision: 0, DocumentJSON: document, UpdatedAtMs: clock.NowMillis(s.clock),
		}, nil
	}
	raw, ok := decodeNotificationDocument(record)
	if !ok {
		return SettingRecord{}, fault.Internal("通知配置损坏")
	}
	normalized, normalizeErr := NormalizeNotificationDocument(raw)
	if normalizeErr != nil {
		return SettingRecord{}, normalizeErr
	}
	encoded, err := json.Marshal(normalized)
	if err != nil {
		return SettingRecord{}, fault.Internal("序列化通知配置失败")
	}
	record.DocumentJSON = encoded
	return record, nil
}

func (s *NotificationService) Put(ctx context.Context, document map[string]any, expectedRevision *int64, nowMs int64) (SettingRecord, *fault.Error) {
	normalized, normalizeErr := NormalizeNotificationDocument(document)
	if normalizeErr != nil {
		return SettingRecord{}, normalizeErr
	}
	encoded, err := json.Marshal(normalized)
	if err != nil {
		return SettingRecord{}, fault.Internal("序列化通知配置失败")
	}
	record, storeErr := s.store.PutSetting(ctx, "notifications", encoded, expectedRevision, nowMs)
	if storeErr != nil {
		if errors.Is(storeErr, ErrRevisionConflict) {
			return SettingRecord{}, fault.Conflict("config.revision_conflict", "配置已被更新", "revision 与当前记录不一致")
		}
		return SettingRecord{}, fault.Internal("保存通知配置失败")
	}
	if s.logger != nil {
		s.logger.Info("notification config saved")
	}
	return record, nil
}

func (s *NotificationService) Test(ctx context.Context, channelName string, override map[string]any) (NotificationTestResult, *fault.Error) {
	name := strings.TrimSpace(channelName)
	if name == "" {
		return NotificationTestResult{}, fault.Validation("/channel", "validation.invalid_argument", "channel 不能为空")
	}
	factory, ok := s.channelFactory(name)
	if !ok {
		return NotificationTestResult{}, fault.Validation("/channel", "validation.invalid_argument", "未知的通知渠道")
	}
	record, recordErr := s.Get(ctx)
	if recordErr != nil {
		return NotificationTestResult{}, recordErr
	}
	document, ok := decodeNotificationDocument(record)
	if !ok {
		return NotificationTestResult{}, fault.Internal("通知配置损坏")
	}
	channels, _ := document["channels"].(map[string]any)
	base := map[string]any{}
	if raw, ok := channels[name].(map[string]any); ok {
		base = cloneNotificationMap(raw)
	}
	if override != nil {
		for key, value := range override {
			base[key] = value
		}
	}
	if validateErr := ValidateNotificationChannelForTest(name, base); validateErr != nil {
		return NotificationTestResult{}, validateErr
	}
	channel, factoryErr := factory(base)
	if factoryErr != nil {
		return NotificationTestResult{}, notificationChannelFault(factoryErr)
	}
	if testErr := channel.Test(ctx); testErr != nil {
		if s.logger != nil {
			s.logger.Warn("notification channel test failed", "channel", name)
		}
		return NotificationTestResult{}, notificationChannelFault(testErr)
	}
	if s.logger != nil {
		s.logger.Info("notification channel test succeeded", "channel", name)
	}
	return NotificationTestResult{Channel: name, Success: true, Message: "测试消息已发送"}, nil
}

func notificationChannelFault(err error) *fault.Error {
	var channelErr *NotificationChannelError
	if errors.As(err, &channelErr) {
		if channelErr.Kind == "config" {
			return fault.New(422, "validation.invalid_argument", "通知配置不合法", channelErr.Message)
		}
		failure := fault.New(502, "upstream.notification_failed", "通知测试失败", channelErr.Message)
		failure.Retryable = true
		return failure
	}
	failure := fault.New(502, "upstream.notification_failed", "通知测试失败", "通知渠道发送失败")
	failure.Retryable = true
	return failure
}

var notificationLevelEmoji = map[string]string{
	"info": "ℹ️", "success": "✅", "warning": "⚠️", "error": "❌",
}

func FormatNotificationText(message NotificationMessage, now time.Time) string {
	level := message.Level
	if _, ok := notificationLevelEmoji[level]; !ok {
		level = "info"
	}
	var builder strings.Builder
	builder.WriteString(notificationLevelEmoji[level])
	builder.WriteString(" ")
	builder.WriteString(message.Title)
	builder.WriteString("\n\n")
	builder.WriteString(message.Content)
	if len(message.Data) > 0 {
		builder.WriteString("\n\n📊 详细信息")
		keys := make([]string, 0, len(message.Data))
		for key := range message.Data {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			builder.WriteString("\n• ")
			builder.WriteString(key)
			builder.WriteString(": ")
			builder.WriteString(fmt.Sprint(message.Data[key]))
		}
	}
	builder.WriteString("\n\n🕐 ")
	builder.WriteString(now.In(time.FixedZone("UTC+8", 8*3600)).Format("2006/01/02 15:04:05"))
	return builder.String()
}

const testNotificationTitle = "测试通知"

const testNotificationContent = "La Pluma Next 通知系统测试成功！"
