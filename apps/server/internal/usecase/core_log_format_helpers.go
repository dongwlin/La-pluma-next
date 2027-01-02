package usecase

import (
	"fmt"
	"sort"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

type subTaskLogSpec struct {
	level     string
	kind      string
	tone      logging.Tone
	cardSplit logging.CardSplit
	summary   string
}

var subTaskStartWhitelist = map[string]subTaskLogSpec{
	"StartButton2":                   {level: "info", kind: "milestone", tone: logging.ToneInfo, cardSplit: logging.CardSplitBefore, summary: "开始行动"},
	"AnnihilationConfirm":            {level: "info", kind: "milestone", tone: logging.ToneInfo, cardSplit: logging.CardSplitBefore, summary: "确认开始剿灭"},
	"StoneConfirm":                   {level: "warn", kind: "milestone", tone: logging.ToneWarn, summary: "确认使用源石恢复理智"},
	"RecruitConfirm":                 {level: "info", kind: "recruit", tone: logging.ToneInfo, summary: "确认开始公开招募"},
	"RecruitRefreshConfirm":          {level: "info", kind: "recruit", tone: logging.ToneInfo, summary: "确认刷新公招标签"},
	"InfrastDormDoubleConfirmButton": {level: "warn", kind: "infrast", tone: logging.ToneWarn, summary: "确认宿舍换班"},
	"MissionCompletedFlag":           {level: "info", kind: "roguelike", tone: logging.ToneSuccess, summary: "肉鸽：作战胜利"},
	"MissionFailedFlag":              {level: "warn", kind: "roguelike", tone: logging.ToneError, summary: "肉鸽：作战失败"},
	"StageTrader":                    {level: "info", kind: "roguelike", tone: logging.ToneInfo, summary: "肉鸽：进入诡意行商"},
	"StageSafeHouse":                 {level: "info", kind: "roguelike", tone: logging.ToneInfo, summary: "肉鸽：进入安全屋"},
	"StageCombatOps":                 {level: "info", kind: "roguelike", tone: logging.ToneInfo, summary: "肉鸽：进入作战节点"},
	"StageEmergencyOps":              {level: "warn", kind: "roguelike", tone: logging.ToneWarn, summary: "肉鸽：进入紧急作战"},
	"StageDreadfulFoe":               {level: "warn", kind: "roguelike", tone: logging.ToneWarn, summary: "肉鸽：遭遇险路恶敌"},
	"GamePass":                       {level: "info", kind: "roguelike", tone: logging.ToneSuccess, summary: "肉鸽：通关结算"},
}

var taskChainDisplayNames = map[string]string{
	"StartUp":              "启动游戏",
	"CloseDown":            "关闭游戏",
	"Fight":                "刷理智",
	"Recruit":              "公开招募",
	"Infrast":              "基建换班",
	"Mall":                 "信用商店",
	"Award":                "领取奖励",
	"Roguelike":            "集成战略",
	"Reclamation":          "生息演算",
	"ReclamationAlgorithm": "生息演算",
	"Copilot":              "作业执行",
	"SSSCopilot":           "保全派驻",
	"ParadoxCopilot":       "悖论模拟",
	"Depot":                "仓库识别",
	"OperBox":              "干员识别",
	"SwitchTheme":          "切换主题",
	"OperProgress":         "干员培养",
	"Custom":               "自定义任务",
	"SingleStep":           "单步任务",
	"VideoRecognition":     "视频识别",
	"Gacha":                "抽卡",
	"MiniGame":             "小游戏",
	"StrongholdProtocol":   "卫戍协议",
}

var facilityDisplayNames = map[string]string{
	"Mfg":        "制造站",
	"Trade":      "贸易站",
	"Power":      "发电站",
	"Control":    "控制中枢",
	"Reception":  "会客室",
	"Office":     "办公室",
	"Dorm":       "宿舍",
	"Processing": "加工站",
	"Training":   "训练室",
	"Recycle":    "回收站",
}

func taskChainDisplayName(taskChain string) string {
	trimmed := strings.TrimSpace(taskChain)
	if trimmed == "" {
		return "未知任务"
	}
	if label, ok := taskChainDisplayNames[trimmed]; ok {
		return label
	}
	return trimmed
}

func formatElapsed(elapsedMs int64) string {
	if elapsedMs <= 0 {
		return "0秒"
	}
	if elapsedMs < 1000 {
		return fmt.Sprintf("%d毫秒", elapsedMs)
	}
	totalSec := elapsedMs / 1000
	hours := totalSec / 3600
	minutes := (totalSec % 3600) / 60
	seconds := totalSec % 60
	if hours > 0 {
		return fmt.Sprintf("%d小时%d分%d秒", hours, minutes, seconds)
	}
	if minutes > 0 {
		return fmt.Sprintf("%d分%d秒", minutes, seconds)
	}
	return fmt.Sprintf("%d秒", seconds)
}

func translateTaskChainError(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	lower := strings.ToLower(trimmed)
	switch {
	case strings.Contains(lower, "outofmemory"):
		return "内存不足（OutOfMemory）"
	case strings.Contains(lower, "gpudeviceremoved"):
		return "GPU 设备已移除或驱动重置（GpuDeviceRemoved）"
	case strings.Contains(lower, "opencvexception"):
		return "图像处理异常（OpenCVException）"
	case strings.Contains(lower, "filenotfound"):
		return "缺少必要文件（FileNotFound）"
	case strings.Contains(lower, "invalidargument"):
		return "参数无效（InvalidArgument）"
	case strings.Contains(lower, "timeout"):
		return "操作超时（Timeout）"
	default:
		return trimmed
	}
}

func firstNonEmptyString(details map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := stringField(details, key); ok {
			return value
		}
	}
	return ""
}

type formattedDropItem struct {
	itemID         string
	name           string
	add            int
	total          int
	hasExplicitAdd bool
}

func normalizeDropIdentity(itemID, name string) (string, string) {
	id := strings.TrimSpace(itemID)
	label := strings.TrimSpace(name)
	if strings.EqualFold(id, "furni") || strings.EqualFold(label, "furni") {
		return "3401", "家具"
	}
	if id == "3401" && label == "" {
		return "3401", "家具"
	}
	if label == "" {
		label = id
	}
	return id, label
}

func formatStageDrops(rec *logging.Record, data map[string]any, details map[string]any) {
	rec.Level = "info"
	rec.Visibility = logging.VisibilityUser
	rec.Kind = "drop"
	rec.Tone = logging.ToneDefault
	stage, _ := readFightStage(details)
	if stage != "" {
		data["stage"] = stage
	}
	if curTimes, ok := intField(details, "cur_times"); ok {
		data["curTimes"] = curTimes
	}

	merged := map[string]*formattedDropItem{}
	keyFor := func(itemID, name string) string {
		if itemID != "" {
			return "id:" + itemID
		}
		return "name:" + name
	}

	if stats, ok := details["stats"].([]any); ok {
		for _, raw := range stats {
			entry, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			itemID, _ := stringField(entry, "itemId")
			name, _ := stringField(entry, "itemName")
			if name == "" {
				name, _ = stringField(entry, "name")
			}
			itemID, name = normalizeDropIdentity(itemID, name)
			if itemID == "" && name == "" {
				continue
			}
			total, ok := intField(entry, "quantity")
			if !ok {
				total, _ = intField(entry, "count")
			}
			add, hasAdd := intField(entry, "addQuantity")
			key := keyFor(itemID, name)
			if existing, exists := merged[key]; exists {
				existing.total += total
				if hasAdd {
					existing.add += add
					existing.hasExplicitAdd = true
				}
				continue
			}
			merged[key] = &formattedDropItem{
				itemID: itemID, name: name, add: add, total: total, hasExplicitAdd: hasAdd,
			}
		}
	}

	if drops, ok := details["drops"].([]any); ok {
		for _, raw := range drops {
			entry, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			itemID, _ := stringField(entry, "itemId")
			name, _ := stringField(entry, "itemName")
			if name == "" {
				name, _ = stringField(entry, "name")
			}
			itemID, name = normalizeDropIdentity(itemID, name)
			if itemID == "" && name == "" {
				continue
			}
			qty, ok := intField(entry, "quantity")
			if !ok {
				qty, _ = intField(entry, "count")
			}
			if qty <= 0 {
				continue
			}
			key := keyFor(itemID, name)
			if existing, exists := merged[key]; exists {
				if (existing.name == "" || existing.name == existing.itemID) && name != "" && name != itemID {
					existing.name = name
				}
				if !existing.hasExplicitAdd {
					existing.add += qty
				}
				continue
			}
			merged[key] = &formattedDropItem{
				itemID: itemID, name: name, add: qty, total: qty,
			}
		}
	}

	list := make([]formattedDropItem, 0, len(merged))
	for _, item := range merged {
		list = append(list, *item)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].add != list[j].add {
			return list[i].add > list[j].add
		}
		if list[i].total != list[j].total {
			return list[i].total > list[j].total
		}
		if list[i].itemID != list[j].itemID {
			return list[i].itemID < list[j].itemID
		}
		return list[i].name < list[j].name
	})

	outDrops := make([]map[string]any, 0, len(list))
	addedParts := make([]string, 0, 5)
	addedCount := 0
	for _, item := range list {
		outDrops = append(outDrops, map[string]any{
			"itemId": item.itemID,
			"name":   item.name,
			"add":    item.add,
			"total":  item.total,
		})
		if item.add > 0 {
			addedCount++
			if len(addedParts) < 5 {
				addedParts = append(addedParts, fmt.Sprintf("%s +%d", item.name, item.add))
			}
		}
	}
	data["drops"] = outDrops
	prefix := "掉落结算"
	if stage != "" {
		prefix = fmt.Sprintf("关卡 %s 掉落", stage)
	}
	if addedCount == 0 {
		rec.Summary = prefix + "（无新增）"
		return
	}
	summary := prefix + "：" + strings.Join(addedParts, "、")
	if addedCount > len(addedParts) {
		summary += fmt.Sprintf(" 等 %d 种", addedCount)
	}
	rec.Summary = summary
}

func formatFightTimes(rec *logging.Record, data map[string]any, details map[string]any) {
	rec.Level = "info"
	rec.Visibility = logging.VisibilityUser
	rec.Kind = "milestone"
	rec.Tone = logging.ToneInfo
	finishedTimes, hasFinishedTimes := intField(details, "times_finished")
	totalTimes, hasTotalTimes := intField(details, "times_total")
	if !hasTotalTimes {
		totalTimes, hasTotalTimes = intField(details, "times")
	}
	sanityCost, hasSanityCost := intField(details, "sanity_cost")
	finishedFlag, hasFinishedFlag := boolField(details, "finished")
	if hasFinishedTimes {
		data["timesFinished"] = finishedTimes
	}
	if hasTotalTimes {
		data["timesTotal"] = totalTimes
	}
	if hasSanityCost {
		data["sanityCost"] = sanityCost
	}
	if hasFinishedFlag {
		data["finished"] = finishedFlag
	}
	if hasFinishedFlag && finishedFlag {
		if hasFinishedTimes {
			rec.Summary = fmt.Sprintf("作战完成（共 %d 次）", finishedTimes)
		} else {
			rec.Summary = "作战完成"
		}
		return
	}
	parts := make([]string, 0, 2)
	if hasFinishedTimes && hasTotalTimes {
		parts = append(parts, fmt.Sprintf("已完成 %d/%d 次", finishedTimes, totalTimes))
	} else if hasFinishedTimes {
		parts = append(parts, fmt.Sprintf("已完成 %d 次", finishedTimes))
	}
	if hasSanityCost {
		parts = append(parts, fmt.Sprintf("理智消耗 %d", sanityCost))
	}
	if len(parts) > 0 {
		rec.Summary = "作战进度：" + strings.Join(parts, "，")
		return
	}
	rec.Summary = "作战进度更新"
}

func formatSanityBeforeStage(rec *logging.Record, data map[string]any, details map[string]any) {
	rec.Level = "info"
	rec.Visibility = logging.VisibilityUser
	rec.Kind = "milestone"
	rec.Tone = logging.ToneInfo
	current, hasCurrent := intField(details, "current_sanity")
	maxSanity, hasMax := intField(details, "max_sanity")
	if hasCurrent {
		data["currentSanity"] = current
	}
	if hasMax {
		data["maxSanity"] = maxSanity
	}
	if hasCurrent && hasMax {
		rec.Summary = fmt.Sprintf("当前理智：%d/%d", current, maxSanity)
		return
	}
	if hasCurrent {
		rec.Summary = fmt.Sprintf("当前理智：%d", current)
		return
	}
	rec.Summary = "已获取当前理智"
}
