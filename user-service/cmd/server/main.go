package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"training/user-service/internal/config"
	"training/user-service/internal/grpcapi"
	"training/user-service/internal/httpapi"
	"training/user-service/internal/postgres"
	"training/user-service/internal/requestlog"
	"training/user-service/internal/service"
	"training/user-service/migrations"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid configuration", "error", err)
		os.Exit(1)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel})).With("service", "user-service")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, cfg, logger); err != nil {
		logger.Error("service exited", "error", requestlog.Text(err.Error()))
		os.Exit(1)
	}
}

func run(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		// A connection-string parse error can contain credentials.
		return errors.New("invalid PostgreSQL configuration")
	}
	poolConfig.ConnConfig.Tracer = postgres.Tracer{Logger: logger, LogParams: cfg.LogSQLParams}
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return err
	}
	defer pool.Close()

	startup := requestlog.WithID(ctx, nil)
	if err := waitForDatabase(startup, pool); err != nil {
		return fmt.Errorf("connect to users database: %w", err)
	}
	if err := migrate(startup, pool); err != nil {
		return fmt.Errorf("migrate users database: %w", err)
	}
	listener, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		return err
	}
	rpcListener, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		listener.Close()
		return fmt.Errorf("listen for gRPC: %w", err)
	}
	users := service.NewUsers(postgres.NewUsers(pool))
	rpc := grpcapi.NewServer(users.GetUser, logger, cfg.LogBodies)
	router := httpapi.NewRouter(func(ctx context.Context) error {
		var one int
		return pool.QueryRow(ctx, "SELECT 1").Scan(&one)
	}, logger, cfg)
	httpapi.RegisterUsers(router, users)
	server := &http.Server{
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	done := make(chan error, 2)
	go func() { done <- server.Serve(listener) }()
	go func() { done <- rpc.Serve(rpcListener) }()
	logger.Info("Servers listening", "http_addr", listener.Addr().String(), "grpc_addr", rpcListener.Addr().String())
	var serveErr error
	select {
	case serveErr = <-done:
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	rpcStopped := make(chan struct{})
	go func() { rpc.GracefulStop(); close(rpcStopped) }()
	httpErr := server.Shutdown(shutdown)
	if httpErr != nil {
		_ = server.Close()
	}
	select {
	case <-rpcStopped:
	case <-shutdown.Done():
		rpc.Stop()
		<-rpcStopped
	}
	logger.Info("HTTP and gRPC servers stopped")
	return errors.Join(serveErr, httpErr, shutdown.Err())
}

func waitForDatabase(ctx context.Context, pool *pgxpool.Pool) error {
	// Compose can restart both containers before PostgreSQL is ready again.
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		err := pool.Ping(ctx)
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return err
		case <-ticker.C:
		}
	}
}

func migrate(ctx context.Context, pool *pgxpool.Pool) error {
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	_, err = provider.Up(ctx)
	return err
}
