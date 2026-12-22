package legacy

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type dropRow struct {
	ProfileID    string
	BusinessDate string
	OccurredAtMs int64
	Stage        string
	Times        int64
	Sanity       *int64
	SanityBefore *int64
	MaxSanity    *int64
	Medicine     float64
	Stone        float64
	Source       string
	Mode         string
	ItemsJSON    string
	RecordKey    *string
	SourceLabel  string
	SourceIndex  int
}

type dropDay struct {
	Date    string
	Records []dropRow
	Summary map[string]any
}

func (im *Importer) activeProfileID(ctx context.Context, tx *sql.Tx) string {
	var id string
	err := tx.QueryRowContext(ctx, `SELECT id FROM profiles WHERE active = 1 LIMIT 1`).Scan(&id)
	if err != nil {
		return ""
	}
	return id
}

func (im *Importer) ImportDropRecords(ctx context.Context, tx *sql.Tx) error {
	activeID := im.activeProfileID(ctx, tx)
	type candidate struct {
		Path      string
		ProfileID string
		Root      bool
	}
	candidates := make([]candidate, 0)
	profileDir := im.profilesDataDir()
	if entries, err := os.ReadDir(profileDir); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			dirName := strings.ToLower(entry.Name())
			if !isUUIDv4(dirName) {
				im.Report.Warn("drop-records profile directory invalid: " + entry.Name())
				continue
			}
			dropDir := filepath.Join(profileDir, entry.Name(), "drop-records")
			files, _ := os.ReadDir(dropDir)
			for _, file := range files {
				if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") {
					continue
				}
				candidates = append(candidates, candidate{Path: filepath.Join(dropDir, file.Name()), ProfileID: dirName})
			}
		}
	}
	rootDir := im.legacyRootDropRecordsDir()
	if files, err := os.ReadDir(rootDir); err == nil && activeID != "" {
		profileFileNames := map[string]struct{}{}
		for _, file := range candidates {
			if file.ProfileID == activeID {
				profileFileNames[filepath.Base(file.Path)] = struct{}{}
			}
		}
		for _, file := range files {
			if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") {
				continue
			}
			if _, exists := profileFileNames[file.Name()]; exists {
				im.Report.AddFile(4, FileReport{
					Path: relativePath(im.Paths.DataDir, filepath.Join(rootDir, file.Name())), Rows: map[string]int{},
					Skipped: []string{"root fallback duplicate of profile drop-record"},
				})
				continue
			}
			candidates = append(candidates, candidate{Path: filepath.Join(rootDir, file.Name()), ProfileID: activeID, Root: true})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].Path < candidates[j].Path })
	allRows := make([]dropRow, 0)
	fileReports := map[string]FileReport{}
	quarantinedAny := false
	for _, item := range candidates {
		rel := relativePath(im.Paths.DataDir, item.Path)
		sum, _, shaErr := fileSHA256(item.Path)
		if shaErr != nil {
			im.Report.Warn("drop-record file unreadable: " + rel)
			continue
		}
		day, err := parseDropRecordFile(item.Path, item.ProfileID, rel)
		if err != nil {
			if qerr := quarantineCopy(item.Path, im.Paths.DataDir, im.Report, "drop-record file quarantined: "+rel+" ("+err.Error()+")"); qerr != nil {
				return qerr
			}
			fileReports[rel] = FileReport{
				Path: rel, SHA256: sum, Rows: map[string]int{},
				Quarantined: []string{err.Error()},
			}
			quarantinedAny = true
			continue
		}
		if len(day.Records) == 0 {
			fileReports[rel] = FileReport{
				Path: rel, SHA256: sum, Rows: map[string]int{"drop_records": 0},
				Skipped: []string{"empty records"},
			}
			im.Report.ZeroRow(rel)
			continue
		}
		if day.Summary != nil {
			im.checkDropSummary(day, rel)
		}
		fileReports[rel] = FileReport{Path: rel, SHA256: sum, Rows: map[string]int{}}
		allRows = append(allRows, day.Records...)
	}
	sort.SliceStable(allRows, func(i, j int) bool {
		if allRows[i].ProfileID != allRows[j].ProfileID {
			return allRows[i].ProfileID < allRows[j].ProfileID
		}
		if allRows[i].BusinessDate != allRows[j].BusinessDate {
			return allRows[i].BusinessDate < allRows[j].BusinessDate
		}
		if allRows[i].OccurredAtMs != allRows[j].OccurredAtMs {
			return allRows[i].OccurredAtMs < allRows[j].OccurredAtMs
		}
		if allRows[i].SourceLabel != allRows[j].SourceLabel {
			return allRows[i].SourceLabel < allRows[j].SourceLabel
		}
		return allRows[i].SourceIndex < allRows[j].SourceIndex
	})
	kept := make([]dropRow, 0, len(allRows))
	seenKeys := map[string]dropRow{}
	inserted := 0
	for _, row := range allRows {
		if row.RecordKey != nil {
			key := row.ProfileID + "\x00" + row.BusinessDate + "\x00" + *row.RecordKey
			if previous, exists := seenKeys[key]; exists {
				im.Report.Conflict(Conflict{
					Kind: "recordKey", Kept: previous.SourceLabel + "#" + itoaSmall(previous.SourceIndex),
					Dropped: row.SourceLabel + "#" + itoaSmall(row.SourceIndex),
					Reason:  "duplicate recordKey; earliest timestamp kept",
				})
				continue
			}
			seenKeys[key] = row
		}
		kept = append(kept, row)
	}
	for _, row := range kept {
		var recordKey any
		if row.RecordKey != nil {
			recordKey = *row.RecordKey
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO drop_records(profile_id, business_date, occurred_at_ms, stage, times, sanity, sanity_before, max_sanity, medicine, stone, source, mode, items_json, record_key)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			row.ProfileID, row.BusinessDate, row.OccurredAtMs, row.Stage, row.Times,
			nullableInt(row.Sanity), nullableInt(row.SanityBefore), nullableInt(row.MaxSanity),
			row.Medicine, row.Stone, row.Source, row.Mode, row.ItemsJSON, recordKey); err != nil {
			return err
		}
		inserted++
		report, ok := fileReports[row.SourceLabel]
		if !ok {
			report = FileReport{Path: row.SourceLabel, Rows: map[string]int{}}
			fileReports[row.SourceLabel] = report
		}
		rows := fileReports[row.SourceLabel].Rows
		rows["drop_records"] = rows["drop_records"] + 1
		fileReports[row.SourceLabel] = FileReport{
			Path: row.SourceLabel, SHA256: report.SHA256, Rows: rows,
			Skipped: report.Skipped, Quarantined: report.Quarantined,
		}
	}
	keys := make([]string, 0, len(fileReports))
	for key := range fileReports {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		im.Report.AddFile(4, fileReports[key])
	}
	_ = quarantinedAny
	if inserted == 0 && len(candidates) > 0 && !quarantinedAny {
		im.Report.Warn("drop-record inputs produced zero rows")
	}
	return nil
}

func itoaSmall(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	var buf [20]byte
	i := len(buf)
	for value > 0 {
		i--
		buf[i] = byte('0' + value%10)
		value /= 10
	}
	if negative {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func nullableInt(value *int64) any {
	if value == nil {
		return nil
	}
	return *value
}

func parseDropRecordFile(path, profileID, rel string) (dropDay, error) {
	obj, err := readJSONObject(path)
	if err != nil {
		return dropDay{}, err
	}
	fileName := strings.TrimSuffix(filepath.Base(path), ".json")
	date := ""
	if value, ok := obj["date"].(string); ok && validDate(value) {
		date = value
	} else if validDate(fileName) {
		date = fileName
	}
	if date == "" {
		return dropDay{}, errors.New("business date cannot be determined")
	}
	rawRecords, ok := obj["records"].([]any)
	if !ok {
		return dropDay{}, errors.New("records must be an array")
	}
	day := dropDay{Date: date}
	for index, raw := range rawRecords {
		record, ok := raw.(map[string]any)
		if !ok {
			return dropDay{}, errors.New("record must be an object")
		}
		row, err := parseDropRecordEntry(record, profileID, date, rel, index)
		if err != nil {
			return dropDay{}, err
		}
		day.Records = append(day.Records, row)
	}
	if summary, ok := obj["summary"].(map[string]any); ok {
		day.Summary = summary
	}
	return day, nil
}

func parseDropRecordEntry(record map[string]any, profileID, date, rel string, index int) (dropRow, error) {
	timestampText, ok := record["timestamp"].(string)
	if !ok {
		return dropRow{}, errors.New("record timestamp missing")
	}
	occurredAt, ok := parseISOMs(timestampText)
	if !ok {
		return dropRow{}, errors.New("record timestamp invalid")
	}
	stage, ok := record["stage"].(string)
	if !ok || strings.TrimSpace(stage) == "" {
		return dropRow{}, errors.New("record stage invalid")
	}
	times, ok := finiteInt(record["times"])
	if !ok {
		return dropRow{}, errors.New("record times invalid")
	}
	sanity, err := optionalInt(record, "sanity")
	if err != nil {
		return dropRow{}, err
	}
	sanityBefore, err := optionalInt(record, "sanityBefore")
	if err != nil {
		return dropRow{}, err
	}
	maxSanity, err := optionalInt(record, "maxSanity")
	if err != nil {
		return dropRow{}, err
	}
	medicine, ok := finiteNumber(record["medicine"])
	if !ok {
		return dropRow{}, errors.New("record medicine invalid")
	}
	stone, ok := finiteNumber(record["stone"])
	if !ok {
		return dropRow{}, errors.New("record stone invalid")
	}
	rawItems, ok := record["items"].([]any)
	if !ok {
		return dropRow{}, errors.New("record items must be an array")
	}
	items := make([]map[string]any, 0, len(rawItems))
	for _, rawItem := range rawItems {
		item, ok := rawItem.(map[string]any)
		if !ok {
			return dropRow{}, errors.New("drop item must be an object")
		}
		name, ok := item["name"].(string)
		if !ok {
			return dropRow{}, errors.New("drop item name invalid")
		}
		count, ok := finiteNumber(item["count"])
		if !ok {
			return dropRow{}, errors.New("drop item count invalid")
		}
		if math.IsNaN(count) || math.IsInf(count, 0) {
			return dropRow{}, errors.New("drop item count invalid")
		}
		clean := cloneRecord(item)
		clean["name"] = name
		clean["count"] = count
		if rawID, exists := clean["itemId"]; exists {
			text, ok := rawID.(string)
			if !ok {
				return dropRow{}, errors.New("drop item itemId invalid")
			}
			if strings.TrimSpace(text) == "" {
				delete(clean, "itemId")
			} else {
				clean["itemId"] = text
			}
		}
		items = append(items, clean)
	}
	source := "fight"
	if value, exists := record["source"]; exists && value != nil {
		text, ok := value.(string)
		if !ok {
			return dropRow{}, errors.New("record source invalid")
		}
		source = text
	}
	mode := "normal"
	if value, exists := record["mode"]; exists && value != nil {
		text, ok := value.(string)
		if !ok {
			return dropRow{}, errors.New("record mode invalid")
		}
		mode = text
	}
	var recordKey *string
	if value, exists := record["recordKey"]; exists && value != nil {
		text, ok := value.(string)
		if !ok {
			return dropRow{}, errors.New("record recordKey invalid")
		}
		trimmed := strings.TrimSpace(text)
		if trimmed != "" {
			recordKey = &trimmed
		}
	}
	itemsBytes, err := json.Marshal(items)
	if err != nil {
		return dropRow{}, err
	}
	return dropRow{
		ProfileID: profileID, BusinessDate: date, OccurredAtMs: occurredAt,
		Stage: strings.TrimSpace(stage), Times: times,
		Sanity: sanity, SanityBefore: sanityBefore, MaxSanity: maxSanity,
		Medicine: medicine, Stone: stone, Source: source, Mode: mode,
		ItemsJSON: string(itemsBytes), RecordKey: recordKey, SourceLabel: rel, SourceIndex: index,
	}, nil
}

func optionalInt(record map[string]any, key string) (*int64, error) {
	value, exists := record[key]
	if !exists || value == nil {
		return nil, nil
	}
	n, ok := finiteInt(value)
	if !ok {
		return nil, errors.New("record " + key + " invalid")
	}
	return &n, nil
}

func validDate(value string) bool {
	if len(value) != 10 || value[4] != '-' || value[7] != '-' {
		return false
	}
	for i, ch := range value {
		if i == 4 || i == 7 {
			continue
		}
		if ch < '0' || ch > '9' {
			return false
		}
	}
	month := int(value[5]-'0')*10 + int(value[6]-'0')
	day := int(value[8]-'0')*10 + int(value[9]-'0')
	return month >= 1 && month <= 12 && day >= 1 && day <= 31
}

func (im *Importer) checkDropSummary(day dropDay, rel string) {
	var totalSanity, totalMedicine, totalStone, totalBattles float64
	itemsSummary := map[string]float64{}
	for _, row := range day.Records {
		if row.Sanity != nil {
			totalSanity += float64(*row.Sanity)
		}
		totalMedicine += row.Medicine
		totalStone += row.Stone
		totalBattles += float64(row.Times)
		var items []map[string]any
		if err := json.Unmarshal([]byte(row.ItemsJSON), &items); err == nil {
			for _, item := range items {
				name, _ := item["name"].(string)
				if count, ok := finiteNumber(item["count"]); ok {
					itemsSummary[name] += count
				}
			}
		}
	}
	summary := day.Summary
	if value, ok := finiteNumber(summary["totalSanity"]); ok && value != totalSanity {
		im.Report.Warn("drop summary totalSanity mismatch in " + rel)
	}
	if value, ok := finiteNumber(summary["totalMedicine"]); ok && value != totalMedicine {
		im.Report.Warn("drop summary totalMedicine mismatch in " + rel)
	}
	if value, ok := finiteNumber(summary["totalStone"]); ok && value != totalStone {
		im.Report.Warn("drop summary totalStone mismatch in " + rel)
	}
	if value, ok := finiteNumber(summary["totalBattles"]); ok && value != totalBattles {
		im.Report.Warn("drop summary totalBattles mismatch in " + rel)
	}
	if rawItems, ok := summary["itemsSummary"].(map[string]any); ok {
		for name, raw := range rawItems {
			if value, ok := finiteNumber(raw); ok && value != itemsSummary[name] {
				im.Report.Warn("drop summary itemsSummary mismatch in " + rel + ": " + name)
			}
		}
	}
}
