package httpapi

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"
)

//go:embed all:web/dist
var webAssets embed.FS

const webContentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; style-src-attr 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self'; font-src 'self'; manifest-src 'self'; worker-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

const webFallbackHTML = `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>La Pluma Next</title>
<style>body{font-family:system-ui,sans-serif;max-width:44rem;margin:4rem auto;padding:0 1rem;line-height:1.6;color:#1f2933;background:#f7f8fa}code{background:#e9edf2;padding:.15rem .4rem;border-radius:4px}</style></head>
<body><h1>前端产物尚未构建</h1><p>服务端二进制已启动，但没有嵌入前端产物。请在仓库根目录执行 <code>pnpm build</code> 或使用发布镜像。</p></body></html>`

var (
	webInlineStylePattern  = regexp.MustCompile(`(?is)<style\b[^>]*>(.*?)</style>`)
	webInlineScriptPattern = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script>`)
)

type webFile struct {
	name        string
	contentType string
	data        []byte
	modified    time.Time
}

type webBundle struct {
	index    *webFile
	csp      string
	embedded bool
}

func loadWebBundle() *webBundle {
	bundle := &webBundle{csp: webContentSecurityPolicy}
	sub, err := fs.Sub(webAssets, "web/dist")
	if err != nil {
		return bundle
	}
	decoded, readErr := fs.ReadFile(sub, "index.html")
	if readErr != nil {
		return bundle
	}
	bundle.index = &webFile{
		name: "index.html", contentType: "text/html; charset=utf-8",
		data: decoded, modified: time.Now(),
	}
	bundle.embedded = true
	bundle.csp = buildWebCSP(decoded)
	return bundle
}

func buildWebCSP(index []byte) string {
	var scriptHashes, styleHashes []string
	styleHashes = append(styleHashes,
		"'sha256-47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU='",
		"'sha256-StEaX+se6YS7pqjzrzMIA0KaX9zF/8zAhvQXZAe5epY='",
	)
	for _, match := range webInlineStylePattern.FindAllSubmatch(index, -1) {
		styleHashes = append(styleHashes, cspHash(match[1]))
	}
	for _, match := range webInlineScriptPattern.FindAllSubmatch(index, -1) {
		attrs := strings.ToLower(string(match[1]))
		if strings.Contains(attrs, "src=") {
			continue
		}
		scriptHashes = append(scriptHashes, cspHash(match[2]))
	}
	scriptSrc := "'self'"
	if len(scriptHashes) > 0 {
		scriptSrc += " " + strings.Join(uniqueStrings(scriptHashes), " ")
	}
	styleSrc := "'self'"
	if len(styleHashes) > 0 {
		styleSrc += " " + strings.Join(uniqueStrings(styleHashes), " ")
	}
	return "default-src 'self'; script-src " + scriptSrc + "; style-src " + styleSrc +
		"; style-src-attr 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self'; font-src 'self'; manifest-src 'self'; worker-src 'self'" +
		"; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"
}

func cspHash(content []byte) string {
	sum := sha256.Sum256(content)
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

func (a *API) webBundle() *webBundle {
	a.webOnce.Do(func() {
		a.web = loadWebBundle()
	})
	return a.web
}

func (a *API) serveWeb(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	basePath := a.deps.Config.BasePath
	requestPath := r.URL.Path
	relative := requestPath
	if basePath != "" {
		if requestPath == basePath {
			target := basePath + "/"
			if r.URL.RawQuery != "" {
				target += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, target, http.StatusMovedPermanently)
			return
		}
		if !strings.HasPrefix(requestPath, basePath+"/") {
			a.writeWebNotFound(w, r)
			return
		}
		relative = strings.TrimPrefix(requestPath, basePath)
	}
	if basePath == "" && isRootReservedPath(relative) {
		a.writeWebNotFound(w, r)
		return
	}
	bundle := a.webBundle()
	if !bundle.embedded || bundle.index == nil {
		a.serveWebFallback(w, r)
		return
	}
	cleaned := path.Clean("/" + relative)
	if cleaned == "/" {
		a.serveWebFile(w, r, bundle.index, bundle.csp, true)
		return
	}
	sub, err := fs.Sub(webAssets, "web/dist")
	if err != nil {
		a.serveWebFallback(w, r)
		return
	}
	name := strings.TrimPrefix(cleaned, "/")
	if data, readErr := fs.ReadFile(sub, name); readErr == nil {
		file := &webFile{
			name: name, contentType: webContentType(name), data: data,
			modified: time.Now(),
		}
		a.serveWebFile(w, r, file, "", false)
		return
	}
	if path.Ext(name) != "" {
		a.writeWebNotFound(w, r)
		return
	}
	a.serveWebFile(w, r, bundle.index, bundle.csp, true)
}

func (a *API) serveWebFallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", webContentSecurityPolicy)
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusServiceUnavailable)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(webFallbackHTML))
	}
}

func (a *API) serveWebFile(w http.ResponseWriter, r *http.Request, file *webFile, csp string, isIndex bool) {
	w.Header().Set("Content-Type", file.contentType)
	if csp != "" {
		w.Header().Set("Content-Security-Policy", csp)
	}
	switch {
	case isIndex || file.name == "sw.js" || file.name == "manifest.webmanifest" || strings.HasPrefix(file.name, "workbox-"):
		w.Header().Set("Cache-Control", "no-cache")
	case strings.HasPrefix(file.name, "assets/"):
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	default:
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeContent(w, r, file.name, file.modified, bytes.NewReader(file.data))
}

func (a *API) writeWebNotFound(w http.ResponseWriter, r *http.Request) {
	writeProblem(w, &Problem{
		Type: problemType("request.not_found"), Title: "资源不存在", Status: http.StatusNotFound,
		Detail: "资源不存在", Code: "request.not_found",
		RequestID: requestIDFromContext(r.Context()), Instance: r.URL.Path, Retryable: false,
	})
}

func isRootReservedPath(value string) bool {
	for _, prefix := range []string{"/api", "/health", "/readiness", "/webrtc-signaling", "/game-assets"} {
		if value == prefix || strings.HasPrefix(value, prefix+"/") {
			return true
		}
	}
	return false
}

func webContentType(name string) string {
	base := path.Base(name)
	switch {
	case strings.HasSuffix(base, ".js"), strings.HasSuffix(base, ".mjs"):
		return "text/javascript; charset=utf-8"
	case strings.HasSuffix(base, ".css"):
		return "text/css; charset=utf-8"
	case strings.HasSuffix(base, ".html"):
		return "text/html; charset=utf-8"
	case strings.HasSuffix(base, ".json"):
		return "application/json; charset=utf-8"
	case strings.HasSuffix(base, ".webmanifest"):
		return "application/manifest+json; charset=utf-8"
	case strings.HasSuffix(base, ".svg"):
		return "image/svg+xml"
	case strings.HasSuffix(base, ".png"):
		return "image/png"
	case strings.HasSuffix(base, ".ico"):
		return "image/x-icon"
	case strings.HasSuffix(base, ".woff"):
		return "font/woff"
	case strings.HasSuffix(base, ".woff2"):
		return "font/woff2"
	case strings.HasSuffix(base, ".txt"):
		return "text/plain; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}
