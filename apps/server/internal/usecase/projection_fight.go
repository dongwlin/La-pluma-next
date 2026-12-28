package usecase

import (
	"encoding/json"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
)

type fightProjector struct {
	requestedStage      string
	requestedTimes      int
	medicine            int
	stone               int
	stage               string
	stageDropBattles    int
	maxTimesFinished    int
	pendingBatchSanity  *int
	pendingBatchCounted bool
	sanityTotal         int
	sanityUnknown       bool
	sanityBefore        *int
	sanityAfter         *int
	maxSanity           *int
	observedStageDrops  bool
	observedFightTimes  bool
	observedSanity      bool
	incrementalOrder    []string
	incremental         map[string]run.FightDrop
	cumulative          []run.FightDrop
}

func newFightProjector(params map[string]any) *fightProjector {
	projector := &fightProjector{
		incremental: map[string]run.FightDrop{}, pendingBatchCounted: true,
	}
	if stage, ok := stringField(params, "stage"); ok {
		projector.requestedStage = stage
		projector.stage = stage
	}
	if times, ok := intField(params, "times"); ok && times > 0 && times < 2147483647 {
		projector.requestedTimes = times
	}
	if values, exists := params["medicine"]; exists {
		if value, ok := intValue(values); ok && value > 0 {
			projector.medicine = value
		}
	}
	if values, exists := params["stone"]; exists {
		if value, ok := intValue(values); ok && value > 0 {
			projector.stone = value
		}
	}
	return projector
}

func (p *fightProjector) apply(event CoreEvent) bool {
	if event.Type != "SubTaskExtraInfo" {
		return false
	}
	details := parseDetails(event.Details)
	if details == nil {
		return false
	}
	switch event.What {
	case "StageDrops":
		p.observedStageDrops = true
		if stage, ok := readFightStage(details); ok {
			p.stage = stage
		}
		battles := 1
		if curTimes, ok := intField(details, "cur_times"); ok && curTimes >= 1 {
			battles = curTimes
		}
		p.stageDropBattles += battles
		for _, item := range readFightDrops(details["drops"]) {
			if item.Count <= 0 {
				continue
			}
			existing, ok := p.incremental[item.Name]
			if !ok {
				p.incrementalOrder = append(p.incrementalOrder, item.Name)
			}
			existing.Name = item.Name
			existing.Count += item.Count
			if item.ItemID != "" {
				existing.ItemID = item.ItemID
			}
			p.incremental[item.Name] = existing
		}
		if stats := readFightDrops(details["stats"]); len(stats) > 0 {
			p.cumulative = stats
		}
		p.countPendingBatch()
		return true
	case "FightTimes":
		p.observedFightTimes = true
		if finished, ok := intField(details, "times_finished"); ok && finished > p.maxTimesFinished {
			p.countPendingBatch()
			p.maxTimesFinished = finished
		}
		if flag, ok := boolField(details, "finished"); ok && flag {
			return true
		}
		if cost, ok := intField(details, "sanity_cost"); ok && cost >= 0 {
			p.pendingBatchSanity = &cost
			p.pendingBatchCounted = false
		} else {
			p.pendingBatchSanity = nil
			p.pendingBatchCounted = false
		}
		return true
	case "SanityBeforeStage":
		p.observedSanity = true
		if current, ok := intField(details, "current_sanity"); ok {
			if p.sanityBefore == nil {
				value := current
				p.sanityBefore = &value
			}
			value := current
			p.sanityAfter = &value
		}
		if max, ok := intField(details, "max_sanity"); ok {
			value := max
			p.maxSanity = &value
		}
		return true
	}
	return false
}

func (p *fightProjector) countPendingBatch() {
	if p.pendingBatchCounted {
		return
	}
	p.pendingBatchCounted = true
	if p.pendingBatchSanity == nil {
		p.sanityUnknown = true
		return
	}
	p.sanityTotal += *p.pendingBatchSanity
}

func (p *fightProjector) finalize() {
	p.countPendingBatch()
	if p.sanityAfter == nil && p.sanityBefore != nil && !p.sanityUnknown {
		after := *p.sanityBefore - p.sanityTotal
		if after < 0 {
			after = 0
		}
		p.sanityAfter = &after
	}
}

func (p *fightProjector) battles() int {
	battles := p.stageDropBattles
	if p.maxTimesFinished > battles {
		battles = p.maxTimesFinished
	}
	if battles == 0 {
		battles = p.requestedTimes
	}
	return battles
}

func (p *fightProjector) drops() []run.FightDrop {
	if len(p.incrementalOrder) > 0 {
		out := make([]run.FightDrop, 0, len(p.incrementalOrder))
		for _, name := range p.incrementalOrder {
			out = append(out, p.incremental[name])
		}
		return out
	}
	if len(p.cumulative) > 0 {
		return append([]run.FightDrop(nil), p.cumulative...)
	}
	return []run.FightDrop{}
}

func (p *fightProjector) observed() *run.FightObserved {
	return &run.FightObserved{
		StageDrops: p.observedStageDrops, FightTimes: p.observedFightTimes,
		SanityBeforeStage: p.observedSanity,
	}
}

func (p *fightProjector) stageProgress(state run.StepState) run.FightStageProgress {
	stage := p.stage
	if stage == "" {
		stage = p.requestedStage
	}
	times := p.battles()
	progress := run.FightStageProgress{
		Stage: stage, State: state, Times: times, Battles: p.stageDropBattles,
		Drops: p.drops(), Observed: p.observed(),
	}
	if p.maxTimesFinished > progress.Battles {
		progress.Battles = p.maxTimesFinished
	}
	if !p.sanityUnknown && (p.observedFightTimes || p.observedStageDrops) {
		if p.sanityTotal > 0 || p.observedStageDrops {
			sanity := p.sanityTotal
			progress.Sanity = &sanity
		}
	}
	progress.SanityBefore = cloneIntPtr(p.sanityBefore)
	progress.SanityAfter = cloneIntPtr(p.sanityAfter)
	progress.MaxSanity = cloneIntPtr(p.maxSanity)
	return progress
}

func (p *fightProjector) progress() any {
	stage := p.stageProgress("")
	return map[string]any{
		"kind": "fight", "stage": stage.Stage, "times": stage.Times, "battles": stage.Battles,
		"sanity": stage.Sanity, "sanityBefore": stage.SanityBefore, "sanityAfter": stage.SanityAfter,
		"maxSanity": stage.MaxSanity, "drops": stage.Drops, "observed": stage.Observed,
	}
}

func (p *fightProjector) data() any {
	stage := p.stageProgress("")
	observed := map[string]any{
		"stageDrops": p.observedStageDrops, "fightTimes": p.observedFightTimes,
		"sanityBeforeStage": p.observedSanity,
	}
	out := map[string]any{
		"kind": "fight", "stage": stage.Stage, "times": stage.Times, "battles": stage.Battles,
		"drops": stage.Drops, "cumulativeDrops": p.cumulative, "observed": observed,
	}
	if stage.Sanity != nil {
		out["sanity"] = *stage.Sanity
	}
	if stage.SanityBefore != nil {
		out["sanityBeforeStage"] = *stage.SanityBefore
	}
	if stage.MaxSanity != nil {
		out["maxSanity"] = *stage.MaxSanity
	}
	if stage.SanityAfter != nil {
		out["sanityAfter"] = *stage.SanityAfter
	}
	return out
}

func (p *fightProjector) artifact() *stepArtifact {
	if !p.observedStageDrops && !p.observedFightTimes && !p.observedSanity && len(p.drops()) == 0 {
		return nil
	}
	stage := p.stageProgress("")
	record := map[string]any{
		"stage": stage.Stage, "times": p.battles(),
		"medicine": p.medicine, "stone": p.stone, "items": stage.Drops,
		"source": "fight", "mode": "normal",
	}
	if !p.sanityUnknown && (p.observedFightTimes || p.observedStageDrops) {
		record["sanity"] = p.sanityTotal
	}
	if p.sanityBefore != nil {
		record["sanityBefore"] = *p.sanityBefore
	}
	if p.maxSanity != nil {
		record["maxSanity"] = *p.maxSanity
	}
	payload, err := json.Marshal(map[string]any{"records": []any{record}})
	if err != nil {
		return nil
	}
	return &stepArtifact{Kind: "drops", Payload: payload}
}

func readFightStage(details map[string]any) (string, bool) {
	if stage, ok := details["stage"].(map[string]any); ok {
		if code, ok := stringField(stage, "stageCode"); ok {
			return code, true
		}
		if id, ok := stringField(stage, "stageId"); ok {
			return id, true
		}
	}
	if stage, ok := stringField(details, "stage"); ok {
		return stage, true
	}
	if stage, ok := details["stage"].(map[string]any); ok {
		if code, ok := stringField(stage, "code"); ok {
			return code, true
		}
	}
	return "", false
}

func readFightDrops(value any) []run.FightDrop {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]run.FightDrop, 0, len(items))
	for _, raw := range items {
		record, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		quantity, ok := intField(record, "quantity")
		if !ok {
			quantity, ok = intField(record, "count")
		}
		if !ok || quantity <= 0 {
			continue
		}
		name, _ := stringField(record, "itemName")
		if name == "" {
			name, _ = stringField(record, "name")
		}
		if name == "" {
			continue
		}
		itemID, _ := stringField(record, "itemId")
		out = append(out, run.FightDrop{ItemID: itemID, Name: name, Count: quantity})
	}
	return out
}

func cloneIntPtr(value *int) *int {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}
