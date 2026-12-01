package grpcapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pb "training/proto/users/v1"
	"training/user-service/internal/postgres"
	"training/user-service/internal/service"
)

func TestGetUserWithPostgres(t *testing.T) {
	if os.Getenv("TEST_POSTGRES") != "1" {
		t.Skip("requires PostgreSQL")
	}
	cfg, err := pgxpool.ParseConfig("")
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	cfg.ConnConfig.Tracer = postgres.Tracer{Logger: logger, LogParams: true}
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	_, err = pool.Exec(t.Context(), `CREATE TEMP TABLE users AS SELECT id, 'Иван'::text first_name, 'Тестов'::text last_name,
  'u07@example.test'::text email, 'employee'::text role, false is_active, now() created_at, now() updated_at,
  CASE WHEN id=2 THEN now() END deleted_at FROM generate_series(1,2) id`)
	if err != nil {
		t.Fatal(err)
	}
	users := service.NewUsers(postgres.NewUsers(pool))
	client := testClient(t, NewServer(users.GetUser, logger, true))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, "x-request-id", "u07-sql")
	user, err := client.GetUser(ctx, &pb.GetUserRequest{Id: 1})
	if err != nil || user.GetId() != 1 || user.GetIsActive() || user.GetRole() != pb.Role_ROLE_EMPLOYEE {
		t.Fatal(user, err)
	}
	var events []string
	dec := json.NewDecoder(bytes.NewReader(logs.Bytes()))
	for {
		var row map[string]any
		if err := dec.Decode(&row); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		if row["request_id"] == "u07-sql" {
			events = append(events, row["event"].(string))
		}
	}
	if !slices.Equal(events, []string{"grpc.server.request", "db.query", "db.result", "grpc.server.response"}) {
		t.Fatal(events)
	}
	for _, tc := range []struct {
		id   int32
		want codes.Code
	}{{2, codes.NotFound}, {3, codes.NotFound}, {-1, codes.InvalidArgument}} {
		_, err := client.GetUser(ctx, &pb.GetUserRequest{Id: tc.id})
		if status.Code(err) != tc.want {
			t.Fatal(tc, err)
		}
	}
}

func TestDatabaseConnectionRefused(t *testing.T) {
	// Loopback port 1 has no PostgreSQL listener in the test container.
	pool, err := pgxpool.New(t.Context(), "postgres://test@127.0.0.1:1/test?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	users := service.NewUsers(postgres.NewUsers(pool))
	client := testClient(t, NewServer(users.GetUser, slog.Default(), false))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err = client.GetUser(ctx, &pb.GetUserRequest{Id: 1})
	if status.Code(err) != codes.Unavailable {
		t.Fatal(err)
	}
}
