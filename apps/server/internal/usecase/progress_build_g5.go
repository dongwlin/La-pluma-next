package usecase

import (
	"encoding/json"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
)

func buildOperProgress(steps []run.Step) *run.OperProgress {
	var selected *run.Step
	for index := range steps {
		if steps[index].Type != "OperProgress" {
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
	progress := run.OperProgress{Details: []run.OperProgressDetail{}}
	if len(selected.Progress) > 0 {
		_ = json.Unmarshal(selected.Progress, &progress)
	}
	if progress.Details == nil {
		progress.Details = []run.OperProgressDetail{}
	}
	if progress.Summary != nil && progress.Summary.Finished == nil {
		progress.Summary.Finished = []run.OperProgressPlan{}
	}
	return &progress
}

func buildSwitchThemeProgress(steps []run.Step) *run.SwitchThemeProgress {
	var selected *run.Step
	for index := range steps {
		if steps[index].Type != "SwitchTheme" {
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
	progress := run.SwitchThemeProgress{Status: "running", Themes: []string{}, NotFound: []string{}}
	if len(selected.Progress) > 0 {
		_ = json.Unmarshal(selected.Progress, &progress)
	}
	if progress.Status == "" {
		progress.Status = "running"
	}
	if progress.Themes == nil {
		progress.Themes = []string{}
	}
	if len(progress.Themes) == 0 {
		params := parseNormalizedParams(selected.Params)
		if raw, ok := params["themes"].([]any); ok {
			for _, item := range raw {
				if text, ok := item.(string); ok && text != "" {
					progress.Themes = append(progress.Themes, text)
				}
			}
		}
	}
	if progress.NotFound == nil {
		progress.NotFound = []string{}
	}
	return &progress
}
