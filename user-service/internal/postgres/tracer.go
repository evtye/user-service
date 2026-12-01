package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"training/user-service/internal/requestlog"
)

type Tracer struct {
	Logger    *slog.Logger
	LogParams bool
}

type startKey struct{}

func (t Tracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	sql := q.SQL
	sensitive := requestlog.SensitiveSQL(sql)
	if sensitive {
		sql = requestlog.Redacted
	}
	attrs := []any{"event", "db.query", "request_id", requestlog.ID(ctx), "sql", sql}
	if t.LogParams {
		args := make([]any, len(q.Args))
		for i, arg := range q.Args {
			if sensitive {
				args[i] = requestlog.Redacted
			} else {
				args[i] = requestlog.SafeValue(arg)
			}
		}
		attrs = append(attrs, "args", args)
	}
	t.Logger.DebugContext(ctx, "SQL query", attrs...)
	return context.WithValue(ctx, startKey{}, time.Now())
}

func (t Tracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, result pgx.TraceQueryEndData) {
	start := ctx.Value(startKey{}).(time.Time)
	attrs := []any{"event", "db.result", "request_id", requestlog.ID(ctx), "duration_ms", float64(time.Since(start).Microseconds()) / 1000}
	if result.Err != nil {
		// PostgreSQL Detail and Message can echo raw parameters, including secrets.
		var pgErr *pgconn.PgError
		if errors.As(result.Err, &pgErr) {
			attrs = append(attrs, "sqlstate", pgErr.Code, "constraint", pgErr.ConstraintName, "error", pgErr.Severity, "routine", pgErr.Routine)
		} else {
			// Client-side encoding errors can also contain the argument itself.
			reason := fmt.Sprintf("%T", result.Err)
			if errors.Is(result.Err, context.Canceled) {
				reason = context.Canceled.Error()
			}
			if errors.Is(result.Err, context.DeadlineExceeded) {
				reason = context.DeadlineExceeded.Error()
			}
			attrs = append(attrs, "error", reason)
		}
		t.Logger.ErrorContext(ctx, "SQL failed", attrs...)
		return
	}
	if result.CommandTag.String() != "" {
		attrs = append(attrs, "rows_affected", result.CommandTag.RowsAffected())
	}
	t.Logger.DebugContext(ctx, "SQL result", attrs...)
}
