package httpapi

import (
	"embed"
	"net/http"
)

//go:embed web/index.html web/app.js web/style.css
var webAssets embed.FS

const webContentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; connect-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'"

func (a *API) serveWebFile(w http.ResponseWriter, r *http.Request, name, contentType string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	data, err := webAssets.ReadFile(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Security-Policy", webContentSecurityPolicy)
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = w.Write(data)
	}
}

func (a *API) handleWebIndex(w http.ResponseWriter, r *http.Request) {
	a.serveWebFile(w, r, "web/index.html", "text/html; charset=utf-8")
}

func (a *API) handleWebAppJS(w http.ResponseWriter, r *http.Request) {
	a.serveWebFile(w, r, "web/app.js", "text/javascript; charset=utf-8")
}

func (a *API) handleWebStyle(w http.ResponseWriter, r *http.Request) {
	a.serveWebFile(w, r, "web/style.css", "text/css; charset=utf-8")
}
