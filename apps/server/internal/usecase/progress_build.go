package usecase

import (
	"encoding/json"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
)

type fightStepProgressView struct {
	Stage        string             `json:"stage"`
	Times        int                `json:"times"`
	Battles      int                `json:"battles"`
	Sanity       *int               `json:"sanity"`
	SanityBefore *int               `json:"sanityBefore"`
	SanityAfter  *int               `json:"sanityAfter"`
	MaxSanity    *int               `json:"maxSanity"`
	Drops        []run.FightDrop    `json:"drops"`
	Observed     *run.FightObserved `json:"observed"`
}

func buildProgress(snapshot RunInputSnapshot, steps []run.Step, state, stopIntent string) run.Progress {
	stepViews := make([]run.StepProgress, 0, len(steps))
	currentStep := 0
	currentType := ""
	for _, step := range steps {
		stepViews = append(stepViews, run.StepProgress{
			Index: step.Index, Type: step.Type, State: step.State, Progress: step.Progress,
		})
		if currentStep == 0 && (step.State == run.StepRunning || step.State == run.StepNotStarted) {
			currentStep = step.Index + 1
			currentType = step.Type
		}
	}
	progress := run.Progress{
		PlanID: snapshot.PlanID, CurrentStep: currentStep, TotalSteps: len(steps),
		CurrentType: currentType, Steps: stepViews,
	}
	if snapshot.PlanID != "" {
		progress.TotalProfiles = len(snapshot.Profiles)
		progress.Profiles = make([]run.ProfileProgress, 0, len(snapshot.Profiles))
		currentProfileIndex := -1
		for index, profileSnapshot := range snapshot.Profiles {
			status := profileProgressStatus(profileSnapshot.ProfileID, snapshot.Steps, steps)
			progress.Profiles = append(progress.Profiles, run.ProfileProgress{
				ProfileID: profileSnapshot.ProfileID, ProfileName: profileSnapshot.ProfileName, Status: status,
			})
			if status == "running" && currentProfileIndex == -1 {
				currentProfileIndex = index
			}
		}
		if currentProfileIndex >= 0 {
			progress.CurrentProfileIndex = &currentProfileIndex
		}
	}
	if state == string(run.StateRunning) && stopIntent != "" {
		progress.StopIntent = stopIntent
	}
	progress.Fight = buildFightProgress(steps)
	progress.Roguelike = buildRoguelikeProgress(steps)
	progress.Reclamation = buildReclamationProgress(steps)
	progress.Copilot = buildCopilotProgress(steps)
	progress.OperProgress = buildOperProgress(steps)
	progress.SwitchTheme = buildSwitchThemeProgress(steps)
	return progress
}

func buildFightProgress(steps []run.Step) *run.FightProgress {
	stages := make([]run.FightStageProgress, 0)
	fightIndices := make([]int, 0)
	totals := run.FightTotals{}
	for index, step := range steps {
		if step.Type != "Fight" {
			continue
		}
		var payload fightStepProgressView
		if len(step.Progress) > 0 {
			_ = json.Unmarshal(step.Progress, &payload)
		}
		if payload.Stage == "" {
			params := parseNormalizedParams(step.Params)
			if params != nil {
				payload.Stage, _ = params["stage"].(string)
				if payload.Times == 0 {
					if times, ok := intValue(params["times"]); ok && times > 0 && times < 2147483647 {
						payload.Times = times
					}
				}
				if medicine, ok := intValue(params["medicine"]); ok && medicine > 0 {
					totals.Medicine += medicine
				}
				if stone, ok := intValue(params["stone"]); ok && stone > 0 {
					totals.Stone += stone
				}
			}
		} else if len(step.Progress) == 0 {
			params := parseNormalizedParams(step.Params)
			if params != nil {
				if medicine, ok := intValue(params["medicine"]); ok && medicine > 0 {
					totals.Medicine += medicine
				}
				if stone, ok := intValue(params["stone"]); ok && stone > 0 {
					totals.Stone += stone
				}
			}
		} else {
			params := parseNormalizedParams(step.Params)
			if params != nil {
				if medicine, ok := intValue(params["medicine"]); ok && medicine > 0 {
					totals.Medicine += medicine
				}
				if stone, ok := intValue(params["stone"]); ok && stone > 0 {
					totals.Stone += stone
				}
			}
		}
		drops := payload.Drops
		if drops == nil {
			drops = []run.FightDrop{}
		}
		battles := payload.Battles
		if battles == 0 && len(step.Progress) > 0 {
			battles = payload.Times
		}
		stage := run.FightStageProgress{
			Stage: payload.Stage, State: step.State, Times: payload.Times, Battles: battles,
			Sanity: cloneIntPtr(payload.Sanity), SanityBefore: cloneIntPtr(payload.SanityBefore),
			SanityAfter: cloneIntPtr(payload.SanityAfter), MaxSanity: cloneIntPtr(payload.MaxSanity),
			Drops: drops, Observed: payload.Observed,
		}
		if stage.Times == 0 && payload.Times > 0 {
			stage.Times = payload.Times
		}
		if step.StartedAtMs != nil && step.FinishedAtMs != nil {
			duration := *step.FinishedAtMs - *step.StartedAtMs
			if duration >= 0 {
				stage.DurationMs = &duration
			}
		}
		stages = append(stages, stage)
		fightIndices = append(fightIndices, index)
		totals.Battles += battles
		if stage.Sanity != nil {
			totals.SanitySpent += *stage.Sanity
		} else if step.State == run.StepSucceeded || step.State == run.StepRunning || step.State == run.StepStopped {
			if step.State != run.StepNotStarted {
				totals.SanityUnknown = true
			}
		}
	}
	if len(stages) == 0 {
		return nil
	}
	currentIndex := len(stages)
	for position, stepIndex := range fightIndices {
		state := steps[stepIndex].State
		if state == run.StepRunning {
			currentIndex = position
			break
		}
		if state == run.StepNotStarted {
			currentIndex = position
			break
		}
	}
	progress := &run.FightProgress{
		CurrentStage: currentIndex + 1, TotalStages: len(stages), Stages: stages, Totals: totals,
	}
	return progress
}

func buildRoguelikeProgress(steps []run.Step) *run.RoguelikeProgress {
	var selected *run.Step
	for index := range steps {
		if steps[index].Type != "Roguelike" {
			continue
		}
		if selected == nil || steps[index].State == run.StepRunning || len(steps[index].Progress) > 0 {
			selected = &steps[index]
			if steps[index].State == run.StepRunning {
				break
			}
		}
	}
	if selected == nil {
		return nil
	}
	progress := run.RoguelikeProgress{
		RecentEvents: []run.RoguelikeEventEntry{}, RecentRuns: []run.RoguelikeRunEntry{},
	}
	if len(selected.Progress) > 0 {
		_ = json.Unmarshal(selected.Progress, &progress)
	}
	if progress.Theme == "" {
		params := parseNormalizedParams(selected.Params)
		progress.Theme, _ = params["theme"].(string)
		if mode, ok := intValue(params["mode"]); ok {
			progress.Mode = &mode
		}
	}
	if progress.RecentEvents == nil {
		progress.RecentEvents = []run.RoguelikeEventEntry{}
	}
	if progress.RecentRuns == nil {
		progress.RecentRuns = []run.RoguelikeRunEntry{}
	}
	return &progress
}

func buildReclamationProgress(steps []run.Step) *run.ReclamationProgress {
	var selected *run.Step
	for index := range steps {
		if steps[index].Type != "Reclamation" {
			continue
		}
		if selected == nil || steps[index].State == run.StepRunning || len(steps[index].Progress) > 0 {
			selected = &steps[index]
			if steps[index].State == run.StepRunning {
				break
			}
		}
	}
	if selected == nil {
		return nil
	}
	progress := run.ReclamationProgress{Events: []run.RoguelikeEventEntry{}}
	if len(selected.Progress) > 0 {
		_ = json.Unmarshal(selected.Progress, &progress)
	}
	if progress.Theme == "" {
		params := parseNormalizedParams(selected.Params)
		progress.Theme, _ = params["theme"].(string)
		if mode, ok := intValue(params["mode"]); ok {
			progress.Mode = &mode
		}
	}
	if progress.Events == nil {
		progress.Events = []run.RoguelikeEventEntry{}
	}
	return &progress
}

func buildCopilotProgress(steps []run.Step) *run.CopilotProgress {
	hasCopilot := false
	items := make([]run.CopilotItemProgress, 0)
	currentItem := -1
	actionCount := 0
	var action, target *string
	for stepIndex := range steps {
		step := &steps[stepIndex]
		switch step.Type {
		case "Copilot", "SSSCopilot", "ParadoxCopilot":
			hasCopilot = true
			var payload run.CopilotProgress
			if len(step.Progress) > 0 {
				_ = json.Unmarshal(step.Progress, &payload)
			}
			offset := len(items)
			for _, item := range payload.Items {
				item.StepIndex = step.Index
				items = append(items, item)
			}
			if step.State == run.StepRunning && payload.CurrentItem != nil {
				index := offset + *payload.CurrentItem
				currentItem = index
			}
			actionCount += payload.ActionCount
			if payload.Action != nil {
				action = payload.Action
			}
			if payload.Target != nil {
				target = payload.Target
			}
		}
	}
	if !hasCopilot {
		return nil
	}
	var currentPtr *int
	if currentItem >= 0 && currentItem < len(items) {
		value := currentItem
		currentPtr = &value
	}
	return &run.CopilotProgress{
		Items: items, CurrentItem: currentPtr, Action: action, Target: target, ActionCount: actionCount,
	}
}

func profileProgressStatus(profileID string, definitions []RunStepSnapshot, steps []run.Step) string {
	total := 0
	hasFailed := false
	hasStopped := false
	hasRunning := false
	hasProgress := false
	hasPending := false
	for index := range steps {
		step := steps[index]
		stepProfile := step.ProfileID
		if stepProfile == "" && index < len(definitions) {
			stepProfile = definitions[index].ProfileID
		}
		if stepProfile == "" && len(definitions) > 0 {
			stepProfile = definitions[0].ProfileID
		}
		if stepProfile != profileID {
			continue
		}
		total++
		switch step.State {
		case run.StepRunning:
			hasRunning = true
		case run.StepFailed, run.StepUnknown:
			hasFailed = true
		case run.StepStopped:
			hasStopped = true
		case run.StepSucceeded, run.StepSkipped:
			hasProgress = true
		case run.StepNotStarted:
			hasPending = true
		}
	}
	if total == 0 {
		return "pending"
	}
	switch {
	case hasStopped:
		return "stopped"
	case hasFailed:
		return "failed"
	case hasRunning:
		return "running"
	case hasProgress && !hasPending:
		return "succeeded"
	case hasProgress:
		return "running"
	default:
		return "pending"
	}
}
