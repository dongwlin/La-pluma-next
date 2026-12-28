package usecase

import (
	"encoding/json"
	"strings"
)

func (p *recognitionProjector) apply(event CoreEvent, what string) bool {
	if event.Type != "SubTaskExtraInfo" || event.What != what {
		return false
	}
	details := parseDetails(event.Details)
	if details == nil {
		return false
	}
	done, _ := boolField(details, "done")
	switch what {
	case "DepotInfo":
		counts := parseDepotCounts(details["data"])
		if len(counts) > 0 {
			p.counts = counts
			p.itemCount = len(counts)
		}
		if done {
			p.done = true
			p.capturedAtMs = event.AtMs
			p.rawDetails = details
		}
		return true
	case "OperBoxInfo":
		owned := rawObjectArray(details["own_opers"])
		allOpers := rawObjectArray(details["all_opers"])
		if len(owned) > 0 || done {
			p.owned = owned
			p.allOpers = allOpers
			p.operCount = len(owned)
			p.operTotal = len(allOpers)
			if p.operTotal == 0 {
				p.operTotal = len(owned)
			}
			if done {
				p.recognition = "complete"
				if len(allOpers) == 0 {
					p.recognition = "partial"
				}
			} else {
				p.recognition = "partial"
			}
		}
		if done {
			p.done = true
			p.capturedAtMs = event.AtMs
			p.rawDetails = details
		}
		return true
	}
	return false
}

func parseDepotCounts(value any) map[string]int {
	counts := map[string]int{}
	switch typed := value.(type) {
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return counts
		}
		var raw map[string]any
		if err := json.Unmarshal([]byte(text), &raw); err != nil {
			return counts
		}
		for id, item := range raw {
			if quantity, ok := intValue(item); ok && quantity >= 0 {
				counts[id] = quantity
			}
		}
	case map[string]any:
		for id, item := range typed {
			if quantity, ok := intValue(item); ok && quantity >= 0 {
				counts[id] = quantity
			}
		}
	}
	return counts
}

func (p *recognitionProjector) progress() any {
	if p.kind == "depot" {
		return map[string]any{"kind": "depot", "done": p.done, "itemCount": p.itemCount}
	}
	recognition := p.recognition
	if recognition == "" {
		recognition = "missing"
	}
	return map[string]any{
		"kind": "operbox", "done": p.done, "operCount": p.operCount,
		"operTotal": p.operTotal, "recognition": recognition,
	}
}

func (p *recognitionProjector) data() any {
	if p.kind == "depot" {
		counts := p.counts
		if counts == nil {
			counts = map[string]int{}
		}
		return map[string]any{
			"kind": "depot", "done": p.done, "itemCount": p.itemCount, "counts": counts,
		}
	}
	owned := p.owned
	if owned == nil {
		owned = []map[string]any{}
	}
	recognition := p.recognition
	if recognition == "" {
		recognition = "missing"
	}
	return map[string]any{
		"kind": "operbox", "done": p.done, "operCount": p.operCount, "operTotal": p.operTotal,
		"recognition": recognition, "owned": owned,
	}
}

func (p *recognitionProjector) artifact(finishedAt int64) *stepArtifact {
	if !p.done {
		return nil
	}
	capturedAt := p.capturedAtMs
	if capturedAt <= 0 {
		capturedAt = finishedAt
	}
	var payload map[string]any
	if p.kind == "depot" {
		counts := p.counts
		if counts == nil {
			counts = map[string]int{}
		}
		payload = map[string]any{"kind": "depot", "capturedAtMs": capturedAt, "counts": counts}
	} else {
		owned := p.owned
		if owned == nil {
			owned = []map[string]any{}
		}
		allOpers := p.allOpers
		if allOpers == nil {
			allOpers = []map[string]any{}
		}
		payload = map[string]any{
			"kind": "operbox", "capturedAtMs": capturedAt, "owned": owned, "allOpers": allOpers,
		}
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil
	}
	return &stepArtifact{Kind: p.kind, Payload: encoded, CapturedAtMs: capturedAt}
}
