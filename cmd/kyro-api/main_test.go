package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/zirolith/Kyro/internal/logging"
	"github.com/zirolith/Kyro/internal/storage/postgres"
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
	cases := []struct {
		name     string
		addr     string
		wantWarn bool
	}{
		{"empty host", ":8080", true},
		{"wildcard IPv4", "0.0.0.0:8080", true},
		{"wildcard IPv6", "[::]:8080", true},
		{"loopback IPv4", "127.0.0.1:8080", false},
		{"loopback IPv6", "[::1]:8080", false},
		{"localhost", "localhost:8080", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger, err := logging.New(&buf, slog.LevelInfo, "json")
			if err != nil {
				t.Fatalf("logging.New() error = %v", err)
			}
			logBindWarning(logger, tc.addr)
			gotWarn := strings.Contains(buf.String(), logging.MessageWildcardBind)
			if gotWarn != tc.wantWarn {
				t.Fatalf("logBindWarning(%q) warned=%v, want %v; output=%q", tc.addr, gotWarn, tc.wantWarn, buf.String())
			}
		})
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

type fakeReadiness struct{ err error }

func (f fakeReadiness) Ready(context.Context) error { return f.err }

type fakeRecovery struct {
	err   error
	calls int
}

func (f *fakeRecovery) RecoverInFlightJobs(context.Context, time.Time) (int64, error) {
	f.calls++
	return 0, f.err
}

func TestPrepareDatabaseFailsClosedOnReadinessOrRecoveryFailure(t *testing.T) {
	t.Run("readiness", func(t *testing.T) {
		var buf bytes.Buffer
		logger, _ := logging.New(&buf, slog.LevelInfo, "json")
		recovery := &fakeRecovery{}
		err := prepareDatabase(context.Background(), logger, recovery, fakeReadiness{err: errors.New("secret-host-postgres")})
		if err == nil {
			t.Fatal("prepareDatabase() error = nil, want failure")
		}
		if recovery.calls != 0 {
			t.Errorf("recovery called %d times after readiness failure", recovery.calls)
		}
		if strings.Contains(buf.String(), "secret-host-postgres") || strings.Contains(err.Error(), "secret-host-postgres") {
			t.Fatal("readiness failure leaked raw database details")
		}
	})

	t.Run("recovery", func(t *testing.T) {
		var buf bytes.Buffer
		logger, _ := logging.New(&buf, slog.LevelInfo, "json")
		recovery := &fakeRecovery{err: errors.New("secret-recovery-error")}
		err := prepareDatabase(context.Background(), logger, recovery, fakeReadiness{})
		if err == nil {
			t.Fatal("prepareDatabase() error = nil, want recovery failure")
		}
		if recovery.calls != 1 {
			t.Errorf("recovery calls = %d, want 1", recovery.calls)
		}
		if strings.Contains(buf.String(), "secret-recovery-error") || strings.Contains(err.Error(), "secret-recovery-error") {
			t.Fatal("recovery failure leaked raw database details")
		}
	})
}

type fakeCleanupRunner struct {
	stats postgres.CleanupStats
	err   error
}

func (f fakeCleanupRunner) RunCleanupPass(context.Context, postgres.CleanupOptions) (postgres.CleanupStats, error) {
	return f.stats, f.err
}

func TestRunCleanupPassLogsSanitizedFailureAndBacklog(t *testing.T) {
	t.Run("failure", func(t *testing.T) {
		var buf bytes.Buffer
		logger, _ := logging.New(&buf, slog.LevelInfo, "json")
		runCleanupPass(context.Background(), logger, fakeCleanupRunner{err: errors.New("secret-cleanup-error")})
		output := buf.String()
		if !strings.Contains(output, logging.MessageCleanupFailed) {
			t.Fatalf("cleanup failure was not logged: %q", output)
		}
		if strings.Contains(output, "secret-cleanup-error") {
			t.Fatalf("cleanup failure leaked raw error: %q", output)
		}
	})

	t.Run("backlog", func(t *testing.T) {
		var buf bytes.Buffer
		logger, _ := logging.New(&buf, slog.LevelWarn, "json")
		runCleanupPass(context.Background(), logger, fakeCleanupRunner{stats: postgres.CleanupStats{Backlog: true}})
		if !strings.Contains(buf.String(), logging.MessageCleanupBacklog) {
			t.Fatalf("cleanup backlog was not logged: %q", buf.String())
		}
	})
}

type fakeExecutionShutdown struct {
	began       bool
	shutdownErr error
}

func (f *fakeExecutionShutdown) BeginShutdown() { f.began = true }

func (f *fakeExecutionShutdown) Shutdown(context.Context) error { return f.shutdownErr }

func TestGracefulShutdownReturnsSanitizedExecutionFailure(t *testing.T) {
	var buf bytes.Buffer
	logger, _ := logging.New(&buf, slog.LevelInfo, "json")
	exec := &fakeExecutionShutdown{shutdownErr: errors.New("secret-shutdown-error")}
	err := gracefulShutdown(logger, &http.Server{}, exec)
	if err == nil {
		t.Fatal("gracefulShutdown() error = nil, want reconciliation failure")
	}
	if !exec.began {
		t.Error("execution admission was not stopped")
	}
	if strings.Contains(buf.String(), "secret-shutdown-error") || strings.Contains(err.Error(), "secret-shutdown-error") {
		t.Fatal("shutdown failure leaked raw database details")
	}
}
