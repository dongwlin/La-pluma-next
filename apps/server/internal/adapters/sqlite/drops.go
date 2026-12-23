package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

const dropColumns = `id, profile_id, business_date, occurred_at_ms, stage, times, sanity, sanity_before, max_sanity, medicine, stone, source, mode, items_json, record_key`

func scanDropRecord(scanner interface{ Scan(dest ...any) error }) (usecase.DropRecord, error) {
	var (
		item                               usecase.DropRecord
		sanity, sanityBefore, maxSanity    sql.NullInt64
		medicine, stone                    sql.NullFloat64
		source, mode, itemsJSON, recordKey sql.NullString
	)
	err := scanner.Scan(
		&item.ID, &item.ProfileID, &item.BusinessDate, &item.OccurredAtMs, &item.Stage, &item.Times,
		&sanity, &sanityBefore, &maxSanity, &medicine, &stone, &source, &mode, &itemsJSON, &recordKey,
	)
	if err != nil {
		return usecase.DropRecord{}, err
	}
	item.Sanity = nullableInt(sanity)
	item.SanityBefore = nullableInt(sanityBefore)
	item.MaxSanity = nullableInt(maxSanity)
	item.Medicine = nullableFloat(medicine)
	item.Stone = nullableFloat(stone)
	item.Source = source.String
	item.Mode = mode.String
	item.RecordKey = nullableString(recordKey)
	if itemsJSON.Valid && strings.TrimSpace(itemsJSON.String) != "" {
		_ = json.Unmarshal([]byte(itemsJSON.String), &item.Items)
	}
	if item.Items == nil {
		item.Items = []usecase.DropItem{}
	}
	return item, nil
}

func nullableFloat(value sql.NullFloat64) float64 {
	if !value.Valid {
		return 0
	}
	return value.Float64
}

func nullableInt(value sql.NullInt64) *int {
	if !value.Valid {
		return nil
	}
	n := int(value.Int64)
	return &n
}

func (s *Store) InsertDropRecord(ctx context.Context, item usecase.DropRecord) error {
	items := item.Items
	if items == nil {
		items = []usecase.DropItem{}
	}
	itemsJSON, err := json.Marshal(items)
	if err != nil {
		return err
	}
	var recordKey any
	if item.RecordKey != nil && strings.TrimSpace(*item.RecordKey) != "" {
		recordKey = strings.TrimSpace(*item.RecordKey)
	}
	var sanity, sanityBefore, maxSanity any
	if item.Sanity != nil {
		sanity = *item.Sanity
	}
	if item.SanityBefore != nil {
		sanityBefore = *item.SanityBefore
	}
	if item.MaxSanity != nil {
		maxSanity = *item.MaxSanity
	}
	_, err = s.SQL.ExecContext(ctx,
		`INSERT INTO drop_records(profile_id, business_date, occurred_at_ms, stage, times, sanity, sanity_before, max_sanity, medicine, stone, source, mode, items_json, record_key)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(profile_id, business_date, record_key) DO NOTHING`,
		item.ProfileID, item.BusinessDate, item.OccurredAtMs, item.Stage, item.Times,
		sanity, sanityBefore, maxSanity, item.Medicine, item.Stone,
		item.Source, item.Mode, string(itemsJSON), recordKey)
	return err
}

func (s *Store) ListDropRecords(ctx context.Context, filter usecase.DropFilter) ([]usecase.DropRecord, bool, error) {
	where := []string{"profile_id = ?"}
	args := []any{filter.ProfileID}
	if strings.TrimSpace(filter.FromDate) != "" {
		where = append(where, "business_date >= ?")
		args = append(args, strings.TrimSpace(filter.FromDate))
	}
	if strings.TrimSpace(filter.ToDate) != "" {
		where = append(where, "business_date <= ?")
		args = append(args, strings.TrimSpace(filter.ToDate))
	}
	if strings.TrimSpace(filter.Stage) != "" {
		where = append(where, "stage = ?")
		args = append(args, strings.TrimSpace(filter.Stage))
	}
	if filter.AfterID > 0 {
		where = append(where, "id < ?")
		args = append(args, filter.AfterID)
	}
	query := `SELECT ` + dropColumns + ` FROM drop_records WHERE ` + strings.Join(where, " AND ") + ` ORDER BY id DESC`
	if filter.Limit > 0 && filter.Item == "" {
		query += ` LIMIT ?`
		args = append(args, filter.Limit+1)
	}
	rows, err := s.SQL.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	items := make([]usecase.DropRecord, 0)
	for rows.Next() {
		item, scanErr := scanDropRecord(rows)
		if scanErr != nil {
			return nil, false, scanErr
		}
		if filter.Item != "" && !dropRecordHasItem(item, filter.Item) {
			continue
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	hasMore := false
	if filter.Limit > 0 && len(items) > filter.Limit {
		hasMore = true
		items = items[:filter.Limit]
	}
	return items, hasMore, nil
}

func dropRecordHasItem(record usecase.DropRecord, needle string) bool {
	needle = strings.TrimSpace(needle)
	for _, item := range record.Items {
		if item.Name == needle || item.ItemID == needle {
			return true
		}
	}
	return false
}
