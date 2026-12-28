package usecase

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/id"
)

type ProfileImportCandidateList struct {
	Items []ProfileImportCandidate `json:"items"`
}

var legacyProfileNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

func (s *ProfileService) ListImportCandidates() (ProfileImportCandidateList, *fault.Error) {
	if s.legacy == nil {
		return ProfileImportCandidateList{Items: []ProfileImportCandidate{}}, nil
	}
	items, err := s.legacy.ListCandidates()
	if err != nil {
		return ProfileImportCandidateList{}, fault.Internal("读取 MAA profile 候选失败")
	}
	if items == nil {
		items = []ProfileImportCandidate{}
	}
	return ProfileImportCandidateList{Items: items}, nil
}

func validLegacyProfileName(value string) bool {
	trimmed := strings.TrimSpace(value)
	return legacyProfileNamePattern.MatchString(trimmed) && trimmed != "default"
}

func (s *ProfileService) ImportLegacy(ctx context.Context, profileName, displayName string) (ProfileView, *fault.Error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name := strings.TrimSpace(profileName)
	if !validLegacyProfileName(name) {
		return ProfileView{}, fault.Validation("/profileName", "validation.invalid_argument", "profileName 必须是 MAA profile 名称且不能为 default")
	}
	label := strings.TrimSpace(displayName)
	if label == "" {
		label = name
	}
	normalized, nameErr := profile.ValidateName(label)
	if nameErr != nil {
		return ProfileView{}, nameErr
	}
	if s.legacy == nil {
		return ProfileView{}, fault.New(503, "profile.import_unavailable", "无法读取 MAA profile", "MAA 配置目录不可用")
	}
	exists, err := s.repo.ProfileNameExists(ctx, normalized, "")
	if err != nil {
		return ProfileView{}, fault.Internal("检查配置名称失败")
	}
	if exists {
		return ProfileView{}, fault.Conflict("profile.name_conflict", "配置名称已存在", "配置名称必须唯一")
	}
	record, readErr := s.legacy.ReadCandidate(name)
	if readErr != nil {
		if errors.Is(readErr, ErrNotFound) {
			return ProfileView{}, fault.NotFound("profile.import_not_found", "MAA profile 不存在", "未找到指定的 MAA profile 文件")
		}
		return ProfileView{}, fault.Validation("/profileName", "validation.invalid_argument", "MAA profile 文件格式无效")
	}
	connection := record.Connection
	if connection.ADBPath == "" {
		connection.ADBPath = s.defaults.ADBPath
	}
	if connection.Address == "" {
		connection.Address = s.defaults.Address
	}
	if connection.Config == "" {
		connection.Config = s.defaults.Config
	}
	if connection.ClientType == "" {
		connection.ClientType = s.defaults.ClientType
	}
	connection.RuntimeStart = profile.NormalizeRuntimeStart(connection.RuntimeStart)
	connection.RuntimeStop = profile.NormalizeRuntimeStop(connection.RuntimeStop)
	options := record.InstanceOptions
	if options == nil {
		options = map[string]any{}
	}
	now := clock.NowMillis(s.clock)
	count, err := s.repo.CountProfiles(ctx)
	if err != nil {
		return ProfileView{}, fault.Internal("读取配置数量失败")
	}
	profileID := id.NewV4()
	if s.dataDir != "" {
		if mkErr := os.MkdirAll(filepath.Join(s.dataDir, "profiles", profileID), 0o755); mkErr != nil {
			return ProfileView{}, fault.Internal("创建配置数据目录失败")
		}
	}
	created := &profile.Profile{
		ID: profileID, Name: normalized, Connection: connection, InstanceOptions: options,
		TaskFlow: []byte("[]"), Active: count == 0, CreatedAtMs: now, UpdatedAtMs: now,
	}
	if err := s.repo.CreateProfile(ctx, created); err != nil {
		if errors.Is(err, ErrConflict) {
			return ProfileView{}, fault.Conflict("profile.name_conflict", "配置名称已存在", "配置名称必须唯一")
		}
		return ProfileView{}, fault.Internal("保存导入配置失败")
	}
	if s.scheduler != nil {
		s.scheduler.ReconcileAll(ctx)
	}
	return ProfileViewFrom(*created), nil
}
