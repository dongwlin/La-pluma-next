package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/task"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/id"
)

const defaultProfileName = "默认配置"

type ProfileService struct {
	mu           sync.Mutex
	repo         ProfileRepository
	clock        clock.Clock
	defaults     profile.Connection
	dataDir      string
	maaConfigDir string
	settings     SettingsRepository
	scheduler    ScheduleSyncer
	legacy       LegacyProfileSource
	logger       *slog.Logger
}

func NewProfileService(repo ProfileRepository, c clock.Clock, defaults profile.Connection, dataDir, maaConfigDir string) *ProfileService {
	return &ProfileService{repo: repo, clock: c, defaults: defaults, dataDir: dataDir, maaConfigDir: maaConfigDir}
}

func (s *ProfileService) SetSettings(store SettingsRepository) {
	s.settings = store
}

func (s *ProfileService) SetScheduler(syncer ScheduleSyncer) {
	s.scheduler = syncer
}

func (s *ProfileService) SetLegacyProfileSource(source LegacyProfileSource) {
	s.legacy = source
}

func (s *ProfileService) SetLogger(logger *slog.Logger) {
	s.logger = logger
}

func (s *ProfileService) logInfo(message string, args ...any) {
	logger := s.logger
	if logger == nil {
		logger = slog.Default()
	}
	logger.Info(message, args...)
}

func (s *ProfileService) logWarn(message string, args ...any) {
	logger := s.logger
	if logger == nil {
		logger = slog.Default()
	}
	logger.Warn(message, args...)
}

func (s *ProfileService) logError(message string, args ...any) {
	logger := s.logger
	if logger == nil {
		logger = slog.Default()
	}
	logger.Error(message, args...)
}

type ProfileCreateInput struct {
	Name            string
	Connection      *ConnectionView
	InstanceOptions map[string]any
	TaskFlow        json.RawMessage
}

type ProfileUpdateInput struct {
	Name            *string
	Connection      *ConnectionView
	InstanceOptions *map[string]any
	TaskFlow        *json.RawMessage
}

type DeleteProfileResult struct {
	RemovedPlans   []string `json:"removedPlans"`
	PendingCleanup []string `json:"pendingCleanup"`
}

func (s *ProfileService) List(ctx context.Context) ([]ProfileView, *fault.Error) {
	items, err := s.repo.ListProfiles(ctx)
	if err != nil {
		return nil, fault.Internal("读取配置列表失败")
	}
	views := make([]ProfileView, 0, len(items))
	for _, item := range items {
		views = append(views, ProfileViewFrom(item))
	}
	return views, nil
}

func (s *ProfileService) Get(ctx context.Context, profileID string) (ProfileView, *fault.Error) {
	item, err := s.repo.GetProfile(ctx, profileID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ProfileView{}, fault.NotFound("profile.not_found", "配置不存在", "未找到指定执行配置")
		}
		return ProfileView{}, fault.Internal("读取配置失败")
	}
	return ProfileViewFrom(*item), nil
}

func validateTaskFlow(raw json.RawMessage) (json.RawMessage, *fault.Error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return json.RawMessage("[]"), nil
	}
	decoder := json.NewDecoder(strings.NewReader(trimmed))
	decoder.UseNumber()
	var entries []any
	if err := decoder.Decode(&entries); err != nil {
		return nil, fault.Validation("/taskFlow", "validation.invalid_argument", "taskFlow 必须是数组")
	}
	seenID := map[string]struct{}{}
	normalized := make([]map[string]any, 0, len(entries))
	for _, rawEntry := range entries {
		entry, ok := rawEntry.(map[string]any)
		if !ok {
			return nil, fault.Validation("/taskFlow", "validation.invalid_argument", "taskFlow 条目必须是对象")
		}
		entryID, ok := entry["id"].(string)
		if !ok || strings.TrimSpace(entryID) == "" {
			return nil, fault.Validation("/taskFlow", "validation.invalid_argument", "taskFlow 条目缺少 id")
		}
		entryID = strings.TrimSpace(entryID)
		if _, dup := seenID[entryID]; dup {
			return nil, fault.Validation("/taskFlow", "validation.invalid_argument", "taskFlow 条目 id 不能重复")
		}
		seenID[entryID] = struct{}{}
		entryType, ok := entry["type"].(string)
		if !ok || strings.TrimSpace(entryType) == "" {
			return nil, fault.Validation("/taskFlow", "validation.invalid_argument", "taskFlow 条目缺少 type")
		}
		if task.Type(entryType) == task.TypeVideoRecognition {
			return nil, fault.Validation("/taskFlow", "validation.invalid_argument", "VideoRecognition 不可用")
		}
		if _, ok := task.Lookup(entryType); !ok && task.Type(entryType) != task.PseudoUserDataUpdate && task.Type(entryType) != task.PseudoDepotMaintain {
			return nil, fault.Validation("/taskFlow", "validation.invalid_argument", "taskFlow 条目类型不受支持")
		}
		clean := map[string]any{"id": entryID, "type": entryType, "params": map[string]any{}}
		if name, exists := entry["name"]; exists {
			text, ok := name.(string)
			if !ok {
				return nil, fault.Validation("/taskFlow", "validation.invalid_argument", "taskFlow 条目 name 必须是字符串")
			}
			clean["name"] = text
		}
		if rawParams, exists := entry["params"]; exists && rawParams != nil {
			params, ok := rawParams.(map[string]any)
			if !ok {
				return nil, fault.Validation("/taskFlow", "validation.invalid_argument", "taskFlow 条目 params 必须是对象")
			}
			clean["params"] = params
		}
		for _, key := range []string{"enabled", "required", "dailyOnce"} {
			if value, exists := entry[key]; exists && value != nil {
				b, ok := value.(bool)
				if !ok {
					return nil, fault.Validation("/taskFlow", "validation.invalid_argument", "taskFlow 条目 "+key+" 必须是布尔值")
				}
				if key == "dailyOnce" && !b {
					continue
				}
				if key == "enabled" || key == "required" {
					if key == "enabled" && b {
						continue
					}
					if key == "required" && !b {
						continue
					}
				}
				clean[key] = b
			}
		}
		if rawDays, exists := entry["daysOfWeek"]; exists && rawDays != nil {
			list, ok := rawDays.([]any)
			if !ok {
				return nil, fault.Validation("/taskFlow", "validation.invalid_argument", "taskFlow daysOfWeek 必须是数组")
			}
			days := make([]int, 0, len(list))
			for _, item := range list {
				n, ok := jsonInt(item)
				if !ok || n < 1 || n > 7 {
					return nil, fault.Validation("/taskFlow", "validation.invalid_argument", "taskFlow daysOfWeek 必须是 1 至 7 的整数")
				}
				days = append(days, int(n))
			}
			clean["daysOfWeek"] = days
		}
		for key := range entry {
			switch key {
			case "id", "name", "type", "params", "enabled", "required", "daysOfWeek", "dailyOnce":
			default:
				return nil, fault.Validation("/taskFlow", "validation.invalid_argument", "taskFlow 条目包含未知字段 "+key)
			}
		}
		normalized = append(normalized, clean)
	}
	data, err := json.Marshal(normalized)
	if err != nil {
		return nil, fault.Internal("taskFlow 序列化失败")
	}
	return data, nil
}

func (s *ProfileService) defaultConnection() profile.Connection {
	return profile.Connection{
		ADBPath: s.defaults.ADBPath, Address: s.defaults.Address, Config: s.defaults.Config,
		ClientType: s.defaults.ClientType, RuntimeStop: profile.RuntimeStopNever,
		RuntimeStart: profile.RuntimeStartAuto,
	}
}

func (s *ProfileService) EnsureDefaultProfile(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	count, err := s.repo.CountProfiles(ctx)
	if err != nil {
		return fmt.Errorf("count profiles: %w", err)
	}
	if count > 0 {
		return nil
	}
	now := clock.NowMillis(s.clock)
	created := &profile.Profile{
		ID: id.NewV4(), Name: defaultProfileName, Connection: s.defaultConnection(),
		InstanceOptions: map[string]any{}, TaskFlow: json.RawMessage("[]"),
		Active: true, CreatedAtMs: now, UpdatedAtMs: now,
	}
	if err := s.repo.CreateProfile(ctx, created); err != nil {
		return fmt.Errorf("create default profile: %w", err)
	}
	s.logInfo("default execution profile created", "profileId", created.ID, "name", created.Name)
	return nil
}

func (s *ProfileService) Create(ctx context.Context, input ProfileCreateInput) (ProfileView, *fault.Error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name, nameErr := profile.ValidateName(input.Name)
	if nameErr != nil {
		return ProfileView{}, fault.BadRequest("validation.invalid_argument", "配置名称不合法", "name 长度必须在 1-64 之间")
	}
	exists, err := s.repo.ProfileNameExists(ctx, name, "")
	if err != nil {
		return ProfileView{}, fault.Internal("检查配置名称失败")
	}
	if exists {
		return ProfileView{}, fault.Conflict("profile.name_conflict", "配置名称已存在", "配置名称必须唯一")
	}
	connection := s.defaultConnection()
	if input.Connection != nil {
		connection = connectionFromView(*input.Connection, s.defaults)
	}
	taskFlow, flowErr := validateTaskFlow(input.TaskFlow)
	if flowErr != nil {
		return ProfileView{}, flowErr
	}
	now := clock.NowMillis(s.clock)
	count, err := s.repo.CountProfiles(ctx)
	if err != nil {
		return ProfileView{}, fault.Internal("读取配置数量失败")
	}
	created := &profile.Profile{
		ID: id.NewV4(), Name: name, Connection: connection, InstanceOptions: input.InstanceOptions,
		TaskFlow: taskFlow, Active: count == 0, CreatedAtMs: now, UpdatedAtMs: now,
	}
	if created.InstanceOptions == nil {
		created.InstanceOptions = map[string]any{}
	}
	if err := s.repo.CreateProfile(ctx, created); err != nil {
		if errors.Is(err, ErrConflict) {
			return ProfileView{}, fault.Conflict("profile.name_conflict", "配置名称已存在", "配置名称必须唯一")
		}
		return ProfileView{}, fault.Internal("创建配置失败")
	}
	if s.scheduler != nil {
		s.scheduler.ReconcileAll(ctx)
	}
	return ProfileViewFrom(*created), nil
}

func (s *ProfileService) Update(ctx context.Context, profileID string, input ProfileUpdateInput) (ProfileView, *fault.Error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, err := s.repo.GetProfile(ctx, profileID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ProfileView{}, fault.NotFound("profile.not_found", "配置不存在", "未找到指定执行配置")
		}
		return ProfileView{}, fault.Internal("读取配置失败")
	}
	updated := *existing
	if input.Name != nil {
		name, nameErr := profile.ValidateName(*input.Name)
		if nameErr != nil {
			return ProfileView{}, fault.BadRequest("validation.invalid_argument", "配置名称不合法", "name 长度必须在 1-64 之间")
		}
		exists, err := s.repo.ProfileNameExists(ctx, name, profileID)
		if err != nil {
			return ProfileView{}, fault.Internal("检查配置名称失败")
		}
		if exists {
			return ProfileView{}, fault.Conflict("profile.name_conflict", "配置名称已存在", "配置名称必须唯一")
		}
		updated.Name = name
	}
	if input.Connection != nil {
		updated.Connection = mergeConnection(existing.Connection, *input.Connection, s.defaults)
	}
	if input.InstanceOptions != nil {
		updated.InstanceOptions = mergeInstanceOptions(updated.InstanceOptions, *input.InstanceOptions)
	}
	if input.TaskFlow != nil {
		taskFlow, flowErr := validateTaskFlow(*input.TaskFlow)
		if flowErr != nil {
			return ProfileView{}, flowErr
		}
		updated.TaskFlow = taskFlow
	}
	updated.UpdatedAtMs = clock.NowMillis(s.clock)
	if err := s.repo.UpdateProfile(ctx, &updated); err != nil {
		if errors.Is(err, ErrConflict) {
			return ProfileView{}, fault.Conflict("profile.name_conflict", "配置名称已存在", "配置名称必须唯一")
		}
		if errors.Is(err, ErrNotFound) {
			return ProfileView{}, fault.NotFound("profile.not_found", "配置不存在", "未找到指定执行配置")
		}
		return ProfileView{}, fault.Internal("更新配置失败")
	}
	if s.scheduler != nil {
		s.scheduler.ReconcileAll(ctx)
	}
	return ProfileViewFrom(updated), nil
}

func (s *ProfileService) Delete(ctx context.Context, profileID string, deleteData, confirmDeleteData bool) (DeleteProfileResult, *fault.Error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if deleteData && !confirmDeleteData {
		return DeleteProfileResult{}, fault.BadRequest("validation.invalid_argument", "删除数据确认缺失", "deleteData=true 时必须同时 confirmDeleteData=true")
	}
	if _, err := profile.NormalizeID(profileID); err != nil {
		return DeleteProfileResult{}, fault.BadRequest("validation.invalid_argument", "配置 id 不合法", "profileId 必须是 UUIDv4")
	}
	if _, err := s.repo.GetProfile(ctx, profileID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return DeleteProfileResult{}, fault.NotFound("profile.not_found", "配置不存在", "未找到指定执行配置")
		}
		return DeleteProfileResult{}, fault.Internal("读取配置失败")
	}
	count, err := s.repo.CountProfiles(ctx)
	if err != nil {
		return DeleteProfileResult{}, fault.Internal("读取配置数量失败")
	}
	if count <= 1 {
		return DeleteProfileResult{}, fault.Conflict("profile.last_one", "不能删除最后一个配置", "至少保留一个执行配置")
	}
	inUse, err := s.repo.HasActiveRunForProfile(ctx, profileID)
	if err != nil {
		return DeleteProfileResult{}, fault.Internal("检查配置占用失败")
	}
	if inUse {
		return DeleteProfileResult{}, fault.Conflict("profile.in_use", "配置正在使用", "存在引用该配置的非终态 Run")
	}
	removedPlans, err := s.repo.DeleteProfile(ctx, profileID, deleteData)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return DeleteProfileResult{}, fault.NotFound("profile.not_found", "配置不存在", "未找到指定执行配置")
		}
		s.logError("delete profile failed", "profileId", profileID, "deleteData", deleteData, "error", err.Error())
		deleteErr := fault.New(500, "profile.delete_failed", "删除配置失败", "删除执行配置及其账户数据失败")
		deleteErr.Retryable = true
		return DeleteProfileResult{}, deleteErr
	}
	pendingCleanup := make([]string, 0)
	if deleteData {
		pendingCleanup = append(pendingCleanup, s.cleanupProfileSettings(ctx, profileID)...)
		pendingCleanup = append(pendingCleanup, s.cleanupProfileDataFiles(profileID)...)
	}
	if s.scheduler != nil {
		s.scheduler.ReconcileAll(ctx)
	}
	if removedPlans == nil {
		removedPlans = []string{}
	}
	return DeleteProfileResult{RemovedPlans: removedPlans, PendingCleanup: pendingCleanup}, nil
}

func (s *ProfileService) cleanupProfileDataFiles(profileID string) []string {
	pending := make([]string, 0)
	if s.dataDir != "" {
		profileDir := filepath.Join(s.dataDir, "profiles", profileID)
		if err := os.RemoveAll(profileDir); err != nil {
			s.logWarn("remove profile data directory failed", "profileId", profileID, "path", profileDir, "error", err.Error())
			pending = append(pending, profileDir)
		}
	}
	if s.maaConfigDir != "" {
		tomlPath := filepath.Join(s.maaConfigDir, "profiles", profileID+".toml")
		if err := os.Remove(tomlPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			s.logWarn("remove profile TOML failed", "profileId", profileID, "path", tomlPath, "error", err.Error())
			pending = append(pending, tomlPath)
		}
	} else {
		pending = append(pending, "<maa-config>/profiles/"+profileID+".toml")
	}
	return pending
}

func (s *ProfileService) Activate(ctx context.Context, profileID string) (ProfileView, *fault.Error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := profile.NormalizeID(profileID); err != nil {
		return ProfileView{}, fault.BadRequest("validation.invalid_argument", "配置 id 不合法", "profileId 必须是 UUIDv4")
	}
	if err := s.repo.SetActiveProfile(ctx, profileID, clock.NowMillis(s.clock)); err != nil {
		if errors.Is(err, ErrNotFound) {
			return ProfileView{}, fault.NotFound("profile.not_found", "配置不存在", "未找到指定执行配置")
		}
		return ProfileView{}, fault.Internal("切换配置失败")
	}
	item, err := s.repo.GetProfile(ctx, profileID)
	if err != nil {
		return ProfileView{}, fault.Internal("读取配置失败")
	}
	return ProfileViewFrom(*item), nil
}
