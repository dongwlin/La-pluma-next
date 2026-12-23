package usecase

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
)

type copilotItemState struct {
	index    int
	filename string
	stage    string
	status   string
	err      string
}

type copilotStageDrops struct {
	battles int
	order   []string
	items   map[string]run.FightDrop
}

type copilotProjector struct {
	items         []copilotItemState
	currentItem   *int
	action        *string
	target        *string
	actionCount   int
	observedStage map[string]*copilotStageDrops
}

func newCopilotProjector(params map[string]any) *copilotProjector {
	projector := &copilotProjector{observedStage: map[string]*copilotStageDrops{}}
	if filename, ok := stringField(params, "filename"); ok {
		projector.items = append(projector.items, copilotItemState{
			index: 0, filename: filename, status: "loaded",
		})
		current := 0
		projector.currentItem = &current
	}
	if rawList, ok := params["copilot_list"].([]any); ok {
		for _, raw := range rawList {
			entry, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			filename, _ := stringField(entry, "filename")
			if filename == "" {
				continue
			}
			stage, _ := stringField(entry, "stage_name")
			projector.items = append(projector.items, copilotItemState{
				index: len(projector.items), filename: filename, stage: stripStageSuffix(stage),
				status: "not_started",
			})
		}
	}
	return projector
}

func (p *copilotProjector) apply(event CoreEvent) bool {
	if event.Type != "SubTaskExtraInfo" {
		return false
	}
	details := parseDetails(event.Details)
	if details == nil {
		return false
	}
	switch event.What {
	case "CopilotListLoadTaskFileSuccess":
		fileName, _ := stringField(details, "file_name")
		stage, _ := stringField(details, "stage_name")
		index := p.locateItem(details, fileName)
		if index < 0 {
			return false
		}
		item := &p.items[index]
		item.status = "loaded"
		if stage != "" {
			item.stage = stripStageSuffix(stage)
		}
		if item.filename == "" {
			item.filename = fileName
		}
		position := index
		p.currentItem = &position
		return true
	case "CopilotAction":
		action, _ := stringField(details, "action")
		target, _ := stringField(details, "target")
		if action != "" {
			p.action = &action
		}
		if target != "" {
			p.target = &target
		}
		p.actionCount++
		return true
	case "StageDrops":
		stage, _ := readFightStage(details)
		stage = stripStageSuffix(stage)
		drops := readFightDrops(details["drops"])
		if stage != "" {
			record := p.observedStage[stage]
			if record == nil {
				record = &copilotStageDrops{items: map[string]run.FightDrop{}}
				p.observedStage[stage] = record
			}
			battles := 1
			if curTimes, ok := intField(details, "cur_times"); ok && curTimes >= 1 {
				battles = curTimes
			}
			record.battles += battles
			for _, item := range drops {
				if item.Count <= 0 {
					continue
				}
				existing, ok := record.items[item.Name]
				if !ok {
					record.order = append(record.order, item.Name)
				}
				existing.Name = item.Name
				existing.Count += item.Count
				if item.ItemID != "" {
					existing.ItemID = item.ItemID
				}
				record.items[item.Name] = existing
			}
		}
		p.markObserved(stage)
		return true
	case "CopilotFileReadError":
		fileName, _ := stringField(details, "file_name")
		index := p.locateItem(details, fileName)
		if index >= 0 {
			p.items[index].status = "failed"
			p.items[index].err = "copilot file read error"
		}
		return index >= 0
	case "CopilotStageNotSupported":
		stage, _ := stringField(details, "stage_name")
		index := p.currentItemIndex()
		if index < 0 && len(p.items) > 0 {
			index = 0
		}
		if index >= 0 {
			p.items[index].status = "failed"
			p.items[index].err = "stage not supported"
			if stage != "" {
				p.items[index].stage = stripStageSuffix(stage)
			}
		}
		return index >= 0
	case "OperboxDataParseFailed":
		index := p.currentItemIndex()
		if index < 0 && len(p.items) > 0 {
			index = 0
		}
		if index >= 0 {
			p.items[index].status = "failed"
			p.items[index].err = "operbox data parse failed"
		}
		return index >= 0
	}
	return false
}

func (p *copilotProjector) locateItem(details map[string]any, fileName string) int {
	if len(p.items) == 0 {
		return -1
	}
	if id, ok := intField(details, "id"); ok && id >= 0 && id < len(p.items) {
		return id
	}
	if fileName != "" {
		base := filepath.Base(fileName)
		for index := range p.items {
			if p.items[index].filename == fileName || filepath.Base(p.items[index].filename) == base {
				return index
			}
		}
	}
	if p.currentItem != nil && *p.currentItem < len(p.items) {
		return *p.currentItem
	}
	for index := range p.items {
		if p.items[index].status == "not_started" || p.items[index].status == "loaded" {
			return index
		}
	}
	return 0
}

func (p *copilotProjector) currentItemIndex() int {
	if p.currentItem == nil {
		return -1
	}
	return *p.currentItem
}

func (p *copilotProjector) markObserved(stage string) {
	if len(p.items) == 0 {
		return
	}
	matched := -1
	if stage != "" {
		for index := range p.items {
			itemStage := stripStageSuffix(p.items[index].stage)
			if itemStage != "" && strings.EqualFold(itemStage, stage) {
				matched = index
				break
			}
		}
	}
	if matched < 0 && p.currentItem != nil {
		matched = *p.currentItem
	}
	if matched < 0 && len(p.items) == 1 {
		matched = 0
	}
	if matched >= 0 && p.items[matched].status == "loaded" {
		p.items[matched].status = "observed"
	}
}

func (p *copilotProjector) finalize(state run.StepState, errInfo *run.ErrorInfo) {
	if len(p.items) == 0 {
		return
	}
	errText := ""
	if errInfo != nil {
		errText = errInfo.Message
	}
	current := p.currentItemIndex()
	switch state {
	case run.StepSucceeded:
		for index := range p.items {
			if p.items[index].status == "loaded" {
				p.items[index].status = "unverified"
			}
		}
	case run.StepFailed, run.StepUnknown:
		target := current
		if target < 0 {
			for index := range p.items {
				if p.items[index].status == "loaded" || p.items[index].status == "observed" {
					target = index
					break
				}
			}
		}
		if target < 0 && len(p.items) > 0 {
			target = 0
		}
		if target >= 0 {
			p.items[target].status = "failed"
			if errText == "" {
				errText = "copilot entry failed"
			}
			p.items[target].err = errText
		}
	case run.StepStopped:
		target := current
		if target < 0 {
			for index := range p.items {
				if p.items[index].status == "not_started" {
					target = index
					break
				}
			}
		}
		if target >= 0 {
			p.items[target].status = "stopped"
		}
	}
}

func (p *copilotProjector) markStopped(state run.StepState) {
	p.finalize(state, nil)
}

func (p *copilotProjector) progress() run.CopilotProgress {
	items := make([]run.CopilotItemProgress, 0, len(p.items))
	for _, item := range p.items {
		entry := run.CopilotItemProgress{
			ItemIndex: item.index, Key: fmt.Sprintf("%d:%s", item.index, item.filename),
			Filename: item.filename, Stage: stringPtr(item.stage), Status: item.status,
		}
		if item.err != "" {
			errText := item.err
			entry.Error = &errText
		}
		items = append(items, entry)
	}
	return run.CopilotProgress{
		Items: items, CurrentItem: cloneIntPtr(p.currentItem),
		Action: cloneStringPtr(p.action), Target: cloneStringPtr(p.target), ActionCount: p.actionCount,
	}
}

func (p *copilotProjector) data() any {
	progress := p.progress()
	observed := map[string]any{}
	for stage, record := range p.observedStage {
		observed[stage] = map[string]any{"battles": record.battles, "drops": p.stageDrops(record)}
	}
	return map[string]any{
		"items": progress.Items, "currentItem": progress.CurrentItem,
		"action": progress.Action, "target": progress.Target, "actionCount": progress.ActionCount,
		"observedStages": observed,
	}
}

func (p *copilotProjector) stageDrops(record *copilotStageDrops) []run.FightDrop {
	if record == nil {
		return []run.FightDrop{}
	}
	out := make([]run.FightDrop, 0, len(record.order))
	for _, name := range record.order {
		out = append(out, record.items[name])
	}
	return out
}

func (p *copilotProjector) artifact() *stepArtifact {
	records := make([]any, 0, len(p.observedStage))
	for stage, record := range p.observedStage {
		drops := p.stageDrops(record)
		if stage == "" && len(drops) == 0 {
			continue
		}
		records = append(records, map[string]any{
			"stage": stage, "times": record.battles, "medicine": 0, "stone": 0,
			"items": drops, "source": "copilot", "mode": "normal",
		})
	}
	if len(records) == 0 {
		return nil
	}
	payload, err := json.Marshal(map[string]any{"records": records})
	if err != nil {
		return nil
	}
	return &stepArtifact{Kind: "drops", Payload: payload}
}

func stripStageSuffix(stage string) string {
	stage = strings.TrimSpace(stage)
	lower := strings.ToLower(stage)
	for _, suffix := range []string{"#f#", "#n#", "#s"} {
		if strings.HasSuffix(lower, suffix) {
			return strings.TrimSpace(stage[:len(stage)-len(suffix)])
		}
	}
	return stage
}
