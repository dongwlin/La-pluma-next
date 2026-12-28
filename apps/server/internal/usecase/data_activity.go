package usecase

import (
	"context"
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

var activityRerunPattern = regexp.MustCompile(`(?i)复刻|復刻|reopen|rerun|재개방`)

type ActivityEntry struct {
	Code      string   `json:"code"`
	Name      string   `json:"name"`
	StartTime *int64   `json:"startTime"`
	EndTime   *int64   `json:"endTime"`
	Stages    []string `json:"stages"`
	Rerun     bool     `json:"rerun"`
}

type ResourceCollectionView struct {
	Open      bool    `json:"open"`
	StartTime *int64  `json:"startTime"`
	EndTime   *int64  `json:"endTime"`
	Tip       *string `json:"tip"`
}

type ActivityFailure struct {
	Source  string `json:"source"`
	Message string `json:"message"`
}

type ActivityView struct {
	Status             string                 `json:"status"`
	ClientType         string                 `json:"clientType"`
	Source             string                 `json:"source"`
	Code               *string                `json:"code"`
	Name               *string                `json:"name"`
	StartTime          *int64                 `json:"startTime"`
	EndTime            *int64                 `json:"endTime"`
	Stages             []string               `json:"stages"`
	Rerun              bool                   `json:"rerun"`
	Activities         []ActivityEntry        `json:"activities"`
	ResourceCollection ResourceCollectionView `json:"resourceCollection"`
	DataUpdatedAt      *int64                 `json:"dataUpdatedAt"`
	Failure            *ActivityFailure       `json:"failure"`
}

type DailyOpenStage struct {
	Stage  string `json:"stage"`
	Name   string `json:"name"`
	IsOpen bool   `json:"isOpen"`
}

type OpenStagesView struct {
	GameDate              string           `json:"gameDate"`
	ClientType            string           `json:"clientType"`
	Weekday               int              `json:"weekday"`
	AllResourceStagesOpen bool             `json:"allResourceStagesOpen"`
	Open                  []DailyOpenStage `json:"open"`
	Closed                []DailyOpenStage `json:"closed"`
}

var resourceStageSchedule = []struct {
	Stage  string
	Name   string
	Days   []int
	Hidden bool
}{
	{"CE-6", "龙门币", []int{0, 2, 4, 6}, false},
	{"AP-5", "采购凭证", []int{0, 1, 4, 6}, false},
	{"CA-5", "技巧概要", []int{0, 2, 3, 5}, false},
	{"LS-6", "作战记录", []int{0, 1, 2, 3, 4, 5, 6}, false},
	{"PR-A", "重装/医疗芯片", []int{0, 1, 4, 5}, false},
	{"PR-A-1", "重装/医疗芯片", []int{0, 1, 4, 5}, true},
	{"PR-A-2", "重装/医疗芯片组", []int{0, 1, 4, 5}, true},
	{"PR-B", "狙击/术师芯片", []int{1, 2, 5, 6}, false},
	{"PR-B-1", "狙击/术师芯片", []int{1, 2, 5, 6}, true},
	{"PR-B-2", "狙击/术师芯片组", []int{1, 2, 5, 6}, true},
	{"PR-C", "先锋/辅助芯片", []int{0, 3, 4, 6}, false},
	{"PR-C-1", "先锋/辅助芯片", []int{0, 3, 4, 6}, true},
	{"PR-C-2", "先锋/辅助芯片组", []int{0, 3, 4, 6}, true},
	{"PR-D", "近卫/特种芯片", []int{0, 2, 3, 6}, false},
	{"PR-D-1", "近卫/特种芯片", []int{0, 2, 3, 6}, true},
	{"PR-D-2", "近卫/特种芯片组", []int{0, 2, 3, 6}, true},
	{"SK-5", "碳", []int{1, 3, 5, 6}, false},
}

func (s *DataService) Activity(ctx context.Context, profileID, clientTypeOverride string) (ActivityView, *fault.Error) {
	clientType := strings.TrimSpace(clientTypeOverride)
	if clientType == "" {
		profileItem, profileErr := lookupProfile(ctx, s.profiles, profileID)
		if profileErr != nil {
			return ActivityView{}, profileErr
		}
		clientType = profileClientType(profileItem, s.defaultType)
	}
	return s.activityForClient(ctx, clientType)
}

func normalizeActivityClient(clientType string) string {
	trimmed := strings.TrimSpace(clientType)
	switch strings.ToLower(trimmed) {
	case "", "official":
		return "Official"
	case "bilibili":
		return "Official"
	case "txwy":
		return "Txwy"
	case "yostaren":
		return "YoStarEN"
	case "yostarjp":
		return "YoStarJP"
	case "yostarkr":
		return "YoStarKR"
	default:
		return trimmed
	}
}

func (s *DataService) activityForClient(ctx context.Context, clientType string) (ActivityView, *fault.Error) {
	normalized := normalizeActivityClient(clientType)
	view := ActivityView{
		Status: "unavailable", ClientType: normalized, Source: "local",
		Stages: []string{}, Activities: []ActivityEntry{},
	}
	nowMs := clock.NowMillis(s.clock)
	if s.catalog == nil {
		view.Failure = &ActivityFailure{Source: "local", Message: "活动资源不可用"}
		return view, nil
	}
	doc, err := s.catalog.ActivityDocument(ctx)
	if err != nil {
		view.Failure = &ActivityFailure{Source: "local", Message: "活动资源读取失败"}
		return view, nil
	}
	if strings.TrimSpace(doc.Source) != "" {
		view.Source = doc.Source
	}
	if len(doc.Data) == 0 {
		message := strings.TrimSpace(doc.FailureMessage)
		if message == "" {
			message = "无法获取活动表"
		}
		view.Failure = &ActivityFailure{Source: view.Source, Message: message}
		return view, nil
	}
	if doc.UpdatedAt > 0 {
		view.DataUpdatedAt = &doc.UpdatedAt
	}
	var document map[string]any
	if err := json.Unmarshal(doc.Data, &document); err != nil {
		view.Failure = &ActivityFailure{Source: view.Source, Message: "StageActivityV2.json 格式无效"}
		return view, nil
	}
	clientData, ok := activityClientData(document, normalized)
	if !ok {
		view.Failure = &ActivityFailure{Source: view.Source, Message: "活动表缺少该区服数据"}
		return view, nil
	}
	parsed, resourceCollection, parseErr := parseActivityDocument(clientData, nowMs)
	if parseErr != nil {
		view.Failure = &ActivityFailure{Source: view.Source, Message: parseErr.Error()}
		return view, nil
	}
	view.ResourceCollection = resourceCollection
	view.Activities = parsed
	if len(parsed) == 0 {
		view.Status = "none"
	} else {
		view.Status = "active"
		first := parsed[0]
		view.Code = stringPtr(first.Code)
		view.Name = stringPtr(first.Name)
		view.StartTime = first.StartTime
		view.EndTime = first.EndTime
		view.Stages = first.Stages
		view.Rerun = first.Rerun
	}
	if doc.Stale {
		view.Status = "stale"
		message := strings.TrimSpace(doc.FailureMessage)
		if message == "" {
			message = "活动表可能已过期"
		}
		view.Failure = &ActivityFailure{Source: view.Source, Message: message}
	}
	return view, nil
}

func activityClientKeys(clientType string) []string {
	trimmed := strings.TrimSpace(clientType)
	switch strings.ToLower(trimmed) {
	case "", "official", "bilibili":
		return []string{"Official", "CN"}
	case "txwy":
		return []string{"txwy", "Txwy"}
	case "yostaren":
		return []string{"YoStarEN"}
	case "yostarjp":
		return []string{"YoStarJP"}
	case "yostarkr":
		return []string{"YoStarKR"}
	default:
		if trimmed == "" {
			return []string{"Official", "CN"}
		}
		return []string{trimmed}
	}
}

func activityClientData(document map[string]any, clientType string) (map[string]any, bool) {
	for _, key := range activityClientKeys(clientType) {
		value, ok := document[key]
		if !ok || value == nil {
			continue
		}
		if record, ok := value.(map[string]any); ok {
			return record, true
		}
	}
	return nil, false
}

func activityMarksRerun(values ...string) bool {
	for _, value := range values {
		if value != "" && activityRerunPattern.MatchString(value) {
			return true
		}
	}
	return false
}

func parseActivityDocument(clientData map[string]any, nowMs int64) ([]ActivityEntry, ResourceCollectionView, error) {
	resourceCollection := parseResourceCollection(clientData["resourceCollection"], nowMs)
	rawSide, exists := clientData["sideStoryStage"]
	if !exists || rawSide == nil {
		return []ActivityEntry{}, resourceCollection, nil
	}
	groups, ok := rawSide.(map[string]any)
	if !ok {
		return nil, resourceCollection, nil
	}
	entries := make([]ActivityEntry, 0)
	for code, rawGroup := range groups {
		group, ok := rawGroup.(map[string]any)
		if !ok {
			continue
		}
		activity := mapField(group, "Activity")
		if activity == nil {
			activity = mapField(group, "activity")
		}
		if activity == nil {
			activity = group
		}
		startMs, endMs := parseActivityWindow(activity)
		if startMs == nil || endMs == nil || nowMs < *startMs || nowMs >= *endMs {
			continue
		}
		name := stringValue(activity["Tip"])
		if name == "" {
			name = stringValue(activity["StageName"])
		}
		if name == "" {
			name = code
		}
		stages := parseActivityStages(group)
		rerun, _ := boolField(activity, "Rerun")
		if !rerun {
			rerun, _ = boolField(group, "Rerun")
		}
		if !rerun {
			rerun = strings.EqualFold(strings.TrimSpace(code), "SSREOPEN") ||
				activityMarksRerun(
					code,
					name,
					stringValue(activity["Tip"]),
					stringValue(activity["StageName"]),
					strings.Join(stages, " "),
				)
		}
		entries = append(entries, ActivityEntry{
			Code: code, Name: name, StartTime: startMs, EndTime: endMs, Stages: stages, Rerun: rerun,
		})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].StartTime == nil || entries[j].StartTime == nil {
			return entries[i].Code < entries[j].Code
		}
		if *entries[i].StartTime != *entries[j].StartTime {
			return *entries[i].StartTime > *entries[j].StartTime
		}
		return entries[i].Code < entries[j].Code
	})
	return entries, resourceCollection, nil
}

func parseActivityStages(group map[string]any) []string {
	raw, exists := group["Stages"]
	if !exists {
		raw = group["stages"]
	}
	list, ok := raw.([]any)
	if !ok {
		return []string{}
	}
	stages := make([]string, 0, len(list))
	seen := map[string]struct{}{}
	for _, entry := range list {
		record, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		code := stringValue(record["Value"])
		if code == "" {
			code = stringValue(record["Display"])
		}
		if code == "" {
			continue
		}
		upper := strings.ToUpper(code)
		if _, exists := seen[upper]; exists {
			continue
		}
		seen[upper] = struct{}{}
		stages = append(stages, code)
	}
	return stages
}

func parseResourceCollection(raw any, nowMs int64) ResourceCollectionView {
	view := ResourceCollectionView{}
	record, ok := raw.(map[string]any)
	if !ok {
		return view
	}
	startMs, endMs := parseActivityWindow(record)
	view.StartTime = startMs
	view.EndTime = endMs
	if tip := stringValue(record["Tip"]); tip != "" {
		view.Tip = &tip
	}
	if startMs != nil && endMs != nil && nowMs >= *startMs && nowMs < *endMs {
		view.Open = true
	}
	return view
}

func parseActivityWindow(record map[string]any) (*int64, *int64) {
	if record == nil {
		return nil, nil
	}
	timezoneHours := 0
	if hours, ok := intField(record, "TimeZone"); ok {
		timezoneHours = hours
	}
	start := parseActivityTime(record["UtcStartTime"], timezoneHours)
	end := parseActivityTime(record["UtcExpireTime"], timezoneHours)
	return start, end
}

func parseActivityTime(raw any, timezoneHours int) *int64 {
	text := strings.TrimSpace(stringValue(raw))
	if text == "" {
		return nil
	}
	layouts := []string{"2006/01/02 15:04:05", "2006-01-02 15:04:05", time.RFC3339}
	for _, layout := range layouts {
		parsed, err := time.ParseInLocation(layout, text, time.UTC)
		if err != nil {
			continue
		}
		ms := parsed.Add(-time.Duration(timezoneHours) * time.Hour).UnixMilli()
		return &ms
	}
	return nil
}

func mapField(record map[string]any, key string) map[string]any {
	value, ok := record[key].(map[string]any)
	if !ok {
		return nil
	}
	return value
}

func stringValue(value any) string {
	text, _ := value.(string)
	return strings.TrimSpace(text)
}

func (s *DataService) OpenStages(ctx context.Context, profileID, clientTypeOverride string) (OpenStagesView, *fault.Error) {
	clientType := strings.TrimSpace(clientTypeOverride)
	if clientType == "" {
		profileItem, profileErr := lookupProfile(ctx, s.profiles, profileID)
		if profileErr != nil {
			return OpenStagesView{}, profileErr
		}
		clientType = profileClientType(profileItem, s.defaultType)
	}
	normalized := normalizeActivityClient(clientType)
	now := s.clock.Now()
	day, isoWeekday := gameDay(now, normalized)
	weekday := isoWeekday % 7
	allOpen := false
	if activity, activityErr := s.activityForClient(ctx, normalized); activityErr == nil {
		allOpen = activity.ResourceCollection.Open
	}
	view := OpenStagesView{
		GameDate: day, ClientType: normalized, Weekday: weekday,
		AllResourceStagesOpen: allOpen, Open: []DailyOpenStage{}, Closed: []DailyOpenStage{},
	}
	for _, schedule := range resourceStageSchedule {
		if schedule.Hidden {
			continue
		}
		isOpen := allOpen || containsInt(schedule.Days, weekday)
		item := DailyOpenStage{Stage: schedule.Stage, Name: schedule.Name, IsOpen: isOpen}
		if isOpen {
			view.Open = append(view.Open, item)
		} else {
			view.Closed = append(view.Closed, item)
		}
	}
	return view, nil
}

func containsInt(values []int, target int) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func stageOpenForClient(stage string, now time.Time, clientType string, allOpen bool) bool {
	if allOpen {
		return true
	}
	key := strings.ToUpper(strings.TrimSpace(stage))
	for _, schedule := range resourceStageSchedule {
		if strings.ToUpper(schedule.Stage) != key {
			continue
		}
		_, isoWeekday := gameDay(now, clientType)
		return containsInt(schedule.Days, isoWeekday%7)
	}
	return true
}

func parseIntDefault(value string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return fallback
	}
	return n
}
