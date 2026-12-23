package httpapi

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/config"
)

func signalingGuardMiddleware(cfg config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/webrtc-signaling/api/login", "/webrtc-signaling/connect_client", "/api/device/preview/ticket":
				if !isAllowedSignalingRequest(cfg, r) {
					writeProblem(w, &Problem{
						Type: problemType("auth.signaling_forbidden"), Title: "信令来源不允许", Status: http.StatusForbidden,
						Detail: "该来源不能签发信令凭据或建立预览连接", Code: "auth.signaling_forbidden",
						RequestID: requestIDFromContext(r.Context()), Instance: r.URL.Path, Retryable: false,
					})
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func isAllowedSignalingRequest(cfg config.Config, r *http.Request) bool {
	host := strings.TrimSpace(r.Host)
	if host == "" || strings.ContainsAny(host, "@\\/") {
		return false
	}
	hostname, ok := hostnameFromHost(host)
	if !ok || hostname == "" {
		return false
	}
	if cfg.LocalMode {
		switch hostname {
		case "localhost", "127.0.0.1", "::1":
		default:
			return false
		}
	}
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		if strings.EqualFold(origin, "null") {
			return false
		}
		parsed, err := url.Parse(origin)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.User != nil {
			return false
		}
		originHost, ok := hostnameFromHost(parsed.Host)
		if !ok || !strings.EqualFold(originHost, hostname) {
			return false
		}
	}
	switch strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))) {
	case "", "same-origin", "same-site", "none":
	default:
		return false
	}
	return true
}

func hostnameFromHost(host string) (string, bool) {
	parsed, err := url.Parse("http://" + host)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.Path != "" {
		return "", false
	}
	return strings.ToLower(parsed.Hostname()), true
}
