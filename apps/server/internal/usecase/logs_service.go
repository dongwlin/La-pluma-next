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
	files  LogFileStore
}

func NewLogsService(buffer *logging.Buffer, stores ...LogFileStore) *LogsService {
	service := &LogsService{buffer: buffer}
	if len(stores) > 0 {
		service.files = stores[0]
	}
	return service
}

func (s *LogsService) Append(record logging.Record) uint64 {
	stored := s.buffer.Append(record)
	if s.files != nil && stored.RunID != "" {
		_ = s.files.Append(stored)
	}
	return stored.Seq
}

type LogQuery struct {
	RunID      string
	Level      string
	Visibility string
	Source     string
	Kind       string
	TaskChain  string
	SubTask    string
	ProfileID  string
	SinceMs    int64
	UntilMs    int64
	Keyword    string
	Cursor     string
	Limit      int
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
	filter := logging.Filter{
		RunID: query.RunID, Level: query.Level,
		Visibility: logging.Visibility(strings.TrimSpace(query.Visibility)),
		Source:     strings.TrimSpace(query.Source),
		Kind:       strings.TrimSpace(query.Kind),
		TaskChain:  query.TaskChain, SubTask: query.SubTask,
		ProfileID: query.ProfileID, SinceMs: query.SinceMs, UntilMs: query.UntilMs,
		Keyword: query.Keyword, AfterSeq: cursor.Seq, Limit: limit,
	}
	if query.RunID != "" && s.files != nil {
		records, found, err := s.files.QueryRun(query.RunID, cursor.Seq, 0)
		if err != nil {
			return LogPage{}, fault.Internal("读取日志文件失败")
		}
		if found {
			matched := make([]logging.Record, 0, limit)
			for _, record := range records {
				if !logging.MatchFilter(record, filter) {
					continue
				}
				matched = append(matched, record)
				if cursor.Seq > 0 && len(matched) == limit {
					break
				}
			}
			items := matched
			if cursor.Seq == 0 && len(matched) > limit {
				items = matched[len(matched)-limit:]
			}
			next := cursor
			if len(items) > 0 {
				last := items[len(items)-1]
				next = logCursor{Ts: last.Ts, RunID: last.RunID, Seq: last.Seq}
			}
			return LogPage{Items: items, NextCursor: encodeCursor(next)}, nil
		}
	}
	items := s.buffer.Query(filter)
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

func (s *LogsService) Prune(nowMs, maxAgeMs, maxBytes int64) {
	if s.files != nil {
		s.files.Prune(nowMs, maxAgeMs, maxBytes)
	}
}
