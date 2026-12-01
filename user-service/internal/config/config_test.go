package config

import (
	"log/slog"
	"testing"
)

func TestLoggingSettings(t *testing.T) {
	for _, key := range []string{"LOG_LEVEL", "LOG_BODIES", "LOG_SQL_PARAMS", "CORS_ORIGINS"} {
		t.Setenv(key, "")
	}
	cfg, err := Load()
	if err != nil || cfg.LogLevel != slog.LevelDebug || !cfg.LogBodies || !cfg.LogSQLParams || len(cfg.CORSOrigins) != 2 {
		t.Fatal("unexpected defaults")
	}
	t.Setenv("LOG_BODIES", "false")
	t.Setenv("CORS_ORIGINS", "https://ui.example")
	for _, level := range []slog.Level{slog.LevelDebug, slog.LevelInfo, slog.LevelWarn, slog.LevelError} {
		t.Setenv("LOG_LEVEL", level.String())
		cfg, err = Load()
		if err != nil || cfg.LogBodies || !cfg.LogSQLParams || cfg.LogLevel != level || cfg.CORSOrigins[0] != "https://ui.example" {
			t.Fatal("incorrect settings")
		}
	}
	t.Setenv("LOG_SQL_PARAMS", "bad")
	if _, err := Load(); err == nil {
		t.Fatal("accepted invalid boolean")
	}
}
