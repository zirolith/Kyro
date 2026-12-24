package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

const (
	defaultHTTPAddr = "127.0.0.1:8080"
	defaultLogLevel = "info"
	defaultLogFmt   = "json"
	redactedValue   = "[REDACTED]"
)

// Config contains the runtime configuration for the Kyro API process.
type Config struct {
	HTTPAddr    string
	DatabaseURL string
	LogLevel    slog.Level
	LogFormat   string
}

// LogValue prevents accidental serialization of the database credential when a
// Config is passed to structured logging.
func (c Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("http_addr", c.HTTPAddr),
		slog.String("database_url", redactedValue),
		slog.String("log_level", c.LogLevel.String()),
		slog.String("log_format", c.LogFormat),
	)
}

// MigrationConfig contains configuration for the one-shot migration process.
type MigrationConfig struct {
	DatabaseURL string
	LogLevel    slog.Level
	LogFormat   string
}

// LogValue redacts the migration database credential in structured logs.
func (c MigrationConfig) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("database_url", redactedValue),
		slog.String("log_level", c.LogLevel.String()),
		slog.String("log_format", c.LogFormat),
	)
}

// Load reads API runtime configuration from environment variables and
// validates it. API runtime and migration credentials are intentionally
// separate variables.
func Load() (Config, error) {
	return load(os.LookupEnv)
}

// LoadMigration reads one-shot migration configuration from environment
// variables. It does not fall back to KYRO_DATABASE_URL so the API runtime
// role and migration role cannot be conflated accidentally.
func LoadMigration() (MigrationConfig, error) {
	return loadMigration(os.LookupEnv)
}

func load(lookup func(string) (string, bool)) (Config, error) {
	httpAddr := get(lookup, "KYRO_HTTP_ADDR", defaultHTTPAddr)
	databaseURL, err := loadDatabaseURL(lookup, "KYRO_DATABASE_URL")
	if err != nil {
		return Config{}, err
	}
	if err := validateHTTPAddr(httpAddr); err != nil {
		return Config{}, errors.New("KYRO_HTTP_ADDR must be a valid host:port address with a numeric TCP port from 1-65535")
	}
	level, format, err := loadLogging(lookup)
	if err != nil {
		return Config{}, err
	}

	return Config{
		HTTPAddr:    httpAddr,
		DatabaseURL: databaseURL,
		LogLevel:    level,
		LogFormat:   format,
	}, nil
}

func loadMigration(lookup func(string) (string, bool)) (MigrationConfig, error) {
	databaseURL, err := loadDatabaseURL(lookup, "KYRO_MIGRATION_DATABASE_URL")
	if err != nil {
		return MigrationConfig{}, err
	}
	level, format, err := loadLogging(lookup)
	if err != nil {
		return MigrationConfig{}, err
	}
	return MigrationConfig{
		DatabaseURL: databaseURL,
		LogLevel:    level,
		LogFormat:   format,
	}, nil
}

func loadDatabaseURL(lookup func(string) (string, bool), key string) (string, error) {
	raw := get(lookup, key, "")
	if raw == "" {
		return "", fmt.Errorf("%s is required", key)
	}
	if !isPostgresURL(raw) {
		return "", fmt.Errorf("%s must be a valid postgres URL with host and database name", key)
	}
	return raw, nil
}

func loadLogging(lookup func(string) (string, bool)) (slog.Level, string, error) {
	level, err := parseLogLevel(strings.ToLower(get(lookup, "KYRO_LOG_LEVEL", defaultLogLevel)))
	if err != nil {
		return 0, "", err
	}
	format := strings.ToLower(get(lookup, "KYRO_LOG_FORMAT", defaultLogFmt))
	switch format {
	case "json", "text":
	default:
		return 0, "", errors.New("KYRO_LOG_FORMAT must be one of: json, text")
	}
	return level, format, nil
}

func get(lookup func(string) (string, bool), key, fallback string) string {
	if value, ok := lookup(key); ok {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return fallback
}

func isPostgresURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if parsed.Scheme != "postgres" && parsed.Scheme != "postgresql" {
		return false
	}
	if parsed.Host == "" {
		return false
	}
	return strings.Trim(parsed.Path, "/") != ""
}

func validateHTTPAddr(addr string) error {
	_, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return errors.New("invalid host:port")
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return errors.New("port out of range")
	}
	return nil
}

func parseLogLevel(raw string) (slog.Level, error) {
	switch raw {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, errors.New("KYRO_LOG_LEVEL must be one of: debug, info, warn, error")
	}
}
