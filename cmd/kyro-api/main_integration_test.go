package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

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

func testDatabaseURL(t *testing.T) string {
	t.Helper()
	baseURL := os.Getenv("KYRO_TEST_DATABASE_URL")
	if baseURL == "" {
		t.Skip("KYRO_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	return baseURL
}

func schemaURL(t *testing.T, baseURL, schema string) string {
	t.Helper()
	parsed, err := url.Parse(baseURL)
	if err != nil {
		t.Fatalf("parse test database URL: %v", err)
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

func createTestSchema(t *testing.T, baseURL string) (string, string) {
	t.Helper()
	ctx := context.Background()
	admin, err := postgres.Open(ctx, baseURL, postgres.ApplicationNameAPI)
	if err != nil {
		t.Fatalf("open admin pool: %v", err)
	}
	t.Cleanup(admin.Close)
	schema := fmt.Sprintf("kyro_api_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = admin.Exec(cleanupCtx, "DROP SCHEMA "+schema+" CASCADE")
	})
	return schema, schemaURL(t, baseURL, schema)
}

func migrateSchema(t *testing.T, baseURL, schema string) {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(schemaURL(t, baseURL, schema))
	if err != nil {
		t.Fatalf("parse schema config: %v", err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("open schema pool: %v", err)
	}
	defer pool.Close()
	if err := postgres.Migrate(context.Background(), pool); err != nil {
		t.Fatalf("migrate test schema: %v", err)
	}
}

func TestAPIStartupFailsClosedAgainstUnmigratedSchema(t *testing.T) {
	baseURL := testDatabaseURL(t)
	schema, databaseURL := createTestSchema(t, baseURL)

	t.Setenv("KYRO_DATABASE_URL", databaseURL)
	t.Setenv("KYRO_HTTP_ADDR", freeTCPAddress(t))
	t.Setenv("KYRO_LOG_LEVEL", "error")
	t.Setenv("KYRO_LOG_FORMAT", "json")
	t.Setenv("KYRO_ENVIRONMENT", "local")
	t.Setenv("KYRO_PUBLIC_ORIGIN", "")

	err := runWithContext(context.Background())
	if err == nil {
		t.Fatal("runWithContext() error = nil, want startup failure for unmigrated schema")
	}

	admin, err := postgres.Open(context.Background(), baseURL, postgres.ApplicationNameAPI)
	if err != nil {
		t.Fatalf("open admin pool: %v", err)
	}
	defer admin.Close()
	var tableCount int
	if err := admin.QueryRow(context.Background(),
		"SELECT count(*) FROM pg_tables WHERE schemaname = $1", schema,
	).Scan(&tableCount); err != nil {
		t.Fatalf("count schema tables: %v", err)
	}
	if tableCount != 0 {
		t.Errorf("API created %d schema objects in empty database, want 0", tableCount)
	}
}

func startMigratedAPI(t *testing.T) (string, func() error) {
	t.Helper()
	baseURL := testDatabaseURL(t)
	schema, databaseURL := createTestSchema(t, baseURL)
	migrateSchema(t, baseURL, schema)

	addr := freeTCPAddress(t)
	origin := "http://" + addr
	t.Setenv("KYRO_DATABASE_URL", databaseURL)
	t.Setenv("KYRO_HTTP_ADDR", addr)
	t.Setenv("KYRO_LOG_LEVEL", "error")
	t.Setenv("KYRO_LOG_FORMAT", "json")
	t.Setenv("KYRO_ENVIRONMENT", "local")
	t.Setenv("KYRO_PUBLIC_ORIGIN", origin)

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- runWithContext(ctx) }()

	healthClient := &http.Client{Timeout: 200 * time.Millisecond}
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := healthClient.Get(origin + "/healthz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				break
			}
		}
		select {
		case runErr := <-errCh:
			cancel()
			t.Fatalf("API exited before startup: %v", runErr)
		default:
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatalf("timed out waiting for API health: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}

	var once sync.Once
	var stopErr error
	stop := func() error {
		once.Do(func() {
			cancel()
			select {
			case stopErr = <-errCh:
			case <-time.After(20 * time.Second):
				stopErr = fmt.Errorf("timed out waiting for API shutdown")
			}
		})
		return stopErr
	}
	t.Cleanup(func() {
		if err := stop(); err != nil {
			t.Errorf("API shutdown error: %v", err)
		}
	})
	return origin, stop
}

func apiClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	return &http.Client{Jar: jar, Timeout: 5 * time.Second}
}

func doJSONRequest(t *testing.T, client *http.Client, method, url, origin, csrf, key, body string) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if csrf != "" {
		req.Header.Set("X-Kyro-CSRF", csrf)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return resp, payload
}

func TestAPIMilestone2EndToEnd(t *testing.T) {
	origin, stop := startMigratedAPI(t)
	client := apiClient(t)

	resp, body := doJSONRequest(t, client, http.MethodPost, origin+"/v1/session", origin, "", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("bootstrap status = %d, body = %s", resp.StatusCode, body)
	}
	var sessionBody struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.Unmarshal(body, &sessionBody); err != nil {
		t.Fatalf("decode bootstrap response: %v", err)
	}
	if sessionBody.CSRFToken == "" {
		t.Fatal("bootstrap returned empty csrf_token")
	}
	if bytes.Contains(body, []byte("kyro_session_dev")) {
		t.Fatal("bootstrap response exposed raw session cookie")
	}

	submitJSON := `{"language":"python","source":"print('SECRET_SOURCE')","stdin":"SECRET_STDIN"}`
	resp, body = doJSONRequest(t, client, http.MethodPost, origin+"/v1/executions", origin, sessionBody.CSRFToken, "e2e-key-1", submitJSON)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("submit status = %d, body = %s", resp.StatusCode, body)
	}
	if bytes.Contains(body, []byte("SECRET_SOURCE")) || bytes.Contains(body, []byte("SECRET_STDIN")) {
		t.Fatal("submit response leaked request content")
	}
	var created struct {
		ID            string `json:"id"`
		Status        string `json:"status"`
		ExecutionMode string `json:"execution_mode"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("decode submit response: %v", err)
	}
	if created.ID == "" || created.ExecutionMode != "mock" || created.Status != "queued" {
		t.Fatalf("created job = %+v", created)
	}

	deadline := time.Now().Add(3 * time.Second)
	var terminalStatus string
	for time.Now().Before(deadline) {
		resp, body = doJSONRequest(t, client, http.MethodGet, origin+"/v1/executions/"+created.ID, "", "", "", "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("get status = %d, body = %s", resp.StatusCode, body)
		}
		var current map[string]any
		if err := json.Unmarshal(body, &current); err != nil {
			t.Fatalf("decode status response: %v", err)
		}
		terminalStatus, _ = current["status"].(string)
		if terminalStatus == "completed" || terminalStatus == "cancelled" || terminalStatus == "infrastructure_failed" {
			for _, forbidden := range []string{"source", "stdin", "stdout", "stderr"} {
				if _, exists := current[forbidden]; exists {
					t.Errorf("status response exposed %q: %s", forbidden, body)
				}
			}
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if terminalStatus != "completed" {
		t.Fatalf("terminal status = %q, want completed", terminalStatus)
	}

	resp, body = doJSONRequest(t, client, http.MethodPost, origin+"/v1/executions", origin, sessionBody.CSRFToken, "e2e-key-1", submitJSON)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Idempotency-Replayed") != "true" {
		t.Fatalf("replay status = %d header=%q body=%s", resp.StatusCode, resp.Header.Get("Idempotency-Replayed"), body)
	}
	var replayed struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &replayed); err != nil || replayed.ID != created.ID {
		t.Fatalf("replayed ID = %q, err=%v, want %q", replayed.ID, err, created.ID)
	}

	conflictingJSON := `{"language":"python","source":"print('DIFFERENT')"}`
	resp, body = doJSONRequest(t, client, http.MethodPost, origin+"/v1/executions", origin, sessionBody.CSRFToken, "e2e-key-1", conflictingJSON)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("conflict status = %d, body = %s", resp.StatusCode, body)
	}

	resp, body = doJSONRequest(t, client, http.MethodDelete, origin+"/v1/session", origin, sessionBody.CSRFToken, "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete session status = %d, body = %s", resp.StatusCode, body)
	}
	resp, body = doJSONRequest(t, client, http.MethodGet, origin+"/v1/executions/"+created.ID, "", "", "", "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("get after revocation status = %d, body = %s", resp.StatusCode, body)
	}
	if err := stop(); err != nil {
		t.Fatalf("API shutdown error = %v", err)
	}
}
