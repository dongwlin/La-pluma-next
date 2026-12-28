package logging

import (
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"sync"
)

type Record struct {
	Seq       uint64         `json:"seq"`
	Ts        int64          `json:"ts"`
	Level     string         `json:"level"`
	Source    string         `json:"source"`
	RunID     string         `json:"runId,omitempty"`
	StepIndex *int           `json:"stepIndex,omitempty"`
	TaskChain string         `json:"taskchain,omitempty"`
	Msg       string         `json:"msg,omitempty"`
	What      string         `json:"what,omitempty"`
	SubTask   string         `json:"subtask,omitempty"`
	Message   string         `json:"message,omitempty"`
	Fields    map[string]any `json:"fields,omitempty"`
}

type Buffer struct {
	mu       sync.RWMutex
	capacity int
	records  []Record
	seq      uint64
}

func NewBuffer(capacity int) *Buffer {
	if capacity <= 0 {
		capacity = 5000
	}
	return &Buffer{capacity: capacity, records: make([]Record, 0, capacity)}
}

func (b *Buffer) Append(record Record) Record {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.seq++
	record.Seq = b.seq
	if record.Fields != nil {
		record.Fields = Redact(record.Fields)
	}
	if len(b.records) < b.capacity {
		b.records = append(b.records, record)
	} else {
		copy(b.records, b.records[1:])
		b.records[len(b.records)-1] = record
	}
	return record
}

type Filter struct {
	RunID     string
	Level     string
	TaskChain string
	SubTask   string
	ProfileID string
	SinceMs   int64
	UntilMs   int64
	Keyword   string
	AfterSeq  uint64
	Limit     int
}

func (b *Buffer) Query(filter Filter) []Record {
	b.mu.RLock()
	defer b.mu.RUnlock()
	limit := filter.Limit
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}
	out := make([]Record, 0, limit)
	if filter.AfterSeq > 0 {
		for _, record := range b.records {
			if !MatchFilter(record, filter) {
				continue
			}
			out = append(out, record)
			if len(out) == limit {
				break
			}
		}
		return out
	}
	for i := len(b.records) - 1; i >= 0 && len(out) < limit; i-- {
		record := b.records[i]
		if !MatchFilter(record, filter) {
			continue
		}
		out = append(out, record)
	}
	for left, right := 0, len(out)-1; left < right; left, right = left+1, right-1 {
		out[left], out[right] = out[right], out[left]
	}
	return out
}

func MatchFilter(record Record, filter Filter) bool {
	if record.Seq <= filter.AfterSeq {
		return false
	}
	if filter.RunID != "" && record.RunID != filter.RunID {
		return false
	}
	if filter.Level != "" && !levelMatches(record.Level, filter.Level) {
		return false
	}
	if filter.TaskChain != "" && record.TaskChain != filter.TaskChain {
		return false
	}
	if filter.SubTask != "" && record.SubTask != filter.SubTask {
		return false
	}
	if filter.ProfileID != "" {
		if value, ok := record.Fields["profileId"].(string); !ok || value != filter.ProfileID {
			return false
		}
	}
	if filter.SinceMs > 0 && record.Ts < filter.SinceMs {
		return false
	}
	if filter.UntilMs > 0 && record.Ts > filter.UntilMs {
		return false
	}
	if filter.Keyword != "" && !keywordMatches(record, filter.Keyword) {
		return false
	}
	return true
}

func (b *Buffer) LastSeq() uint64 {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.seq
}

func levelMatches(recordLevel, want string) bool {
	rank := map[string]int{"debug": 10, "info": 20, "warn": 30, "error": 40}
	r, ok := rank[strings.ToLower(recordLevel)]
	if !ok {
		r = 20
	}
	w, ok := rank[strings.ToLower(want)]
	if !ok {
		return strings.EqualFold(recordLevel, want)
	}
	return r >= w
}

func keywordMatches(record Record, keyword string) bool {
	needle := strings.ToLower(keyword)
	parts := []string{record.Msg, record.What, record.SubTask, record.Message, record.TaskChain}
	for _, part := range parts {
		if strings.Contains(strings.ToLower(part), needle) {
			return true
		}
	}
	if len(record.Fields) > 0 {
		if encoded, err := json.Marshal(record.Fields); err == nil && strings.Contains(strings.ToLower(string(encoded)), needle) {
			return true
		}
	}
	return false
}

var sensitiveKeys = map[string]struct{}{
	"authorization": {},
	"token":         {},
	"bottoken":      {},
	"appsecret":     {},
	"secret":        {},
	"password":      {},
	"cdk":           {},
	"cookie":        {},
	"apikey":        {},
	"api_key":       {},
}

func Redact(fields map[string]any) map[string]any {
	out := make(map[string]any, len(fields))
	for key, value := range fields {
		if _, ok := sensitiveKeys[strings.ToLower(strings.ReplaceAll(key, "_", ""))]; ok {
			out[key] = "[redacted]"
			continue
		}
		switch typed := value.(type) {
		case map[string]any:
			out[key] = Redact(typed)
		default:
			out[key] = value
		}
	}
	return out
}

func NewSlog(w io.Writer, level slog.Level) *slog.Logger {
	handler := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level, ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
		if isSensitive(attr.Key) {
			return slog.String(attr.Key, "[redacted]")
		}
		return attr
	}})
	return slog.New(handler)
}

func isSensitive(key string) bool {
	if _, ok := sensitiveKeys[strings.ToLower(strings.ReplaceAll(key, "_", ""))]; ok {
		return true
	}
	lower := strings.ToLower(key)
	return strings.Contains(lower, "token") || strings.Contains(lower, "secret") || strings.Contains(lower, "password")
}

func MarshalRecord(record Record) ([]byte, error) {
	return json.Marshal(record)
}
