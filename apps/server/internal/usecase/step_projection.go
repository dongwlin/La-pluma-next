package usecase

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/task"
)

type stepArtifact struct {
	Kind         string
	Payload      json.RawMessage
	CapturedAtMs int64
}

type stepProjector struct {
	mu         sync.Mutex
	stepType   string
	profileID  string
	params     map[string]any
	startedAt  int64
	finishedAt int64

	fight        *fightProjector
	roguelike    *roguelikeProjector
	reclamation  *reclamationProjector
	copilot      *copilotProjector
	depot        *recognitionProjector
	operbox      *recognitionProjector
	operProgress *operProgressProjector
	switchTheme  *switchThemeProjector
	artifact     *stepArtifact
	dirty        bool
}

type recognitionProjector struct {
	kind         string
	done         bool
	capturedAtMs int64
	counts       map[string]int
	rawDetails   map[string]any
	itemCount    int
	operCount    int
	operTotal    int
	recognition  string
	owned        []map[string]any
	allOpers     []map[string]any
}

func newStepProjector(step run.Step, profileID string, now int64) *stepProjector {
	params := map[string]any{}
	if len(step.Params) > 0 {
		_ = json.Unmarshal(step.Params, &params)
	}
	projector := &stepProjector{
		stepType: step.Type, profileID: profileID, params: params, startedAt: now,
	}
	switch task.Type(step.Type) {
	case task.TypeFight:
		projector.fight = newFightProjector(params)
	case task.TypeRoguelike:
		projector.roguelike = newRoguelikeProjector(params)
	case task.TypeReclamation:
		projector.reclamation = newReclamationProjector(params)
	case task.TypeCopilot, task.TypeSSSCopilot, task.TypeParadoxCopilot:
		projector.copilot = newCopilotProjector(params)
	case task.TypeDepot:
		projector.depot = &recognitionProjector{kind: "depot"}
	case task.TypeOperBox:
		projector.operbox = &recognitionProjector{kind: "operbox"}
	case task.TypeOperProgress:
		projector.operProgress = newOperProgressProjector()
	case task.TypeSwitchTheme:
		projector.switchTheme = newSwitchThemeProjector(params)
	default:
		return nil
	}
	return projector
}

func (p *stepProjector) Apply(event CoreEvent) bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	changed := false
	switch {
	case p.fight != nil:
		changed = p.fight.apply(event)
	case p.roguelike != nil:
		changed = p.roguelike.apply(event)
	case p.reclamation != nil:
		changed = p.reclamation.apply(event)
	case p.copilot != nil:
		changed = p.copilot.apply(event)
	case p.depot != nil:
		changed = p.depot.apply(event, "DepotInfo")
	case p.operbox != nil:
		changed = p.operbox.apply(event, "OperBoxInfo")
	case p.operProgress != nil:
		changed = p.operProgress.apply(event)
	case p.switchTheme != nil:
		changed = p.switchTheme.apply(event)
	}
	if changed {
		p.dirty = true
	}
	return changed
}

func (p *stepProjector) Finalize(state run.StepState, errInfo *run.ErrorInfo, finishedAt int64) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.finishedAt = finishedAt
	switch {
	case p.fight != nil:
		p.fight.finalize()
		p.artifact = p.fight.artifact()
	case p.roguelike != nil:
		p.roguelike.finalize()
	case p.reclamation != nil:
		p.reclamation.finalize()
	case p.copilot != nil:
		p.copilot.finalize(state, errInfo)
		p.artifact = p.copilot.artifact()
	case p.depot != nil:
		p.artifact = p.depot.artifact(p.finishedAt)
	case p.operbox != nil:
		p.artifact = p.operbox.artifact(p.finishedAt)
	case p.operProgress != nil:
		p.operProgress.finalize()
	case p.switchTheme != nil:
		p.switchTheme.finalize(state, errInfo)
	}
}

func (p *stepProjector) StepProgress() json.RawMessage {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	var payload any
	switch {
	case p.fight != nil:
		payload = p.fight.progress()
	case p.roguelike != nil:
		payload = p.roguelike.snapshot()
	case p.reclamation != nil:
		payload = p.reclamation.snapshot()
	case p.copilot != nil:
		payload = p.copilot.progress()
	case p.depot != nil:
		payload = p.depot.progress()
	case p.operbox != nil:
		payload = p.operbox.progress()
	case p.operProgress != nil:
		payload = p.operProgress.snapshot()
	case p.switchTheme != nil:
		payload = p.switchTheme.snapshot()
	}
	if payload == nil {
		return nil
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil
	}
	return encoded
}

func (p *stepProjector) StepData() json.RawMessage {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	var payload any
	switch {
	case p.fight != nil:
		payload = p.fight.data()
	case p.roguelike != nil:
		payload = p.roguelike.snapshot()
	case p.reclamation != nil:
		payload = p.reclamation.snapshot()
	case p.copilot != nil:
		payload = p.copilot.data()
	case p.depot != nil:
		payload = p.depot.data()
	case p.operbox != nil:
		payload = p.operbox.data()
	case p.operProgress != nil:
		payload = p.operProgress.data()
	case p.switchTheme != nil:
		payload = p.switchTheme.data()
	}
	if payload == nil {
		return nil
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil
	}
	return encoded
}

func (p *stepProjector) Artifact() *stepArtifact {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.artifact == nil {
		return nil
	}
	copied := *p.artifact
	copied.Payload = append(json.RawMessage(nil), p.artifact.Payload...)
	return &copied
}

func (p *stepProjector) markStopped(state run.StepState) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.copilot != nil {
		p.copilot.markStopped(state)
	}
}

func parseDetails(raw json.RawMessage) map[string]any {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil
	}
	return value
}

func stringField(fields map[string]any, key string) (string, bool) {
	value, exists := fields[key]
	if !exists || value == nil {
		return "", false
	}
	text, ok := value.(string)
	if !ok {
		return "", false
	}
	text = strings.TrimSpace(text)
	return text, text != ""
}

func intValue(value any) (int, bool) {
	switch typed := value.(type) {
	case float64:
		if typed != float64(int(typed)) {
			return 0, false
		}
		return int(typed), true
	case json.Number:
		n, err := typed.Int64()
		if err != nil {
			return 0, false
		}
		return int(n), true
	case int:
		return typed, true
	case int64:
		return int(typed), true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(typed))
		if err != nil {
			return 0, false
		}
		return n, true
	}
	return 0, false
}

func intField(fields map[string]any, key string) (int, bool) {
	value, exists := fields[key]
	if !exists || value == nil {
		return 0, false
	}
	return intValue(value)
}

func boolField(fields map[string]any, key string) (bool, bool) {
	value, exists := fields[key]
	if !exists || value == nil {
		return false, false
	}
	flag, ok := value.(bool)
	return flag, ok
}

func intPtrFromField(fields map[string]any, key string) *int {
	if value, ok := intField(fields, key); ok {
		return &value
	}
	return nil
}

func stringPtrFromField(fields map[string]any, key string) *string {
	if value, ok := stringField(fields, key); ok {
		return &value
	}
	return nil
}

func isoAt(ms int64) string {
	return time.UnixMilli(ms).UTC().Format(time.RFC3339Nano)
}

func isoPtrAt(ms int64) *string {
	if ms <= 0 {
		return nil
	}
	text := isoAt(ms)
	return &text
}

func rawObjectArray(value any) []map[string]any {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(items))
	for _, raw := range items {
		if item, ok := raw.(map[string]any); ok {
			out = append(out, item)
		}
	}
	return out
}
