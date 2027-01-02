package usecase

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

type MiniGameEntryView struct {
	Value           string `json:"value"`
	Display         string `json:"display"`
	Tip             string `json:"tip,omitempty"`
	Category        string `json:"category"`
	Activity        string `json:"activity,omitempty"`
	MinimumRequired string `json:"minimumRequired,omitempty"`
	StartTime       *int64 `json:"startTime"`
	EndTime         *int64 `json:"endTime"`
}

type MiniGameCatalogView struct {
	Status        string              `json:"status"`
	ClientType    string              `json:"clientType"`
	Source        string              `json:"source"`
	Entries       []MiniGameEntryView `json:"entries"`
	DataUpdatedAt *int64              `json:"dataUpdatedAt"`
	Failure       *ActivityFailure    `json:"failure"`
}

var miniGameTexts = map[string]string{
	"Toolbox.MiniGame.Category.CurrentEvent":        "当期活动",
	"Toolbox.MiniGame.Category.Permanent":           "常驻活动",
	"Toolbox.MiniGame.Category.PermanentFeature":    "常驻功能",
	"Toolbox.MiniGame.AT.ConversationRoom":          "AT-相谈室",
	"Toolbox.MiniGame.AT.ConversationRoom.Tip":      "在活动主界面（右下角有 ｢开始营业｣ 处）开始任务。",
	"Toolbox.MiniGame.All.GreenGrass":               "争锋频道：青草城",
	"Toolbox.MiniGame.All.GreenGrass.Tip":           "手动跳过教程对话，然后可以直接退出。\n在活动主界面（右下角有 ｢加入赛事｣ 处）开始任务。\n\n跟着鸭总喝口汤。",
	"Toolbox.MiniGame.All.HoneyFruit":               "争锋频道：蜜果城",
	"Toolbox.MiniGame.All.HoneyFruit.Tip":           "手动跳过教程对话，然后可以直接退出。\n在活动主界面（右下角有 ｢加入赛事｣ 处）开始任务。\n\n跟着鸭总喝口汤。",
	"Toolbox.MiniGame.All.IvyVine":                  "争锋频道：绿藤城",
	"Toolbox.MiniGame.All.IvyVine.Tip":              "手动跳过教程对话，然后可以直接退出。\n在活动主界面（右下角有 ｢加入赛事｣ 处）开始任务。\n\n跟着鸭总喝口汤。",
	"Toolbox.MiniGame.CursedRelic":                  "刷傀影维多利亚皇冠",
	"Toolbox.MiniGame.CursedRelic.Tip":              "请从傀影肉鸽主菜单中 ｢探索｣ 按钮可见的状态开始。",
	"Toolbox.MiniGame.InteractiveExhibition":        "奇象巡展-找未收录生物",
	"Toolbox.MiniGame.InteractiveExhibition.Tip":    "在所选地图的高级区草地右下角开始任务。\n在草地来回走动寻找未收录生物，找到后自动停止。\n只有草地能遇到生物。",
	"Toolbox.MiniGame.OS":                           "OS-喀兰贸易技术研发部",
	"Toolbox.MiniGame.OS.Tip":                       "在活动主界面（右下角有 ｢开始重建｣ 处）开始任务。",
	"Toolbox.MiniGame.PF":                           "阵地足球锦标赛",
	"Toolbox.MiniGame.PF.Tip":                       "手动通过教程关卡后，进入 PF-1 进行手动编队，要求仅编入 ｢克洛丝｣ 单个干员，并回到在活动关卡界面点击 PF-1 后开始任务。",
	"Toolbox.MiniGame.PV":                           "PV-烟花筹委会",
	"Toolbox.MiniGame.PV.Tip":                       "从所选关卡开始并自动通关。若选择第一关，则从活动页最左侧开始；若选择其他关卡，请先进入上一关再返回以校准位置。",
	"Toolbox.MiniGame.RM1":                          "次生预案 RM-1",
	"Toolbox.MiniGame.RM1.Tip":                      "刷 RM-TR-1 大约 3 小时，营建策略中，石材开采 线点到底，\n特约任命指定维什戴尔，然后尽量精二专三，携带 1 技能，\n带满 12 个干员，其余 11 个的费用需要低于维什戴尔，\n生产模块各带 1 个，手动进入关卡并退出，\n让 RM-1 位于屏幕中央，运行 MAA。",
	"Toolbox.MiniGame.RMTR1":                        "次生预案 RM-TR-1",
	"Toolbox.MiniGame.RMTR1.Tip":                    "过完新手教程后进入前哨支点，滑动到界面最左侧。",
	"Toolbox.MiniGame.TL.WartimePressCommittee":     "战时新闻委员会",
	"Toolbox.MiniGame.TL.WartimePressCommittee.Tip": "请从活动报纸选择界面（可见报纸名称与 ｢开始组版｣ 按钮）的状态开始。",
}

func (s *DataService) MiniGames(ctx context.Context, profileID, clientTypeOverride string) (MiniGameCatalogView, *fault.Error) {
	clientType := strings.TrimSpace(clientTypeOverride)
	if clientType == "" {
		profileItem, profileErr := lookupProfile(ctx, s.profiles, profileID)
		if profileErr != nil {
			return MiniGameCatalogView{}, profileErr
		}
		clientType = profileClientType(profileItem, s.defaultType)
	}
	return s.miniGamesForClient(ctx, clientType), nil
}

func (s *DataService) miniGamesForClient(ctx context.Context, clientType string) MiniGameCatalogView {
	normalized := normalizeActivityClient(clientType)
	view := MiniGameCatalogView{
		Status: "unavailable", ClientType: normalized, Source: "local",
		Entries: []MiniGameEntryView{},
	}
	nowMs := clock.NowMillis(s.clock)
	if s.catalog == nil {
		view.Failure = &ActivityFailure{Source: "local", Message: "活动资源不可用"}
		return view
	}
	doc, err := s.catalog.ActivityDocument(ctx)
	if err != nil {
		view.Failure = &ActivityFailure{Source: "local", Message: "活动资源读取失败"}
		return view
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
		return view
	}
	if doc.UpdatedAt > 0 {
		view.DataUpdatedAt = &doc.UpdatedAt
	}
	var document map[string]any
	if err := json.Unmarshal(doc.Data, &document); err != nil {
		view.Failure = &ActivityFailure{Source: view.Source, Message: "StageActivityV2.json 格式无效"}
		return view
	}
	clientData, ok := activityClientData(document, normalized)
	if !ok {
		view.Failure = &ActivityFailure{Source: view.Source, Message: "活动表缺少该区服数据"}
		return view
	}
	view.Entries = parseMiniGameEntries(clientData["miniGame"], nowMs)
	if len(view.Entries) == 0 {
		view.Status = "none"
	} else {
		view.Status = "active"
	}
	if doc.Stale {
		view.Status = "stale"
		message := strings.TrimSpace(doc.FailureMessage)
		if message == "" {
			message = "活动表可能已过期"
		}
		view.Failure = &ActivityFailure{Source: view.Source, Message: message}
	}
	return view
}

func parseMiniGameEntries(raw any, nowMs int64) []MiniGameEntryView {
	entries := []MiniGameEntryView{}
	switch typed := raw.(type) {
	case []any:
		for _, item := range typed {
			entry, ok := parseMiniGameEntry(item, nowMs)
			if ok {
				entries = append(entries, entry)
			}
		}
	case map[string]any:
		if entry, ok := parseMiniGameEntry(typed, nowMs); ok {
			entries = append(entries, entry)
		}
	}
	return entries
}

func parseMiniGameEntry(raw any, nowMs int64) (MiniGameEntryView, bool) {
	if text, ok := raw.(string); ok {
		text = strings.TrimSpace(text)
		if text == "" {
			return MiniGameEntryView{}, false
		}
		return MiniGameEntryView{Value: text, Display: text, Category: "常驻活动"}, true
	}
	record, ok := raw.(map[string]any)
	if !ok {
		return MiniGameEntryView{}, false
	}
	value := stringValue(record["Value"])
	if value == "" {
		value = stringValue(record["value"])
	}
	displayKey := stringValue(record["DisplayKey"])
	display := stringValue(record["Display"])
	if display == "" {
		display = miniGameResolveText(displayKey)
	}
	if display == "" {
		display = value
	}
	if value == "" {
		value = display
	}
	if value == "" {
		return MiniGameEntryView{}, false
	}
	startMs, endMs := parseActivityWindow(record)
	if !miniGameOpenAt(startMs, endMs, nowMs) {
		return MiniGameEntryView{}, false
	}
	tip := stringValue(record["Tip"])
	if tip == "" {
		tip = miniGameResolveText(stringValue(record["TipKey"]))
	}
	if tip == "" && displayKey != "" {
		tip = miniGameResolveText(displayKey + ".Tip")
	}
	if tip == "" {
		tip = display
	}
	category := stringValue(record["Category"])
	if category == "" {
		category = miniGameResolveText(stringValue(record["CategoryKey"]))
	}
	if category == "" {
		if startMs != nil || endMs != nil {
			category = "当期活动"
		} else {
			category = "常驻活动"
		}
	}
	return MiniGameEntryView{
		Value:           value,
		Display:         display,
		Tip:             tip,
		Category:        category,
		Activity:        stringValue(record["Activity"]),
		MinimumRequired: stringValue(record["MinimumRequired"]),
		StartTime:       startMs,
		EndTime:         endMs,
	}, true
}

func miniGameOpenAt(startMs, endMs *int64, nowMs int64) bool {
	if startMs != nil && nowMs <= *startMs {
		return false
	}
	if endMs != nil && nowMs >= *endMs {
		return false
	}
	return true
}

func miniGameResolveText(key string) string {
	if key == "" {
		return ""
	}
	if text, ok := miniGameTexts[key]; ok {
		return text
	}
	return ""
}
