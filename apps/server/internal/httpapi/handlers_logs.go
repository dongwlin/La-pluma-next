package httpapi

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

const (
	logStreamBufferSize = 512
	sseKeepaliveEvery   = 15 * time.Second
)

type logsFilesOutput struct {
	Body usecase.LogFileList
}

func (a *API) handleLogsFiles(ctx context.Context, _ *struct{}) (*logsFilesOutput, error) {
	list, err := a.deps.LogsService.ListFiles(ctx)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &logsFilesOutput{Body: list}, nil
}

type CleanupLogsBody struct {
	MaxAgeDays *int   `json:"maxAgeDays,omitempty"`
	MaxBytes   *int64 `json:"maxBytes,omitempty"`
}

type logsCleanupInput struct {
	Body *CleanupLogsBody `required:"false"`
}

type logsCleanupOutput struct {
	Body usecase.LogCleanupResult
}

func (a *API) handleLogsCleanup(ctx context.Context, in *logsCleanupInput) (*logsCleanupOutput, error) {
	req := usecase.LogCleanupRequest{}
	if in.Body != nil {
		req.MaxAgeDays = in.Body.MaxAgeDays
		req.MaxBytes = in.Body.MaxBytes
	}
	result, err := a.deps.LogsService.Cleanup(ctx, req)
	if err != nil {
		return nil, ProblemFromFault(err)
	}
	return &logsCleanupOutput{Body: result}, nil
}

func (a *API) handleLogsStream(w http.ResponseWriter, r *http.Request) {
	runID := strings.TrimSpace(r.URL.Query().Get("runId"))
	visibility, ok := parseStreamVisibility(r.URL.Query().Get("visibility"))
	if !ok {
		writeValidationProblem(w, r, "/visibility", "validation.invalid_enum", "visibility 仅支持 user、debug 或 all")
		return
	}
	afterSeq, pointer, err := parseStreamAfterSeq(r)
	if err != nil {
		writeValidationProblem(w, r, pointer, "validation.invalid_argument", "seq 必须是非负整数")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		problem := ProblemFromFault(fault.Internal("当前连接不支持流式响应"))
		problem.RequestID = requestIDFromContext(r.Context())
		problem.Instance = r.URL.Path
		writeProblem(w, problem)
		return
	}
	controller := http.NewResponseController(w)
	_ = controller.SetWriteDeadline(time.Time{})

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	ch, unsubscribe := a.deps.LogsService.Subscribe(logStreamBufferSize)
	defer unsubscribe()

	filter := logging.Filter{
		RunID:      runID,
		Visibility: visibility,
	}
	replay := a.deps.LogsService.ListAfter(afterSeq, filter)
	lastSentSeq := afterSeq
	for _, record := range replay {
		if record.Seq <= lastSentSeq {
			continue
		}
		if err := writeSSELogEvent(w, record); err != nil {
			return
		}
		lastSentSeq = record.Seq
	}
	if len(replay) > 0 {
		flusher.Flush()
	}

	ticker := time.NewTicker(sseKeepaliveEvery)
	defer ticker.Stop()
	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case record, open := <-ch:
			if !open {
				return
			}
			if record.Seq <= lastSentSeq {
				continue
			}
			if !logging.MatchFilter(record, filter) {
				continue
			}
			if err := writeSSELogEvent(w, record); err != nil {
				return
			}
			lastSentSeq = record.Seq
			flusher.Flush()
		case <-ticker.C:
			if _, err := io.WriteString(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func parseStreamVisibility(raw string) (logging.Visibility, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return logging.VisibilityUser, true
	}
	return logging.ParseVisibility(trimmed)
}

func parseStreamAfterSeq(r *http.Request) (uint64, string, error) {
	if raw := strings.TrimSpace(r.Header.Get("Last-Event-ID")); raw != "" {
		seq, err := strconv.ParseUint(raw, 10, 64)
		return seq, "/Last-Event-ID", err
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("afterSeq")); raw != "" {
		seq, err := strconv.ParseUint(raw, 10, 64)
		return seq, "/afterSeq", err
	}
	return 0, "", nil
}

func writeSSELogEvent(w io.Writer, record logging.Record) error {
	payload, err := logging.MarshalRecord(record)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "id: %d\nevent: log\ndata: %s\n\n", record.Seq, payload)
	return err
}

func writeValidationProblem(w http.ResponseWriter, r *http.Request, pointer, code, message string) {
	problem := ProblemFromFault(fault.Validation(pointer, code, message))
	problem.RequestID = requestIDFromContext(r.Context())
	problem.Instance = r.URL.Path
	writeProblem(w, problem)
}
