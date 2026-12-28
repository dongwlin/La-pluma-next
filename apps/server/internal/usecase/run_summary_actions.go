package usecase

import (
	"encoding/json"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
)

func noop(*run.ActionSummary) {}

func describeStepResult(task, actionType string, state run.StepState, data, params map[string]any, errorMessage string) (string, func(*run.ActionSummary)) {
	noop := func(*run.ActionSummary) {}
	switch state {
	case run.StepFailed, run.StepUnknown:
		message := errorMessage
		if message == "" {
			message = task + "执行失败"
		}
		return message, func(action *run.ActionSummary) {
			if observed, ok := boolValue(data, "observed"); ok {
				action.Observed = &observed
			}
		}
	case run.StepSkipped:
		return task + "已跳过", noop
	case run.StepStopped:
		return task + "已终止", noop
	case run.StepSucceeded:
		return describeSuccessfulStep(task, actionType, data, params)
	default:
		return task + "未完成", noop
	}
}

func describeSuccessfulStep(task, actionType string, data, params map[string]any) (string, func(*run.ActionSummary)) {
	switch actionType {
	case "fight":
		stage := stringValueOf(data, "stage")
		if stage == "" {
			stage = stringValueOf(params, "stage")
		}
		times := intValueOf(data, "times")
		if times == 0 {
			times = intValueOf(data, "battles")
		}
		if times == 0 {
			times = intValueOf(params, "times")
		}
		drops := readDrops(data)
		if len(drops) == 0 {
			drops = readDrops(params)
		}
		dropCount := len(drops)
		dropsText := formatDrops(drops)
		sanityAfter, hasAfter := intLookup(data, "sanityAfter")
		sanityBefore, hasBefore := intLookup(data, "sanityBeforeStage")
		sanityDepleted := (hasAfter && sanityAfter == 0) || (hasBefore && sanityBefore == 0 && times == 0)
		details := make([]string, 0, 3)
		if times > 0 {
			label := stage
			if label == "" {
				label = "当前关卡"
			}
			details = append(details, label+" × "+itoa(times))
		} else if stage != "" {
			details = append(details, stage)
		}
		if dropCount > 0 {
			details = append(details, "获得 "+itoa(dropCount)+" 种掉落")
		}
		if sanityDepleted {
			details = append(details, "理智已耗尽")
		}
		message := "理智作战已完成"
		if len(details) > 0 {
			message = "作战完成：" + strings.Join(details, "；")
		}
		return message, func(action *run.ActionSummary) {
			action.Stage = stage
			action.Times = times
			action.DropCount = dropCount
			action.Drops = dropsText
			action.SanityDepleted = sanityDepleted
		}
	case "depot":
		itemCount := intValueOf(data, "itemCount")
		done, _ := boolValue(data, "done")
		message := task + "完成，但未获取到仓库数据"
		if itemCount > 0 {
			message = task + "完成，共 " + itoa(itemCount) + " 项"
		} else if done {
			message = task + "完成"
		}
		return message, noop
	case "operbox":
		operCount := intValueOf(data, "operCount")
		done, _ := boolValue(data, "done")
		message := task + "完成，但未获取到干员数据"
		if operCount > 0 {
			message = task + "完成，共 " + itoa(operCount) + " 名干员"
		} else if done {
			message = task + "完成"
		}
		return message, noop
	case "infrast":
		facilities := stringList(params["facility"])
		if len(facilities) == 0 {
			return task + "完成", noop
		}
		return task + "完成，处理 " + itoa(len(facilities)) + " 类设施", func(action *run.ActionSummary) {
			action.ConfiguredFacilities = facilities
		}
	case "operprogress":
		observed, _ := boolValue(data, "observed")
		summaryMap, _ := data["summary"].(map[string]any)
		successCount := intValueOf(summaryMap, "success")
		failedCount := intValueOf(summaryMap, "failed")
		skippedCount := intValueOf(summaryMap, "skipped")
		parts := make([]string, 0, 3)
		if successCount > 0 {
			parts = append(parts, "成功 "+itoa(successCount)+" 项")
		}
		if failedCount > 0 {
			parts = append(parts, "失败 "+itoa(failedCount)+" 项")
		}
		if skippedCount > 0 {
			parts = append(parts, "跳过 "+itoa(skippedCount)+" 项")
		}
		message := task + "完成"
		if !observed {
			message = task + "流程已完成，游戏结果未确认"
		} else if len(parts) > 0 {
			message = task + "完成：" + strings.Join(parts, "；")
		}
		return message, func(action *run.ActionSummary) {
			action.Observed = &observed
		}
	case "switchtheme":
		observed, _ := boolValue(data, "observed")
		skipped, _ := boolValue(data, "skipped")
		status := stringValueOf(data, "status")
		if status == "skipped" {
			skipped = true
		}
		notFound := stringList(data["notFound"])
		if !observed {
			return task + "流程已完成，游戏结果未确认", func(action *run.ActionSummary) {
				action.Observed = &observed
			}
		}
		if skipped {
			return task + "已跳过", func(action *run.ActionSummary) {
				action.Observed = &observed
			}
		}
		if len(notFound) > 0 {
			return task + "完成，未找到主题：" + strings.Join(notFound, "、"), func(action *run.ActionSummary) {
				action.Observed = &observed
				action.NotFound = notFound
			}
		}
		return task + "完成", func(action *run.ActionSummary) {
			action.Observed = &observed
		}
	default:
		return task + "完成", noop
	}
}

func buildFightDetail(task string, data, params map[string]any) (run.TaskDetailSummary, bool) {
	stage := stringValueOf(data, "stage")
	if stage == "" {
		stage = stringValueOf(params, "stage")
	}
	times := intValueOf(data, "times")
	if times == 0 {
		times = intValueOf(data, "battles")
	}
	if times == 0 {
		times = intValueOf(params, "times")
	}
	dropsText := formatDrops(readDrops(data))
	if stage == "" && dropsText == "" {
		return run.TaskDetailSummary{}, false
	}
	detail := run.TaskDetailSummary{Task: task, Stage: stage, Drops: dropsText}
	if times > 0 {
		detail.Times = itoa(times)
	}
	return detail, true
}

func stepsForProfile(snapshot RunInputSnapshot, steps []run.Step, profileID string) []run.Step {
	out := make([]run.Step, 0, len(steps))
	for index, step := range steps {
		if stepProfileID(snapshot, step, index) == profileID {
			out = append(out, step)
		}
	}
	return out
}

func chainProfileStatus(steps []run.Step, target run.State) (string, string) {
	if len(steps) == 0 {
		if target == run.StateSucceeded {
			return "succeeded", ""
		}
		return "pending", "未执行"
	}
	hasFailed := false
	hasStopped := false
	hasRunning := false
	hasProgress := false
	hasPending := false
	failureMessage := ""
	for _, step := range steps {
		switch step.State {
		case run.StepFailed, run.StepUnknown:
			hasFailed = true
			if failureMessage == "" && step.Error != nil {
				failureMessage = strings.TrimSpace(step.Error.Message)
			}
		case run.StepStopped:
			hasStopped = true
		case run.StepRunning:
			hasRunning = true
		case run.StepSucceeded, run.StepSkipped:
			hasProgress = true
		case run.StepNotStarted:
			hasPending = true
		}
	}
	if hasFailed {
		if failureMessage == "" {
			failureMessage = "执行失败"
		}
		return "failed", failureMessage
	}
	if hasStopped {
		return "stopped", "执行已被终止"
	}
	if hasRunning {
		return "failed", "执行未完成"
	}
	if hasProgress && !hasPending {
		return "succeeded", ""
	}
	if hasProgress && hasPending {
		if target == run.StateFailed || target == run.StateInterrupted {
			return "failed", "执行未完成"
		}
		if target == run.StateStopped {
			return "stopped", "执行已被终止"
		}
		return "succeeded", ""
	}
	return "pending", "未执行"
}

func chainResultMessage(target run.State, failedProfiles int, info *run.ErrorInfo) string {
	if target == run.StateStopped {
		return "执行计划已停止，未开始的配置保持待执行"
	}
	if target == run.StateInterrupted {
		if info != nil && strings.TrimSpace(info.Message) != "" {
			return strings.TrimSpace(info.Message)
		}
		return "执行计划已中断"
	}
	if failedProfiles > 0 {
		return "执行计划完成，" + itoa(failedProfiles) + " 个配置失败"
	}
	if target == run.StateFailed {
		if info != nil && strings.TrimSpace(info.Message) != "" {
			return strings.TrimSpace(info.Message)
		}
		return "执行计划未能完成"
	}
	return "执行计划执行完成"
}

func terminalDuration(steps []run.Step, startedAt *int64, finishedAt int64) int64 {
	if startedAt != nil && finishedAt >= *startedAt {
		return finishedAt - *startedAt
	}
	var earliest, latest int64
	for _, step := range steps {
		if step.StartedAtMs != nil && (*step.StartedAtMs < earliest || earliest == 0) {
			earliest = *step.StartedAtMs
		}
		if step.FinishedAtMs != nil && *step.FinishedAtMs > latest {
			latest = *step.FinishedAtMs
		}
	}
	if earliest > 0 && latest >= earliest {
		return latest - earliest
	}
	return 0
}

func stepDisplayName(step run.Step) string {
	if name := strings.TrimSpace(step.Name); name != "" {
		return name
	}
	return step.Type
}

func stepTaskID(step run.Step) string {
	if key := strings.TrimSpace(step.SourceTaskKey); key != "" {
		return key
	}
	return "step-" + itoa(step.Index)
}

func stepResultStatus(state run.StepState) string {
	switch state {
	case run.StepSucceeded:
		return "success"
	case run.StepFailed, run.StepUnknown:
		return "failed"
	case run.StepSkipped:
		return "skipped"
	case run.StepStopped:
		return "stopped"
	case run.StepRunning:
		return "running"
	default:
		return "pending"
	}
}

func actionStatusForStep(state run.StepState) string {
	switch state {
	case run.StepSucceeded:
		return "success"
	case run.StepSkipped:
		return "skipped"
	case run.StepNotStarted, run.StepRunning:
		return "pending"
	default:
		return "failed"
	}
}

func parseStepData(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil
	}
	return payload
}

func intLookup(fields map[string]any, key string) (int, bool) {
	if fields == nil {
		return 0, false
	}
	value, exists := fields[key]
	if !exists || value == nil {
		return 0, false
	}
	number, ok := intValue(value)
	return number, ok
}

func intValueOf(fields map[string]any, key string) int {
	number, _ := intLookup(fields, key)
	return number
}

func boolValue(fields map[string]any, key string) (bool, bool) {
	if fields == nil {
		return false, false
	}
	value, exists := fields[key]
	if !exists || value == nil {
		return false, false
	}
	flag, ok := value.(bool)
	return flag, ok
}

func stringList(value any) []string {
	items, ok := value.([]any)
	if !ok {
		if typed, ok := value.([]string); ok {
			return append([]string(nil), typed...)
		}
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		text, ok := item.(string)
		if !ok {
			continue
		}
		text = strings.TrimSpace(text)
		if text != "" {
			out = append(out, text)
		}
	}
	return out
}

type dropSummary struct {
	name  string
	count int
}

func readDrops(fields map[string]any) []dropSummary {
	if fields == nil {
		return nil
	}
	raw, ok := fields["drops"].([]any)
	if !ok {
		raw, ok = fields["cumulativeDrops"].([]any)
	}
	if !ok {
		return nil
	}
	out := make([]dropSummary, 0, len(raw))
	for _, entry := range raw {
		record, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		name := stringValueOf(record, "name")
		if name == "" {
			name = stringValueOf(record, "itemName")
		}
		count := intValueOf(record, "count")
		if count == 0 {
			count = intValueOf(record, "quantity")
		}
		if name == "" || count <= 0 {
			continue
		}
		out = append(out, dropSummary{name: name, count: count})
	}
	return out
}

func formatDrops(drops []dropSummary) string {
	if len(drops) == 0 {
		return ""
	}
	parts := make([]string, 0, len(drops))
	for _, drop := range drops {
		parts = append(parts, drop.name+" × "+itoa(drop.count))
	}
	return strings.Join(parts, ", ")
}
