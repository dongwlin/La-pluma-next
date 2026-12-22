package usecase

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

type LogsService struct {
	buffer *logging.Buffer
}

func NewLogsService(buffer *logging.Buffer) *LogsService {
	return &LogsService{buffer: buffer}
}

func (s *LogsService) Append(record logging.Record) uint64 {
	return s.buffer.Append(record)
}

type LogQuery struct {
	RunID     string
	Level     string
	TaskChain string
	SubTask   string
	ProfileID string
	SinceMs   int64
	UntilMs   int64
	Keyword   string
	Cursor    string
	Limit     int
}

type LogPage struct {
	Items      []logging.Record `json:"items"`
	NextCursor string           `json:"nextCursor"`
}

type logCursor struct {
	Ts    int64  `json:"ts"`
	RunID string `json:"runId,omitempty"`
	Seq   uint64 `json:"seq"`
}

func encodeCursor(c logCursor) string {
	data, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(data)
}

func decodeCursor(raw string) (logCursor, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return logCursor{}, true
	}
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return logCursor{}, false
	}
	var cursor logCursor
	if err := json.Unmarshal(data, &cursor); err != nil {
		return logCursor{}, false
	}
	return cursor, true
}

func (s *LogsService) Query(ctx context.Context, query LogQuery) (LogPage, *fault.Error) {
	_ = ctx
	limit := query.Limit
	if limit == 0 {
		limit = 200
	}
	if limit < 1 || limit > 1000 {
		return LogPage{}, fault.Validation("/limit", "validation.invalid_argument", "limit 必须在 1 至 1000 之间")
	}
	cursor, ok := decodeCursor(query.Cursor)
	if !ok {
		return LogPage{}, fault.Validation("/cursor", "validation.invalid_argument", "cursor 不合法")
	}
	items := s.buffer.Query(logging.Filter{
		RunID: query.RunID, Level: query.Level, TaskChain: query.TaskChain, SubTask: query.SubTask,
		ProfileID: query.ProfileID, SinceMs: query.SinceMs, UntilMs: query.UntilMs,
		Keyword: query.Keyword, AfterSeq: cursor.Seq, Limit: limit,
	})
	next := cursor
	if len(items) > 0 {
		last := items[len(items)-1]
		next = logCursor{Ts: last.Ts, RunID: last.RunID, Seq: last.Seq}
	}
	if next.Seq == 0 && len(items) == 0 && query.Cursor == "" {
		next = logCursor{Seq: s.buffer.LastSeq()}
	}
	return LogPage{Items: items, NextCursor: encodeCursor(next)}, nil
}
