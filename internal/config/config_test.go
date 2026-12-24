package config

import (
	"log/slog"
	"strings"
	"testing"
)

func setBaselineEnv(t *testing.T) {
	t.Helper()
	t.Setenv("KYRO_DATABASE_URL", "postgres://kyro:kyro@127.0.0.1:5432/kyro?sslmode=disable")
	t.Setenv("KYRO_MIGRATION_DATABASE_URL", "")
	t.Setenv("KYRO_HTTP_ADDR", "")
	t.Setenv("KYRO_LOG_LEVEL", "")
	t.Setenv("KYRO_LOG_FORMAT", "")
}

func TestLoadDefaults(t *testing.T) {
	setBaselineEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.HTTPAddr != "127.0.0.1:8080" {
		t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, "127.0.0.1:8080")
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("LogLevel = %v, want %v", cfg.LogLevel, slog.LevelInfo)
	}
	if cfg.LogFormat != "json" {
		t.Errorf("LogFormat = %q, want %q", cfg.LogFormat, "json")
	}
	if cfg.DatabaseURL == "" {
		t.Error("DatabaseURL is empty")
	}
}

func TestLoadOverrides(t *testing.T) {
	setBaselineEnv(t)
	t.Setenv("KYRO_DATABASE_URL", "postgresql://user:pass@localhost:5433/app")
	t.Setenv("KYRO_HTTP_ADDR", "127.0.0.1:9090")
	t.Setenv("KYRO_LOG_LEVEL", "debug")
	t.Setenv("KYRO_LOG_FORMAT", "TEXT")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.HTTPAddr != "127.0.0.1:9090" {
		t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, "127.0.0.1:9090")
	}
	if cfg.DatabaseURL != "postgresql://user:pass@localhost:5433/app" {
		t.Errorf("DatabaseURL = %q", cfg.DatabaseURL)
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Errorf("LogLevel = %v, want %v", cfg.LogLevel, slog.LevelDebug)
	}
	if cfg.LogFormat != "text" {
		t.Errorf("LogFormat = %q, want %q", cfg.LogFormat, "text")
	}
}

func TestLoadRequiresDatabaseURL(t *testing.T) {
	setBaselineEnv(t)
	t.Setenv("KYRO_DATABASE_URL", "")

	_, err := Load()
	if err == nil {
		t.Fatal("Load() error = nil, want error")
	}
	if !strings.Contains(err.Error(), "KYRO_DATABASE_URL") {
		t.Errorf("error %q does not identify KYRO_DATABASE_URL", err)
	}
}

func TestLoadRejectsInvalidDatabaseURLWithoutLeakingValue(t *testing.T) {
	setBaselineEnv(t)
	const secret = "super-secret-password"
	t.Setenv("KYRO_DATABASE_URL", "mysql://user:"+secret+"@localhost:3306/app")

	_, err := Load()
	if err == nil {
		t.Fatal("Load() error = nil, want error")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("error leaked secret value: %q", err)
	}
}

func TestLoadRejectsInvalidLogLevel(t *testing.T) {
	setBaselineEnv(t)
	t.Setenv("KYRO_LOG_LEVEL", "verbose")

	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want error")
	}
}

func TestLoadRejectsInvalidLogFormat(t *testing.T) {
	setBaselineEnv(t)
	t.Setenv("KYRO_LOG_FORMAT", "yaml")

	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want error")
	}
}

func TestLoadRejectsInvalidHTTPAddr(t *testing.T) {
	setBaselineEnv(t)
	t.Setenv("KYRO_HTTP_ADDR", "not-an-address")

	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want error")
	}
}

func TestLoadValidatesTCPPortRange(t *testing.T) {
	valid := []string{
		"127.0.0.1:8080",
		"[::1]:8080",
		":8080", // explicit wildcard bind
	}
	for _, addr := range valid {
		t.Run("valid_"+addr, func(t *testing.T) {
			setBaselineEnv(t)
			t.Setenv("KYRO_HTTP_ADDR", addr)
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if cfg.HTTPAddr != addr {
				t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, addr)
			}
		})
	}

	invalid := []string{
		"127.0.0.1:0",
		"127.0.0.1:65536",
		"127.0.0.1:-1",
		"127.0.0.1:abc",
		"127.0.0.1:",
		"127.0.0.1",
	}
	for _, addr := range invalid {
		t.Run("invalid_"+addr, func(t *testing.T) {
			setBaselineEnv(t)
			t.Setenv("KYRO_HTTP_ADDR", addr)
			if _, err := Load(); err == nil {
				t.Fatalf("Load() error = nil for %q, want error", addr)
			}
		})
	}
}

func TestLoadRejectsIncompletePostgresURL(t *testing.T) {
	cases := []string{
		"postgres://",
		"postgres://localhost",
		"postgres://localhost/",
		"postgres:///kyro",
		"postgres://user:super-secret@localhost:abc/kyro",
	}
	for _, raw := range cases {
		t.Run(raw, func(t *testing.T) {
			setBaselineEnv(t)
			t.Setenv("KYRO_DATABASE_URL", raw)
			_, err := Load()
			if err == nil {
				t.Fatal("Load() error = nil, want error")
			}
			if strings.Contains(err.Error(), "super-secret") {
				t.Fatalf("error leaked secret value: %q", err)
			}
		})
	}
}

func TestLoadDoesNotFallBackToMigrationDatabaseURL(t *testing.T) {
	setBaselineEnv(t)
	t.Setenv("KYRO_DATABASE_URL", "")
	t.Setenv("KYRO_MIGRATION_DATABASE_URL", "postgres://migrator:secret@127.0.0.1:5432/kyro")

	_, err := Load()
	if err == nil {
		t.Fatal("Load() error = nil, want error")
	}
	if !strings.Contains(err.Error(), "KYRO_DATABASE_URL") {
		t.Errorf("error = %q, want KYRO_DATABASE_URL requirement", err)
	}
}

func TestLoadMigrationUsesSeparateDatabaseURL(t *testing.T) {
	setBaselineEnv(t)
	t.Setenv("KYRO_DATABASE_URL", "postgres://api:secret@127.0.0.1:5432/kyro")
	t.Setenv("KYRO_MIGRATION_DATABASE_URL", "postgres://migrator:secret@127.0.0.1:5432/kyro")
	t.Setenv("KYRO_LOG_LEVEL", "debug")
	t.Setenv("KYRO_LOG_FORMAT", "text")

	cfg, err := LoadMigration()
	if err != nil {
		t.Fatalf("LoadMigration() error = %v", err)
	}
	if cfg.DatabaseURL != "postgres://migrator:secret@127.0.0.1:5432/kyro" {
		t.Errorf("DatabaseURL = %q", cfg.DatabaseURL)
	}
	if cfg.LogLevel != slog.LevelDebug || cfg.LogFormat != "text" {
		t.Errorf("logging config = %v/%q", cfg.LogLevel, cfg.LogFormat)
	}
}

func TestLoadMigrationRequiresSeparateDatabaseURL(t *testing.T) {
	setBaselineEnv(t)
	t.Setenv("KYRO_DATABASE_URL", "postgres://api:secret@127.0.0.1:5432/kyro")
	t.Setenv("KYRO_MIGRATION_DATABASE_URL", "")

	_, err := LoadMigration()
	if err == nil {
		t.Fatal("LoadMigration() error = nil, want error")
	}
	if !strings.Contains(err.Error(), "KYRO_MIGRATION_DATABASE_URL") {
		t.Errorf("error = %q, want KYRO_MIGRATION_DATABASE_URL requirement", err)
	}
}

func TestLoadMigrationRejectsInvalidURLWithoutLeakingValue(t *testing.T) {
	setBaselineEnv(t)
	const secret = "super-secret-password"
	t.Setenv("KYRO_MIGRATION_DATABASE_URL", "mysql://user:"+secret+"@localhost:3306/app")

	_, err := LoadMigration()
	if err == nil {
		t.Fatal("LoadMigration() error = nil, want error")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("error leaked secret value: %q", err)
	}
}
