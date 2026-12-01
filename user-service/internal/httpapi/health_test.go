package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"training/user-service/internal/config"
)

func TestHealthDuringDatabaseOutage(t *testing.T) {
	var dbErr error
	var pings int
	router := NewRouter(func(ctx context.Context) error {
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("readiness check needs a deadline")
		}
		pings++
		return dbErr
	}, slog.Default(), config.Config{})
	for _, check := range []struct {
		path          string
		dbErr         error
		status, pings int
	}{
		{"/readyz", nil, 200, 1},
		{"/readyz", errors.New("connection lost"), 503, 2},
		{"/healthz", errors.New("connection lost"), 200, 2},
		{"/readyz", nil, 200, 3},
	} {
		dbErr = check.dbErr
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, check.path, nil))
		if response.Code != check.status || pings != check.pings {
			t.Fatalf("%s: status=%d pings=%d, want %d and %d", check.path, response.Code, pings, check.status, check.pings)
		}
	}
}
