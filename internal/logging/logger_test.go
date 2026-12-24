package logging

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/zirolith/Kyro/internal/config"
)

func validLogArgs() []any {
	return []any{
		"http_addr", "127.0.0.1:8080",
		"error_class", "database",
		"dependency", "postgres",
		"method", "GET",
		"route", "GET /healthz",
		"status", 200,
		"duration_ms", int64(12),
		"bytes", 42,
	}
}

func TestNewJSONLoggerOutputsStructuredApprovedFields(t *testing.T) {
	var buf bytes.Buffer
	logger, err := New(&buf, slog.LevelInfo, "json")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	logger.Info(MessageHTTPRequest, validLogArgs()...)

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("log output is not JSON: %v; output=%q", err, buf.String())
	}
	if entry["msg"] != MessageHTTPRequest {
		t.Errorf("msg = %v", entry["msg"])
	}
	if entry["level"] != "INFO" {
		t.Errorf("level = %v", entry["level"])
	}
	for key, want := range map[string]any{
		"http_addr":   "127.0.0.1:8080",
		"error_class": "database",
		"dependency":  "postgres",
		"method":      "GET",
		"route":       "GET /healthz",
		"status":      float64(200),
		"duration_ms": float64(12),
		"bytes":       float64(42),
	} {
		if got := entry[key]; got != want {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}
}

func TestNewLoggerRespectsLevel(t *testing.T) {
	var buf bytes.Buffer
	logger, err := New(&buf, slog.LevelWarn, "json")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	logger.Info(MessageHTTPRequest)
	logger.Warn(MessageReadinessCheckFailed)

	output := buf.String()
	if strings.Contains(output, MessageHTTPRequest) {
		t.Errorf("info entry was not filtered: %q", output)
	}
	if !strings.Contains(output, MessageReadinessCheckFailed) {
		t.Errorf("warn entry missing: %q", output)
	}
}

func TestNewTextLogger(t *testing.T) {
	var buf bytes.Buffer
	logger, err := New(&buf, slog.LevelInfo, "text")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	logger.Info(MessageHTTPRequest, "method", "GET")
	output := buf.String()
	if !strings.Contains(output, "msg=") || !strings.Contains(output, MessageHTTPRequest) {
		t.Errorf("text output missing message: %q", output)
	}
	if !strings.Contains(output, "method=GET") {
		t.Errorf("text output missing approved field: %q", output)
	}
}

func TestNewRejectsUnknownFormat(t *testing.T) {
	if _, err := New(&bytes.Buffer{}, slog.LevelInfo, "yaml"); err == nil {
		t.Fatal("New() error = nil, want error")
	}
}

func TestUnknownAttributeKeysAreDroppedWithoutPreservingKeyNames(t *testing.T) {
	var buf bytes.Buffer
	logger, err := New(&buf, slog.LevelInfo, "json")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	logger.Info(MessageHTTPRequest,
		"note", "unknown-value-secret",
		"unknown-key-name", "another-secret",
		"session_id", "session-secret",
		"source", "source-secret",
	)

	output := buf.String()
	for _, forbidden := range []string{
		"note", "unknown-key-name", "session_id", "source",
		"unknown-value-secret", "another-secret", "session-secret", "source-secret",
	} {
		if strings.Contains(output, forbidden) {
			t.Errorf("log output contained forbidden token %q: %s", forbidden, output)
		}
	}

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("log output is not JSON: %v; output=%q", err, output)
	}
	if len(entry) != 3 { // time, level, msg only
		t.Errorf("unexpected fields in output: %v", entry)
	}
}

func TestInvalidValuesForApprovedKeysAreDropped(t *testing.T) {
	cases := []struct {
		name string
		key  string
		val  any
	}{
		{"http_addr control", "http_addr", "127.0.0.1:8080\nsecret"},
		{"http_addr arbitrary", "http_addr", "super-secret"},
		{"error_class arbitrary", "error_class", "super-secret"},
		{"dependency arbitrary", "dependency", "secret-dependency"},
		{"method arbitrary", "method", "SECRET"},
		{"route arbitrary", "route", "super-secret"},
		{"route control", "route", "GET /healthz\nsecret"},
		{"status range", "status", 999},
		{"duration negative", "duration_ms", int64(-1)},
		{"bytes negative", "bytes", -1},
		{"wrong type", "status", "200"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger, err := New(&buf, slog.LevelInfo, "json")
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			logger.Info(MessageHTTPRequest, tc.key, tc.val)
			output := buf.String()
			if strings.Contains(output, tc.key) || strings.Contains(output, "secret") {
				t.Errorf("invalid value was logged for %s: %s", tc.key, output)
			}
			var entry map[string]any
			if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
				t.Fatalf("invalid JSON: %v; output=%q", err, output)
			}
			if _, exists := entry[tc.key]; exists {
				t.Errorf("invalid field %s was preserved: %v", tc.key, entry)
			}
		})
	}
}

type trapValuer struct {
	called *bool
	secret string
}

func (v trapValuer) LogValue() slog.Value {
	if v.called != nil {
		*v.called = true
	}
	return slog.StringValue(v.secret)
}

func TestNestedValuesAndCustomLogValuerAreNeverSerializedOrResolved(t *testing.T) {
	var buf bytes.Buffer
	logger, err := New(&buf, slog.LevelInfo, "json")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	called := false
	cfg := config.Config{
		HTTPAddr:    "127.0.0.1:8080",
		DatabaseURL: "postgres://user:config-secret@localhost:5432/kyro",
		LogLevel:    slog.LevelInfo,
		LogFormat:   "json",
	}
	logger.Info(MessageHTTPRequest,
		"route", map[string]string{"inner": "map-secret"},
		"method", []string{"slice-secret"},
		"dependency", struct{ Secret string }{Secret: "struct-secret"},
		"error_class", trapValuer{called: &called, secret: "valuer-secret"},
		"http_addr", cfg,
		slog.Group("nested-group", slog.String("inner", "group-secret")),
	)

	output := buf.String()
	if called {
		t.Error("custom slog.LogValuer.Resolve was called")
	}
	for _, secret := range []string{
		"map-secret", "slice-secret", "struct-secret", "valuer-secret",
		"config-secret", "group-secret", "nested-group", "map", "slice", "struct",
	} {
		if strings.Contains(output, secret) {
			t.Errorf("log output leaked %q: %s", secret, output)
		}
	}
	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("log output is not JSON: %v; output=%q", err, output)
	}
	if len(entry) != 3 {
		t.Errorf("expected only time/level/msg fields, got %v", entry)
	}
}

func TestWithAttrsAndWithGroupAreFailClosed(t *testing.T) {
	var buf bytes.Buffer
	logger, err := New(&buf, slog.LevelInfo, "json")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	logger.With("note", "with-secret", "method", "GET").Info(MessageHTTPRequest, "route", "GET /healthz")
	logger.WithGroup("secret-group").Info(MessageHTTPRequest, "note", "group-secret")

	output := buf.String()
	for _, forbidden := range []string{"with-secret", "group-secret", "secret-group", "note"} {
		if strings.Contains(output, forbidden) {
			t.Errorf("output contained forbidden token %q: %s", forbidden, output)
		}
	}
	if strings.Contains(output, `"method":"GET"`) == false {
		t.Errorf("approved With attribute was dropped: %s", output)
	}
}

func TestUnknownLogMessageIsRedacted(t *testing.T) {
	var buf bytes.Buffer
	logger, err := New(&buf, slog.LevelInfo, "json")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	const secretMessage = "secret source code from user program"
	logger.Info(secretMessage)

	output := buf.String()
	if strings.Contains(output, secretMessage) {
		t.Errorf("unknown message leaked: %s", output)
	}
	if !strings.Contains(output, "[REDACTED_MESSAGE]") {
		t.Errorf("unknown message was not marked redacted: %s", output)
	}
}

func TestServerErrorLogIsStructuredAndDoesNotLeakRawContent(t *testing.T) {
	var buf bytes.Buffer
	logger, err := New(&buf, slog.LevelInfo, "json")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	serverLog := NewServerErrorLog(logger)
	serverLog.Printf("panic serving: secret-source %s", "server-error-secret")

	output := strings.TrimSpace(buf.String())
	if strings.Contains(output, "server-error-secret") || strings.Contains(output, "secret-source") {
		t.Fatalf("server error log leaked raw content: %q", output)
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(output), &entry); err != nil {
		t.Fatalf("server error log is not JSON: %v; output=%q", err, output)
	}
	if entry["msg"] != MessageHTTPServerError {
		t.Errorf("msg = %v, want %q", entry["msg"], MessageHTTPServerError)
	}
	if entry["level"] != "ERROR" {
		t.Errorf("level = %v, want ERROR", entry["level"])
	}
}

func TestConfigLogValueRedactsSecrets(t *testing.T) {
	var buf bytes.Buffer
	// Raw slog handler verifies Config.LogValue's own redaction contract.
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	cfg := config.Config{
		HTTPAddr:    "127.0.0.1:8080",
		DatabaseURL: "postgres://user:logvalue-secret@localhost:5432/kyro",
		LogLevel:    slog.LevelInfo,
		LogFormat:   "json",
	}
	var _ slog.LogValuer = cfg
	logger.Info("config", slog.Any("config", cfg))

	output := buf.String()
	if strings.Contains(output, "logvalue-secret") {
		t.Errorf("Config.LogValue leaked secret: %s", output)
	}
	if !strings.Contains(output, "[REDACTED]") {
		t.Errorf("Config.LogValue missing redaction marker: %s", output)
	}
}

func TestMigrationConfigLogValueRedactsSecrets(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	cfg := config.MigrationConfig{
		DatabaseURL: "postgres://migrator:migration-logvalue-secret@localhost:5432/kyro",
		LogLevel:    slog.LevelInfo,
		LogFormat:   "json",
	}
	var _ slog.LogValuer = cfg
	logger.Info("config", slog.Any("config", cfg))

	output := buf.String()
	if strings.Contains(output, "migration-logvalue-secret") {
		t.Errorf("MigrationConfig.LogValue leaked secret: %s", output)
	}
}
