package httpapi

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/config"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/id"
)

type contextKey string

const (
	requestIDKey   contextKey = "lpn.requestId"
	requestHostKey contextKey = "lpn.requestHost"
	principalKey   contextKey = "lpn.principal"
)

type Principal struct {
	TokenID string
	Role    config.Role
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(data)
}

func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("hijack unsupported")
	}
	return hijacker.Hijack()
}

func (w *statusWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := strings.TrimSpace(r.Header.Get("X-Request-Id"))
		if requestID == "" || len(requestID) > 128 || !isPrintableASCII(requestID) {
			requestID = id.NewV4()
		}
		ctx := context.WithValue(r.Context(), requestIDKey, requestID)
		ctx = context.WithValue(ctx, requestHostKey, r.Host)
		w.Header().Set("X-Request-Id", requestID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func isPrintableASCII(value string) bool {
	for _, ch := range value {
		if ch < 0x21 || ch > 0x7e {
			return false
		}
	}
	return true
}

func accessLogMiddleware(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			writer := &statusWriter{ResponseWriter: w}
			next.ServeHTTP(writer, r)
			if logger == nil {
				return
			}
			status := writer.status
			if status == 0 {
				status = http.StatusOK
			}
			logger.Info("http request",
				"method", r.Method, "path", r.URL.Path, "status", status,
				"durationMs", time.Since(start).Milliseconds(),
				"requestId", requestIDFromContext(r.Context()))
		})
	}
}

func recoverMiddleware(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if recovered := recover(); recovered != nil {
					if logger != nil {
						logger.Error("panic recovered", "requestId", requestIDFromContext(r.Context()), "panic", recovered, "stack", string(debug.Stack()))
					}
					problem := &Problem{
						Type: problemType("internal"), Title: "内部错误", Status: http.StatusInternalServerError,
						Detail: "内部错误", Code: "internal", RequestID: requestIDFromContext(r.Context()),
						Instance: r.URL.Path, Retryable: false,
					}
					writeProblem(w, problem)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

func writeProblem(w http.ResponseWriter, problem *Problem) {
	data, err := json.Marshal(problem)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/problem+json")
	if problem.RequestID != "" {
		w.Header().Set("X-Request-Id", problem.RequestID)
	}
	if problem.Status == http.StatusTooManyRequests {
		w.Header().Set("Retry-After", "1")
	}
	w.WriteHeader(problem.Status)
	_, _ = w.Write(data)
}

func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api" {
			w.Header().Set("Cache-Control", "no-store")
		}
		if strings.HasPrefix(r.URL.Path, "/game-assets/") {
			w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		}
		next.ServeHTTP(w, r)
	})
}

func hostBoundaryMiddleware(cfg config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if cfg.LocalMode && r.URL.Path != "/health" && r.URL.Path != "/readiness" {
				if err := checkLocalAdmin(r, cfg.AllowLocalAdmin); err != nil {
					writeProblem(w, &Problem{
						Type: problemType("auth.local_boundary"), Title: "本地管理员边界不满足", Status: http.StatusForbidden,
						Detail: "无 token 模式只允许回环本地请求", Code: "auth.local_boundary",
						RequestID: requestIDFromContext(r.Context()), Instance: r.URL.Path, Retryable: false,
					})
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func checkLocalAdmin(r *http.Request, allowLocalAdmin bool) error {
	if !remoteIsLoopback(r.RemoteAddr) {
		return errors.New("remote is not loopback")
	}
	if allowLocalAdmin {
		return nil
	}
	if r.Header.Get("Forwarded") != "" || r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("X-Real-IP") != "" {
		return errors.New("forwarded headers present")
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(strings.ToLower(strings.TrimSpace(host)), "[]")
	switch host {
	case "localhost", "127.0.0.1", "::1":
		return nil
	}
	return errors.New("host is not literal loopback")
}

func remoteIsLoopback(address string) bool {
	host := address
	if h, _, err := net.SplitHostPort(address); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func corsMiddleware(origins []string) func(http.Handler) http.Handler {
	allowed := map[string]struct{}{}
	for _, origin := range origins {
		allowed[origin] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if len(allowed) == 0 {
				next.ServeHTTP(w, r)
				return
			}
			origin := r.Header.Get("Origin")
			if origin != "" {
				if _, ok := allowed[origin]; ok {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Set("Vary", "Origin")
					w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
					w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key, X-Request-Id")
				}
			}
			if r.Method == http.MethodOptions && origin != "" {
				if _, ok := allowed[origin]; ok {
					w.WriteHeader(http.StatusNoContent)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

type routeRegistry struct {
	mu    sync.RWMutex
	rules []routeRule
}

type routeRule struct {
	Method      string
	Path        string
	Role        config.Role
	OperationID string
}

func (r *routeRegistry) add(rule routeRule) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rules = append(r.rules, rule)
}

func (r *routeRegistry) match(method, path string) (routeRule, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, rule := range r.rules {
		if rule.Method != method {
			continue
		}
		if pathMatches(rule.Path, path) {
			return rule, true
		}
	}
	return routeRule{}, false
}

func pathMatches(template, path string) bool {
	templateParts := strings.Split(strings.Trim(template, "/"), "/")
	pathParts := strings.Split(strings.Trim(path, "/"), "/")
	if len(templateParts) != len(pathParts) {
		return false
	}
	for i, part := range templateParts {
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			if pathParts[i] == "" {
				return false
			}
			continue
		}
		if part != pathParts[i] {
			return false
		}
	}
	return true
}

func authMiddleware(cfg config.Config, registry *routeRegistry) func(http.Handler) http.Handler {
	hashed := make([][32]byte, len(cfg.Tokens))
	for i, token := range cfg.Tokens {
		hashed[i] = sha256.Sum256([]byte(token.Token))
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rule, matched := registry.match(r.Method, r.URL.Path)
			if !matched || rule.Role == "" {
				next.ServeHTTP(w, r)
				return
			}
			if cfg.LocalMode {
				principal := Principal{TokenID: "local", Role: config.RoleAdmin}
				ctx := context.WithValue(r.Context(), principalKey, principal)
				if matched && !roleSatisfies(principal.Role, rule.Role) {
					writeProblem(w, &Problem{
						Type: problemType("auth.forbidden"), Title: "权限不足", Status: http.StatusForbidden,
						Detail: "当前身份无权访问该端点", Code: "auth.forbidden",
						RequestID: requestIDFromContext(r.Context()), Instance: r.URL.Path, Retryable: false,
					})
					return
				}
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
			header := strings.TrimSpace(r.Header.Get("Authorization"))
			var presented string
			if len(header) >= 7 && strings.EqualFold(header[:7], "bearer ") {
				presented = strings.TrimSpace(header[7:])
			}
			if presented == "" {
				w.Header().Set("WWW-Authenticate", `Bearer realm="la-pluma"`)
				writeProblem(w, &Problem{
					Type: problemType("auth.unauthorized"), Title: "未认证", Status: http.StatusUnauthorized,
					Detail: "缺少 Bearer token", Code: "auth.unauthorized",
					RequestID: requestIDFromContext(r.Context()), Instance: r.URL.Path, Retryable: false,
				})
				return
			}
			presentedHash := sha256.Sum256([]byte(presented))
			matchedIndex := -1
			for i := range hashed {
				if subtle.ConstantTimeCompare(presentedHash[:], hashed[i][:]) == 1 {
					matchedIndex = i
				}
			}
			if matchedIndex == -1 {
				w.Header().Set("WWW-Authenticate", `Bearer realm="la-pluma"`)
				writeProblem(w, &Problem{
					Type: problemType("auth.unauthorized"), Title: "未认证", Status: http.StatusUnauthorized,
					Detail: "Bearer token 无效", Code: "auth.unauthorized",
					RequestID: requestIDFromContext(r.Context()), Instance: r.URL.Path, Retryable: false,
				})
				return
			}
			principal := Principal{TokenID: cfg.Tokens[matchedIndex].ID, Role: cfg.Tokens[matchedIndex].Role}
			if matched && !roleSatisfies(principal.Role, rule.Role) {
				writeProblem(w, &Problem{
					Type: problemType("auth.forbidden"), Title: "权限不足", Status: http.StatusForbidden,
					Detail: "当前 token 无权访问该端点", Code: "auth.forbidden",
					RequestID: requestIDFromContext(r.Context()), Instance: r.URL.Path, Retryable: false,
				})
				return
			}
			ctx := context.WithValue(r.Context(), principalKey, principal)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func roleSatisfies(actual, required config.Role) bool {
	if required == "" {
		return true
	}
	rank := map[config.Role]int{config.RoleRead: 1, config.RoleExecute: 2, config.RoleAdmin: 3}
	return rank[actual] >= rank[required]
}

func principalFromContext(ctx context.Context) Principal {
	value, _ := ctx.Value(principalKey).(Principal)
	if value.Role == "" {
		return Principal{TokenID: "unknown", Role: config.RoleRead}
	}
	return value
}

type rateBucket struct {
	tokens   float64
	lastSeen time.Time
}

type rateLimiter struct {
	mu       sync.Mutex
	buckets  map[string]*rateBucket
	capacity float64
	refill   float64
}

func newRateLimiter(capacity, refillPerSecond float64) *rateLimiter {
	return &rateLimiter{buckets: map[string]*rateBucket{}, capacity: capacity, refill: refillPerSecond}
}

func (l *rateLimiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	bucket, ok := l.buckets[key]
	if !ok {
		bucket = &rateBucket{tokens: l.capacity, lastSeen: now}
		l.buckets[key] = bucket
	}
	elapsed := now.Sub(bucket.lastSeen).Seconds()
	if elapsed > 0 {
		bucket.tokens += elapsed * l.refill
		if bucket.tokens > l.capacity {
			bucket.tokens = l.capacity
		}
		bucket.lastSeen = now
	}
	if bucket.tokens < 1 {
		return false
	}
	bucket.tokens -= 1
	if len(l.buckets) > 4096 {
		for bucketKey, candidate := range l.buckets {
			if now.Sub(candidate.lastSeen) > 10*time.Minute {
				delete(l.buckets, bucketKey)
			}
		}
	}
	return true
}

func rateLimitMiddleware(limit *rateLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if limit != nil {
				host, _, err := net.SplitHostPort(r.RemoteAddr)
				if err != nil {
					host = r.RemoteAddr
				}
				if !limit.allow(host, time.Now()) {
					writeProblem(w, &Problem{
						Type: problemType("request.rate_limited"), Title: "请求过于频繁", Status: http.StatusTooManyRequests,
						Detail: "短时间内请求过多", Code: "request.rate_limited", Retryable: true,
						RequestID: requestIDFromContext(r.Context()), Instance: r.URL.Path,
					})
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}
