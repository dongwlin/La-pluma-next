package usecase

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
)

const notificationFanoutTimeout = 30 * time.Second

func (s *RunService) SetNotifier(notifier NotificationSender) {
	s.notifyMu.Lock()
	s.notifier = notifier
	s.notifyMu.Unlock()
}

func (s *RunService) claimRunNotification(runID string) bool {
	if strings.TrimSpace(runID) == "" {
		return false
	}
	s.notifyMu.Lock()
	defer s.notifyMu.Unlock()
	if s.notifiedRuns == nil {
		s.notifiedRuns = map[string]struct{}{}
	}
	if _, exists := s.notifiedRuns[runID]; exists {
		return false
	}
	s.notifiedRuns[runID] = struct{}{}
	s.notifyOrder = append(s.notifyOrder, runID)
	const maxRememberedRuns = 512
	for len(s.notifyOrder) > maxRememberedRuns {
		oldest := s.notifyOrder[0]
		s.notifyOrder = s.notifyOrder[1:]
		delete(s.notifiedRuns, oldest)
	}
	return true
}

func (s *RunService) notifierPort() NotificationSender {
	s.notifyMu.Lock()
	defer s.notifyMu.Unlock()
	return s.notifier
}

func (s *RunService) dispatchRunNotification(runID string, snapshot RunInputSnapshot, result run.Result, target run.State, info *run.ErrorInfo) {
	message, shouldSend := buildRunNotificationMessage(snapshot, result, target, info)
	if !shouldSend {
		return
	}
	notifier := s.notifierPort()
	if notifier == nil {
		return
	}
	if !s.claimRunNotification(runID) {
		return
	}
	dispatchNotificationAsync(notifier, message)
}

func (s *RunService) dispatchStoredRunNotification(item run.Run, target run.State, info *run.ErrorInfo, now int64) {
	snapshot, _ := parseSnapshot(item.InputJSON)
	result, ok := buildStoredResult(item.InputJSON, item.ProgressJSON, target, info, item.StartedAtMs, now)
	if !ok {
		result = run.Result{Completion: run.CompletionNone, Summary: run.Summary{TotalProfiles: len(snapshot.Profiles)}}
	}
	s.dispatchRunNotification(item.ID, snapshot, result, target, info)
}

func dispatchNotificationAsync(notifier NotificationSender, message NotificationMessage) {
	if notifier == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), notificationFanoutTimeout)
		defer cancel()
		notifier.Send(ctx, message)
	}()
}

func buildRunNotificationMessage(snapshot RunInputSnapshot, result run.Result, target run.State, info *run.ErrorInfo) (NotificationMessage, bool) {
	if target != run.StateSucceeded && target != run.StateFailed && target != run.StateInterrupted {
		return NotificationMessage{}, false
	}
	summary := result.Summary
	isPlan := summary.PlanID != "" || snapshot.PlanID != ""
	titleBase := "任务"
	planName := strings.TrimSpace(summary.PlanName)
	if planName == "" {
		planName = strings.TrimSpace(snapshot.PlanName)
	}
	profileName := strings.TrimSpace(snapshot.ProfileName)
	if isPlan {
		titleBase = "计划"
	} else if len(snapshot.Profiles) > 0 && profileName == "" {
		profileName = strings.TrimSpace(snapshot.Profiles[0].ProfileName)
	}
	hasFailure := summary.Failed > 0 || summary.FailedProfiles > 0 || len(summary.Errors) > 0
	hasSkip := summary.Skipped > 0 || summary.SkippedCount > 0 || result.Completion == run.CompletionPartial
	var title, level string
	switch target {
	case run.StateSucceeded:
		switch {
		case hasFailure:
			title, level = titleBase+"完成（部分失败）", "warning"
		case hasSkip:
			title, level = titleBase+"完成（部分跳过）", "info"
		default:
			title, level = titleBase+"完成", "success"
		}
	case run.StateFailed:
		title, level = titleBase+"失败", "error"
	default:
		title, level = titleBase+"已中断", "error"
	}
	suffix := planName
	if !isPlan {
		suffix = profileName
	}
	if suffix != "" {
		title += " · " + suffix
	}

	var content strings.Builder
	data := map[string]any{}
	if isPlan {
		stateLabel := map[run.State]string{
			run.StateSucceeded: "完成", run.StateFailed: "失败", run.StateInterrupted: "已中断",
		}[target]
		if planName != "" {
			fmt.Fprintf(&content, "计划：%s\n", planName)
		} else {
			content.WriteString("计划：未命名\n")
		}
		content.WriteString("状态：")
		content.WriteString(stateLabel)
		content.WriteString("\n")
		if summary.TotalProfiles > 0 {
			fmt.Fprintf(&content, "执行配置：%d 个（成功 %d，失败 %d，待执行 %d）\n",
				summary.TotalProfiles, summary.SucceededProfiles, summary.FailedProfiles, summary.PendingProfiles)
			data["执行配置数"] = summary.TotalProfiles
			data["成功配置"] = summary.SucceededProfiles
			if summary.FailedProfiles > 0 {
				data["失败配置"] = summary.FailedProfiles
			}
			if summary.PendingProfiles > 0 {
				data["待执行配置"] = summary.PendingProfiles
			}
			lines := make([]string, 0, len(summary.Profiles))
			for _, profileItem := range summary.Profiles {
				statusLabel := profileChainStatusLabel(profileItem.Status)
				line := "• " + profileNameOrFallback(profileItem.ProfileName, profileItem.ProfileID) + "：" + statusLabel
				if strings.TrimSpace(profileItem.Message) != "" {
					line += " - " + strings.TrimSpace(profileItem.Message)
				}
				lines = append(lines, line)
			}
			if len(lines) > 0 {
				content.WriteString("\n执行配置结果\n")
				content.WriteString(strings.Join(lines, "\n"))
				content.WriteString("\n")
			}
		}
	} else {
		taskLabel := profileName
		if taskLabel == "" {
			taskLabel = "自动化任务"
		}
		stateLabel := map[run.State]string{
			run.StateSucceeded: "完成", run.StateFailed: "失败", run.StateInterrupted: "已中断",
		}[target]
		fmt.Fprintf(&content, "任务：%s\n状态：%s\n", taskLabel, stateLabel)
		fmt.Fprintf(&content, "步骤：成功 %d，跳过 %d，失败 %d\n",
			summary.Succeeded, summary.Skipped+summary.StoppedCount, summary.Failed)
	}
	fmt.Fprintf(&content, "耗时：%d 秒\n", summary.DurationMs/1000)
	data["总任务数"] = summary.Total
	data["成功"] = summary.Succeeded
	if skipped := summary.Skipped + summary.StoppedCount; skipped > 0 {
		data["跳过"] = skipped
	}
	if summary.Failed > 0 {
		data["失败"] = summary.Failed
	}
	data["耗时"] = fmt.Sprintf("%d 秒", summary.DurationMs/1000)

	appendRunActions(&content, result, isPlan)
	appendRunFailureDetails(&content, result, info)
	return NotificationMessage{Title: title, Content: strings.TrimSpace(content.String()), Level: level, Data: data}, true
}

func profileChainStatusLabel(status string) string {
	switch status {
	case "succeeded":
		return "完成"
	case "failed":
		return "失败"
	case "stopped":
		return "已停止"
	default:
		return "未执行"
	}
}

func profileNameOrFallback(name, profileID string) string {
	if trimmed := strings.TrimSpace(name); trimmed != "" {
		return trimmed
	}
	if trimmed := strings.TrimSpace(profileID); trimmed != "" {
		return trimmed
	}
	return "未命名配置"
}

func appendRunActions(content *strings.Builder, result run.Result, isPlan bool) {
	actions := result.Summary.Actions
	if isPlan {
		return
	}
	if len(actions) > 10 {
		actions = actions[:10]
	}
	if len(actions) == 0 {
		return
	}
	lines := make([]string, 0, len(actions))
	for _, action := range actions {
		message := strings.TrimSpace(action.Message)
		if message == "" {
			continue
		}
		task := strings.TrimSpace(action.Task)
		if task != "" && !strings.HasPrefix(message, task) {
			message = task + "：" + message
		}
		status := strings.TrimSpace(action.Status)
		switch status {
		case "success":
			message = "✅ " + message
		case "skipped":
			message = "⏭️ " + message
		case "failed":
			message = "❌ " + message
		default:
			message = "• " + message
		}
		lines = append(lines, message)
	}
	if len(lines) > 0 {
		content.WriteString("\n执行结果\n")
		content.WriteString(strings.Join(lines, "\n"))
		content.WriteString("\n")
	}
}

func appendRunFailureDetails(content *strings.Builder, result run.Result, info *run.ErrorInfo) {
	seen := map[string]struct{}{}
	lines := make([]string, 0)
	add := func(line string) {
		line = strings.TrimSpace(line)
		if line == "" {
			return
		}
		if _, exists := seen[line]; exists {
			return
		}
		seen[line] = struct{}{}
		lines = append(lines, line)
	}
	if info != nil {
		if message := strings.TrimSpace(info.Message); message != "" {
			add(message)
		}
	}
	if message := strings.TrimSpace(result.Message); message != "" {
		add(message)
	}
	for _, item := range result.Summary.Errors {
		task := strings.TrimSpace(item.Task)
		message := strings.TrimSpace(item.Error)
		if task != "" && message != "" {
			add("• " + task + "：" + message)
		} else if message != "" {
			add("• " + message)
		}
	}
	if len(lines) == 0 {
		return
	}
	content.WriteString("\n问题\n")
	content.WriteString(strings.Join(lines, "\n"))
	content.WriteString("\n")
}

func buildMaintenanceFailureNotification(job MaintenanceJobView) NotificationMessage {
	component := strings.TrimSpace(job.Kind)
	componentLabel := component
	switch component {
	case "core":
		componentLabel = "MaaCore"
	case "resource":
		componentLabel = "游戏资源"
	}
	triggerLabel := "手动更新"
	if strings.TrimSpace(job.Trigger) == "auto" {
		triggerLabel = "自动更新"
	}
	var content strings.Builder
	fmt.Fprintf(&content, "组件：%s\n触发方式：%s\n", componentLabel, triggerLabel)
	if version := strings.TrimSpace(job.Version); version != "" {
		fmt.Fprintf(&content, "版本：%s\n", version)
	}
	if job.Error != nil {
		fmt.Fprintf(&content, "错误：%s\n", strings.TrimSpace(job.Error.Message))
	} else {
		content.WriteString("错误：更新任务失败\n")
	}
	data := map[string]any{"组件": componentLabel, "触发方式": triggerLabel}
	if job.Error != nil {
		if code := strings.TrimSpace(job.Error.Code); code != "" {
			data["错误码"] = code
		}
		data["错误"] = strings.TrimSpace(job.Error.Message)
	}
	if version := strings.TrimSpace(job.Version); version != "" {
		data["版本"] = version
	}
	return NotificationMessage{
		Title:   "组件更新失败",
		Content: strings.TrimSpace(content.String()),
		Level:   "error",
		Data:    data,
	}
}
