package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zirolith/Kyro/internal/logging"
)

type fakeChecker struct {
	err   error
	calls int
}

func (f *fakeChecker) Ready(context.Context) error {
	f.calls++
	return f.err
}

func testLogger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(buf, nil))
}

func TestHealthz(t *testing.T) {
	handler := New(testLogger(&bytes.Buffer{}), &fakeChecker{})

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q", cc)
	}
	if xcto := rec.Header().Get("X-Content-Type-Options"); xcto != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q", xcto)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON body: %v; body=%q", err, rec.Body.String())
	}
	if body["status"] != "ok" {
		t.Errorf("status body = %v, want ok", body["status"])
	}
}

func TestHealthzRejectsNonGET(t *testing.T) {
	handler := New(testLogger(&bytes.Buffer{}), &fakeChecker{})

	req := httptest.NewRequest(http.MethodPost, "/healthz", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestReadyzWhenDatabaseIsReady(t *testing.T) {
	checker := &fakeChecker{}
	handler := New(testLogger(&bytes.Buffer{}), checker)

	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if checker.calls != 1 {
		t.Errorf("Ready calls = %d, want 1", checker.calls)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON body: %v", err)
	}
	if body["status"] != "ready" {
		t.Errorf("status body = %v, want ready", body["status"])
	}
}

func TestReadyzWhenDatabaseIsUnavailableDoesNotLeakError(t *testing.T) {
	var logs bytes.Buffer
	handler := New(testLogger(&logs), &fakeChecker{err: errors.New("dial tcp 10.0.0.5:5432: connection refused")})

	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
	combined := rec.Body.String() + logs.String()
	for _, leaked := range []string{"10.0.0.5", "5432", "connection refused"} {
		if strings.Contains(combined, leaked) {
			t.Errorf("response/log leaked error detail %q: body=%q logs=%q", leaked, rec.Body.String(), logs.String())
		}
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON body: %v", err)
	}
	if body["status"] != "unavailable" {
		t.Errorf("status body = %v, want unavailable", body["status"])
	}
}

func TestRequestLoggingIsStructuredAndPrivacySafe(t *testing.T) {
	var logs bytes.Buffer
	logger := testLogger(&logs)
	handler := New(logger, &fakeChecker{})

	req := httptest.NewRequest(http.MethodGet, "/healthz?token=query-secret", strings.NewReader("body-secret"))
	req.Header.Set("Authorization", "Bearer header-secret")
	req.Header.Set("Cookie", "kyro_session=cookie-secret")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	output := logs.String()
	for _, secret := range []string{"query-secret", "body-secret", "header-secret", "cookie-secret"} {
		if strings.Contains(output, secret) {
			t.Errorf("request log leaked %q: %s", secret, output)
		}
	}

	var entry map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(output)), &entry); err != nil {
		t.Fatalf("request log is not JSON: %v; output=%q", err, output)
	}
	if entry["msg"] != logging.MessageHTTPRequest {
		t.Errorf("msg = %v, want %s", entry["msg"], logging.MessageHTTPRequest)
	}
	if entry["method"] != http.MethodGet {
		t.Errorf("method = %v, want GET", entry["method"])
	}
	if entry["route"] != "GET /healthz" {
		t.Errorf("route = %v, want GET /healthz", entry["route"])
	}
	if entry["status"] != float64(http.StatusOK) {
		t.Errorf("status = %v, want 200", entry["status"])
	}
}

func TestStatusRecorderIgnoresSubsequentWriteHeader(t *testing.T) {
	var logs bytes.Buffer
	logger := testLogger(&logs)
	handler := requestLogger(logger, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("created"))
	}))

	req := httptest.NewRequest(http.MethodGet, "/status", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("response status = %d, want %d", rec.Code, http.StatusCreated)
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(logs.String())), &entry); err != nil {
		t.Fatalf("log is not JSON: %v; output=%q", err, logs.String())
	}
	if entry["status"] != float64(http.StatusCreated) {
		t.Errorf("logged status = %v, want 201", entry["status"])
	}
}

func TestResponseWriterPreservesFlushingForStreaming(t *testing.T) {
	var logs bytes.Buffer
	logger := testLogger(&logs)
	handler := requestLogger(logger, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, ok := w.(http.Flusher); !ok {
			t.Error("wrapped ResponseWriter does not implement http.Flusher")
			return
		}
		controller := http.NewResponseController(w)
		if err := controller.Flush(); err != nil {
			t.Errorf("ResponseController.Flush() error = %v", err)
		}
	}))

	req := httptest.NewRequest(http.MethodGet, "/stream", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if !rec.Flushed {
		t.Error("underlying ResponseRecorder was not flushed")
	}
}

func TestFlushRecordsImplicitOKAndIgnoresLaterWriteHeader(t *testing.T) {
	var logs bytes.Buffer
	logger := testLogger(&logs)
	handler := requestLogger(logger, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.(http.Flusher).Flush()
		w.WriteHeader(http.StatusInternalServerError)
	}))

	req := httptest.NewRequest(http.MethodGet, "/stream", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("response status = %d, want %d", rec.Code, http.StatusOK)
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(logs.String())), &entry); err != nil {
		t.Fatalf("log is not JSON: %v; output=%q", err, logs.String())
	}
	if entry["status"] != float64(http.StatusOK) {
		t.Errorf("logged status = %v, want 200", entry["status"])
	}
}
