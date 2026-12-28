package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"sort"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

type InfrastScheduleFile struct {
	Name        string
	Data        []byte
	UpdatedAtMs int64
	Size        int64
}

type InfrastFileStore interface {
	ListInfrastFiles(ctx context.Context) ([]InfrastScheduleFile, error)
	ReadInfrastFile(ctx context.Context, name string) ([]byte, int64, error)
	WriteInfrastFile(ctx context.Context, name string, data []byte) error
}

type InfrastScheduleSummary struct {
	Name      string `json:"name"`
	Title     string `json:"title,omitempty"`
	PlanCount int    `json:"planCount"`
	Size      int64  `json:"size"`
	UpdatedAt string `json:"updatedAt"`
	Valid     bool   `json:"valid"`
}

type InfrastScheduleList struct {
	Items []InfrastScheduleSummary `json:"items"`
}

type InfrastScheduleDocument struct {
	Name      string         `json:"name"`
	Document  map[string]any `json:"document"`
	PlanCount int            `json:"planCount"`
	Valid     bool           `json:"valid"`
}

type InfrastService struct {
	store InfrastFileStore
}

func NewInfrastService(store InfrastFileStore) *InfrastService {
	return &InfrastService{store: store}
}

func (s *InfrastService) List(ctx context.Context) (InfrastScheduleList, *fault.Error) {
	if s.store == nil {
		return InfrastScheduleList{Items: []InfrastScheduleSummary{}}, nil
	}
	files, err := s.store.ListInfrastFiles(ctx)
	if err != nil {
		return InfrastScheduleList{}, fault.Internal("读取基建排班目录失败")
	}
	items := make([]InfrastScheduleSummary, 0, len(files))
	for _, file := range files {
		summary := InfrastScheduleSummary{
			Name: file.Name, UpdatedAt: isoMillis(file.UpdatedAtMs), Valid: false, Size: file.Size,
		}
		var document map[string]any
		if json.Unmarshal(file.Data, &document) == nil && document != nil {
			if title, ok := stringField(document, "title"); ok {
				summary.Title = title
			}
			if plans, ok := document["plans"].([]any); ok {
				summary.PlanCount = len(plans)
			}
			summary.Valid = validateInfrastDocument(document) == ""
		}
		items = append(items, summary)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	return InfrastScheduleList{Items: items}, nil
}

func (s *InfrastService) Get(ctx context.Context, name string) (InfrastScheduleDocument, *fault.Error) {
	if storeErr := validateInfrastName(name); storeErr != nil {
		return InfrastScheduleDocument{}, storeErr
	}
	if s.store == nil {
		return InfrastScheduleDocument{}, fault.NotFound("infrast.schedule_not_found", "排班文件不存在", "未找到基建排班文件")
	}
	data, _, err := s.store.ReadInfrastFile(ctx, name)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return InfrastScheduleDocument{}, fault.NotFound("infrast.schedule_not_found", "排班文件不存在", "未找到基建排班文件")
		}
		return InfrastScheduleDocument{}, fault.Internal("读取基建排班文件失败")
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil || document == nil {
		return InfrastScheduleDocument{}, fault.Internal("基建排班文件格式无效")
	}
	planCount := 0
	if plans, ok := document["plans"].([]any); ok {
		planCount = len(plans)
	}
	return InfrastScheduleDocument{
		Name: name, Document: document, PlanCount: planCount, Valid: validateInfrastDocument(document) == "",
	}, nil
}

func (s *InfrastService) Put(ctx context.Context, name string, document map[string]any) (InfrastScheduleDocument, *fault.Error) {
	if nameErr := validateInfrastName(name); nameErr != nil {
		return InfrastScheduleDocument{}, nameErr
	}
	if document == nil {
		return InfrastScheduleDocument{}, fault.Validation("/", "validation.invalid_argument", "排班文档必须是 JSON 对象")
	}
	if message := validateInfrastDocument(document); message != "" {
		return InfrastScheduleDocument{}, fault.Validation("/document", "validation.invalid_argument", message)
	}
	encoded, err := json.Marshal(document)
	if err != nil {
		return InfrastScheduleDocument{}, fault.Internal("序列化基建排班失败")
	}
	if s.store == nil {
		return InfrastScheduleDocument{}, fault.Internal("基建排班存储不可用")
	}
	if err := s.store.WriteInfrastFile(ctx, name, append(encoded, '\n')); err != nil {
		return InfrastScheduleDocument{}, fault.Internal("保存基建排班文件失败")
	}
	planCount := 0
	if plans, ok := document["plans"].([]any); ok {
		planCount = len(plans)
	}
	return InfrastScheduleDocument{Name: name, Document: document, PlanCount: planCount, Valid: true}, nil
}

func validateInfrastName(name string) *fault.Error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || trimmed == "." || trimmed == ".." {
		return fault.BadRequest("validation.invalid_argument", "排班文件名不合法", "排班文件名不能为空")
	}
	if trimmed != name {
		return fault.BadRequest("validation.invalid_argument", "排班文件名不合法", "排班文件名不能包含首尾空白")
	}
	if strings.ContainsAny(trimmed, "/\\") || strings.ContainsAny(trimmed, "\x00") {
		return fault.BadRequest("validation.invalid_argument", "排班文件名不合法", "排班文件名不能包含路径分隔符或控制字符")
	}
	if !strings.HasSuffix(strings.ToLower(trimmed), ".json") {
		return fault.BadRequest("validation.invalid_argument", "排班文件名不合法", "排班文件名必须以 .json 结尾")
	}
	if len(trimmed) > 200 || strings.ContainsAny(trimmed, "\r\n\t") {
		return fault.BadRequest("validation.invalid_argument", "排班文件名不合法", "排班文件名不合法")
	}
	return nil
}

func validateInfrastDocument(document map[string]any) string {
	if title, exists := document["title"]; exists && title != nil {
		if _, ok := title.(string); !ok {
			return "排班表.title 必须是字符串"
		}
	}
	if description, exists := document["description"]; exists && description != nil {
		if _, ok := description.(string); !ok {
			return "排班表.description 必须是字符串"
		}
	}
	rawPlans, exists := document["plans"]
	if !exists {
		return "排班表.plans 缺失，MAA 要求顶层提供 plans 数组"
	}
	plans, ok := rawPlans.([]any)
	if !ok {
		return "排班表.plans 必须是数组"
	}
	if len(plans) == 0 {
		return "排班表.plans 不能为空"
	}
	for index, rawPlan := range plans {
		if message := validateInfrastPlan(rawPlan, index); message != "" {
			return message
		}
	}
	return ""
}

func validateInfrastPlan(raw any, index int) string {
	plan, ok := raw.(map[string]any)
	if !ok {
		return "排班表.plans[" + itoa(index) + "] 必须是 JSON 对象"
	}
	label := "排班表.plans[" + itoa(index) + "]"
	for _, key := range []string{"name", "description", "description_post"} {
		if value, exists := plan[key]; exists && value != nil {
			if _, ok := value.(string); !ok {
				return label + "." + key + " 必须是字符串"
			}
		}
	}
	if duration, exists := plan["duration"]; exists && duration != nil {
		if _, ok := floatField(map[string]any{"duration": duration}, "duration"); !ok {
			return label + ".duration 必须是数字（分钟）"
		}
	}
	if period, exists := plan["period"]; exists && period != nil {
		list, ok := period.([]any)
		if !ok {
			return label + ".period 必须是数组"
		}
		for rangeIndex, rawRange := range list {
			pair, ok := rawRange.([]any)
			if !ok || len(pair) != 2 {
				return label + ".period[" + itoa(rangeIndex) + "] 必须是 [开始时间, 结束时间] 两元素数组"
			}
			for _, value := range pair {
				if _, ok := value.(string); !ok {
					return label + ".period[" + itoa(rangeIndex) + "] 必须是 [开始时间, 结束时间] 两元素数组"
				}
			}
		}
	}
	if fiammetta, exists := plan["Fiammetta"]; exists && fiammetta != nil {
		record, ok := fiammetta.(map[string]any)
		if !ok {
			return label + ".Fiammetta 必须是 JSON 对象"
		}
		if value, exists := record["enable"]; exists && value != nil {
			if _, ok := value.(bool); !ok {
				return label + ".Fiammetta.enable 必须是布尔值"
			}
		}
		if value, exists := record["target"]; exists && value != nil {
			if _, ok := value.(string); !ok {
				return label + ".Fiammetta.target 必须是字符串"
			}
		}
		if value, exists := record["order"]; exists && value != nil {
			if text, ok := value.(string); !ok || (text != "pre" && text != "post") {
				return label + ".Fiammetta.order 必须是 pre / post 之一"
			}
		}
	}
	if drones, exists := plan["drones"]; exists && drones != nil {
		record, ok := drones.(map[string]any)
		if !ok {
			return label + ".drones 必须是 JSON 对象"
		}
		if value, exists := record["enable"]; exists && value != nil {
			if _, ok := value.(bool); !ok {
				return label + ".drones.enable 必须是布尔值"
			}
		}
		if value, exists := record["room"]; exists && value != nil {
			if text, ok := value.(string); !ok || (text != "trading" && text != "manufacture") {
				return label + ".drones.room 必须是 trading / manufacture 之一"
			}
		}
		if value, exists := record["index"]; exists && value != nil {
			number, ok := intValue(value)
			if !ok || number < 1 || number > 5 {
				return label + ".drones.index 必须是 1-5 之间的整数"
			}
		}
		if value, exists := record["order"]; exists && value != nil {
			if text, ok := value.(string); !ok || (text != "pre" && text != "post") {
				return label + ".drones.order 必须是 pre / post 之一"
			}
		}
		if value, exists := record["rule"]; exists && value != nil {
			if _, ok := value.(string); !ok {
				return label + ".drones.rule 必须是字符串"
			}
		}
	}
	if groups, exists := plan["groups"]; exists && groups != nil {
		list, ok := groups.([]any)
		if !ok {
			return label + ".groups 必须是数组"
		}
		for groupIndex, rawGroup := range list {
			group, ok := rawGroup.(map[string]any)
			if !ok {
				return label + ".groups[" + itoa(groupIndex) + "] 必须是 JSON 对象"
			}
			groupLabel := label + ".groups[" + itoa(groupIndex) + "]"
			if _, ok := group["name"].(string); !ok {
				return groupLabel + ".name 必须是字符串"
			}
			operators, ok := group["operators"].([]any)
			if !ok {
				return groupLabel + ".operators 必须是字符串数组"
			}
			for _, operator := range operators {
				if _, ok := operator.(string); !ok {
					return groupLabel + ".operators 必须是字符串数组"
				}
			}
		}
	}
	rawRooms, exists := plan["rooms"]
	if !exists {
		return label + ".rooms 缺失，MAA 要求每个计划提供 rooms"
	}
	rooms, ok := rawRooms.(map[string]any)
	if !ok {
		return label + ".rooms 必须是 JSON 对象"
	}
	for facility, rawFacilityRooms := range rooms {
		list, ok := rawFacilityRooms.([]any)
		if !ok {
			return label + ".rooms." + facility + " 必须是数组"
		}
		for roomIndex, rawRoom := range list {
			if message := validateInfrastRoom(rawRoom, label+".rooms."+facility+"["+itoa(roomIndex)+"]"); message != "" {
				return message
			}
		}
	}
	return ""
}

func validateInfrastRoom(raw any, label string) string {
	room, ok := raw.(map[string]any)
	if !ok {
		return label + " 必须是 JSON 对象"
	}
	for _, key := range []string{"skip", "autofill", "sort", "use_operator_groups"} {
		if value, exists := room[key]; exists && value != nil {
			if _, ok := value.(bool); !ok {
				return label + "." + key + " 必须是布尔值"
			}
		}
	}
	for _, key := range []string{"operators", "candidates", "operatorsA", "operatorsB"} {
		if value, exists := room[key]; exists && value != nil {
			list, ok := value.([]any)
			if !ok {
				return label + "." + key + " 必须是字符串数组"
			}
			for _, item := range list {
				if _, ok := item.(string); !ok {
					return label + "." + key + " 必须是字符串数组"
				}
			}
		}
	}
	if product, exists := room["product"]; exists && product != nil {
		if _, ok := product.(string); !ok {
			return label + ".product 必须是字符串"
		}
	}
	return ""
}
