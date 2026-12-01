package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"training/user-service/internal/config"

	"github.com/go-chi/chi/v5"
)

func NewRouter(ping func(context.Context) error, logger *slog.Logger, cfg config.Config) *chi.Mux {
	r := chi.NewRouter()
	r.Use(observe(r, logger, cfg.LogBodies), cors(cfg))
	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		WriteError(w, req, APIError{404, "NOT_FOUND", "Resource not found", nil})
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		var allowed []string
		for _, method := range []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "CONNECT", "TRACE"} {
			if r.Match(chi.NewRouteContext(), method, req.URL.EscapedPath()) {
				allowed = append(allowed, method)
			}
		}
		w.Header().Set("Allow", strings.Join(allowed, ", "))
		WriteError(w, req, APIError{405, "METHOD_NOT_ALLOWED", "Method not allowed", nil})
	})
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := ping(ctx); err != nil {
			WriteError(w, r, APIError{503, "SERVICE_UNAVAILABLE", "Database unavailable", nil})
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	registerDocs(r)
	return r
}
