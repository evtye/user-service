package grpcapi

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	pb "training/proto/users/v1"
	"training/user-service/internal/requestlog"
	"training/user-service/internal/service"
)

func TestGetUserTransport(t *testing.T) {
	for _, bodies := range []bool{true, false} {
		var logs bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&logs, nil))
		lookup := func(ctx context.Context, id int32) (service.User, error) {
			switch id {
			case 0:
				return service.User{}, service.ErrInvalidInput
			case 10:
				return service.User{}, service.ErrUserNotFound
			case 11:
				return service.User{}, errors.New("private db information")
			case 12:
				return service.User{}, service.ErrDatabaseUnavailable
			case 13:
				return service.User{}, context.DeadlineExceeded
			case 14:
				return service.User{}, context.Canceled
			}
			return service.User{ID: id, FirstName: "Анна", LastName: "Тестова", Email: "demo@example.test", Role: "employee", IsActive: false}, nil
		}
		server := NewServer(lookup, logger, bodies)
		client := testClient(t, server)
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		ctx = metadata.NewOutgoingContext(ctx, metadata.Pairs("x-request-id", "test-u07", "authorization", "private-metadata"))
		for id, want := range map[int32]codes.Code{5: codes.OK, 0: codes.InvalidArgument, 10: codes.NotFound, 11: codes.Internal, 12: codes.Unavailable, 13: codes.DeadlineExceeded, 14: codes.Canceled} {
			var header metadata.MD
			u, err := client.GetUser(ctx, &pb.GetUserRequest{Id: id}, grpc.Header(&header))
			if status.Code(err) != want || strings.Contains(status.Convert(err).Message(), "private") {
				t.Fatalf("id %d: %v", id, err)
			}
			if got := header.Get("x-request-id"); len(got) != 1 || got[0] != "test-u07" {
				t.Fatalf("response metadata: %v", header)
			}
			if want == codes.OK && (u.GetIsActive() || u.GetId() != 5 || u.GetRole() != pb.Role_ROLE_EMPLOYEE || u.GetFirstName() != "Анна") {
				t.Fatal(u)
			}
		}
		cancel()
		output := logs.String()
		if !strings.Contains(output, "grpc.server.request") || !strings.Contains(output, "grpc.server.response") || !strings.Contains(output, "test-u07") || strings.Contains(output, "private-metadata") || strings.Contains(output, "demo@example.test") != bodies {
			t.Fatal(output)
		}
	}
}

func TestRequestIDReachesLookup(t *testing.T) {
	ids := make(chan string, 1)
	server := NewServer(func(ctx context.Context, id int32) (service.User, error) {
		ids <- requestlog.ID(ctx)
		return service.User{ID: id, Role: "admin", IsActive: true}, nil
	}, slog.Default(), false)
	client := testClient(t, server)
	for _, input := range []string{"from-client", "bad id", ""} {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		ctx = metadata.AppendToOutgoingContext(ctx, "x-request-id", input)
		var header metadata.MD
		u, err := client.GetUser(ctx, &pb.GetUserRequest{Id: 1}, grpc.Header(&header))
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		got := <-ids
		if u.GetRole() != pb.Role_ROLE_ADMIN || got == "" || len(header.Get("x-request-id")) != 1 || got != header.Get("x-request-id")[0] || (input == "from-client") != (got == input) {
			t.Fatalf("request id %q: %q %v %v", input, got, header, err)
		}
	}
}

func testClient(t *testing.T, server *grpc.Server) pb.UserServiceClient {
	t.Helper()
	listener := bufconn.Listen(1024 * 1024)
	go server.Serve(listener)
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient("passthrough:///test", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return pb.NewUserServiceClient(conn)
}
