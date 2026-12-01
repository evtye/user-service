package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	HTTPAddr, GRPCAddr, DatabaseURL string
	LogLevel                        slog.Level
	LogBodies, LogSQLParams         bool
	CORSOrigins                     []string
}

func Load() (Config, error) {
	cfg := Config{HTTPAddr: os.Getenv("HTTP_ADDR"), DatabaseURL: os.Getenv("DATABASE_URL"), LogLevel: slog.LevelDebug}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = ":8081"
	}
	cfg.GRPCAddr = os.Getenv("GRPC_ADDR")
	if cfg.GRPCAddr == "" {
		cfg.GRPCAddr = ":9091"
	}
	if value := os.Getenv("LOG_LEVEL"); value != "" {
		switch strings.ToUpper(value) {
		case "DEBUG", "INFO", "WARN", "ERROR":
			_ = cfg.LogLevel.UnmarshalText([]byte(strings.ToUpper(value)))
		default:
			return Config{}, fmt.Errorf("LOG_LEVEL must be DEBUG, INFO, WARN or ERROR")
		}
	}
	for key, target := range map[string]*bool{"LOG_BODIES": &cfg.LogBodies, "LOG_SQL_PARAMS": &cfg.LogSQLParams} {
		value := os.Getenv(key)
		*target = true
		if value != "" {
			v, err := strconv.ParseBool(value)
			if err != nil {
				return Config{}, fmt.Errorf("%s must be a boolean", key)
			}
			*target = v
		}
	}
	origins := os.Getenv("CORS_ORIGINS")
	if origins == "" {
		origins = "http://localhost:3000,http://127.0.0.1:3000"
	}
	for _, s := range strings.Split(origins, ",") {
		cfg.CORSOrigins = append(cfg.CORSOrigins, strings.TrimSpace(s))
	}
	return cfg, nil
}
