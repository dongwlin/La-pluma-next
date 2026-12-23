package usecase

import (
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
)

var operProgressResults = []string{"Success", "Failed", "Skipped"}

var operProgressResultDetails = []string{
	"Completed", "AlreadySatisfied", "ResourceInsufficient", "OperatorNotFound",
	"PrerequisiteNotMet", "ChipNotCraftable", "FormulaLocked", "Unsupported",
	"RecognitionFailed", "TrainingRoomBusy", "PrerequisiteTraining", "Interrupt",
}

type operProgressProjector struct {
	observed bool
	details  []run.OperProgressDetail
	summary  *run.OperProgressSummary
}

func newOperProgressProjector() *operProgressProjector {
	return &operProgressProjector{details: []run.OperProgressDetail{}}
}

func (p *operProgressProjector) apply(event CoreEvent) bool {
	if event.Type != "SubTaskExtraInfo" {
		return false
	}
	details := parseDetails(event.Details)
	if details == nil {
		return false
	}
	at := isoAt(event.AtMs)
	switch event.What {
	case "OperProgressDetail":
		entry := run.OperProgressDetail{
			At: at, Role: stringValueOf(details, "role"), Name: stringValueOf(details, "name"),
			Result:       enumStringValue(details["result"], operProgressResults),
			ResultDetail: enumStringValue(details["result_detail"], operProgressResultDetails),
			Elite:        intPtrFromField(details, "elite"), SkillLevel: intPtrFromField(details, "skill_level"),
			SkillMastery: intSliceField(details, "skill_mastery"),
		}
		if entry.Role == "" && entry.Name == "" {
			return false
		}
		p.details = append(p.details, entry)
		if len(p.details) > 100 {
			p.details = p.details[len(p.details)-100:]
		}
		p.observed = true
		return true
	case "OperProgressSummary":
		finished := make([]run.OperProgressPlan, 0)
		if raw, ok := details["finished"].([]any); ok {
			for _, item := range raw {
				record, ok := item.(map[string]any)
				if !ok {
					continue
				}
				plan := run.OperProgressPlan{
					Role: stringValueOf(record, "role"), Name: stringValueOf(record, "name"),
					Elite: intPtrFromField(record, "elite"), SkillLevel: intPtrFromField(record, "skill_level"),
					SkillMastery: intSliceField(record, "skill_mastery"),
				}
				if plan.Name != "" || plan.Role != "" {
					finished = append(finished, plan)
				}
			}
		}
		summary := &run.OperProgressSummary{
			At: at, Finished: finished,
			Success: intFieldDefault(details, "success"),
			Failed:  intFieldDefault(details, "failed"),
			Skipped: intFieldDefault(details, "skipped"),
		}
		p.summary = summary
		p.observed = true
		return true
	}
	return false
}

func (p *operProgressProjector) snapshot() *run.OperProgress {
	details := append([]run.OperProgressDetail{}, p.details...)
	if details == nil {
		details = []run.OperProgressDetail{}
	}
	progress := &run.OperProgress{Observed: p.observed, Details: details}
	if p.summary != nil {
		copied := *p.summary
		copied.Finished = append([]run.OperProgressPlan{}, p.summary.Finished...)
		if copied.Finished == nil {
			copied.Finished = []run.OperProgressPlan{}
		}
		progress.Summary = &copied
	}
	return progress
}

func (p *operProgressProjector) finalize() {}

func (p *operProgressProjector) data() any {
	return p.snapshot()
}

func stringValueOf(fields map[string]any, key string) string {
	text, _ := stringField(fields, key)
	if text != "" {
		return text
	}
	raw, ok := fields[key]
	if !ok || raw == nil {
		return ""
	}
	return strings.TrimSpace(toStringScalar(raw))
}

func toStringScalar(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return formatFloat(typed)
	case int:
		return formatInt(typed)
	case int64:
		return formatInt(int(typed))
	default:
		return ""
	}
}

func formatFloat(value float64) string {
	if value == float64(int(value)) {
		return formatInt(int(value))
	}
	return ""
}

func enumStringValue(value any, names []string) string {
	if value == nil {
		return ""
	}
	switch typed := value.(type) {
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return ""
		}
		if n, ok := coerceIndex(text); ok && n >= 0 && n < len(names) {
			return names[n]
		}
		return text
	default:
		if n, ok := intValue(value); ok && n >= 0 && n < len(names) {
			return names[n]
		}
	}
	return ""
}

func coerceIndex(text string) (int, bool) {
	n := 0
	for _, ch := range text {
		if ch < '0' || ch > '9' {
			return 0, false
		}
		n = n*10 + int(ch-'0')
	}
	return n, len(text) > 0
}

func intSliceField(fields map[string]any, key string) []int {
	raw, exists := fields[key]
	if !exists || raw == nil {
		return nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]int, 0, len(list))
	for _, item := range list {
		n, ok := intValue(item)
		if !ok {
			return nil
		}
		out = append(out, n)
	}
	return out
}
