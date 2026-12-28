package usecase

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

var splitFightIDPattern = regexp.MustCompile(`^(.*)#([0-9]+)$`)

type flowEntry struct {
	Data      map[string]any
	FromSplit bool
}

type trainingFlowTarget struct {
	Applied        bool
	EntryIndex     int
	Binding        map[string]any
	BindingPresent bool
	TaskID         string
	TaskName       string
	FlowName       string
	Mode           string
	Status         string
	SyncedRevision string
	BindingError   string
	FromSplit      bool
	HasSmartStages bool
}

func parseFlowEntries(raw json.RawMessage) ([]flowEntry, *fault.Error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return []flowEntry{}, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.UseNumber()
	var entries []map[string]any
	if err := decoder.Decode(&entries); err != nil {
		return nil, fault.Validation("/profile/taskFlow", "validation.invalid_argument", "现有任务流程格式无效")
	}
	out := make([]flowEntry, 0, len(entries))
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		out = append(out, flowEntry{Data: entry})
	}
	return out, nil
}

func encodeFlowEntries(entries []flowEntry) (json.RawMessage, *fault.Error) {
	raw := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		raw = append(raw, entry.Data)
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, fault.Internal("序列化任务流程失败")
	}
	return data, nil
}

func entryType(entry map[string]any) string {
	if value, ok := stringField(entry, "type"); ok && value != "" {
		return value
	}
	if value, ok := stringField(entry, "taskType"); ok && value != "" {
		return value
	}
	commandID, _ := stringField(entry, "commandId")
	if commandID == "" {
		if value, ok := stringField(entry, "id"); ok {
			commandID = strings.SplitN(value, "-", 2)[0]
		}
	}
	switch strings.ToLower(commandID) {
	case "fight":
		return "Fight"
	case "startup":
		return "StartUp"
	case "closedown":
		return "CloseDown"
	}
	return ""
}

func isFightEntry(entry map[string]any) bool {
	return strings.EqualFold(entryType(entry), "Fight")
}

func entryID(entry map[string]any) string {
	value, _ := stringField(entry, "id")
	return strings.TrimSpace(value)
}

func entryName(entry map[string]any) string {
	value, _ := stringField(entry, "name")
	return strings.TrimSpace(value)
}

func entryParams(entry map[string]any) map[string]any {
	switch raw := entry["params"].(type) {
	case map[string]any:
		return raw
	case json.RawMessage:
		if len(bytes.TrimSpace(raw)) == 0 {
			return map[string]any{}
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		var parsed map[string]any
		if decoder.Decode(&parsed) != nil || parsed == nil {
			return map[string]any{}
		}
		return parsed
	case string:
		var parsed map[string]any
		if json.Unmarshal([]byte(raw), &parsed) != nil || parsed == nil {
			return map[string]any{}
		}
		return parsed
	default:
		return map[string]any{}
	}
}

func setEntryParams(entry map[string]any, params map[string]any) {
	entry["params"] = params
}

func cloneJSONValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, item := range typed {
			out[key] = cloneJSONValue(item)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for index, item := range typed {
			out[index] = cloneJSONValue(item)
		}
		return out
	case []string:
		return append([]string(nil), typed...)
	default:
		return typed
	}
}

func cloneEntryData(entry map[string]any) map[string]any {
	out := make(map[string]any, len(entry))
	for key, value := range entry {
		out[key] = cloneJSONValue(value)
	}
	return out
}

func paramsStages(params map[string]any) ([]any, bool) {
	raw, exists := params["stages"]
	if !exists {
		return nil, false
	}
	switch typed := raw.(type) {
	case []any:
		out := make([]any, len(typed))
		copy(out, typed)
		return out, true
	case []string:
		out := make([]any, len(typed))
		for index, item := range typed {
			out[index] = item
		}
		return out, true
	case nil:
		return []any{}, true
	default:
		return []any{}, true
	}
}

func stageText(raw any) string {
	switch typed := raw.(type) {
	case string:
		return strings.TrimSpace(typed)
	case map[string]any:
		value, _ := stringField(typed, "stage")
		return strings.TrimSpace(value)
	default:
		return ""
	}
}

func stageBool(raw any, key string) bool {
	record, ok := raw.(map[string]any)
	if !ok {
		return false
	}
	value, ok := boolField(record, key)
	return ok && value
}

func isSmartStageValue(raw any) bool {
	return stageBool(raw, "smart")
}

func isPinnedStageValue(raw any) bool {
	return stageBool(raw, "pinned")
}

func isNormalStageValue(raw any) bool {
	if _, ok := raw.(string); ok {
		return stageText(raw) != ""
	}
	record, ok := raw.(map[string]any)
	if !ok {
		return false
	}
	if stageText(record) == "" {
		return false
	}
	return !isPinnedStageValue(record) && !isSmartStageValue(record)
}

func normalizeStageTimesText(value any) any {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case json.Number:
		return typed.String()
	case float64:
		if typed == float64(int(typed)) {
			return strconv.Itoa(int(typed))
		}
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	default:
		return value
	}
}

func stageFromScalarParams(params map[string]any) any {
	stage, _ := stringField(params, "stage")
	stage = strings.TrimSpace(stage)
	if stage == "" {
		return nil
	}
	hasTimes := false
	var timesValue any
	if value, exists := params["times"]; exists {
		hasTimes = true
		timesValue = normalizeStageTimesText(value)
	}
	markers := map[string]any{}
	for _, key := range []string{"smart", "pinned", "trainingOperators"} {
		if value, exists := params[key]; exists {
			markers[key] = cloneJSONValue(value)
		}
	}
	if !hasTimes && len(markers) == 0 {
		return stage
	}
	record := map[string]any{"stage": stage}
	if hasTimes {
		record["times"] = timesValue
	}
	for key, value := range markers {
		record[key] = value
	}
	return record
}

func entryStages(params map[string]any) []any {
	if stages, exists := paramsStages(params); exists {
		out := make([]any, 0, len(stages))
		for _, stage := range stages {
			out = append(out, cloneJSONValue(stage))
		}
		return out
	}
	if stage := stageFromScalarParams(params); stage != nil {
		return []any{stage}
	}
	return []any{}
}

func collapseSplitFightEntries(entries []flowEntry) []flowEntry {
	baseIndex := map[string]int{}
	for index, entry := range entries {
		if !isFightEntry(entry.Data) {
			continue
		}
		if _, exists := baseIndex[entryID(entry.Data)]; !exists {
			baseIndex[entryID(entry.Data)] = index
		}
	}
	grouped := map[string][]int{}
	for index, entry := range entries {
		if !isFightEntry(entry.Data) {
			continue
		}
		id := entryID(entry.Data)
		base := id
		if match := splitFightIDPattern.FindStringSubmatch(id); match != nil {
			base = match[1]
		}
		if _, exists := baseIndex[base]; !exists {
			continue
		}
		grouped[base] = append(grouped[base], index)
	}
	removed := map[int]struct{}{}
	replacements := map[int]flowEntry{}
	for base, indices := range grouped {
		if len(indices) < 2 {
			continue
		}
		representativeIndex := baseIndex[base]
		firstIndex := indices[0]
		baseEntry := entries[representativeIndex]
		baseParams := cloneJSONMap(entryParams(baseEntry.Data))
		mergedStages := []any{}
		for _, index := range indices {
			mergedStages = append(mergedStages, entryStages(entryParams(entries[index].Data))...)
		}
		delete(baseParams, "stage")
		delete(baseParams, "times")
		delete(baseParams, "smart")
		delete(baseParams, "pinned")
		delete(baseParams, "trainingOperators")
		baseParams["stages"] = mergedStages
		mergedData := cloneEntryData(baseEntry.Data)
		setEntryParams(mergedData, baseParams)
		for _, index := range indices {
			removed[index] = struct{}{}
		}
		replacements[firstIndex] = flowEntry{Data: mergedData, FromSplit: true}
	}
	if len(removed) == 0 {
		return entries
	}
	out := make([]flowEntry, 0, len(entries)-len(removed)+len(replacements))
	for index, entry := range entries {
		if replaced, ok := replacements[index]; ok {
			out = append(out, replaced)
			continue
		}
		if _, drop := removed[index]; drop {
			continue
		}
		out = append(out, entry)
	}
	return out
}

func cloneJSONMap(source map[string]any) map[string]any {
	out := make(map[string]any, len(source))
	for key, value := range source {
		out[key] = cloneJSONValue(value)
	}
	return out
}

func removeLegacyTrainingEntries(entries []flowEntry) []flowEntry {
	out := make([]flowEntry, 0, len(entries))
	for _, entry := range entries {
		if isFightEntry(entry.Data) && strings.HasPrefix(entryID(entry.Data), "training-") {
			continue
		}
		out = append(out, entry)
	}
	return out
}

func entryHasSmartStages(entry map[string]any) bool {
	params := entryParams(entry)
	if stages, exists := paramsStages(params); exists {
		for _, stage := range stages {
			if isSmartStageValue(stage) {
				return true
			}
		}
		if len(stages) > 0 {
			return false
		}
	}
	value, ok := boolField(params, "smart")
	return ok && value
}
