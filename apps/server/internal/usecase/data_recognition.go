package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

type DepotItemView struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Count        int    `json:"count"`
	Icon         string `json:"icon,omitempty"`
	IconID       string `json:"iconId,omitempty"`
	ClassifyType string `json:"classifyType,omitempty"`
	SortID       int    `json:"sortId,omitempty"`
	Rarity       int    `json:"rarity,omitempty"`
}

type DepotView struct {
	ProfileID  string          `json:"profileId"`
	CapturedAt *string         `json:"capturedAt"`
	Timestamp  *string         `json:"timestamp"`
	ItemCount  int             `json:"itemCount"`
	Items      []DepotItemView `json:"items"`
}

type RecognitionSummary struct {
	Status string `json:"status"`
	Total  int    `json:"total"`
	Owned  int    `json:"owned"`
}

type OperBoxView struct {
	ProfileID   string             `json:"profileId"`
	CapturedAt  *string            `json:"capturedAt"`
	Timestamp   *string            `json:"timestamp"`
	OperCount   int                `json:"operCount"`
	OperTotal   int                `json:"operTotal"`
	Data        []map[string]any   `json:"data"`
	AllOpers    []map[string]any   `json:"allOpers"`
	Recognition RecognitionSummary `json:"recognition"`
}

func (s *DataService) RecordArtifact(ctx context.Context, profileID string, artifact *stepArtifact, recordKey, clientType string, nowMs int64) error {
	if artifact == nil {
		return nil
	}
	switch artifact.Kind {
	case "drops":
		return s.recordDropArtifact(ctx, profileID, artifact.Payload, recordKey, clientType, nowMs)
	case "depot":
		return s.recordDepotArtifact(ctx, profileID, artifact.Payload, nowMs)
	case "operbox":
		return s.recordOperBoxArtifact(ctx, profileID, artifact.Payload, nowMs)
	}
	return nil
}

type dropArtifactRecord struct {
	Stage        string     `json:"stage"`
	Times        int        `json:"times"`
	Sanity       *int       `json:"sanity"`
	SanityBefore *int       `json:"sanityBefore"`
	MaxSanity    *int       `json:"maxSanity"`
	Medicine     float64    `json:"medicine"`
	Stone        float64    `json:"stone"`
	Source       string     `json:"source"`
	Mode         string     `json:"mode"`
	Items        []DropItem `json:"items"`
	RecordKey    string     `json:"recordKey"`
}

func (s *DataService) recordDropArtifact(ctx context.Context, profileID string, payload json.RawMessage, recordKey, clientType string, nowMs int64) error {
	var document struct {
		Records []dropArtifactRecord `json:"records"`
	}
	if err := json.Unmarshal(payload, &document); err != nil {
		return err
	}
	now := s.clock.Now()
	if nowMs > 0 {
		now = timeFromMillis(nowMs)
	} else {
		nowMs = now.UnixMilli()
	}
	businessDate, _ := gameDay(now, clientType)
	for index, record := range document.Records {
		stage := strings.TrimSpace(record.Stage)
		if stage == "" {
			continue
		}
		key := strings.TrimSpace(record.RecordKey)
		if key == "" {
			key = strings.TrimSpace(recordKey)
		}
		if key != "" && len(document.Records) > 1 {
			key = key + ":" + itoa(index)
		}
		item := DropRecord{
			ProfileID: profileID, BusinessDate: businessDate, OccurredAtMs: nowMs, Stage: stage,
			Times: record.Times, Sanity: cloneIntPtr(record.Sanity), SanityBefore: cloneIntPtr(record.SanityBefore),
			MaxSanity: cloneIntPtr(record.MaxSanity), Medicine: record.Medicine, Stone: record.Stone,
			Source: strings.TrimSpace(record.Source), Mode: strings.TrimSpace(record.Mode),
			Items: append([]DropItem(nil), record.Items...),
		}
		if item.Times <= 0 {
			item.Times = 1
		}
		if item.Source == "" {
			item.Source = "fight"
		}
		if item.Mode == "" {
			item.Mode = "normal"
		}
		if item.Items == nil {
			item.Items = []DropItem{}
		}
		if key != "" {
			item.RecordKey = &key
		}
		if err := s.drops.InsertDropRecord(ctx, item); err != nil && !errors.Is(err, ErrConflict) {
			return err
		}
	}
	return nil
}

func timeFromMillis(ms int64) (result time.Time) {
	return time.UnixMilli(ms).UTC()
}

func (s *DataService) recordDepotArtifact(ctx context.Context, profileID string, payload json.RawMessage, nowMs int64) error {
	var document struct {
		CapturedAtMs int64          `json:"capturedAtMs"`
		Counts       map[string]int `json:"counts"`
	}
	if err := json.Unmarshal(payload, &document); err != nil {
		return err
	}
	capturedAt := document.CapturedAtMs
	if capturedAt <= 0 {
		capturedAt = nowMs
	}
	items, err := s.depotItemsForCounts(ctx, document.Counts)
	if err != nil {
		return err
	}
	depot := map[string]any{
		"timestamp": isoAt(capturedAt), "itemCount": len(items), "items": items,
	}
	encoded, err := json.Marshal(depot)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(encoded)
	return s.snapshots.PutSnapshot(ctx, SnapshotRecord{
		ProfileID: profileID, Kind: "depot", CapturedAtMs: capturedAt,
		PayloadJSON: encoded, SHA256: hex.EncodeToString(sum[:]),
	})
}

func (s *DataService) depotItemsForCounts(ctx context.Context, counts map[string]int) ([]DepotItemView, error) {
	catalog := map[string]GameDataItem{}
	if s.catalog != nil {
		loaded, err := s.catalog.ItemCatalog(ctx)
		if err == nil {
			catalog = loaded
		}
	}
	items := make([]DepotItemView, 0, len(counts))
	for id, count := range counts {
		info, ok := catalog[id]
		item := DepotItemView{ID: id, Name: id, Count: count}
		if ok {
			item.Name = info.Name
			item.Icon = info.Icon
			item.IconID = info.IconID
			item.ClassifyType = info.ClassifyType
			item.SortID = info.SortID
			item.Rarity = info.Rarity
		} else if item.Icon == "" {
			item.Icon = id + ".png"
		}
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].SortID != items[j].SortID {
			if items[i].SortID == 0 {
				return false
			}
			if items[j].SortID == 0 {
				return true
			}
			return items[i].SortID < items[j].SortID
		}
		return items[i].ID < items[j].ID
	})
	return items, nil
}

func normalizeOperBoxCatalog(raw []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(raw))
	for _, entry := range raw {
		id, _ := stringField(entry, "id")
		name, _ := stringField(entry, "name")
		if id == "" && name == "" {
			continue
		}
		normalized := map[string]any{"id": id, "name": name}
		if rarity, ok := intField(entry, "rarity"); ok {
			normalized["rarity"] = rarity
		}
		if own, ok := boolField(entry, "own"); ok {
			normalized["own"] = own
		}
		names := map[string]any{}
		for key, field := range map[string]string{"en": "name_en", "jp": "name_jp", "kr": "name_kr", "tw": "name_tw"} {
			if value, ok := stringField(entry, field); ok {
				names[key] = value
			}
		}
		if len(names) > 0 {
			normalized["names"] = names
		}
		out = append(out, normalized)
	}
	return out
}

func (s *DataService) recordOperBoxArtifact(ctx context.Context, profileID string, payload json.RawMessage, nowMs int64) error {
	var document struct {
		CapturedAtMs int64            `json:"capturedAtMs"`
		Owned        []map[string]any `json:"owned"`
		AllOpers     []map[string]any `json:"allOpers"`
	}
	if err := json.Unmarshal(payload, &document); err != nil {
		return err
	}
	capturedAt := document.CapturedAtMs
	if capturedAt <= 0 {
		capturedAt = nowMs
	}
	owned := normalizeOwnedOpers(document.Owned)
	allOpers := normalizeOperBoxCatalog(document.AllOpers)
	total := len(allOpers)
	if total == 0 {
		total = len(owned)
	}
	status := "complete"
	if len(allOpers) == 0 {
		status = "partial"
	}
	snapshot := map[string]any{
		"timestamp": isoAt(capturedAt), "operCount": len(owned), "data": owned,
		"allOpers": allOpers, "operTotal": total,
		"recognition": map[string]any{"status": status, "total": total, "owned": len(owned)},
	}
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(encoded)
	return s.snapshots.PutSnapshot(ctx, SnapshotRecord{
		ProfileID: profileID, Kind: "operbox", CapturedAtMs: capturedAt,
		PayloadJSON: encoded, SHA256: hex.EncodeToString(sum[:]),
	})
}

func normalizeOwnedOpers(raw []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(raw))
	for _, entry := range raw {
		id, _ := stringField(entry, "id")
		name, _ := stringField(entry, "name")
		if id == "" && name == "" {
			continue
		}
		normalized := map[string]any{"id": id, "name": name, "own": true}
		for _, key := range []string{"elite", "level", "potential", "rarity"} {
			if value, ok := intField(entry, key); ok {
				normalized[key] = value
			}
		}
		out = append(out, normalized)
	}
	return out
}

func (s *DataService) Depot(ctx context.Context, profileID string) (DepotView, *fault.Error) {
	profileItem, profileErr := lookupProfile(ctx, s.profiles, profileID)
	if profileErr != nil {
		return DepotView{}, profileErr
	}
	view := DepotView{ProfileID: profileItem.ID, Items: []DepotItemView{}}
	record, found, err := s.snapshots.GetSnapshot(ctx, profileItem.ID, "depot")
	if err != nil {
		return DepotView{}, fault.Internal("读取仓库快照失败")
	}
	if !found {
		return view, nil
	}
	captured := isoMillis(record.CapturedAtMs)
	view.CapturedAt = &captured
	var payload struct {
		Timestamp string          `json:"timestamp"`
		ItemCount int             `json:"itemCount"`
		Items     []DepotItemView `json:"items"`
		Data      map[string]int  `json:"data"`
	}
	if err := json.Unmarshal(record.PayloadJSON, &payload); err != nil {
		return DepotView{}, fault.Internal("仓库快照损坏")
	}
	if payload.Timestamp != "" {
		timestamp := payload.Timestamp
		view.Timestamp = &timestamp
	} else {
		view.Timestamp = view.CapturedAt
	}
	if len(payload.Items) > 0 {
		view.Items = payload.Items
		view.ItemCount = len(payload.Items)
	} else if len(payload.Data) > 0 {
		items, itemErr := s.depotItemsForCounts(ctx, payload.Data)
		if itemErr == nil {
			view.Items = items
		}
		view.ItemCount = len(items)
	} else if payload.ItemCount > 0 {
		view.ItemCount = payload.ItemCount
	}
	return view, nil
}

func (s *DataService) OperBox(ctx context.Context, profileID string) (OperBoxView, *fault.Error) {
	profileItem, profileErr := lookupProfile(ctx, s.profiles, profileID)
	if profileErr != nil {
		return OperBoxView{}, profileErr
	}
	view := OperBoxView{
		ProfileID: profileItem.ID, Data: []map[string]any{}, AllOpers: []map[string]any{},
		Recognition: RecognitionSummary{Status: "missing"},
	}
	record, found, err := s.snapshots.GetSnapshot(ctx, profileItem.ID, "operbox")
	if err != nil {
		return OperBoxView{}, fault.Internal("读取干员识别快照失败")
	}
	if !found {
		return view, nil
	}
	captured := isoMillis(record.CapturedAtMs)
	view.CapturedAt = &captured
	var payload struct {
		Timestamp   string              `json:"timestamp"`
		OperCount   int                 `json:"operCount"`
		Data        []map[string]any    `json:"data"`
		Operators   []map[string]any    `json:"operators"`
		AllOpers    []map[string]any    `json:"allOpers"`
		OperTotal   int                 `json:"operTotal"`
		Recognition *RecognitionSummary `json:"recognition"`
	}
	if err := json.Unmarshal(record.PayloadJSON, &payload); err != nil {
		return OperBoxView{}, fault.Internal("干员识别快照损坏")
	}
	if payload.Timestamp != "" {
		timestamp := payload.Timestamp
		view.Timestamp = &timestamp
	} else {
		view.Timestamp = view.CapturedAt
	}
	if len(payload.Data) > 0 {
		view.Data = payload.Data
	} else if len(payload.Operators) > 0 {
		view.Data = payload.Operators
	}
	view.AllOpers = payload.AllOpers
	if view.AllOpers == nil {
		view.AllOpers = []map[string]any{}
	}
	view.OperCount = len(view.Data)
	if payload.OperCount > 0 && view.OperCount == 0 {
		view.OperCount = payload.OperCount
	}
	view.OperTotal = payload.OperTotal
	if view.OperTotal == 0 {
		view.OperTotal = len(view.AllOpers)
	}
	if view.OperTotal == 0 {
		view.OperTotal = view.OperCount
	}
	status := "complete"
	if payload.Recognition != nil && payload.Recognition.Status != "" {
		status = payload.Recognition.Status
	} else if len(view.AllOpers) == 0 {
		status = "partial"
	}
	view.Recognition = RecognitionSummary{Status: status, Total: view.OperTotal, Owned: view.OperCount}
	return view, nil
}
