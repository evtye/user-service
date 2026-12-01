package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"training/user-service/internal/config"
	"training/user-service/internal/httpapi"
	"training/user-service/internal/postgres"
)

// This read-only integration test uses the same PG* environment as the service.
func TestHTTPToPostgres(t *testing.T) {
	if os.Getenv("TEST_POSTGRES") != "1" {
		t.Skip("set TEST_POSTGRES=1 with a running PostgreSQL database")
	}
	for _, cfg := range []config.Config{{LogBodies: true, LogSQLParams: true}, {LogBodies: true}, {LogSQLParams: true}, {}} {
		var buf bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})).With("service", "user-service")
		pc, err := pgxpool.ParseConfig("")
		if err != nil {
			t.Fatal(err)
		}
		pc.ConnConfig.Tracer = postgres.Tracer{Logger: logger, LogParams: cfg.LogSQLParams}
		pool, err := pgxpool.NewWithConfig(t.Context(), pc)
		if err != nil {
			t.Fatal(err)
		}
		router := httpapi.NewRouter(func(ctx context.Context) error {
			for _, commit := range []bool{true, false} {
				tx, err := pool.Begin(ctx)
				if err != nil {
					return err
				}
				var n int
				if err = tx.QueryRow(ctx, "select $1::int", 42).Scan(&n); err != nil {
					return err
				}
				var s string
				if err = tx.QueryRow(ctx, "select $1::text as password", "test-private-value").Scan(&s); err != nil {
					return err
				}
				if commit {
					err = tx.Commit(ctx)
				} else {
					err = tx.Rollback(ctx)
				}
				if err != nil {
					return err
				}
			}
			return nil
		}, logger, cfg)
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/readyz", nil)
		req.Header.Set("X-Request-ID", "trace-test")
		router.ServeHTTP(w, req)
		pool.Close()
		if w.Code != 200 || strings.Contains(buf.String(), "test-private-value") {
			t.Fatal("SQL failed or secret logged", w.Code)
		}
		seen := map[string]bool{}
		dec := json.NewDecoder(&buf)
		for {
			var row map[string]any
			err := dec.Decode(&row)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			if row["request_id"] != "trace-test" || row["service"] != "user-service" {
				t.Fatal(row)
			}
			event := row["event"].(string)
			seen[event] = true
			switch event {
			case "http.request", "http.response":
				if _, ok := row["body"]; ok != cfg.LogBodies {
					t.Fatal(row)
				}
				if event == "http.response" && (row["status"] != float64(200) || row["duration_ms"] == nil) {
					t.Fatal(row)
				}
			case "db.query":
				sql := strings.ToLower(row["sql"].(string))
				seen[sql] = true
				args, ok := row["args"].([]any)
				if ok != cfg.LogSQLParams {
					t.Fatal(row)
				}
				if ok && sql == "select $1::int" && (len(args) != 1 || args[0] != float64(42)) {
					t.Fatal(row)
				}
				if ok && sql == "[redacted]" && (len(args) != 1 || args[0] != "[REDACTED]") {
					t.Fatal(row)
				}
			case "db.result":
				if row["duration_ms"] == nil || row["rows_affected"] == nil {
					t.Fatal(row)
				}
			}
		}
		for _, want := range []string{"http.request", "http.response", "db.query", "db.result", "select $1::int", "[redacted]", "begin", "commit", "rollback"} {
			if !seen[want] {
				t.Fatalf("missing %s: %v", want, seen)
			}
		}
	}
}
