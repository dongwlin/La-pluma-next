package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

type PRTSClient interface {
	Query(ctx context.Context, params map[string]string) (map[string]any, error)
	Copilot(ctx context.Context, id string) (map[string]any, error)
	Set(ctx context.Context, id string) (map[string]any, error)
}

type PRTSLevelsClient interface {
	Levels(ctx context.Context) (any, error)
}

type CopilotSavedFile struct {
	ID    string
	Name  string
	Path  string
	Bytes int
}

type CopilotFileWriter interface {
	SaveCopilotFile(ctx context.Context, name, content string) (CopilotSavedFile, error)
}

type CopilotService struct {
	prts      PRTSClient
	catalog   GameDataCatalog
	profiles  ProfileRepository
	progress  CopilotProgressRepository
	files     CopilotFileWriter
	snapshots RecognitionRepository

	stageMu        sync.Mutex
	stageEntries   []CopilotStageCatalogEntry
	stageFetchedAt time.Time
}

func NewCopilotService(prts PRTSClient, catalog GameDataCatalog, profiles ProfileRepository, progress CopilotProgressRepository, files CopilotFileWriter) *CopilotService {
	return &CopilotService{prts: prts, catalog: catalog, profiles: profiles, progress: progress, files: files}
}

type CopilotSearchQuery struct {
	Query     string
	Stage     string
	Operator  string
	OrderBy   string
	Page      int
	Limit     int
	ProfileID string
}

type CopilotSearchItem struct {
	ID              string                  `json:"id"`
	URI             string                  `json:"uri"`
	Views           int                     `json:"views"`
	HotScore        float64                 `json:"hotScore"`
	StageName       string                  `json:"stageName,omitempty"`
	StageID         string                  `json:"stageId,omitempty"`
	StageCode       string                  `json:"stageCode,omitempty"`
	StageLabel      string                  `json:"stageLabel,omitempty"`
	Title           string                  `json:"title,omitempty"`
	Uploader        string                  `json:"uploader,omitempty"`
	UploadTime      string                  `json:"uploadTime,omitempty"`
	Operators       []string                `json:"operators,omitempty"`
	OperatorDetails []CopilotOperatorDetail `json:"operatorDetails,omitempty"`
	GroupNames      []string                `json:"groupNames,omitempty"`
	RecommendedMode string                  `json:"recommendedMode,omitempty"`
	Details         string                  `json:"details,omitempty"`
	Match           *CopilotMatchSummary    `json:"match,omitempty"`
}

type CopilotRecommended struct {
	URI string `json:"uri"`
}

type CopilotSearchResult struct {
	Keyword     string              `json:"keyword,omitempty"`
	Stage       string              `json:"stage"`
	StageID     string              `json:"stageId,omitempty"`
	OrderBy     string              `json:"orderBy"`
	Page        int                 `json:"page"`
	Limit       int                 `json:"limit"`
	Total       *int                `json:"total,omitempty"`
	HasNext     bool                `json:"hasNext"`
	Copilots    []CopilotSearchItem `json:"copilots"`
	Recommended *CopilotRecommended `json:"recommended,omitempty"`
}

type CopilotDetailView struct {
	ID              string                  `json:"id"`
	URI             string                  `json:"uri"`
	StatusCode      int                     `json:"statusCode"`
	Title           string                  `json:"title"`
	Stage           string                  `json:"stage,omitempty"`
	StageID         string                  `json:"stageId,omitempty"`
	APCost          *int                    `json:"apCost"`
	RecommendedMode string                  `json:"recommendedMode,omitempty"`
	PresetFormation bool                    `json:"presetFormation"`
	Operators       string                  `json:"operators,omitempty"`
	OperatorNames   []string                `json:"operatorNames,omitempty"`
	OperatorDetails []CopilotOperatorDetail `json:"operatorDetails,omitempty"`
	GroupNames      []string                `json:"groupNames,omitempty"`
	Details         string                  `json:"details,omitempty"`
	Content         map[string]any          `json:"content"`
	Uploader        string                  `json:"uploader,omitempty"`
	Views           int                     `json:"views,omitempty"`
	HotScore        float64                 `json:"hotScore,omitempty"`
	UploadTime      string                  `json:"uploadTime,omitempty"`
	Match           *CopilotMatchSummary    `json:"match,omitempty"`
}

type CopilotSetItem struct {
	ID              int                     `json:"id"`
	Name            string                  `json:"name"`
	Stage           string                  `json:"stage,omitempty"`
	StageID         string                  `json:"stageId,omitempty"`
	APCost          *int                    `json:"apCost"`
	Details         string                  `json:"details,omitempty"`
	Operators       string                  `json:"operators,omitempty"`
	OperatorDetails []CopilotOperatorDetail `json:"operatorDetails,omitempty"`
	GroupNames      []string                `json:"groupNames,omitempty"`
	PresetFormation bool                    `json:"presetFormation"`
	SupportsRaid    bool                    `json:"supportsRaid"`
	RecommendedMode string                  `json:"recommendedMode,omitempty"`
	CompletedModes  []string                `json:"completedModes,omitempty"`
	URI             string                  `json:"uri"`
	Match           *CopilotMatchSummary    `json:"match,omitempty"`
}

type CopilotSetEntry struct {
	Key             string `json:"key"`
	ItemIndex       int    `json:"itemIndex"`
	CopilotID       int    `json:"copilotId"`
	StageID         string `json:"stageId"`
	DisplayStage    string `json:"displayStage"`
	APCost          *int   `json:"apCost"`
	Mode            string `json:"mode"`
	PresetFormation bool   `json:"presetFormation"`
	Completed       bool   `json:"completed"`
	CompletedAtMs   *int64 `json:"completedAtMs,omitempty"`
}

type CopilotSetView struct {
	SetID             string            `json:"setId"`
	Name              string            `json:"name"`
	Raid              string            `json:"raid"`
	ProgressProfileID string            `json:"progressProfileId,omitempty"`
	Items             []CopilotSetItem  `json:"items"`
	Entries           []CopilotSetEntry `json:"entries"`
}

type CopilotImportView struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Bytes   int    `json:"bytes"`
	StageID string `json:"stageId"`
	Stage   string `json:"stage"`
}

type CopilotSetProgressResetView struct {
	SetID     string `json:"setId"`
	ProfileID string `json:"profileId"`
}

type CopilotStageCatalogEntry struct {
	StageID  string `json:"stageId"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Zone     string `json:"zone"`
}

func copilotUpstreamError(action string, err error) *fault.Error {
	failure := fault.New(502, "upstream.prts_unavailable", "作业站暂不可用", action+"失败")
	failure.Retryable = true
	return failure
}

func copilotUpstreamData(payload map[string]any) (any, int, string) {
	code, _ := intField(payload, "status_code")
	if code == 0 {
		code = 200
	}
	message, _ := stringField(payload, "message")
	if data, exists := payload["data"]; exists && data != nil {
		return data, code, message
	}
	return payload, code, message
}

func copilotNotFoundError(message string) *fault.Error {
	if strings.TrimSpace(message) == "" {
		message = "作业站未找到对应资源"
	}
	return fault.NotFound("copilot.not_found", "作业不存在", message)
}

func normalizeCopilotNumericID(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	trimmed = strings.TrimPrefix(trimmed, "prts://")
	trimmed = strings.TrimPrefix(trimmed, "maa://")
	trimmed = strings.TrimPrefix(trimmed, "s")
	if trimmed == "" {
		return "", false
	}
	for _, ch := range trimmed {
		if ch < '0' || ch > '9' {
			return "", false
		}
	}
	return trimmed, true
}

func parseCopilotID(raw string) (string, *fault.Error) {
	trimmed, ok := normalizeCopilotNumericID(raw)
	if !ok {
		return "", fault.Validation("/id", "validation.invalid_argument", "作业 id 必须是数字")
	}
	return trimmed, nil
}

func idText(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case float64:
		if typed == float64(int64(typed)) {
			return formatInt(int(typed))
		}
		return strings.TrimSpace(jsonNumberString(typed))
	default:
		if n, ok := intValue(value); ok {
			return formatInt(n)
		}
	}
	return ""
}

func jsonNumberString(value float64) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func copilotOperatorSummary(details []CopilotOperatorDetail) string {
	names := make([]string, 0, len(details))
	for _, detail := range details {
		if detail.Name != "" {
			names = append(names, detail.Name)
		}
	}
	return strings.Join(names, "、")
}

func (s *CopilotService) resolveSearchStage(ctx context.Context, input string) (string, *fault.Error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return "", nil
	}
	stages := s.loadStages(ctx)
	stage, status := matchLocalStage(stages, trimmed)
	switch status {
	case "matched":
		if stage.StageID != "" {
			return stage.StageID, nil
		}
		return trimmed, nil
	case "ambiguous":
		return "", fault.Validation("/stage", "validation.invalid_argument", "关卡代号对应多个关卡，请使用具体关卡标识")
	default:
		return "", fault.NotFound("copilot.stage_not_found", "关卡不存在", "未找到对应关卡")
	}
}

func (s *CopilotService) Search(ctx context.Context, query CopilotSearchQuery) (CopilotSearchResult, *fault.Error) {
	if s.prts == nil {
		return CopilotSearchResult{}, copilotUpstreamError("查询作业", errors.New("prts unavailable"))
	}
	if query.Page <= 0 {
		query.Page = 1
	}
	if query.Limit <= 0 {
		query.Limit = 30
	}
	if query.Limit > 100 {
		query.Limit = 100
	}
	orderBy := strings.TrimSpace(query.OrderBy)
	if orderBy != "latest" && orderBy != "views" {
		orderBy = "hot"
	}
	upstreamOrderBy := "hot"
	if orderBy == "latest" {
		upstreamOrderBy = "id"
	} else if orderBy == "views" {
		upstreamOrderBy = "views"
	}
	stageID, stageErr := s.resolveSearchStage(ctx, query.Stage)
	if stageErr != nil {
		return CopilotSearchResult{}, stageErr
	}
	params := map[string]string{
		"page": formatInt(query.Page), "limit": formatInt(query.Limit), "order_by": upstreamOrderBy,
	}
	if keyword := strings.TrimSpace(query.Query); keyword != "" {
		params["document"] = keyword
	}
	if stageID != "" {
		params["level_keyword"] = stageID
	}
	if operator := strings.TrimSpace(query.Operator); operator != "" {
		params["operator"] = operator
	}
	payload, err := s.prts.Query(ctx, params)
	if err != nil {
		return CopilotSearchResult{}, copilotUpstreamError("查询作业", err)
	}
	data, statusCode, message := copilotUpstreamData(payload)
	if statusCode != 200 {
		return CopilotSearchResult{}, copilotUpstreamError("查询作业", errors.New(message))
	}
	record, _ := data.(map[string]any)
	items, _ := record["data"].([]any)
	stages := s.loadStages(ctx)
	owned, hasOwned := s.ownedOperators(ctx, query.ProfileID)
	copilots := make([]CopilotSearchItem, 0, len(items))
	for _, raw := range items {
		itemRecord, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		id := idText(itemRecord["id"])
		if id == "" {
			continue
		}
		content := parseCopilotContent(itemRecord)
		parsed := parseCopilotContentFields(content)
		stageCode, resolvedStageID, apCost := resolveContentStage(parsed, stages)
		item := CopilotSearchItem{
			ID: id, URI: "prts://" + id,
			Views: intFieldDefault(itemRecord, "views"), HotScore: floatFieldDefault(itemRecord, "hot_score"),
			StageName: parsed.StageName, StageID: resolvedStageID, StageCode: stageCode,
			Title: parsed.Title, Uploader: uploaderName(itemRecord), UploadTime: stringFieldDefault(itemRecord, "upload_time"),
			Operators: parsed.Operators, OperatorDetails: parsed.OperatorDetails, GroupNames: parsed.GroupNames,
			RecommendedMode: parsed.RecommMode, Details: parsed.Details,
		}
		if hasOwned {
			item.Match = resolveCopilotMatch(content, owned)
		}
		_ = apCost
		if item.Title == "" {
			item.Title = "作业 " + id
		}
		copilots = append(copilots, item)
	}
	result := CopilotSearchResult{
		Keyword: strings.TrimSpace(query.Query), Stage: strings.TrimSpace(query.Stage), StageID: stageID,
		OrderBy: orderBy, Page: query.Page, Limit: query.Limit, HasNext: boolFieldDefault(record, "has_next"),
		Copilots: copilots,
	}
	if total, ok := intField(record, "total"); ok {
		result.Total = &total
	}
	if len(copilots) > 0 {
		result.Recommended = &CopilotRecommended{URI: copilots[0].URI}
	}
	return result, nil
}

func uploaderName(record map[string]any) string {
	if uploader, ok := stringField(record, "uploader"); ok {
		return uploader
	}
	if uploader, ok := stringField(record, "uploader_id"); ok {
		return uploader
	}
	return ""
}

func stringFieldDefault(fields map[string]any, key string) string {
	value, _ := stringField(fields, key)
	return value
}

func intFieldDefault(fields map[string]any, key string) int {
	value, _ := intField(fields, key)
	return value
}

func floatFieldDefault(fields map[string]any, key string) float64 {
	value, _ := floatField(fields, key)
	return value
}

func boolFieldDefault(fields map[string]any, key string) bool {
	value, _ := boolField(fields, key)
	return value
}

func (s *CopilotService) Get(ctx context.Context, rawID, profileID string) (CopilotDetailView, *fault.Error) {
	if s.prts == nil {
		return CopilotDetailView{}, copilotUpstreamError("读取作业", errors.New("prts unavailable"))
	}
	id, idErr := parseCopilotID(rawID)
	if idErr != nil {
		return CopilotDetailView{}, idErr
	}
	payload, err := s.prts.Copilot(ctx, id)
	if err != nil {
		return CopilotDetailView{}, copilotUpstreamError("读取作业", err)
	}
	data, statusCode, message := copilotUpstreamData(payload)
	if statusCode != 200 {
		return CopilotDetailView{}, copilotNotFoundError(message)
	}
	record, ok := data.(map[string]any)
	if !ok {
		return CopilotDetailView{}, copilotNotFoundError("作业内容格式无效")
	}
	content := parseCopilotContent(record)
	if len(content) == 0 {
		return CopilotDetailView{}, copilotNotFoundError("作业内容为空")
	}
	parsed := parseCopilotContentFields(content)
	stages := s.loadStages(ctx)
	stageCode, stageID, apCost := resolveContentStage(parsed, stages)
	view := CopilotDetailView{
		ID: id, URI: "prts://" + id, StatusCode: statusCode,
		Title: parsed.Title, Stage: stageCode, StageID: stageID, APCost: apCost,
		RecommendedMode: parsed.RecommMode, PresetFormation: parsed.PresetFormation,
		Operators: copilotOperatorSummary(parsed.OperatorDetails), OperatorNames: parsed.Operators,
		OperatorDetails: parsed.OperatorDetails, GroupNames: parsed.GroupNames,
		Details: parsed.Details, Content: content,
		Uploader: uploaderName(record), Views: intFieldDefault(record, "views"),
		HotScore: floatFieldDefault(record, "hot_score"), UploadTime: stringFieldDefault(record, "upload_time"),
	}
	if view.Title == "" {
		view.Title = "未命名作业"
	}
	if owned, ok := s.ownedOperators(ctx, profileID); ok {
		view.Match = resolveCopilotMatch(content, owned)
	}
	return view, nil
}
