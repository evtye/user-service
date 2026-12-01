package grpcapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"runtime/debug"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"training/user-service/internal/requestlog"
)

func loggedMessage(value any) any {
	msg, ok := value.(proto.Message)
	if !ok || msg == nil {
		return nil
	}
	raw, err := (protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: true}).Marshal(msg)
	if err != nil {
		return "[message omitted]"
	}
	var fields map[string]any
	if err = json.Unmarshal(raw, &fields); err != nil {
		return "[message omitted]"
	}
	return requestlog.SafeValue(fields)
}

func observe(logger *slog.Logger, logBodies bool) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (resp any, err error) {
		start := time.Now()
		md, _ := metadata.FromIncomingContext(ctx)
		ctx = requestlog.WithID(ctx, md.Get("x-request-id"))
		id := requestlog.ID(ctx)
		replyMD := metadata.Pairs("x-request-id", id)
		source := "unknown"
		if p, ok := peer.FromContext(ctx); ok && p.Addr != nil {
			source = p.Addr.String()
		}
		if names := md.Get("x-source-service"); len(names) == 1 {
			source = requestlog.Text(names[0])
		}
		log := logger.With("request_id", id, "method", info.FullMethod, "source", source, "target", "user-service")
		attrs := []any{"event", "grpc.server.request", "metadata", replyMD}
		if logBodies {
			attrs = append(attrs, "body", loggedMessage(req))
		}
		log.InfoContext(ctx, "gRPC request", attrs...)
		defer func() {
			if p := recover(); p != nil {
				log.ErrorContext(ctx, "gRPC panic", "event", "grpc.server.panic", "stack", string(debug.Stack()))
				resp = nil
				err = status.Error(codes.Internal, "Internal server error")
			}
			fields := []any{"event", "grpc.server.response", "grpc_code", status.Code(err).String(), "duration_ms", float64(time.Since(start).Microseconds()) / 1000}
			level := slog.LevelInfo
			if err != nil {
				level = slog.LevelWarn
				fields = append(fields, "error", status.Convert(err).Message())
			}
			if logBodies && err == nil {
				fields = append(fields, "body", loggedMessage(resp))
			}
			log.Log(ctx, level, "gRPC response", fields...)
		}()
		if err := grpc.SetHeader(ctx, replyMD); err != nil {
			return nil, status.Error(codes.Internal, "Could not set response metadata")
		}
		return next(ctx, req)
	}
}
