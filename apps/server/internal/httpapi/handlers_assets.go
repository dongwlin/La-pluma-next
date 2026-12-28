package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func (a *API) handleGameAsset(w http.ResponseWriter, r *http.Request) {
	kind := chi.URLParam(r, "kind")
	file := chi.URLParam(r, "file")
	if a.deps.AssetService == nil {
		http.NotFound(w, r)
		return
	}
	data, contentType, found, err := a.deps.AssetService.ReadGameAsset(r.Context(), kind, file)
	if err != nil {
		writeProblem(w, &Problem{
			Type: problemType("internal"), Title: "内部错误", Status: http.StatusInternalServerError,
			Detail: "读取游戏资源失败", Code: "internal",
			RequestID: requestIDFromContext(r.Context()), Instance: r.URL.Path, Retryable: false,
		})
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
