package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"training/user-service/internal/config"
)

func TestDocumentationRoutes(t *testing.T) {
	router := NewRouter(func(context.Context) error { return nil }, slog.New(slog.NewTextHandler(io.Discard, nil)), config.Config{})
	for _, tc := range []struct {
		path, contentType, snippet string
	}{
		{"/openapi.yaml", "application/yaml", "openapi: 3.0.3"},
		{"/swagger/", "text/html", "/openapi.yaml"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), tc.contentType) || !strings.Contains(w.Body.String(), tc.snippet) {
				t.Fatalf("GET %s returned HTTP %d with Content-Type %q", tc.path, w.Code, w.Header().Get("Content-Type"))
			}
		})
	}

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/swagger", nil))
	if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != "/swagger/" {
		t.Fatalf("GET /swagger returned HTTP %d and Location %q", w.Code, w.Header().Get("Location"))
	}
}
