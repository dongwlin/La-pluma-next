package usecase

import (
	"context"
	"sort"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

type DropRecordView struct {
	ID           int64      `json:"id"`
	ProfileID    string     `json:"profileId"`
	BusinessDate string     `json:"businessDate"`
	Timestamp    string     `json:"timestamp"`
	Stage        string     `json:"stage"`
	Times        int        `json:"times"`
	Sanity       *int       `json:"sanity"`
	SanityBefore *int       `json:"sanityBefore,omitempty"`
	MaxSanity    *int       `json:"maxSanity,omitempty"`
	Medicine     float64    `json:"medicine"`
	Stone        float64    `json:"stone"`
	Source       string     `json:"source"`
	Mode         string     `json:"mode"`
	Items        []DropItem `json:"items"`
	RecordKey    *string    `json:"recordKey,omitempty"`
}

type DropListPage struct {
	Items      []DropRecordView `json:"items"`
	NextCursor *string          `json:"nextCursor"`
}

type DropQuery struct {
	ProfileID string
	From      string
	To        string
	Stage     string
	Item      string
	Cursor    string
	Limit     int
}

func validBusinessDate(value string) bool {
	if len(value) != 10 || value[4] != '-' || value[7] != '-' {
		return false
	}
	for _, index := range []int{0, 1, 2, 3, 5, 6, 8, 9} {
		if value[index] < '0' || value[index] > '9' {
			return false
		}
	}
	return true
}

func (s *DataService) Drops(ctx context.Context, query DropQuery) (DropListPage, *fault.Error) {
	profileItem, profileErr := lookupProfile(ctx, s.profiles, query.ProfileID)
	if profileErr != nil {
		return DropListPage{}, profileErr
	}
	if query.From != "" && !validBusinessDate(query.From) {
		return DropListPage{}, fault.Validation("/from", "validation.invalid_argument", "from 必须是 YYYY-MM-DD")
	}
	if query.To != "" && !validBusinessDate(query.To) {
		return DropListPage{}, fault.Validation("/to", "validation.invalid_argument", "to 必须是 YYYY-MM-DD")
	}
	if query.From != "" && query.To != "" && query.From > query.To {
		return DropListPage{}, fault.Validation("/to", "validation.invalid_argument", "to 不能早于 from")
	}
	limit := query.Limit
	if limit == 0 {
		limit = 100
	}
	if limit < 1 || limit > 200 {
		return DropListPage{}, fault.Validation("/limit", "validation.invalid_argument", "limit 必须在 1 至 200 之间")
	}
	afterID, ok := decodeSeqCursor(query.Cursor)
	if !ok {
		return DropListPage{}, fault.Validation("/cursor", "validation.invalid_argument", "cursor 不合法")
	}
	records, hasMore, err := s.drops.ListDropRecords(ctx, DropFilter{
		ProfileID: profileItem.ID, FromDate: query.From, ToDate: query.To,
		Stage: query.Stage, Item: query.Item, AfterID: afterID, Limit: limit,
	})
	if err != nil {
		return DropListPage{}, fault.Internal("读取掉落记录失败")
	}
	views := make([]DropRecordView, 0, len(records))
	for _, record := range records {
		items := record.Items
		if items == nil {
			items = []DropItem{}
		}
		views = append(views, DropRecordView{
			ID: record.ID, ProfileID: record.ProfileID, BusinessDate: record.BusinessDate,
			Timestamp: isoMillis(record.OccurredAtMs), Stage: record.Stage, Times: record.Times,
			Sanity: record.Sanity, SanityBefore: record.SanityBefore, MaxSanity: record.MaxSanity,
			Medicine: record.Medicine, Stone: record.Stone, Source: record.Source, Mode: record.Mode,
			Items: items, RecordKey: record.RecordKey,
		})
	}
	page := DropListPage{Items: views}
	if hasMore && len(records) > 0 {
		cursor := encodeSeqCursor(records[len(records)-1].ID)
		page.NextCursor = &cursor
	}
	return page, nil
}

type DropStatsTotal struct {
	Battles  int     `json:"battles"`
	Sanity   int     `json:"sanity"`
	Medicine float64 `json:"medicine"`
	Stone    float64 `json:"stone"`
	Records  int     `json:"records"`
}

type DropStatsItem struct {
	Name   string         `json:"name"`
	ID     string         `json:"id,omitempty"`
	Count  int            `json:"count"`
	Stages map[string]int `json:"stages"`
	IconID string         `json:"iconId,omitempty"`
	Rarity int            `json:"rarity,omitempty"`
}

type DropStatsStage struct {
	Battles int            `json:"battles"`
	Sanity  int            `json:"sanity"`
	Items   map[string]int `json:"items"`
}

type DropStatsDay struct {
	Date     string         `json:"date"`
	Sanity   int            `json:"sanity"`
	Medicine float64        `json:"medicine"`
	Stone    float64        `json:"stone"`
	Battles  int            `json:"battles"`
	Items    map[string]int `json:"items"`
}

type DropStatsGroup struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Count   int    `json:"count"`
	Battles int    `json:"battles"`
	Sanity  int    `json:"sanity"`
}

type DropStatsView struct {
	GroupBy    string                    `json:"groupBy"`
	From       *string                   `json:"from"`
	To         *string                   `json:"to"`
	DateRange  map[string]any            `json:"dateRange"`
	Total      DropStatsTotal            `json:"total"`
	Items      map[string]DropStatsItem  `json:"items"`
	Stages     map[string]DropStatsStage `json:"stages"`
	Groups     []DropStatsGroup          `json:"groups"`
	DailyTrend []DropStatsDay            `json:"dailyTrend"`
}

func (s *DataService) DropStats(ctx context.Context, query DropQuery, groupBy string) (DropStatsView, *fault.Error) {
	if groupBy == "" {
		groupBy = "item"
	}
	if groupBy != "item" && groupBy != "stage" {
		return DropStatsView{}, fault.Validation("/groupBy", "validation.invalid_argument", "groupBy 必须是 stage 或 item")
	}
	profileItem, profileErr := lookupProfile(ctx, s.profiles, query.ProfileID)
	if profileErr != nil {
		return DropStatsView{}, profileErr
	}
	if query.From != "" && !validBusinessDate(query.From) {
		return DropStatsView{}, fault.Validation("/from", "validation.invalid_argument", "from 必须是 YYYY-MM-DD")
	}
	if query.To != "" && !validBusinessDate(query.To) {
		return DropStatsView{}, fault.Validation("/to", "validation.invalid_argument", "to 必须是 YYYY-MM-DD")
	}
	if query.From != "" && query.To != "" && query.From > query.To {
		return DropStatsView{}, fault.Validation("/to", "validation.invalid_argument", "to 不能早于 from")
	}
	records, _, err := s.drops.ListDropRecords(ctx, DropFilter{
		ProfileID: profileItem.ID, FromDate: query.From, ToDate: query.To, Stage: query.Stage, Limit: 0,
	})
	if err != nil {
		return DropStatsView{}, fault.Internal("读取掉落记录失败")
	}
	catalog := map[string]GameDataItem{}
	if s.catalog != nil {
		if loaded, loadErr := s.catalog.ItemCatalog(ctx); loadErr == nil {
			catalog = loaded
		}
	}
	view := DropStatsView{
		GroupBy: groupBy, Items: map[string]DropStatsItem{}, Stages: map[string]DropStatsStage{},
		Groups: []DropStatsGroup{}, DailyTrend: []DropStatsDay{},
	}
	if query.From != "" {
		from := query.From
		view.From = &from
	}
	if query.To != "" {
		to := query.To
		view.To = &to
	}
	days := map[string]*DropStatsDay{}
	var minDate, maxDate string
	limited := make([]DropRecord, 0, len(records))
	for _, record := range records {
		if query.Item != "" && !dropRecordMatchesItem(record, query.Item) {
			continue
		}
		limited = append(limited, record)
	}
	sort.SliceStable(limited, func(i, j int) bool {
		if limited[i].BusinessDate != limited[j].BusinessDate {
			return limited[i].BusinessDate < limited[j].BusinessDate
		}
		return limited[i].OccurredAtMs < limited[j].OccurredAtMs
	})
	for _, record := range limited {
		if minDate == "" || record.BusinessDate < minDate {
			minDate = record.BusinessDate
		}
		if maxDate == "" || record.BusinessDate > maxDate {
			maxDate = record.BusinessDate
		}
		view.Total.Records++
		view.Total.Battles += record.Times
		if record.Sanity != nil {
			view.Total.Sanity += *record.Sanity
		}
		view.Total.Medicine += record.Medicine
		view.Total.Stone += record.Stone
		day := days[record.BusinessDate]
		if day == nil {
			day = &DropStatsDay{Date: record.BusinessDate, Items: map[string]int{}}
			days[record.BusinessDate] = day
		}
		day.Battles += record.Times
		if record.Sanity != nil {
			day.Sanity += *record.Sanity
		}
		day.Medicine += record.Medicine
		day.Stone += record.Stone
		stage := view.Stages[record.Stage]
		if stage.Items == nil {
			stage.Items = map[string]int{}
		}
		stage.Battles += record.Times
		if record.Sanity != nil {
			stage.Sanity += *record.Sanity
		}
		for _, item := range record.Items {
			if item.Name == "" {
				continue
			}
			delayItem := view.Items[item.Name]
			if delayItem.Stages == nil {
				delayItem.Stages = map[string]int{}
			}
			if delayItem.Name == "" {
				delayItem.Name = item.Name
			}
			if delayItem.ID == "" {
				delayItem.ID = item.ItemID
			}
			delayItem.Count += item.Count
			delayItem.Stages[record.Stage] += item.Count
			if info, ok := catalog[delayItem.ID]; ok {
				delayItem.IconID = info.IconID
				delayItem.Rarity = info.Rarity
			}
			view.Items[item.Name] = delayItem
			stage.Items[item.Name] += item.Count
			day.Items[item.Name] += item.Count
		}
		view.Stages[record.Stage] = stage
	}
	for _, date := range sortedDateKeys(days) {
		day := days[date]
		view.DailyTrend = append(view.DailyTrend, *day)
		itemNames := sortedItemNames(day.Items)
		items := map[string]int{}
		for _, name := range itemNames {
			items[name] = day.Items[name]
		}
		view.DailyTrend[len(view.DailyTrend)-1].Items = items
	}
	view.DateRange = map[string]any{
		"start": nullableDate(minDate), "end": nullableDate(maxDate), "days": len(days),
	}
	if groupBy == "item" {
		names := make([]string, 0, len(view.Items))
		for name := range view.Items {
			names = append(names, name)
		}
		sort.SliceStable(names, func(i, j int) bool {
			left, right := view.Items[names[i]], view.Items[names[j]]
			if left.Count != right.Count {
				return left.Count > right.Count
			}
			return left.Name < right.Name
		})
		for _, name := range names {
			item := view.Items[name]
			view.Groups = append(view.Groups, DropStatsGroup{Key: item.ID, Name: item.Name, Count: item.Count})
		}
	} else {
		stages := make([]string, 0, len(view.Stages))
		for stage := range view.Stages {
			stages = append(stages, stage)
		}
		sort.SliceStable(stages, func(i, j int) bool {
			left, right := view.Stages[stages[i]], view.Stages[stages[j]]
			if left.Battles != right.Battles {
				return left.Battles > right.Battles
			}
			return stages[i] < stages[j]
		})
		for _, stage := range stages {
			data := view.Stages[stage]
			view.Groups = append(view.Groups, DropStatsGroup{Key: stage, Name: stage, Battles: data.Battles, Sanity: data.Sanity})
		}
	}
	return view, nil
}

func sortedDateKeys(days map[string]*DropStatsDay) []string {
	keys := make([]string, 0, len(days))
	for key := range days {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sortedItemNames(items map[string]int) []string {
	keys := make([]string, 0, len(items))
	for key := range items {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func nullableDate(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func dropRecordMatchesItem(record DropRecord, needle string) bool {
	needle = strings.TrimSpace(needle)
	for _, item := range record.Items {
		if item.Name == needle || item.ItemID == needle {
			return true
		}
	}
	return false
}
