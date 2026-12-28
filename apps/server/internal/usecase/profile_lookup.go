package usecase

import (
	"context"
	"errors"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

func lookupProfile(ctx context.Context, repo ProfileRepository, profileID string) (*profile.Profile, *fault.Error) {
	if strings.TrimSpace(profileID) == "" {
		active, err := repo.ActiveProfile(ctx)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return nil, fault.BadRequest("validation.invalid_argument", "缺少执行配置", "profileId 省略时需要有激活配置")
			}
			return nil, fault.Internal("读取执行配置失败")
		}
		return active, nil
	}
	normalized, idErr := profile.NormalizeID(profileID)
	if idErr != nil {
		return nil, fault.BadRequest("validation.invalid_argument", "配置 id 不合法", "profileId 必须是 UUIDv4")
	}
	item, err := repo.GetProfile(ctx, normalized)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, fault.NotFound("profile.not_found", "配置不存在", "未找到指定执行配置")
		}
		return nil, fault.Internal("读取执行配置失败")
	}
	return item, nil
}

func profileClientType(item *profile.Profile, defaultType string) string {
	if item == nil {
		if strings.TrimSpace(defaultType) != "" {
			return defaultType
		}
		return "Official"
	}
	return item.Connection.ClientTypeOrDefault(defaultType)
}
