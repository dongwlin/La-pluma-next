package usecase

import (
	"fmt"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

func formatRecruitTagsDetected(rec *logging.Record, data map[string]any, details map[string]any) {
	rec.Level = "info"
	rec.Visibility = logging.VisibilityUser
	rec.Kind = "recruit"
	rec.Tone = logging.ToneDefault
	rec.CardSplit = logging.CardSplitBefore
	tags := stringArrayFromField(details, "tags")
	if tags == nil {
		tags = []string{}
	}
	data["tags"] = tags
	if len(tags) > 0 {
		rec.Summary = "识别到公招标签：" + strings.Join(tags, "、")
		return
	}
	rec.Summary = "识别到公招标签"
}

func formatRecruitPreservedTag(rec *logging.Record, data map[string]any, details map[string]any) {
	rec.Level = "info"
	rec.Visibility = logging.VisibilityUser
	rec.Kind = "recruit"
	rec.Tone = logging.ToneWarn
	tags := stringArrayFromField(details, "tags")
	if len(tags) == 0 {
		if single, ok := stringField(details, "tag"); ok {
			tags = []string{single}
		}
	}
	if len(tags) > 0 {
		data["tags"] = tags
		rec.Summary = "保留公招标签：" + strings.Join(tags, "、")
		return
	}
	rec.Summary = "保留高星公招标签"
}

func formatRecruitResult(rec *logging.Record, data map[string]any, details map[string]any) {
	rec.Level = "info"
	rec.Visibility = logging.VisibilityUser
	rec.Kind = "recruit"
	level, _ := intField(details, "level")
	if level >= 5 {
		rec.Tone = logging.ToneRare
	} else {
		rec.Tone = logging.ToneInfo
	}
	tags := stringArrayFromField(details, "tags")
	if tags == nil {
		tags = []string{}
	}
	operators := extractRecruitOperators(details)
	data["level"] = level
	data["tags"] = tags
	data["operators"] = operators
	summary := "公招结果"
	if level > 0 {
		summary = fmt.Sprintf("公招结果：%d★", level)
	}
	if len(operators) > 0 {
		display := operators
		if len(display) > 5 {
			display = display[:5]
		}
		summary += "（" + strings.Join(display, "、")
		if len(operators) > len(display) {
			summary += fmt.Sprintf(" 等 %d 名", len(operators))
		}
		summary += "）"
	} else if len(tags) > 0 {
		summary += "（" + strings.Join(tags, "、") + "）"
	}
	rec.Summary = summary
}

func extractRecruitOperators(details map[string]any) []string {
	if direct := stringArrayFromField(details, "operators"); len(direct) > 0 {
		return direct
	}
	rawResult, ok := details["result"].([]any)
	if !ok {
		return []string{}
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(rawResult))
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		if _, exists := seen[name]; exists {
			return
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	for _, entry := range rawResult {
		switch typed := entry.(type) {
		case string:
			add(typed)
		case map[string]any:
			if opers, ok := typed["opers"].([]any); ok {
				for _, rawOper := range opers {
					if oper, ok := rawOper.(map[string]any); ok {
						if name, ok := stringField(oper, "name"); ok {
							add(name)
						}
					}
				}
			} else if name, ok := stringField(typed, "name"); ok {
				add(name)
			}
		}
	}
	return out
}

func formatEnterFacility(rec *logging.Record, data map[string]any, details map[string]any) {
	rec.Level = "info"
	rec.Visibility = logging.VisibilityUser
	rec.Kind = "infrast"
	rec.Tone = logging.ToneInfo
	rec.CardSplit = logging.CardSplitBefore
	facility, _ := stringField(details, "facility")
	index, hasIndex := intField(details, "index")
	label := facility
	if mapped, ok := facilityDisplayNames[facility]; ok {
		label = mapped
	}
	if facility != "" {
		data["facility"] = facility
	}
	if hasIndex {
		data["index"] = index
	}
	if label == "" {
		rec.Summary = "进入基建设施"
		return
	}
	if hasIndex {
		rec.Summary = fmt.Sprintf("进入%s #%d", label, index+1)
		return
	}
	rec.Summary = "进入" + label
}

func formatCopilotAction(rec *logging.Record, data map[string]any, details map[string]any) {
	rec.Level = "info"
	rec.Visibility = logging.VisibilityUser
	rec.Kind = "copilot"
	doc, _ := stringField(details, "doc")
	docColor, _ := stringField(details, "doc_color")
	target, _ := stringField(details, "target")
	action, _ := stringField(details, "action")
	rec.Tone = mapDocColorToTone(docColor)
	if doc != "" {
		data["doc"] = doc
	}
	if docColor != "" {
		data["docColor"] = docColor
	}
	if target != "" {
		data["target"] = target
	}
	if action != "" {
		data["action"] = action
	}
	if elapsed, ok := intField(details, "elapsed_time"); ok {
		data["elapsedTime"] = elapsed
	}
	if doc != "" {
		rec.Summary = doc
		return
	}
	parts := make([]string, 0, 2)
	if action != "" {
		parts = append(parts, action)
	}
	if target != "" {
		parts = append(parts, target)
	}
	if len(parts) > 0 {
		rec.Summary = "作业操作：" + strings.Join(parts, " ")
		return
	}
	rec.Summary = "作业操作执行"
}

func mapDocColorToTone(color string) logging.Tone {
	switch strings.ToLower(strings.TrimSpace(color)) {
	case "black", "gray", "grey", "muted":
		return logging.ToneMuted
	case "red", "tomato", "crimson", "error":
		return logging.ToneError
	case "orange", "yellow", "amber", "gold", "warn", "warning":
		return logging.ToneWarn
	case "green", "lime", "emerald", "success":
		return logging.ToneSuccess
	case "blue", "cyan", "teal", "sky", "info":
		return logging.ToneInfo
	case "purple", "violet", "magenta", "rare":
		return logging.ToneRare
	default:
		return logging.ToneDefault
	}
}

func formatDepotInfo(rec *logging.Record, data map[string]any, details map[string]any) {
	done, hasDone := boolField(details, "done")
	counts := parseDepotCounts(details["data"])
	data["itemCount"] = len(counts)
	data["done"] = done
	if hasDone && !done {
		rec.Level = "debug"
		rec.Visibility = logging.VisibilityDebug
		rec.Kind = "raw"
		rec.Tone = logging.ToneMuted
		if len(counts) > 0 {
			rec.Summary = fmt.Sprintf("正在同步仓库数据（已识别 %d 项）", len(counts))
			return
		}
		rec.Summary = "正在同步仓库数据"
		return
	}
	rec.Level = "info"
	rec.Visibility = logging.VisibilityUser
	rec.Kind = "milestone"
	rec.Tone = logging.ToneSuccess
	if len(counts) > 0 {
		rec.Summary = fmt.Sprintf("已同步仓库数据（共 %d 项）", len(counts))
		return
	}
	rec.Summary = "已同步仓库数据"
}

func formatOperBoxInfo(rec *logging.Record, data map[string]any, details map[string]any) {
	done, hasDone := boolField(details, "done")
	owned := rawObjectArray(details["own_opers"])
	allOpers := rawObjectArray(details["all_opers"])
	data["operCount"] = len(owned)
	data["operTotal"] = len(allOpers)
	data["done"] = done
	if hasDone && !done {
		rec.Level = "debug"
		rec.Visibility = logging.VisibilityDebug
		rec.Kind = "raw"
		rec.Tone = logging.ToneMuted
		if len(owned) > 0 {
			rec.Summary = fmt.Sprintf("正在同步干员数据（已识别 %d 名）", len(owned))
			return
		}
		rec.Summary = "正在同步干员数据"
		return
	}
	rec.Level = "info"
	rec.Visibility = logging.VisibilityUser
	rec.Kind = "milestone"
	rec.Tone = logging.ToneSuccess
	if len(owned) > 0 {
		rec.Summary = fmt.Sprintf("已同步干员数据（共 %d 名）", len(owned))
		return
	}
	rec.Summary = "已同步干员数据"
}

func isRoguelikeLogWhat(what string) bool {
	switch what {
	case "StageInfo", "StageInfoError", "RoguelikeCombatEnd",
		"RoguelikeEvent", "RoguelikeEventSelected", "RoguelikeSettlement",
		"RoguelikeInvestment", "RoguelikeInvestmentReachLimit", "RoguelikeInvestmentReachFull",
		"ReclamationEvent":
		return true
	}
	return isBlackFlowEvent(what)
}

func formatRoguelikeEvent(rec *logging.Record, data map[string]any, what string, details map[string]any) {
	rec.Level = "info"
	rec.Visibility = logging.VisibilityUser
	rec.Kind = "roguelike"
	rec.Tone = logging.ToneInfo
	switch what {
	case "StageInfo":
		name := nameOrEmpty(details)
		if name != "" {
			data["name"] = name
			rec.Summary = "进入关卡：" + name
		} else {
			rec.Summary = "进入肉鸽关卡"
		}
	case "StageInfoError":
		rec.Level = "warn"
		rec.Tone = logging.ToneWarn
		rec.Summary = "关卡信息识别异常"
	case "RoguelikeCombatEnd":
		rec.Summary = "肉鸽作战结束"
	case "RoguelikeEvent":
		name := nameOrEmpty(details)
		if name != "" {
			data["name"] = name
			rec.Summary = "肉鸽事件：" + name
		} else {
			rec.Summary = "肉鸽事件"
		}
	case "RoguelikeEventSelected":
		name := nameOrEmpty(details)
		option := firstNonEmptyString(details, "option_text")
		if name != "" {
			data["name"] = name
		}
		if option != "" {
			data["option"] = option
		}
		if name != "" && option != "" {
			rec.Summary = fmt.Sprintf("肉鸽事件选择：%s → %s", name, option)
		} else if name != "" {
			rec.Summary = "肉鸽事件选择：" + name
		} else {
			rec.Summary = "已选择肉鸽事件选项"
		}
	case "RoguelikeSettlement":
		floor, hasFloor := intField(details, "floor")
		score, hasScore := intField(details, "score")
		gamePass, hasPass := boolField(details, "game_pass")
		if hasFloor {
			data["floor"] = floor
		}
		if hasScore {
			data["score"] = score
		}
		if hasPass {
			data["gamePass"] = gamePass
			if gamePass {
				rec.Tone = logging.ToneSuccess
			}
		}
		parts := make([]string, 0, 3)
		if hasPass {
			if gamePass {
				parts = append(parts, "通关")
			} else {
				parts = append(parts, "未通关")
			}
		}
		if hasFloor {
			parts = append(parts, fmt.Sprintf("%d层", floor))
		}
		if hasScore {
			parts = append(parts, fmt.Sprintf("得分 %d", score))
		}
		if len(parts) > 0 {
			rec.Summary = "肉鸽结算：" + strings.Join(parts, " · ")
		} else {
			rec.Summary = "肉鸽结算完成"
		}
	case "RoguelikeInvestment":
		count, hasCount := intField(details, "count")
		deposit, hasDeposit := intField(details, "deposit")
		if hasCount {
			data["count"] = count
		}
		if hasDeposit {
			data["deposit"] = deposit
		}
		if hasCount && hasDeposit {
			rec.Summary = fmt.Sprintf("肉鸽投资：%d（存款 %d）", count, deposit)
		} else if hasCount {
			rec.Summary = fmt.Sprintf("肉鸽投资：%d", count)
		} else {
			rec.Summary = "肉鸽投资完成"
		}
	case "RoguelikeInvestmentReachLimit":
		rec.Tone = logging.ToneWarn
		rec.Summary = "肉鸽投资已达本轮上限"
	case "RoguelikeInvestmentReachFull":
		rec.Tone = logging.ToneSuccess
		rec.Summary = "肉鸽投资存款已满"
	case "ReclamationEvent":
		name := nameOrEmpty(details)
		if name != "" {
			data["name"] = name
			rec.Summary = "生息演算事件：" + name
		} else {
			rec.Summary = "生息演算事件"
		}
	case "BlackFlowRoutingWarning":
		rec.Level = "warn"
		rec.Tone = logging.ToneWarn
		code := firstNonEmptyString(details, "code")
		msg := firstNonEmptyString(details, "message")
		if code != "" {
			data["code"] = code
		}
		if msg != "" {
			data["message"] = msg
			rec.Summary = "肉鸽路径警告：" + msg
		} else if code != "" {
			rec.Summary = "肉鸽路径警告：" + code
		} else {
			rec.Summary = "肉鸽路径警告"
		}
	default:
		if floor, ok := intField(details, "floor"); ok {
			data["floor"] = floor
		}
		if name := firstNonEmptyString(details, "node_name", "event_name", "outcome", "profile"); name != "" {
			data["name"] = name
			rec.Summary = fmt.Sprintf("肉鸽节点（%s）：%s", what, name)
		} else {
			rec.Summary = "肉鸽状态：" + what
		}
	}
}

func formatConnectionInfo(rec *logging.Record, data map[string]any, event CoreEvent, details map[string]any) {
	rec.Visibility = logging.VisibilityUser
	rec.Kind = "connection"
	rec.SubTask = event.What
	if event.What != "" {
		data["what"] = event.What
	}
	switch event.What {
	case "Connected":
		rec.Level = "info"
		rec.Tone = logging.ToneSuccess
		rec.Summary = "设备已连接"
	case "ConnectFailed":
		rec.Level = "error"
		rec.Tone = logging.ToneError
		rec.Summary = "设备连接失败"
		rec.Raw = rawDetailForEvent(event)
	case "Reconnecting":
		rec.Level = "warn"
		rec.Tone = logging.ToneWarn
		rec.Summary = "正在重连设备"
		rec.Raw = rawDetailForEvent(event)
	case "Reconnected":
		rec.Level = "info"
		rec.Tone = logging.ToneSuccess
		rec.Summary = "设备已重连"
	case "Disconnect":
		rec.Level = "warn"
		rec.Tone = logging.ToneWarn
		rec.Summary = "设备连接已断开"
		rec.Raw = rawDetailForEvent(event)
	case "UnsupportedResolution":
		rec.Level = "error"
		rec.Tone = logging.ToneError
		rec.Summary = "不支持的设备分辨率"
		rec.Raw = rawDetailForEvent(event)
	case "ScreencapFailed":
		rec.Level = "warn"
		rec.Tone = logging.ToneWarn
		rec.Summary = "设备截图失败"
		rec.Raw = rawDetailForEvent(event)
	case "ResolutionGot":
		rec.Level = "info"
		rec.Tone = logging.ToneInfo
		width, hasW := intField(details, "width")
		height, hasH := intField(details, "height")
		if hasW && hasH {
			data["width"] = width
			data["height"] = height
			rec.Summary = fmt.Sprintf("已获取设备分辨率：%d×%d", width, height)
		} else {
			rec.Summary = "已获取设备分辨率"
		}
	case "UUIDGot", "UuidGot":
		rec.Level = "debug"
		rec.Visibility = logging.VisibilityDebug
		rec.Kind = "raw"
		rec.Tone = logging.ToneMuted
		rec.Summary = "已获取设备标识"
	default:
		rec.Level = "debug"
		rec.Visibility = logging.VisibilityDebug
		rec.Kind = "raw"
		rec.Tone = logging.ToneMuted
		if event.What != "" {
			rec.Summary = "连接诊断：" + event.What
		} else {
			rec.Summary = "连接诊断更新"
		}
		rec.Raw = rawDetailForEvent(event)
	}
}
