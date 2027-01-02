package logging

import (
	"encoding/json"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"
)

const MaxRawBytes = 4096

type Visibility string

const (
	VisibilityUser  Visibility = "user"
	VisibilityDebug Visibility = "debug"
	VisibilityAll   Visibility = "all"
)

const DefaultSubscriberBufferSize = 256

func ParseVisibility(raw string) (Visibility, bool) {
	switch strings.TrimSpace(raw) {
	case "", string(VisibilityAll):
		return "", true
	case string(VisibilityUser):
		return VisibilityUser, true
	case string(VisibilityDebug):
		return VisibilityDebug, true
	default:
		return "", false
	}
}

type Tone string

const (
	ToneDefault Tone = "default"
	ToneMuted   Tone = "muted"
	ToneInfo    Tone = "info"
	ToneSuccess Tone = "success"
	ToneWarn    Tone = "warn"
	ToneError   Tone = "error"
	ToneRare    Tone = "rare"
)

type CardSplit string

const (
	CardSplitNone   CardSplit = "none"
	CardSplitBefore CardSplit = "before"
	CardSplitAfter  CardSplit = "after"
)

type Record struct {
	Seq        uint64         `json:"seq"`
	Ts         int64          `json:"ts"`
	Level      string         `json:"level"`
	Visibility Visibility     `json:"visibility"`
	Source     string         `json:"source"`
	Kind       string         `json:"kind"`
	Tone       Tone           `json:"tone,omitempty"`
	CardSplit  CardSplit      `json:"cardSplit,omitempty"`
	RunID      string         `json:"runId,omitempty"`
	StepIndex  *int           `json:"stepIndex,omitempty"`
	TaskChain  string         `json:"taskChain,omitempty"`
	TaskID     int            `json:"taskId,omitempty"`
	What       string         `json:"what,omitempty"`
	SubTask    string         `json:"subTask,omitempty"`
	Summary    string         `json:"summary"`
	Data       map[string]any `json:"data,omitempty"`
	Raw        string         `json:"raw,omitempty"`
}

type Subscription struct {
	ch      chan Record
	dropped atomic.Bool
	unsub   func()
}

func (s *Subscription) Records() <-chan Record {
	return s.ch
}

func (s *Subscription) ConsumeDropped() bool {
	return s.dropped.Swap(false)
}

func (s *Subscription) Unsubscribe() {
	if s.unsub != nil {
		s.unsub()
	}
}

type Buffer struct {
	mu          sync.RWMutex
	capacity    int
	records     []Record
	seq         uint64
	subscribers map[*Subscription]struct{}
}

func NewBuffer(capacity int) *Buffer {
	if capacity <= 0 {
		capacity = 5000
	}
	return &Buffer{
		capacity:    capacity,
		records:     make([]Record, 0, capacity),
		subscribers: make(map[*Subscription]struct{}),
	}
}

func (b *Buffer) Subscribe(bufferSize int) *Subscription {
	if bufferSize <= 0 {
		bufferSize = DefaultSubscriberBufferSize
	}
	sub := &Subscription{ch: make(chan Record, bufferSize)}
	b.mu.Lock()
	if b.subscribers == nil {
		b.subscribers = make(map[*Subscription]struct{})
	}
	b.subscribers[sub] = struct{}{}
	b.mu.Unlock()
	var once sync.Once
	sub.unsub = func() {
		once.Do(func() {
			b.mu.Lock()
			delete(b.subscribers, sub)
			close(sub.ch)
			b.mu.Unlock()
		})
	}
	return sub
}

func (b *Buffer) Append(record Record) Record {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.seq++
	record.Seq = b.seq
	if record.Visibility == "" {
		if record.Level == "debug" {
			record.Visibility = VisibilityDebug
		} else {
			record.Visibility = VisibilityUser
		}
	}
	if record.Summary != "" {
		record.Summary = redactRawText(record.Summary)
	}
	if record.Data != nil {
		record.Data = Redact(record.Data)
	}
	if record.Raw != "" {
		record.Raw = RedactRaw(record.Raw)
		record.Raw = TruncateUTF8(record.Raw, MaxRawBytes)
	}
	if len(b.records) < b.capacity {
		b.records = append(b.records, record)
	} else {
		copy(b.records, b.records[1:])
		b.records[len(b.records)-1] = record
	}
	for sub := range b.subscribers {
		select {
		case sub.ch <- record:
		default:
			sub.dropped.Store(true)
		}
	}
	return record
}

type Filter struct {
	RunID      string
	Level      string
	Visibility Visibility
	Source     string
	Kind       string
	TaskChain  string
	SubTask    string
	ProfileID  string
	SinceMs    int64
	UntilMs    int64
	Keyword    string
	AfterSeq   uint64
	BeforeSeq  uint64
	Limit      int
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

func (b *Buffer) ListAfter(afterSeq uint64, filter Filter) []Record {
	b.mu.RLock()
	defer b.mu.RUnlock()
	filter.AfterSeq = afterSeq
	if afterSeq > 0 {
		limit := filter.Limit
		out := make([]Record, 0)
		for _, record := range b.records {
			if !MatchFilter(record, filter) {
				continue
			}
			out = append(out, record)
			if limit > 0 && len(out) == limit {
				break
			}
		}
		return out
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 200
	}
	out := make([]Record, 0, limit)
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
	if filter.BeforeSeq > 0 && record.Seq >= filter.BeforeSeq {
		return false
	}
	if filter.RunID != "" && record.RunID != filter.RunID {
		return false
	}
	if filter.Level != "" && !levelMatches(record.Level, filter.Level) {
		return false
	}
	if filter.Visibility != "" && filter.Visibility != VisibilityAll && record.Visibility != filter.Visibility {
		return false
	}
	if filter.Source != "" && record.Source != filter.Source {
		return false
	}
	if filter.Kind != "" && record.Kind != filter.Kind {
		return false
	}
	if filter.TaskChain != "" && record.TaskChain != filter.TaskChain {
		return false
	}
	if filter.SubTask != "" && record.SubTask != filter.SubTask {
		return false
	}
	if filter.ProfileID != "" {
		if value, ok := record.Data["profileId"].(string); !ok || value != filter.ProfileID {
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
	parts := []string{record.Summary, record.What, record.SubTask, record.TaskChain, record.Kind, record.Raw}
	for _, part := range parts {
		if strings.Contains(strings.ToLower(part), needle) {
			return true
		}
	}
	if len(record.Data) > 0 {
		if encoded, err := json.Marshal(record.Data); err == nil && strings.Contains(strings.ToLower(string(encoded)), needle) {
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
}

var rawSensitiveKVPattern = regexp.MustCompile(`(?i)("?(?:authorization|token|bot_?token|app_?secret|secret|password|cdk|cookie|api_?key)"?\s*[:=]\s*)(?:"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|(?:(?:bearer|basic|token|digest|negotiate)\s+)?[^\s,;}"')）]+)`)

func Redact(fields map[string]any) map[string]any {
	out := make(map[string]any, len(fields))
	for key, value := range fields {
		if isSensitiveKeyExact(key) {
			out[key] = "[redacted]"
			continue
		}
		out[key] = redactValue(value)
	}
	return out
}

func redactValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return Redact(typed)
	case []map[string]any:
		if typed == nil {
			return nil
		}
		out := make([]map[string]any, len(typed))
		for i, item := range typed {
			if item != nil {
				out[i] = Redact(item)
			}
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = redactValue(item)
		}
		return out
	case string:
		return redactRawText(typed)
	default:
		return value
	}
}

func redactRawText(s string) string {
	if s == "" {
		return ""
	}
	return rawSensitiveKVPattern.ReplaceAllString(s, `${1}"[redacted]"`)
}

func RedactRaw(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		var parsed any
		if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil {
			redacted := redactValue(parsed)
			if encoded, err := json.Marshal(redacted); err == nil {
				return string(encoded)
			}
		}
	}
	return redactRawText(raw)
}

func TruncateUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	for cut > 0 && !utf8.ValidString(s[:cut]) {
		cut--
	}
	return s[:cut]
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

func isSensitiveKeyExact(key string) bool {
	_, ok := sensitiveKeys[strings.ToLower(strings.ReplaceAll(key, "_", ""))]
	return ok
}

func isSensitive(key string) bool {
	if isSensitiveKeyExact(key) {
		return true
	}
	lower := strings.ToLower(key)
	return strings.Contains(lower, "token") || strings.Contains(lower, "secret") || strings.Contains(lower, "password")
}

func MarshalRecord(record Record) ([]byte, error) {
	return json.Marshal(record)
}
