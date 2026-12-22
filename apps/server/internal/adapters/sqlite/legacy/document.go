package legacy

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"
)

type rawProfile struct {
	ID       string
	Name     string
	TaskFlow []any
}

type rawPlan struct {
	ID                string
	Name              string
	ProfileIDs        []string
	FailurePolicy     string
	Schedule          map[string]any
	TimezoneProfileID *string
}

type legacyDocument struct {
	Profiles          []rawProfile
	Plans             []rawPlan
	ActiveID          string
	Revision          int64
	HasRevision       bool
	SourcePath        string
	SourceLabel       string
	SourceMtime       int64
	Synthesized       bool
	MarkerPath        string
	MarkerPresent     bool
	AutomationSkipped bool
	ProfileMtime      int64
}

func (im *Importer) loadLegacyDocument() (*legacyDocument, error) {
	docPath := filepath.Join(im.userConfigsDir(), "execution-profiles.json")
	markerPath := filepath.Join(im.userConfigsDir(), ".execution-profiles-migration.json")
	if fileExists(docPath) {
		obj, err := readJSONObject(docPath)
		if err != nil {
			return nil, errors.New("execution-profiles.json is corrupt: " + err.Error())
		}
		version, hasVersion := finiteInt(obj["version"])
		if !hasVersion || version == 1 {
			im.Report.Warn("execution-profiles.json version missing/1; legacy automation synthesis used")
			doc, err := im.synthesizeLegacyDocument(automationOnlyFor{includeExisting: false})
			if err != nil {
				return nil, err
			}
			doc.AutomationSkipped = false
			return doc, nil
		}
		if version != 2 {
			return nil, errors.New("execution-profiles.json unsupported version")
		}
		doc, err := im.parseExecutionDocument(obj, docPath, markerPath)
		if err != nil {
			return nil, err
		}
		if fileExists(filepath.Join(im.userConfigsDir(), "automation-tasks.json")) {
			doc.AutomationSkipped = true
		}
		return doc, nil
	}
	return im.synthesizeLegacyDocument(automationOnlyFor{includeExisting: true})
}

type automationOnlyFor struct {
	includeExisting bool
}

func (im *Importer) synthesizeLegacyDocument(opts automationOnlyFor) (*legacyDocument, error) {
	markerPath := filepath.Join(im.userConfigsDir(), ".execution-profiles-migration.json")
	automationPath := filepath.Join(im.userConfigsDir(), "automation-tasks.json")
	profileID := legacySyntheticID("profile")
	planID := legacySyntheticID("plan")
	markerPresent := false
	hasAutomation := fileExists(automationPath)
	if fileExists(markerPath) {
		marker, err := readJSONObject(markerPath)
		if err != nil {
			return nil, errors.New("migration marker is corrupt: " + err.Error())
		}
		version, ok := finiteInt(marker["version"])
		if !ok || version != 1 {
			return nil, errors.New("migration marker version invalid")
		}
		pid, _ := marker["profileId"].(string)
		plan, _ := marker["planId"].(string)
		pid = strings.ToLower(strings.TrimSpace(pid))
		plan = strings.ToLower(strings.TrimSpace(plan))
		if !isUUIDv4(pid) || !isUUIDv4(plan) {
			return nil, errors.New("migration marker ids invalid")
		}
		profileID = pid
		planID = plan
		markerPresent = true
	}
	if !markerPresent && !hasAutomation {
		return &legacyDocument{
			ProfileMtime: im.StartMs, SourceMtime: im.StartMs, MarkerPath: markerPath,
		}, nil
	}
	taskFlow := []any{}
	schedule := map[string]any{"enabled": false, "times": []any{}, "pausedTimes": []any{}}
	sourcePath := ""
	sourceLabel := ""
	sourceMtime := im.StartMs
	if hasAutomation {
		obj, err := readJSONObject(automationPath)
		if err != nil {
			return nil, errors.New("automation-tasks.json is corrupt: " + err.Error())
		}
		if values, ok := obj["taskFlow"].([]any); ok {
			taskFlow = values
		}
		if rawSchedule, ok := obj["schedule"]; ok {
			schedule = normalizeLegacySchedule(rawSchedule, im.Report)
		}
		sourcePath = automationPath
		sourceLabel = "user-configs/automation-tasks.json"
		sourceMtime = fileMtimeMs(automationPath, im.StartMs)
	} else if markerPresent {
		sourcePath = markerPath
		sourceLabel = "user-configs/.execution-profiles-migration.json"
		sourceMtime = fileMtimeMs(markerPath, im.StartMs)
	}
	hasPlan := len(taskFlow) > 0 || scheduleEnabled(schedule) || len(scheduleTimes(schedule)) > 0
	doc := &legacyDocument{
		Profiles:      []rawProfile{{ID: profileID, Name: "默认配置", TaskFlow: taskFlow}},
		ActiveID:      profileID,
		Revision:      1,
		SourcePath:    sourcePath,
		SourceLabel:   sourceLabel,
		SourceMtime:   sourceMtime,
		ProfileMtime:  sourceMtime,
		Synthesized:   true,
		MarkerPath:    markerPath,
		MarkerPresent: markerPresent,
	}
	if hasPlan {
		tz := profileID
		doc.Plans = []rawPlan{{
			ID:                planID,
			Name:              "默认计划",
			ProfileIDs:        []string{profileID},
			FailurePolicy:     "stop",
			Schedule:          schedule,
			TimezoneProfileID: &tz,
		}}
	}
	return doc, nil
}

func (im *Importer) parseExecutionDocument(obj map[string]any, docPath, markerPath string) (*legacyDocument, error) {
	profilesRaw := []any{}
	if value, exists := obj["profiles"]; exists && value != nil {
		list, ok := value.([]any)
		if !ok {
			return nil, errors.New("execution-profiles.json profiles must be an array")
		}
		profilesRaw = list
	}
	plansRaw := []any{}
	if value, exists := obj["plans"]; exists && value != nil {
		list, ok := value.([]any)
		if !ok {
			return nil, errors.New("execution-profiles.json plans must be an array")
		}
		plansRaw = list
	}
	profiles := make([]rawProfile, 0, len(profilesRaw))
	seenIDs := map[string]struct{}{}
	seenNames := map[string]struct{}{}
	for index, item := range profilesRaw {
		record, ok := item.(map[string]any)
		if !ok {
			return nil, errors.New("execution-profiles.json profile must be an object")
		}
		idRaw, _ := record["id"].(string)
		id := strings.ToLower(strings.TrimSpace(idRaw))
		if !isUUIDv4(id) {
			return nil, errors.New("execution-profiles.json profile id invalid at index " + strconv.Itoa(index))
		}
		if _, dup := seenIDs[id]; dup {
			return nil, errors.New("execution-profiles.json duplicate profile id " + id)
		}
		seenIDs[id] = struct{}{}
		nameRaw, ok := record["name"].(string)
		if !ok {
			return nil, errors.New("execution-profiles.json profile name invalid")
		}
		name := strings.TrimSpace(nameRaw)
		if name == "" || len([]rune(name)) > 64 {
			return nil, errors.New("execution-profiles.json profile name length invalid")
		}
		lowerName := strings.ToLower(name)
		if _, dup := seenNames[lowerName]; dup {
			return nil, errors.New("execution-profiles.json duplicate profile name " + name)
		}
		seenNames[lowerName] = struct{}{}
		taskFlow := []any{}
		if rawFlow, exists := record["taskFlow"]; exists && rawFlow != nil {
			if list, ok := rawFlow.([]any); ok {
				taskFlow = list
			} else {
				im.Report.Warn("profile taskFlow non-array normalized to empty for " + id)
			}
		}
		for key := range record {
			switch key {
			case "id", "name", "taskFlow":
			default:
				im.Report.Drop("user-configs/execution-profiles.json", "profiles["+strconv.Itoa(index)+"]."+key, "target profile schema has no such field")
			}
		}
		profiles = append(profiles, rawProfile{ID: id, Name: name, TaskFlow: taskFlow})
	}
	plans := make([]rawPlan, 0, len(plansRaw))
	seenPlanIDs := map[string]struct{}{}
	for index, item := range plansRaw {
		record, ok := item.(map[string]any)
		if !ok {
			return nil, errors.New("execution-profiles.json plan must be an object")
		}
		idRaw, _ := record["id"].(string)
		id := strings.ToLower(strings.TrimSpace(idRaw))
		if !isUUIDv4(id) {
			return nil, errors.New("execution-profiles.json plan id invalid")
		}
		if _, dup := seenPlanIDs[id]; dup {
			return nil, errors.New("execution-profiles.json duplicate plan id " + id)
		}
		seenPlanIDs[id] = struct{}{}
		nameRaw, ok := record["name"].(string)
		if !ok {
			return nil, errors.New("execution-profiles.json plan name invalid")
		}
		name := strings.TrimSpace(nameRaw)
		if name == "" || len([]rune(name)) > 64 {
			return nil, errors.New("execution-profiles.json plan name length invalid")
		}
		profileIDs := make([]string, 0)
		if rawIDs, exists := record["profileIds"]; exists && rawIDs != nil {
			list, ok := rawIDs.([]any)
			if !ok {
				return nil, errors.New("execution-profiles.json plan profileIds must be an array")
			}
			seen := map[string]struct{}{}
			for _, entry := range list {
				text, _ := entry.(string)
				pid := strings.ToLower(strings.TrimSpace(text))
				if !isUUIDv4(pid) {
					return nil, errors.New("execution-profiles.json plan profileId invalid")
				}
				if _, exists := seenIDs[pid]; !exists {
					return nil, errors.New("execution-profiles.json plan references missing profile " + pid)
				}
				if _, dup := seen[pid]; dup {
					continue
				}
				seen[pid] = struct{}{}
				profileIDs = append(profileIDs, pid)
			}
		}
		failurePolicy := "stop"
		if value, ok := record["failurePolicy"].(string); ok && value == "continue" {
			failurePolicy = "continue"
		}
		schedule := normalizeLegacySchedule(record["schedule"], im.Report)
		var timezone *string
		if value, exists := record["timezoneProfileId"]; exists && value != nil {
			text, ok := value.(string)
			trimmed := strings.ToLower(strings.TrimSpace(text))
			if !ok || (trimmed != "" && !isUUIDv4(trimmed)) {
				return nil, errors.New("execution-profiles.json plan timezoneProfileId invalid")
			}
			if trimmed != "" {
				if _, exists := seenIDs[trimmed]; !exists {
					return nil, errors.New("execution-profiles.json plan timezoneProfileId missing profile")
				}
				timezone = &trimmed
			}
		}
		for key := range record {
			switch key {
			case "id", "name", "profileIds", "failurePolicy", "schedule", "timezoneProfileId":
			default:
				im.Report.Drop("user-configs/execution-profiles.json", "plans["+strconv.Itoa(index)+"]."+key, "target plan schema has no such field")
			}
		}
		plans = append(plans, rawPlan{
			ID: id, Name: name, ProfileIDs: profileIDs, FailurePolicy: failurePolicy,
			Schedule: schedule, TimezoneProfileID: timezone,
		})
	}
	for key := range obj {
		switch key {
		case "version", "revision", "activeProfileId", "profiles", "plans":
		default:
			im.Report.Drop("user-configs/execution-profiles.json", key, "target document has no such field")
		}
	}
	activeRaw, _ := obj["activeProfileId"].(string)
	active := strings.ToLower(strings.TrimSpace(activeRaw))
	if _, exists := seenIDs[active]; !exists {
		if activeRaw != "" {
			im.Report.Warn("execution-profiles.json activeProfileId invalid; first profile selected")
		}
		if len(profiles) > 0 {
			active = profiles[0].ID
		} else {
			active = ""
		}
	}
	doc := &legacyDocument{
		Profiles:      profiles,
		Plans:         plans,
		ActiveID:      active,
		SourcePath:    docPath,
		SourceLabel:   "user-configs/execution-profiles.json",
		SourceMtime:   fileMtimeMs(docPath, im.StartMs),
		ProfileMtime:  fileMtimeMs(docPath, im.StartMs),
		MarkerPath:    markerPath,
		MarkerPresent: fileExists(markerPath),
	}
	if revision, ok := finiteInt(obj["revision"]); ok {
		doc.Revision = revision
		doc.HasRevision = true
	}
	return doc, nil
}

func normalizeLegacySchedule(value any, report *Report) map[string]any {
	result := map[string]any{"enabled": false, "times": []string{}, "pausedTimes": []string{}}
	record, ok := value.(map[string]any)
	if !ok {
		if value != nil {
			report.Warn("plan schedule non-object normalized to disabled")
		}
		return result
	}
	if enabled, ok := record["enabled"].(bool); ok && enabled {
		result["enabled"] = true
	}
	times := normalizeScheduleTimes(record["times"], report)
	paused := normalizeScheduleTimes(record["pausedTimes"], report)
	timeSet := map[string]struct{}{}
	for _, t := range times {
		timeSet[t] = struct{}{}
	}
	pausedFiltered := make([]string, 0, len(paused))
	for _, t := range paused {
		if _, dup := timeSet[t]; dup {
			continue
		}
		pausedFiltered = append(pausedFiltered, t)
	}
	result["times"] = times
	result["pausedTimes"] = pausedFiltered
	for key := range record {
		if key != "enabled" && key != "times" && key != "pausedTimes" {
			report.Drop("execution-profiles.json", "schedule."+key, "schedule field not in target schema")
		}
	}
	return result
}

func normalizeScheduleTimes(value any, report *Report) []string {
	list, ok := value.([]any)
	if !ok {
		if value != nil {
			report.Warn("schedule times non-array ignored")
		}
		return []string{}
	}
	out := make([]string, 0, len(list))
	seen := map[string]struct{}{}
	for _, item := range list {
		text, ok := item.(string)
		if !ok {
			report.Warn("schedule time non-string ignored")
			continue
		}
		trimmed := strings.TrimSpace(text)
		if !validScheduleTime(trimmed) {
			if trimmed != "" {
				report.Warn("schedule time invalid ignored: " + trimmed)
			}
			continue
		}
		if _, dup := seen[trimmed]; dup {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

func validScheduleTime(value string) bool {
	if len(value) != 5 || value[2] != ':' {
		return false
	}
	hour := int(value[0]-'0')*10 + int(value[1]-'0')
	minute := int(value[3]-'0')*10 + int(value[4]-'0')
	return value[0] >= '0' && value[0] <= '9' && value[1] >= '0' && value[1] <= '9' &&
		value[3] >= '0' && value[3] <= '9' && value[4] >= '0' && value[4] <= '9' &&
		hour <= 23 && minute <= 59
}

func scheduleEnabled(schedule map[string]any) bool {
	value, _ := schedule["enabled"].(bool)
	return value
}

func scheduleTimes(schedule map[string]any) []string {
	value, _ := schedule["times"].([]string)
	return value
}
