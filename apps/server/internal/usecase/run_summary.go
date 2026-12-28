package usecase

import (
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
)

func buildTerminalResult(snapshot RunInputSnapshot, steps []run.Step, completion run.Completion, target run.State, info *run.ErrorInfo, startedAt *int64, finishedAt int64) run.Result {
	summary := buildRunSummary(snapshot, steps, target, info, startedAt, finishedAt)
	result := run.Result{
		Completion: completion,
		Steps:      buildStepResults(steps),
		Summary:    summary,
	}
	if snapshot.PlanID != "" && len(snapshot.Profiles) > 0 {
		result.Message = chainResultMessage(target, summary.FailedProfiles, info)
	}
	return result
}

func buildRunSummary(snapshot RunInputSnapshot, steps []run.Step, target run.State, info *run.ErrorInfo, startedAt *int64, finishedAt int64) run.Summary {
	counts := run.Summarize(steps)
	execution := summarizeSteps(steps)
	execution.DurationMs = terminalDuration(steps, startedAt, finishedAt)
	summary := run.Summary{
		Total: counts.Total, Succeeded: counts.Succeeded, Failed: counts.Failed,
		Skipped: counts.Skipped, StoppedCount: counts.StoppedCount, Unknown: counts.Unknown,
		ExecutionSummary: execution,
	}
	if snapshot.PlanID == "" || len(snapshot.Profiles) == 0 {
		return summary
	}
	summary.PlanID = snapshot.PlanID
	summary.PlanName = snapshot.PlanName
	summary.Stopped = target == run.StateStopped
	profiles := make([]run.ChainProfileSummary, 0, len(snapshot.Profiles))
	succeededProfiles := 0
	failedProfiles := 0
	pendingProfiles := 0
	for _, profileItem := range snapshot.Profiles {
		profileSteps := stepsForProfile(snapshot, steps, profileItem.ProfileID)
		status, message := chainProfileStatus(profileSteps, target)
		var profileSummary *run.ExecutionSummary
		if status != "pending" {
			built := summarizeSteps(profileSteps)
			built.DurationMs = terminalDuration(profileSteps, nil, finishedAt)
			profileSummary = &built
		}
		switch status {
		case "succeeded":
			succeededProfiles++
		case "failed":
			failedProfiles++
		case "pending":
			pendingProfiles++
		}
		profiles = append(profiles, run.ChainProfileSummary{
			ProfileID: profileItem.ProfileID, ProfileName: profileItem.ProfileName,
			Status: status, Message: message, Summary: profileSummary,
		})
	}
	summary.TotalProfiles = len(profiles)
	summary.SucceededProfiles = succeededProfiles
	summary.FailedProfiles = failedProfiles
	summary.PendingProfiles = pendingProfiles
	summary.Profiles = profiles
	return summary
}

func buildStepResults(steps []run.Step) []run.StepResult {
	results := make([]run.StepResult, 0, len(steps))
	for _, step := range steps {
		stepResult := run.StepResult{
			Index: step.Index, State: step.State, Type: step.Type, Required: step.Required,
			Data: step.Data, Error: step.Error, Reason: step.Reason, SourceTaskKey: step.SourceTaskKey,
			Smart: step.Smart, Pinned: step.Pinned, TrainingOperators: step.TrainingOperators,
		}
		if step.StartedAtMs != nil {
			text := isoMillis(*step.StartedAtMs)
			stepResult.StartedAt = &text
		}
		if step.FinishedAtMs != nil {
			text := isoMillis(*step.FinishedAtMs)
			stepResult.FinishedAt = &text
		}
		results = append(results, stepResult)
	}
	return results
}

func summarizeSteps(steps []run.Step) run.ExecutionSummary {
	counts := run.Summarize(steps)
	summary := run.ExecutionSummary{
		SuccessCount: counts.Succeeded,
		FailedCount:  counts.Failed,
		SkippedCount: counts.Skipped + counts.StoppedCount,
		Summaries:    make([]run.TaskDetailSummary, 0),
		Reports:      make([]run.ReportSummary, 0),
		Actions:      make([]run.ActionSummary, 0, len(steps)),
		Errors:       make([]run.ErrorSummary, 0),
		Warnings:     make([]string, 0),
		TaskResults:  make([]run.TaskResultSummary, 0, len(steps)),
	}
	for _, step := range steps {
		task := stepDisplayName(step)
		taskID := stepTaskID(step)
		summary.TaskResults = append(summary.TaskResults, run.TaskResultSummary{
			TaskID: taskID, Task: task, Status: stepResultStatus(step.State),
		})
		data := parseStepData(step.Data)
		params := parseNormalizedParams(step.Params)
		errorMessage := ""
		if step.Error != nil {
			errorMessage = strings.TrimSpace(step.Error.Message)
		}
		message, actionFields := describeStepResult(task, strings.ToLower(step.Type), step.State, data, params, errorMessage)
		action := run.ActionSummary{
			Index: step.Index, TaskID: taskID, Task: task,
			Action: strings.ToLower(step.Type), Status: actionStatusForStep(step.State), Message: message,
		}
		actionFields(&action)
		summary.Actions = append(summary.Actions, action)
		if step.State == run.StepFailed || step.State == run.StepUnknown {
			errorText := errorMessage
			if errorText == "" {
				errorText = "执行失败"
			}
			summary.Errors = append(summary.Errors, run.ErrorSummary{Task: task, Error: errorText})
		}
		if strings.EqualFold(step.Type, "Fight") {
			if detail, ok := buildFightDetail(task, data, params); ok {
				summary.Summaries = append(summary.Summaries, detail)
			}
		}
	}
	return summary
}
