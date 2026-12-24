package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/zirolith/Kyro/internal/logging"
)

func TestRunRejectsInvalidConfigWithoutLeakingSecret(t *testing.T) {
	const secret = "super-secret-password"
	t.Setenv("KYRO_DATABASE_URL", "postgres://user:"+secret+"@localhost:notaport/kyro")
	t.Setenv("KYRO_HTTP_ADDR", "")
	t.Setenv("KYRO_LOG_LEVEL", "")
	t.Setenv("KYRO_LOG_FORMAT", "")

	err := run()
	if err == nil {
		t.Fatal("run() error = nil, want error")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("run() error leaked secret: %q", err)
	}
}

func TestLogBindWarning(t *testing.T) {
	var buf bytes.Buffer
	logger, err := logging.New(&buf, slog.LevelInfo, "json")
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}

	logBindWarning(logger, ":8080")
	if !strings.Contains(buf.String(), logging.MessageWildcardBind) {
		t.Fatalf("wildcard bind warning missing: %q", buf.String())
	}

	buf.Reset()
	logger, err = logging.New(&buf, slog.LevelInfo, "json")
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	logBindWarning(logger, "127.0.0.1:8080")
	if strings.Contains(buf.String(), logging.MessageWildcardBind) {
		t.Fatalf("unexpected wildcard bind warning: %q", buf.String())
	}
}

func TestWarnIfDDLCapable(t *testing.T) {
	var buf bytes.Buffer
	logger, err := logging.New(&buf, slog.LevelInfo, "json")
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}

	warnIfDDLCapable(context.Background(), logger, func(context.Context) (bool, error) { return true, nil })
	if !strings.Contains(buf.String(), logging.MessageRuntimeRoleHasDDL) {
		t.Fatalf("DDL-capable warning missing: %q", buf.String())
	}

	buf.Reset()
	logger, _ = logging.New(&buf, slog.LevelInfo, "json")
	warnIfDDLCapable(context.Background(), logger, func(context.Context) (bool, error) { return false, nil })
	if strings.Contains(buf.String(), logging.MessageRuntimeRoleHasDDL) {
		t.Fatalf("unexpected DDL-capable warning: %q", buf.String())
	}

	buf.Reset()
	logger, _ = logging.New(&buf, slog.LevelInfo, "json")
	warnIfDDLCapable(context.Background(), logger, func(context.Context) (bool, error) {
		return false, errors.New("hidden-database-error")
	})
	output := buf.String()
	if !strings.Contains(output, logging.MessageRuntimeRoleCheckFailed) {
		t.Fatalf("check failure warning missing: %q", output)
	}
	if strings.Contains(output, "hidden-database-error") {
		t.Fatalf("raw privilege check error leaked: %q", output)
	}
}
