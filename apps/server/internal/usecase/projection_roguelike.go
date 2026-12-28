package usecase

import (
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
)

type roguelikeInvestmentState struct {
	rounds       int
	count        *int
	total        *int
	deposit      *int
	full         *bool
	reachedLimit bool
}

type roguelikeProjector struct {
	theme        string
	mode         *int
	observed     bool
	degraded     bool
	currentFloor *int
	currentNode  *string
	investment   *roguelikeInvestmentState
	combat       *run.RoguelikeCombatProgress
	recentEvents []run.RoguelikeEventEntry
	recentRuns   []run.RoguelikeRunEntry
	settlement   *run.RoguelikeSettlementProgress
	blackflow    *blackFlowState
	runCount     int
}

func newRoguelikeProjector(params map[string]any) *roguelikeProjector {
	projector := &roguelikeProjector{}
	if theme, ok := stringField(params, "theme"); ok {
		projector.theme = theme
	}
	if mode, ok := intField(params, "mode"); ok {
		projector.mode = &mode
	}
	return projector
}

func (p *roguelikeProjector) apply(event CoreEvent) bool {
	if event.Type != "SubTaskExtraInfo" {
		return false
	}
	details := parseDetails(event.Details)
	at := isoAt(event.AtMs)
	switch event.What {
	case "StageInfo":
		p.observed = true
		if name, ok := stringField(details, "name"); ok {
			p.combat = &run.RoguelikeCombatProgress{InCombat: true, Stage: &name, StartedAt: &at}
			if p.currentNode == nil {
				p.currentNode = &name
			}
		} else if p.combat != nil {
			p.combat.InCombat = true
			p.combat.StartedAt = &at
		}
		p.appendEvent(run.RoguelikeEventEntry{At: at, Type: "StageInfo", Name: nameOrEmpty(details)})
		return true
	case "StageInfoError":
		p.observed = true
		p.appendEvent(run.RoguelikeEventEntry{At: at, Type: "StageInfoError", Name: "StageInfoError"})
		return true
	case "RoguelikeCombatEnd":
		p.observed = true
		if p.combat == nil {
			p.combat = &run.RoguelikeCombatProgress{}
		}
		p.combat.InCombat = false
		p.combat.EndedAt = &at
		p.appendEvent(run.RoguelikeEventEntry{At: at, Type: "RoguelikeCombatEnd", Name: "RoguelikeCombatEnd"})
		return true
	case "RoguelikeEvent":
		p.observed = true
		name, ok := stringField(details, "name")
		if !ok {
			return false
		}
		entry := run.RoguelikeEventEntry{At: at, Type: "RoguelikeEvent", Name: name}
		p.appendEvent(entry)
		p.currentNode = stringPtr(name)
		return true
	case "RoguelikeEventSelected":
		p.observed = true
		name, _ := stringField(details, "name")
		option := ""
		if text, ok := stringField(details, "option_text"); ok {
			option = text
		} else if choice, ok := intField(details, "choose_option"); ok && choice >= 1 {
			option = "选项 " + formatInt(choice)
		}
		entry := run.RoguelikeEventEntry{At: at, Type: "RoguelikeEventSelected", Name: name}
		if option != "" {
			entry.Option = &option
		}
		p.appendEvent(entry)
		if name != "" {
			p.currentNode = stringPtr(name)
		}
		return true
	case "RoguelikeSettlement":
		p.observed = true
		p.applySettlement(details, at)
		return true
	case "RoguelikeInvestment":
		p.observed = true
		if p.investment == nil {
			p.investment = &roguelikeInvestmentState{}
		}
		p.investment.rounds++
		count := intPtrFromField(details, "count")
		total := intPtrFromField(details, "total")
		deposit := intPtrFromField(details, "deposit")
		if total != nil {
			p.investment.total = total
			p.investment.count = total
		} else if count != nil {
			if p.investment.count == nil {
				p.investment.count = count
			} else {
				sum := *p.investment.count + *count
				p.investment.count = &sum
			}
		}
		if deposit != nil && *deposit >= 0 {
			p.investment.deposit = deposit
		}
		return true
	case "RoguelikeInvestmentReachLimit":
		p.observed = true
		if p.investment == nil {
			p.investment = &roguelikeInvestmentState{}
		}
		p.investment.reachedLimit = true
		return true
	case "RoguelikeInvestmentReachFull":
		p.observed = true
		if p.investment == nil {
			p.investment = &roguelikeInvestmentState{}
		}
		full := true
		p.investment.full = &full
		return true
	}
	if isBlackFlowEvent(event.What) {
		p.observed = true
		if p.blackflow == nil {
			p.blackflow = newBlackFlowState()
		}
		return p.blackflow.apply(event, details)
	}
	return false
}

func (p *roguelikeProjector) applySettlement(details map[string]any, at string) {
	settlement := &run.RoguelikeSettlementProgress{
		Floor: intPtrFromField(details, "floor"), Steps: intPtrFromField(details, "step"),
		Combat: intPtrFromField(details, "combat"), Recruit: intPtrFromField(details, "recruit"),
		Collection: intPtrFromField(details, "collection"), Boss: intPtrFromField(details, "boss"),
		Emergency: intPtrFromField(details, "emergency"), Difficulty: intPtrFromField(details, "difficulty"),
		Score: intPtrFromField(details, "score"), Exp: intPtrFromField(details, "exp"),
		Skill: stringPtrFromField(details, "skill"),
	}
	if value, ok := boolField(details, "game_pass"); ok {
		settlement.GamePass = &value
	}
	p.settlement = settlement
	if settlement.Floor != nil && (p.currentFloor == nil || *settlement.Floor > *p.currentFloor) {
		value := *settlement.Floor
		p.currentFloor = &value
	}
	p.runCount++
	result := "unknown"
	if settlement.GamePass != nil {
		if *settlement.GamePass {
			result = "passed"
		} else {
			result = "not_passed"
		}
	}
	entry := run.RoguelikeRunEntry{
		Index: p.runCount, Result: result, Floor: cloneIntPtr(settlement.Floor),
		Score: cloneIntPtr(settlement.Score), EndedAt: &at,
	}
	p.recentRuns = append(p.recentRuns, entry)
	if len(p.recentRuns) > 5 {
		p.recentRuns = p.recentRuns[len(p.recentRuns)-5:]
	}
}

func (p *roguelikeProjector) appendEvent(entry run.RoguelikeEventEntry) {
	p.recentEvents = append(p.recentEvents, entry)
	if len(p.recentEvents) > 20 {
		p.recentEvents = p.recentEvents[len(p.recentEvents)-20:]
	}
}

func (p *roguelikeProjector) finalize() {
	if p.settlement != nil && p.settlement.Floor != nil {
		if p.currentFloor == nil || *p.settlement.Floor > *p.currentFloor {
			value := *p.settlement.Floor
			p.currentFloor = &value
		}
	}
}

func (p *roguelikeProjector) snapshot() run.RoguelikeProgress {
	progress := run.RoguelikeProgress{
		Theme: p.theme, Mode: cloneIntPtr(p.mode), Observed: p.observed, Degraded: p.degraded,
		CurrentFloor: cloneIntPtr(p.currentFloor), CurrentNode: cloneStringPtr(p.currentNode),
		Squad: nil, Operators: nil, Collectibles: nil,
		Combat:       cloneRoguelikeCombat(p.combat),
		RecentEvents: append([]run.RoguelikeEventEntry{}, p.recentEvents...),
		RecentRuns:   append([]run.RoguelikeRunEntry{}, p.recentRuns...),
		Settlement:   cloneSettlement(p.settlement),
	}
	if progress.RecentEvents == nil {
		progress.RecentEvents = []run.RoguelikeEventEntry{}
	}
	if progress.RecentRuns == nil {
		progress.RecentRuns = []run.RoguelikeRunEntry{}
	}
	if p.investment != nil {
		progress.Investment = &run.RoguelikeInvestmentProgress{
			Rounds: p.investment.rounds, Count: cloneIntPtr(p.investment.count),
			Total: cloneIntPtr(p.investment.total), Deposit: cloneIntPtr(p.investment.deposit),
			Full: cloneBoolPtr(p.investment.full), ReachedLimit: p.investment.reachedLimit,
		}
	}
	if p.blackflow != nil {
		progress.Blackflow = p.blackflow.snapshot()
	}
	return progress
}

type reclamationProjector struct {
	theme         string
	mode          *int
	phase         string
	observed      bool
	currentAction *string
	currentNode   *string
	events        []run.RoguelikeEventEntry
	inCombat      bool
}

func newReclamationProjector(params map[string]any) *reclamationProjector {
	projector := &reclamationProjector{phase: "starting"}
	if theme, ok := stringField(params, "theme"); ok {
		projector.theme = theme
	}
	if mode, ok := intField(params, "mode"); ok {
		projector.mode = &mode
	}
	return projector
}

func (p *reclamationProjector) apply(event CoreEvent) bool {
	at := isoAt(event.AtMs)
	switch event.Type {
	case "TaskChainStart":
		p.observed = true
		p.phase = "starting"
		p.events = appendCapEvents(p.events, run.RoguelikeEventEntry{At: at, Type: "task", Name: "TaskChainStart"})
		return true
	case "TaskChainCompleted", "TaskChainError", "TaskChainStopped":
		p.observed = true
		p.phase = "ended"
		p.events = appendCapEvents(p.events, run.RoguelikeEventEntry{At: at, Type: "task", Name: event.Type})
		return true
	case "SubTaskStart":
		details := parseDetails(event.Details)
		task, ok := stringField(details, "task")
		if !ok || strings.TrimSpace(task) == "" {
			return false
		}
		if p.observed && p.phase == "exploring" && p.currentAction != nil && *p.currentAction == task {
			return false
		}
		p.observed = true
		p.phase = "exploring"
		p.currentAction = stringPtr(task)
		p.events = appendCapEvents(p.events, run.RoguelikeEventEntry{At: at, Type: "task", Name: task})
		return true
	case "SubTaskError", "SubTaskStopped":
		p.observed = true
		p.events = appendCapEvents(p.events, run.RoguelikeEventEntry{At: at, Type: "task", Name: event.Type})
		return true
	}
	if event.Type != "SubTaskExtraInfo" {
		return false
	}
	details := parseDetails(event.Details)
	switch event.What {
	case "StageInfo":
		p.observed = true
		p.inCombat = true
		if name, ok := stringField(details, "name"); ok {
			p.currentNode = stringPtr(name)
		}
		p.events = appendCapEvents(p.events, run.RoguelikeEventEntry{At: at, Type: "StageInfo", Name: nameOrEmpty(details)})
		return true
	case "RoguelikeCombatEnd":
		p.observed = true
		p.inCombat = false
		p.events = appendCapEvents(p.events, run.RoguelikeEventEntry{At: at, Type: "RoguelikeCombatEnd", Name: "RoguelikeCombatEnd"})
		return true
	case "RoguelikeEvent":
		p.observed = true
		name, ok := stringField(details, "name")
		if !ok {
			return false
		}
		p.currentNode = stringPtr(name)
		p.events = appendCapEvents(p.events, run.RoguelikeEventEntry{At: at, Type: "RoguelikeEvent", Name: name})
		return true
	case "ReclamationEvent":
		p.observed = true
		name, _ := stringField(details, "name")
		p.events = appendCapEvents(p.events, run.RoguelikeEventEntry{At: at, Type: "ReclamationEvent", Name: name})
		return true
	}
	return false
}

func (p *reclamationProjector) finalize() {}

func (p *reclamationProjector) snapshot() run.ReclamationProgress {
	events := append([]run.RoguelikeEventEntry{}, p.events...)
	if events == nil {
		events = []run.RoguelikeEventEntry{}
	}
	phase := p.phase
	if phase == "" {
		phase = "starting"
	}
	return run.ReclamationProgress{
		Theme: p.theme, Mode: cloneIntPtr(p.mode), Phase: phase, Observed: p.observed,
		CurrentAction: cloneStringPtr(p.currentAction),
		CurrentNode:   cloneStringPtr(p.currentNode), Events: events,
	}
}

func appendCapEvents(events []run.RoguelikeEventEntry, entry run.RoguelikeEventEntry) []run.RoguelikeEventEntry {
	events = append(events, entry)
	if len(events) > 20 {
		events = events[len(events)-20:]
	}
	return events
}

func nameOrEmpty(details map[string]any) string {
	name, _ := stringField(details, "name")
	return name
}

func stringPtr(value string) *string {
	if value == "" {
		return nil
	}
	copied := value
	return &copied
}

func cloneStringPtr(value *string) *string {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func cloneBoolPtr(value *bool) *bool {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func cloneRoguelikeCombat(value *run.RoguelikeCombatProgress) *run.RoguelikeCombatProgress {
	if value == nil {
		return nil
	}
	return &run.RoguelikeCombatProgress{
		InCombat: value.InCombat, Stage: cloneStringPtr(value.Stage),
		StartedAt: cloneStringPtr(value.StartedAt), EndedAt: cloneStringPtr(value.EndedAt),
	}
}

func cloneSettlement(value *run.RoguelikeSettlementProgress) *run.RoguelikeSettlementProgress {
	if value == nil {
		return nil
	}
	copied := *value
	copied.GamePass = cloneBoolPtr(value.GamePass)
	copied.Floor = cloneIntPtr(value.Floor)
	copied.Steps = cloneIntPtr(value.Steps)
	copied.Combat = cloneIntPtr(value.Combat)
	copied.Recruit = cloneIntPtr(value.Recruit)
	copied.Collection = cloneIntPtr(value.Collection)
	copied.Boss = cloneIntPtr(value.Boss)
	copied.Emergency = cloneIntPtr(value.Emergency)
	copied.Difficulty = cloneIntPtr(value.Difficulty)
	copied.Score = cloneIntPtr(value.Score)
	copied.Exp = cloneIntPtr(value.Exp)
	copied.Skill = cloneStringPtr(value.Skill)
	return &copied
}
