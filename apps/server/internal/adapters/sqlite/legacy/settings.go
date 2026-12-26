package legacy

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
)

type settingsRow struct {
	Namespace string
	Document  map[string]any
}

func (im *Importer) ImportSettings(ctx context.Context, tx *sql.Tx) error {
	discovery := im.discoverProfiles()
	rows := make([]settingsRow, 0, 7)
	notifications, err := im.normalizeNotifications()
	if err != nil {
		return err
	}
	rows = append(rows, settingsRow{Namespace: "notifications", Document: notifications})
	maintenance, err := im.normalizeMaintenance()
	if err != nil {
		return err
	}
	rows = append(rows, settingsRow{Namespace: "maintenance", Document: maintenance})
	ui, err := im.normalizeUI()
	if err != nil {
		return err
	}
	rows = append(rows, settingsRow{Namespace: "ui", Document: ui})
	rows = append(rows, settingsRow{Namespace: "preview", Document: map[string]any{
		"defaultMode":             "snapshot",
		"snapshotIntervalSeconds": 10,
	}})
	rows = append(rows, settingsRow{Namespace: "automation", Document: map[string]any{}})
	training, err := im.normalizeTraining(discovery)
	if err != nil {
		return err
	}
	rows = append(rows, settingsRow{Namespace: "training", Document: training})
	rows = append(rows, settingsRow{Namespace: "daily_task_marks", Document: map[string]any{}})

	if fileExists(filepath.Join(im.userConfigsDir(), "activity-cache.json")) {
		im.Report.Drop("user-configs/activity-cache.json", "*", "activity cache is rebuildable and not migrated")
	}
	if quotes := filepath.Join(im.Paths.DataDir, "operatorQuotes.json"); fileExists(quotes) {
		sum, bytes, err := fileSHA256(quotes)
		if err == nil {
			im.Report.AddFile(2, FileReport{
				Path: "operatorQuotes.json", SHA256: sum, Rows: map[string]int{"archived": 1},
				Skipped: []string{"operatorQuotes.json not parsed"},
			})
			im.Report.Warn("operatorQuotes.json archived without parsing (" + sum + ", " + strconv.FormatInt(bytes, 10) + " bytes)")
		}
	}

	for _, row := range rows {
		doc, err := canonicalObject(row.Document)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO settings(namespace, revision, document_json, updated_at_ms) VALUES (?, 1, ?, ?)`,
			row.Namespace, doc, im.StartMs); err != nil {
			return err
		}
	}
	im.Report.AddFile(2, FileReport{
		Path: "user-configs/*.json", Rows: map[string]int{"settings": len(rows)},
	})
	if discovery.SourceRevision != nil {
		im.Report.SourceRevision = discovery.SourceRevision
	}
	return nil
}

func (im *Importer) normalizeNotifications() (map[string]any, error) {
	path := filepath.Join(im.userConfigsDir(), "notification.json")
	doc := map[string]any{}
	if fileExists(path) {
		parsed, err := readJSONObject(path)
		if err != nil {
			return nil, errors.New("notification.json is corrupt: " + err.Error())
		}
		doc = parsed
		sum, _, _ := fileSHA256(path)
		im.Report.AddFile(2, FileReport{Path: "user-configs/notification.json", SHA256: sum, Rows: map[string]int{}})
	} else {
		im.Report.Warn("user-configs/notification.json missing; defaults used")
	}
	out := make(map[string]any, len(doc)+1)
	for key, value := range doc {
		out[key] = value
	}
	enabled, _ := doc["enabled"].(bool)
	out["enabled"] = enabled
	channels := map[string]any{}
	if raw, ok := doc["channels"].(map[string]any); ok {
		for name, value := range raw {
			record, ok := value.(map[string]any)
			if !ok {
				continue
			}
			channel := make(map[string]any, len(record))
			for key, field := range record {
				channel[key] = field
			}
			channelEnabled, _ := record["enabled"].(bool)
			channel["enabled"] = channelEnabled
			channels[name] = channel
		}
	}
	if _, ok := channels["feishu"]; !ok {
		channels["feishu"] = map[string]any{
			"enabled": false, "appId": "", "appSecret": "", "chatId": "", "msgType": "text",
		}
	}
	if _, ok := channels["telegram"]; !ok {
		channels["telegram"] = map[string]any{"enabled": false, "botToken": "", "chatId": ""}
	}
	out["channels"] = channels
	return out, nil
}

func (im *Importer) normalizeUI() (map[string]any, error) {
	ui := map[string]any{
		"displayName": "",
		"operatorId":  "char_002_amiya",
		"signature":   "",
	}
	combat, err := im.readOptionalUIPreference("combat-tasks.json")
	if err != nil {
		return nil, err
	}
	roguelike, err := im.readOptionalUIPreference("roguelike-tasks.json")
	if err != nil {
		return nil, err
	}
	ui["combatTasks"] = combat
	ui["roguelikeTasks"] = roguelike
	return ui, nil
}

func (im *Importer) readOptionalUIPreference(name string) (map[string]any, error) {
	path := filepath.Join(im.userConfigsDir(), name)
	if !fileExists(path) {
		im.Report.Warn("user-configs/" + name + " missing; empty document used")
		return map[string]any{}, nil
	}
	obj, err := readJSONObject(path)
	if err != nil {
		if qerr := quarantineCopy(path, im.Paths.DataDir, im.Report, "user-configs/"+name+" is corrupt; quarantined"); qerr != nil {
			return nil, qerr
		}
		return map[string]any{}, nil
	}
	sum, _, _ := fileSHA256(path)
	im.Report.AddFile(2, FileReport{Path: "user-configs/" + name, SHA256: sum, Rows: map[string]int{}})
	return obj, nil
}

func (im *Importer) normalizeTraining(disc discovery) (map[string]any, error) {
	profiles := map[string]any{}
	usedRoot := false
	for _, ref := range disc.Profiles {
		var source string
		profilePath := filepath.Join(im.profilesDataDir(), ref.ID, "training-queue.json")
		rootPath := filepath.Join(im.userConfigsDir(), "training-queue.json")
		switch {
		case fileExists(profilePath):
			source = profilePath
		case ref.ID == disc.ActiveID && fileExists(rootPath):
			source = rootPath
			usedRoot = true
		}
		if source == "" {
			profiles[ref.ID] = defaultTrainingDoc(im.StartMs)
			continue
		}
		obj, err := readJSONObject(source)
		if err != nil {
			return nil, errors.New("training-queue.json is corrupt: " + err.Error())
		}
		normalized, drops := im.normalizeTrainingDoc(obj)
		profiles[ref.ID] = normalized
		sum, _, _ := fileSHA256(source)
		rel := relativePath(im.Paths.DataDir, source)
		im.Report.AddFile(2, FileReport{Path: rel, SHA256: sum, Rows: map[string]int{}})
		for _, field := range drops {
			im.Report.Drop(rel, field, "training field not part of target schema")
		}
	}
	if usedRoot {
		im.Report.Warn("root training-queue.json used as fallback for active profile")
	}
	if fileExists(filepath.Join(im.userConfigsDir(), "training-queue.json")) && !usedRoot {
		im.Report.AddFile(2, FileReport{
			Path: "user-configs/training-queue.json", Rows: map[string]int{},
			Skipped: []string{"per-profile training-queue.json takes precedence"},
		})
	}
	return map[string]any{"profiles": profiles}, nil
}

func defaultTrainingDoc(nowMs int64) map[string]any {
	return map[string]any{
		"queue": []any{},
		"settings": map[string]any{
			"autoSwitch":       true,
			"notifyOnComplete": true,
			"useMedicine":      0,
			"useStone":         0,
		},
		"lastUpdated": clockISO(nowMs),
	}
}

func (im *Importer) normalizeTrainingDoc(input map[string]any) (map[string]any, []string) {
	out := make(map[string]any, len(input))
	drops := make([]string, 0)
	for key, value := range input {
		out[key] = value
	}
	queueOut := []any{}
	if rawQueue, ok := input["queue"].([]any); ok {
		for index, item := range rawQueue {
			record, ok := item.(map[string]any)
			if !ok {
				drops = append(drops, "queue["+strconv.Itoa(index)+"]")
				continue
			}
			operatorID, ok := record["operatorId"].(string)
			if !ok || strings.TrimSpace(operatorID) == "" {
				drops = append(drops, "queue["+strconv.Itoa(index)+"].operatorId")
				continue
			}
			entry := make(map[string]any, len(record)+1)
			for key, value := range record {
				entry[key] = value
			}
			entry["operatorId"] = operatorID
			if _, ok := entry["targetElite"]; !ok {
				entry["targetElite"] = 2
			}
			queueOut = append(queueOut, entry)
		}
	}
	out["queue"] = queueOut
	settingsOut := map[string]any{}
	if rawSettings, ok := input["settings"].(map[string]any); ok {
		for key, value := range rawSettings {
			if key == "notify" {
				continue
			}
			settingsOut[key] = value
		}
		if notify, ok := rawSettings["notify"].(bool); ok {
			if _, exists := rawSettings["notifyOnComplete"].(bool); !exists {
				settingsOut["notifyOnComplete"] = notify
			}
		}
	}
	autoSwitch, ok := settingsOut["autoSwitch"].(bool)
	if !ok {
		autoSwitch = true
	}
	settingsOut["autoSwitch"] = autoSwitch
	notify, ok := settingsOut["notifyOnComplete"].(bool)
	if !ok {
		notify = true
	}
	settingsOut["notifyOnComplete"] = notify
	for _, key := range []string{"useMedicine", "useStone"} {
		if f, ok := finiteNumber(settingsOut[key]); ok {
			settingsOut[key] = f
		} else {
			settingsOut[key] = 0
		}
	}
	out["settings"] = settingsOut
	if _, ok := out["lastUpdated"].(string); !ok {
		out["lastUpdated"] = clockISO(im.StartMs)
	}
	if rawFlow, ok := input["trainingFlow"].(map[string]any); ok {
		flow := map[string]any{}
		for _, key := range []string{"taskId", "taskName", "flowName", "mode", "status", "syncedRevision", "error"} {
			if value, exists := rawFlow[key]; exists {
				flow[key] = value
			}
		}
		for key := range rawFlow {
			if _, kept := flow[key]; !kept {
				drops = append(drops, "trainingFlow."+key)
			}
		}
		out["trainingFlow"] = flow
	}
	if flowErr, ok := input["flowSyncError"]; ok {
		if text, ok := flowErr.(string); ok {
			out["flowSyncError"] = text
		} else {
			drops = append(drops, "flowSyncError")
		}
	}
	return out, drops
}
