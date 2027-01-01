package notify

import "github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"

func RegisterChannels(service *usecase.NotificationService) {
	service.RegisterChannel("feishu", NewFeishuChannelFactory(""))
	service.RegisterChannel("telegram", NewTelegramChannelFactory(""))
	service.RegisterChannel("webhook", NewWebhookChannelFactory())
	service.RegisterChannel("bark", NewBarkChannelFactory(defaultBarkServerURL))
}
