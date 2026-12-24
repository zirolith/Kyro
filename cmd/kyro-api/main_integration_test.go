package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/zirolith/Kyro/internal/storage/postgres"
)

func freeTCPAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve free TCP address: %v", err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("close free TCP address listener: %v", err)
	}
	return addr
}

func TestAPIStartupAgainstEmptyDatabaseCreatesNoSchemaObjects(t *testing.T) {
	baseURL := os.Getenv("KYRO_TEST_DATABASE_URL")
	if baseURL == "" {
		t.Skip("KYRO_TEST_DATABASE_URL not set; skipping API startup integration test")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	admin, err := postgres.Open(ctx, baseURL, postgres.ApplicationNameAPI)
	if err != nil {
		t.Fatalf("open admin pool: %v", err)
	}
	t.Cleanup(admin.Close)

	schema := fmt.Sprintf("kyro_api_startup_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cleanupCancel()
		_, _ = admin.Exec(cleanupCtx, "DROP SCHEMA "+schema+" CASCADE")
	})

	parsed, err := url.Parse(baseURL)
	if err != nil {
		t.Fatalf("parse test database URL: %v", err)
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()

	addr := freeTCPAddress(t)
	t.Setenv("KYRO_DATABASE_URL", parsed.String())
	t.Setenv("KYRO_HTTP_ADDR", addr)
	t.Setenv("KYRO_LOG_LEVEL", "error")
	t.Setenv("KYRO_LOG_FORMAT", "json")

	errCh := make(chan error, 1)
	go func() {
		errCh <- runWithContext(ctx)
	}()

	client := &http.Client{Timeout: 500 * time.Millisecond}
	baseHTTP := "http://" + addr
	healthURL := baseHTTP + "/healthz"
	deadline := time.Now().Add(5 * time.Second)
	for {
		select {
		case err := <-errCh:
			t.Fatalf("runWithContext exited before startup: %v", err)
		default:
		}
		resp, err := client.Get(healthURL)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("GET /healthz status = %d, want %d", resp.StatusCode, http.StatusOK)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for API health endpoint: %v", err)
		}
		time.Sleep(25 * time.Millisecond)
	}

	var tableCount int
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM pg_tables WHERE schemaname = $1", schema).Scan(&tableCount); err != nil {
		t.Fatalf("count schema tables: %v", err)
	}
	if tableCount != 0 {
		t.Errorf("API created %d schema objects in empty database, want 0", tableCount)
	}

	resp, err := client.Get(baseHTTP + "/readyz")
	if err != nil {
		t.Fatalf("GET /readyz error: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("GET /readyz status = %d, want %d for unmigrated schema", resp.StatusCode, http.StatusServiceUnavailable)
	}

	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("runWithContext shutdown error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for API shutdown")
	}
}
