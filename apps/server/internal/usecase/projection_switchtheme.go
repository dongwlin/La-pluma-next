package usecase

import (
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
)

type switchThemeProjector struct {
	observed      bool
	status        string
	themes        []string
	currentAction *string
	skipped       bool
	notFound      []string
}

func newSwitchThemeProjector(params map[string]any) *switchThemeProjector {
	projector := &switchThemeProjector{status: "running", notFound: []string{}}
	if raw, ok := params["themes"].([]any); ok {
		for _, item := range raw {
			text, ok := item.(string)
			if ok && strings.TrimSpace(text) != "" {
				projector.themes = append(projector.themes, strings.TrimSpace(text))
			}
		}
	}
	return projector
}

func (p *switchThemeProjector) apply(event CoreEvent) bool {
	switch event.Type {
	case "TaskChainStart":
		p.observed = true
		p.status = "running"
		return true
	case "TaskChainCompleted":
		p.observed = true
		if p.status == "running" {
			p.status = "succeeded"
		}
		return true
	case "TaskChainError", "TaskChainStopped":
		p.observed = true
		if p.status == "running" {
			p.status = "failed"
		}
		return true
	case "SubTaskStart", "SubTaskCompleted":
		details := parseDetails(event.Details)
		task, ok := stringField(details, "task")
		if !ok || !strings.HasPrefix(task, "SwitchTheme") {
			return false
		}
		p.observed = true
		if event.Type == "SubTaskStart" {
			p.currentAction = &task
		}
		return true
	case "SubTaskExtraInfo":
		details := parseDetails(event.Details)
		if details == nil {
			return false
		}
		switch event.What {
		case "SwitchThemeSkipped":
			p.observed = true
			p.skipped = true
			p.status = "skipped"
			return true
		case "SwitchThemeNotFound":
			theme, _ := stringField(details, "theme")
			p.observed = true
			p.status = "not_found"
			if theme != "" {
				for _, existing := range p.notFound {
					if existing == theme {
						return true
					}
				}
				p.notFound = append(p.notFound, theme)
			}
			return true
		}
	}
	return false
}

func (p *switchThemeProjector) finalize(state run.StepState, _ *run.ErrorInfo) {
	if !p.observed {
		return
	}
	if state == run.StepSucceeded {
		if p.status == "" || p.status == "running" {
			p.status = "succeeded"
		}
		return
	}
	if state == run.StepStopped {
		if p.status == "running" {
			p.status = "stopped"
		}
		return
	}
	if state == run.StepFailed || state == run.StepUnknown {
		if p.status == "running" || p.status == "" {
			p.status = "failed"
		}
	}
}

func (p *switchThemeProjector) snapshot() *run.SwitchThemeProgress {
	themes := append([]string{}, p.themes...)
	if themes == nil {
		themes = []string{}
	}
	notFound := append([]string{}, p.notFound...)
	if notFound == nil {
		notFound = []string{}
	}
	status := p.status
	if status == "" {
		status = "running"
	}
	return &run.SwitchThemeProgress{
		Observed: p.observed, Status: status, Themes: themes,
		CurrentAction: cloneStringPtr(p.currentAction), Skipped: p.skipped, NotFound: notFound,
	}
}

func (p *switchThemeProjector) data() any {
	return p.snapshot()
}
