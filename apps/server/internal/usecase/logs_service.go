package usecase

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
)

const (
	DefaultLogMaxAgeMs int64 = int64(7 * 24 * time.Hour / time.Millisecond)
	DefaultLogMaxBytes int64 = 500 << 20
	maxLogCleanupDays        = 36500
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

func (s *LogsService) Subscribe(bufferSize int) *logging.Subscription {
	return s.buffer.Subscribe(bufferSize)
}

func (s *LogsService) LastSeq() uint64 {
	return s.buffer.LastSeq()
}

func (s *LogsService) ListAfter(afterSeq uint64, filter logging.Filter) []logging.Record {
	return s.buffer.ListAfter(afterSeq, filter)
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
	BeforeSeq  uint64
	Cursor     string
	Limit      int
}

type LogPage struct {
	Items      []logging.Record `json:"items"`
	NextCursor string           `json:"nextCursor"`
	HasMore    bool             `json:"hasMore"`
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
	visibility, ok := logging.ParseVisibility(query.Visibility)
	if !ok {
		return LogPage{}, fault.Validation("/visibility", "validation.invalid_enum", "visibility 仅支持 user、debug 或 all")
	}
	filter := logging.Filter{
		RunID: query.RunID, Level: query.Level,
		Visibility: visibility,
		Source:     strings.TrimSpace(query.Source),
		Kind:       strings.TrimSpace(query.Kind),
		TaskChain:  query.TaskChain, SubTask: query.SubTask,
		ProfileID: query.ProfileID, SinceMs: query.SinceMs, UntilMs: query.UntilMs,
		Keyword: query.Keyword, AfterSeq: cursor.Seq, BeforeSeq: query.BeforeSeq, Limit: limit,
	}
	if query.RunID != "" && s.files != nil {
		records, found, err := s.files.QueryRun(query.RunID, cursor.Seq, 0)
		if err != nil {
			return LogPage{}, fault.Internal("读取日志文件失败")
		}
		if found {
			matched := make([]logging.Record, 0, limit+1)
			hasMore := false
			for _, record := range records {
				if !logging.MatchFilter(record, filter) {
					continue
				}
				matched = append(matched, record)
				if cursor.Seq > 0 && len(matched) == limit+1 {
					hasMore = true
					matched = matched[:limit]
					break
				}
			}
			items := matched
			if cursor.Seq == 0 {
				hasMore = len(matched) > limit
				if hasMore {
					items = matched[len(matched)-limit:]
				}
			}
			next := cursor
			if len(items) > 0 {
				last := items[len(items)-1]
				next = logCursor{Ts: last.Ts, RunID: last.RunID, Seq: last.Seq}
			}
			return LogPage{Items: items, NextCursor: encodeCursor(next), HasMore: hasMore}, nil
		}
	}
	probeFilter := filter
	probeFilter.Limit = limit + 1
	matched := s.buffer.ListAfter(cursor.Seq, probeFilter)
	hasMore := len(matched) > limit
	items := matched
	if hasMore {
		if cursor.Seq > 0 {
			items = matched[:limit]
		} else {
			items = matched[len(matched)-limit:]
		}
	}
	next := cursor
	if len(items) > 0 {
		last := items[len(items)-1]
		next = logCursor{Ts: last.Ts, RunID: last.RunID, Seq: last.Seq}
	}
	if next.Seq == 0 && len(items) == 0 && query.Cursor == "" && query.BeforeSeq == 0 {
		next = logCursor{Seq: s.buffer.LastSeq()}
	}
	return LogPage{Items: items, NextCursor: encodeCursor(next), HasMore: hasMore}, nil
}

type LogFileView struct {
	RunID     string `json:"runId"`
	Filename  string `json:"filename"`
	SizeBytes int64  `json:"sizeBytes"`
	UpdatedAt string `json:"updatedAt"`
}

type LogFileList struct {
	Items []LogFileView `json:"items"`
}

func (s *LogsService) ListFiles(ctx context.Context) (LogFileList, *fault.Error) {
	_ = ctx
	if s.files == nil {
		return LogFileList{Items: []LogFileView{}}, nil
	}
	files, err := s.files.ListFiles()
	if err != nil {
		return LogFileList{}, fault.Internal("读取日志文件列表失败")
	}
	items := make([]LogFileView, 0, len(files))
	for _, file := range files {
		items = append(items, LogFileView{
			RunID:     file.RunID,
			Filename:  file.Filename,
			SizeBytes: file.SizeBytes,
			UpdatedAt: isoMillis(file.UpdatedAtMs),
		})
	}
	return LogFileList{Items: items}, nil
}

type LogCleanupRequest struct {
	MaxAgeDays *int
	MaxBytes   *int64
}

type LogCleanupResult struct {
	RemovedFiles int   `json:"removedFiles"`
	FreedBytes   int64 `json:"freedBytes"`
}

func (s *LogsService) Cleanup(ctx context.Context, req LogCleanupRequest) (LogCleanupResult, *fault.Error) {
	_ = ctx
	maxAgeMs := DefaultLogMaxAgeMs
	if req.MaxAgeDays != nil {
		if *req.MaxAgeDays < 0 || *req.MaxAgeDays > maxLogCleanupDays {
			return LogCleanupResult{}, fault.Validation("/maxAgeDays", "validation.invalid_argument", "maxAgeDays 必须在 0 至 36500 之间")
		}
		maxAgeMs = int64(*req.MaxAgeDays) * int64(24*time.Hour/time.Millisecond)
	}
	maxBytes := DefaultLogMaxBytes
	if req.MaxBytes != nil {
		if *req.MaxBytes < 0 {
			return LogCleanupResult{}, fault.Validation("/maxBytes", "validation.invalid_argument", "maxBytes 不能为负数")
		}
		maxBytes = *req.MaxBytes
	}
	removedFiles, freedBytes, err := s.Prune(time.Now().UnixMilli(), maxAgeMs, maxBytes)
	if err != nil {
		return LogCleanupResult{}, fault.Internal("清理日志文件失败")
	}
	return LogCleanupResult{RemovedFiles: removedFiles, FreedBytes: freedBytes}, nil
}

func (s *LogsService) Prune(nowMs, maxAgeMs, maxBytes int64) (int, int64, error) {
	if s.files == nil {
		return 0, 0, nil
	}
	return s.files.Prune(nowMs, maxAgeMs, maxBytes)
}
