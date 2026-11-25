package config

import "os"

type Config struct {
	HTTPAddr    string
	DatabaseURL string
}

func Load() Config {
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8081"
	}
	// pgx also accepts standard PostgreSQL environment variables when the URL is empty.
	return Config{HTTPAddr: addr, DatabaseURL: os.Getenv("DATABASE_URL")}
}
