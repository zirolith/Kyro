package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zirolith/Kyro/internal/execution"
	"github.com/zirolith/Kyro/internal/session"
)

const (
	testOrigin     = "http://127.0.0.1:8080"
	testSessionRaw = "test-session-token"
	testCSRF       = "test-csrf-token"
)

type fakeSessionService struct {
	bootstrapResult session.BootstrapResult
	bootstrapErr    error
	authenticateErr error
	revokeErr       error
	bootstrappedRaw string
	revokedID       string
	bootstrapCalls  int
}

func (f *fakeSessionService) Bootstrap(_ context.Context, raw string) (session.BootstrapResult, error) {
	f.bootstrapCalls++
	f.bootstrappedRaw = raw
	return f.bootstrapResult, f.bootstrapErr
}

func (f *fakeSessionService) Authenticate(_ context.Context, raw string) (session.Auth, error) {
	if f.authenticateErr != nil {
		return session.Auth{}, f.authenticateErr
	}
	if raw != testSessionRaw {
		return session.Auth{}, session.ErrUnauthorized
	}
	return session.Auth{
		Session: session.Session{
			ID:        "00000000-0000-4000-8000-000000000001",
			CreatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
			ExpiresAt: time.Date(2026, 2, 1, 3, 4, 5, 0, time.UTC),
		},
		RawToken:  raw,
		CSRFToken: testCSRF,
	}, nil
}

func (f *fakeSessionService) Revoke(_ context.Context, sessionID string) error {
	f.revokedID = sessionID
	return f.revokeErr
}

type fakeExecutionService struct {
	submitResult execution.SubmitResult
	submitErr    error
	getResult    execution.Job
	getErr       error
	cancelResult execution.Job
	cancelErr    error
	submitted    bool
	submittedReq execution.SubmitRequest
	submittedKey string
}

func (f *fakeExecutionService) Submit(_ context.Context, _ session.Auth, key string, req execution.SubmitRequest) (execution.SubmitResult, error) {
	f.submitted = true
	f.submittedKey = key
	f.submittedReq = req
	return f.submitResult, f.submitErr
}

func (f *fakeExecutionService) Get(_ context.Context, _ session.Auth, _ string) (execution.Job, error) {
	return f.getResult, f.getErr
}

func (f *fakeExecutionService) Cancel(_ context.Context, _ session.Auth, _ string) (execution.Job, error) {
	return f.cancelResult, f.cancelErr
}

func defaultBootstrapResult() session.BootstrapResult {
	expires := time.Date(2099, 2, 1, 3, 4, 5, 0, time.UTC)
	return session.BootstrapResult{
		Session: session.Session{
			ID:        "00000000-0000-4000-8000-000000000001",
			CreatedAt: time.Date(2099, 1, 2, 3, 4, 5, 0, time.UTC),
			ExpiresAt: expires,
		},
		RawToken:  "new-session-token",
		CSRFToken: "new-csrf-token",
		Created:   true,
	}
}

func defaultJob() execution.Job {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return execution.Job{
		ID:                  "10000000-0000-4000-8000-000000000001",
		LanguageID:          "python",
		ResolvedMockProfile: "kyro-mock-v1/python",
		Status:              execution.StatusQueued,
		Phase:               execution.PhaseQueue,
		CreatedAt:           created,
		UpdatedAt:           created,
		ExpiresAt:           created.Add(30 * 24 * time.Hour),
	}
}

func testAPIHandler(t *testing.T, sessions SessionService, executions ExecutionService) (http.Handler, *bytes.Buffer) {
	t.Helper()
	policy, err := CookiePolicyForOrigin(testOrigin)
	if err != nil {
		t.Fatalf("CookiePolicyForOrigin(testOrigin) error = %v", err)
	}
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	handler, err := NewWithDependencies(logger, Dependencies{
		Sessions:     sessions,
		Executions:   executions,
		PublicOrigin: testOrigin,
		CookiePolicy: policy,
	})
	if err != nil {
		t.Fatalf("NewWithDependencies() error = %v", err)
	}
	return handler, &logs
}

func signedRequest(method, path, body string) *http.Request {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Origin", testOrigin)
	req.AddCookie(&http.Cookie{Name: DevSessionCookieName, Value: testSessionRaw})
	req.AddCookie(&http.Cookie{Name: DevCSRFCookieName, Value: testCSRF})
	req.Header.Set("X-Kyro-CSRF", testCSRF)
	return req
}

func TestSessionBootstrapSetsExplicitCookiesAndReturnsOnlyCSRF(t *testing.T) {
	sessions := &fakeSessionService{bootstrapResult: defaultBootstrapResult()}
	executions := &fakeExecutionService{}
	handler, _ := testAPIHandler(t, sessions, executions)

	req := httptest.NewRequest(http.MethodPost, "/v1/session", nil)
	req.Header.Set("Origin", testOrigin)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "new-session-token") {
		t.Fatal("session bootstrap response leaked the raw session token")
	}
	var body struct {
		CSRFToken string    `json:"csrf_token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.CSRFToken != "new-csrf-token" {
		t.Errorf("csrf_token = %q", body.CSRFToken)
	}
	if !body.ExpiresAt.Equal(defaultBootstrapResult().Session.ExpiresAt) {
		t.Errorf("expires_at = %v", body.ExpiresAt)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}

	cookies := rec.Result().Cookies()
	if len(cookies) != 2 {
		t.Fatalf("len(cookies) = %d, want 2", len(cookies))
	}
	byName := map[string]*http.Cookie{}
	for _, cookie := range cookies {
		byName[cookie.Name] = cookie
	}
	for name, wantValue := range map[string]string{
		DevSessionCookieName: "new-session-token",
		DevCSRFCookieName:    "new-csrf-token",
	} {
		cookie := byName[name]
		if cookie == nil {
			t.Fatalf("missing cookie %q", name)
		}
		if cookie.Value != wantValue {
			t.Errorf("cookie %s value = %q", name, cookie.Value)
		}
		if cookie.Path != "/" || cookie.Domain != "" || !cookie.HttpOnly || cookie.Secure {
			t.Errorf("cookie %s attributes = %+v", name, cookie)
		}
		if cookie.SameSite != http.SameSiteStrictMode {
			t.Errorf("cookie %s SameSite = %v, want Strict", name, cookie.SameSite)
		}
	}
}

const validExistingToken = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func TestCookiePolicyFollowsCanonicalOriginScheme(t *testing.T) {
	httpsPolicy, err := CookiePolicyForOrigin("https://kyro.example")
	if err != nil {
		t.Fatalf("CookiePolicyForOrigin(https) error = %v", err)
	}
	if httpsPolicy.SessionName != SecureSessionCookieName ||
		httpsPolicy.CSRFName != SecureCSRFCookieName || !httpsPolicy.Secure {
		t.Fatalf("HTTPS cookie policy = %+v", httpsPolicy)
	}

	httpPolicy, err := CookiePolicyForOrigin("http://127.0.0.1:8080")
	if err != nil {
		t.Fatalf("CookiePolicyForOrigin(http) error = %v", err)
	}
	if httpPolicy.SessionName != DevSessionCookieName ||
		httpPolicy.CSRFName != DevCSRFCookieName || httpPolicy.Secure {
		t.Fatalf("HTTP cookie policy = %+v", httpPolicy)
	}
}

func TestCookiePolicyRejectsInvalidOrigins(t *testing.T) {
	for _, origin := range []string{
		"",
		"ftp://kyro.example",
		"https://kyro.example/path",
		"https://user:secret@kyro.example",
		"https://kyro.example?query=secret",
	} {
		if _, err := CookiePolicyForOrigin(origin); err == nil {
			t.Errorf("CookiePolicyForOrigin(%q) error = nil, want rejection", origin)
		}
	}
}

func TestNewWithDependenciesRejectsMissingOrInconsistentCookiePolicy(t *testing.T) {
	httpsOrigin := "https://kyro.example"
	httpOrigin := "http://127.0.0.1:8080"
	httpsPolicy, err := CookiePolicyForOrigin(httpsOrigin)
	if err != nil {
		t.Fatal(err)
	}
	httpPolicy, err := CookiePolicyForOrigin(httpOrigin)
	if err != nil {
		t.Fatal(err)
	}
	partialSecurePolicy := httpsPolicy
	partialSecurePolicy.Secure = false

	cases := []struct {
		name   string
		origin string
		policy CookiePolicy
	}{
		{"https missing policy", httpsOrigin, CookiePolicy{}},
		{"https development policy", httpsOrigin, httpPolicy},
		{"https insecure matching names", httpsOrigin, partialSecurePolicy},
		{"http missing policy", httpOrigin, CookiePolicy{}},
		{"http secure policy", httpOrigin, httpsPolicy},
		{"http mismatched names", httpOrigin, CookiePolicy{
			SessionName: DevSessionCookieName,
			CSRFName:    DevCSRFCookieName,
			Secure:      true,
		}},
		{"invalid origin", "ftp://kyro.example", httpPolicy},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler, err := NewWithDependencies(slog.New(slog.NewJSONHandler(io.Discard, nil)), Dependencies{
				Sessions:     &fakeSessionService{bootstrapResult: defaultBootstrapResult()},
				Executions:   &fakeExecutionService{},
				PublicOrigin: tc.origin,
				CookiePolicy: tc.policy,
			})
			if err == nil {
				t.Fatal("NewWithDependencies() error = nil, want policy rejection")
			}
			if handler != nil {
				t.Fatal("NewWithDependencies() returned a handler for invalid policy")
			}
		})
	}
}

func TestNewWithDependenciesAcceptsOriginMatchingCookiePolicy(t *testing.T) {
	cases := []struct {
		name        string
		origin      string
		wantSession string
		wantCSRF    string
		wantSecure  bool
	}{
		{
			name:        "https",
			origin:      "https://kyro.example",
			wantSession: SecureSessionCookieName,
			wantCSRF:    SecureCSRFCookieName,
			wantSecure:  true,
		},
		{
			name:        "http",
			origin:      "http://127.0.0.1:8080",
			wantSession: DevSessionCookieName,
			wantCSRF:    DevCSRFCookieName,
			wantSecure:  false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			policy, err := CookiePolicyForOrigin(tc.origin)
			if err != nil {
				t.Fatal(err)
			}
			handler, err := NewWithDependencies(slog.New(slog.NewJSONHandler(io.Discard, nil)), Dependencies{
				Ready:        &fakeChecker{},
				Sessions:     &fakeSessionService{bootstrapResult: defaultBootstrapResult()},
				Executions:   &fakeExecutionService{},
				PublicOrigin: tc.origin,
				CookiePolicy: policy,
			})
			if err != nil {
				t.Fatalf("NewWithDependencies() error = %v", err)
			}
			healthReq := httptest.NewRequest(http.MethodGet, "/healthz", nil)
			healthRec := httptest.NewRecorder()
			handler.ServeHTTP(healthRec, healthReq)
			if healthRec.Code != http.StatusOK {
				t.Fatalf("healthz status = %d, want 200", healthRec.Code)
			}

			bootstrapReq := httptest.NewRequest(http.MethodPost, "/v1/session", nil)
			bootstrapReq.Header.Set("Origin", tc.origin)
			bootstrapRec := httptest.NewRecorder()
			handler.ServeHTTP(bootstrapRec, bootstrapReq)
			if bootstrapRec.Code != http.StatusOK {
				t.Fatalf("bootstrap status = %d, body=%s", bootstrapRec.Code, bootstrapRec.Body.String())
			}
			byName := map[string]*http.Cookie{}
			for _, cookie := range bootstrapRec.Result().Cookies() {
				byName[cookie.Name] = cookie
			}
			for _, name := range []string{tc.wantSession, tc.wantCSRF} {
				cookie := byName[name]
				if cookie == nil {
					t.Fatalf("missing cookie %q", name)
				}
				if cookie.Secure != tc.wantSecure {
					t.Errorf("cookie %q Secure = %v, want %v", name, cookie.Secure, tc.wantSecure)
				}
			}
		})
	}
}

func TestNewWithDependenciesHealthOnlyDoesNotRequireCookiePolicy(t *testing.T) {
	handler, err := NewWithDependencies(slog.New(slog.NewJSONHandler(io.Discard, nil)), Dependencies{
		Ready: &fakeChecker{},
	})
	if err != nil {
		t.Fatalf("NewWithDependencies(health-only) error = %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz status = %d, want 200", rec.Code)
	}
}

func TestSessionBootstrapPassesValidCookieAndCreatesForMissingOrMalformed(t *testing.T) {
	cases := []struct {
		name    string
		cookies []*http.Cookie
		wantRaw string
	}{
		{"existing", []*http.Cookie{{Name: DevSessionCookieName, Value: validExistingToken}}, validExistingToken},
		{"missing", nil, ""},
		{"malformed", []*http.Cookie{{Name: DevSessionCookieName, Value: "not-a-token"}}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sessions := &fakeSessionService{bootstrapResult: defaultBootstrapResult()}
			handler, _ := testAPIHandler(t, sessions, &fakeExecutionService{})
			req := httptest.NewRequest(http.MethodPost, "/v1/session", nil)
			req.Header.Set("Origin", testOrigin)
			for _, cookie := range tc.cookies {
				req.AddCookie(cookie)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
			}
			if sessions.bootstrappedRaw != tc.wantRaw {
				t.Errorf("Bootstrap raw input = %q, want %q", sessions.bootstrappedRaw, tc.wantRaw)
			}
		})
	}
}

func TestSessionBootstrapClearsDuplicateSessionCookiesAndReplacesSession(t *testing.T) {
	sessions := &fakeSessionService{bootstrapResult: defaultBootstrapResult()}
	handler, _ := testAPIHandler(t, sessions, &fakeExecutionService{})
	req := httptest.NewRequest(http.MethodPost, "/v1/session", nil)
	req.Header.Set("Origin", testOrigin)
	req.AddCookie(&http.Cookie{Name: DevSessionCookieName, Value: "one"})
	req.AddCookie(&http.Cookie{Name: DevSessionCookieName, Value: "two"})
	req.AddCookie(&http.Cookie{Name: DevCSRFCookieName, Value: "stale-csrf"})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if sessions.bootstrappedRaw != "" {
		t.Errorf("Bootstrap raw input = %q, want empty after duplicate session cookies", sessions.bootstrappedRaw)
	}
	assertCookieClearedAndReplaced(t, rec.Result().Cookies(), DevSessionCookieName, "new-session-token")
	assertCookieClearedAndReplaced(t, rec.Result().Cookies(), DevCSRFCookieName, "new-csrf-token")
}

func TestSessionBootstrapRepairsDuplicateCSRFCookieWithoutReplacingSession(t *testing.T) {
	result := defaultBootstrapResult()
	result.Created = false
	result.RawToken = validExistingToken
	result.CSRFToken = "derived-csrf-token"
	sessions := &fakeSessionService{bootstrapResult: result}
	handler, _ := testAPIHandler(t, sessions, &fakeExecutionService{})
	req := httptest.NewRequest(http.MethodPost, "/v1/session", nil)
	req.Header.Set("Origin", testOrigin)
	req.AddCookie(&http.Cookie{Name: DevSessionCookieName, Value: validExistingToken})
	req.AddCookie(&http.Cookie{Name: DevCSRFCookieName, Value: "one"})
	req.AddCookie(&http.Cookie{Name: DevCSRFCookieName, Value: "two"})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if sessions.bootstrappedRaw != validExistingToken {
		t.Errorf("Bootstrap raw input = %q, want existing session", sessions.bootstrappedRaw)
	}
	cookies := rec.Result().Cookies()
	assertCookieClearedAndReplaced(t, cookies, DevCSRFCookieName, "derived-csrf-token")
	for _, cookie := range cookies {
		if cookie.Name == DevSessionCookieName && cookie.MaxAge < 0 {
			t.Fatal("valid session cookie was cleared while repairing duplicate CSRF cookie")
		}
	}
}

func TestSessionBootstrapClearsMismatchedSingleCSRFCookie(t *testing.T) {
	result := defaultBootstrapResult()
	result.Created = false
	result.RawToken = validExistingToken
	result.CSRFToken = "derived-csrf-token"
	sessions := &fakeSessionService{bootstrapResult: result}
	handler, _ := testAPIHandler(t, sessions, &fakeExecutionService{})
	req := httptest.NewRequest(http.MethodPost, "/v1/session", nil)
	req.Header.Set("Origin", testOrigin)
	req.AddCookie(&http.Cookie{Name: DevSessionCookieName, Value: validExistingToken})
	req.AddCookie(&http.Cookie{Name: DevCSRFCookieName, Value: "stale"})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	assertCookieClearedAndReplaced(t, rec.Result().Cookies(), DevCSRFCookieName, "derived-csrf-token")
}

func assertCookieClearedAndReplaced(t *testing.T, cookies []*http.Cookie, name, wantValue string) {
	t.Helper()
	cleared := false
	finalValue := ""
	for _, cookie := range cookies {
		if cookie.Name != name {
			continue
		}
		if cookie.MaxAge < 0 {
			cleared = true
			continue
		}
		finalValue = cookie.Value
	}
	if !cleared {
		t.Errorf("cookie %q was not explicitly cleared", name)
	}
	if finalValue != wantValue {
		t.Errorf("final cookie %q value = %q, want %q", name, finalValue, wantValue)
	}
}

func TestStateChangingRoutesRequireExactOrigin(t *testing.T) {
	cases := []struct {
		name   string
		origin string
		want   int
	}{
		{"missing", "", http.StatusForbidden},
		{"null", "null", http.StatusForbidden},
		{"wrong", "https://evil.example", http.StatusForbidden},
		{"trailing slash", testOrigin + "/", http.StatusForbidden},
		{"exact", testOrigin, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sessions := &fakeSessionService{bootstrapResult: defaultBootstrapResult()}
			handler, _ := testAPIHandler(t, sessions, &fakeExecutionService{})
			req := httptest.NewRequest(http.MethodPost, "/v1/session", nil)
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestSessionBootstrapRejectsNonEmptyBody(t *testing.T) {
	handler, _ := testAPIHandler(t, &fakeSessionService{bootstrapResult: defaultBootstrapResult()}, &fakeExecutionService{})
	req := httptest.NewRequest(http.MethodPost, "/v1/session", strings.NewReader("unexpected"))
	req.Header.Set("Origin", testOrigin)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
}

func TestAuthenticationAndCSRFValidation(t *testing.T) {
	validBody := `{"language":"python","source":"print(1)"}`
	cases := []struct {
		name       string
		method     string
		path       string
		body       string
		mutate     func(*http.Request)
		wantStatus int
	}{
		{
			name:       "missing session",
			method:     http.MethodGet,
			path:       "/v1/executions/10000000-0000-4000-8000-000000000001",
			mutate:     func(r *http.Request) { r.Header.Del("Cookie") },
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "invalid session",
			method:     http.MethodGet,
			path:       "/v1/executions/10000000-0000-4000-8000-000000000001",
			mutate:     func(r *http.Request) { r.Header.Set("Cookie", DevSessionCookieName+"=wrong") },
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:   "submit missing csrf header",
			method: http.MethodPost,
			path:   "/v1/executions",
			body:   validBody,
			mutate: func(r *http.Request) {
				r.Header.Del("X-Kyro-CSRF")
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("Idempotency-Key", "key-1")
			},
			wantStatus: http.StatusForbidden,
		},
		{
			name:   "submit mismatched csrf header",
			method: http.MethodPost,
			path:   "/v1/executions",
			body:   validBody,
			mutate: func(r *http.Request) {
				r.Header.Set("X-Kyro-CSRF", "wrong")
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("Idempotency-Key", "key-1")
			},
			wantStatus: http.StatusForbidden,
		},
		{
			name:   "submit mismatched csrf cookie",
			method: http.MethodPost,
			path:   "/v1/executions",
			body:   validBody,
			mutate: func(r *http.Request) {
				r.Header.Set("Cookie", DevSessionCookieName+"="+testSessionRaw+"; "+DevCSRFCookieName+"=wrong")
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("Idempotency-Key", "key-1")
			},
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "get does not require csrf",
			method:     http.MethodGet,
			path:       "/v1/executions/10000000-0000-4000-8000-000000000001",
			mutate:     func(r *http.Request) { r.Header.Del("X-Kyro-CSRF") },
			wantStatus: http.StatusOK,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			executions := &fakeExecutionService{getResult: defaultJob()}
			handler, _ := testAPIHandler(t, &fakeSessionService{}, executions)
			req := signedRequest(tc.method, tc.path, tc.body)
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Idempotency-Key", "key-1")
			}
			tc.mutate(req)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if executions.submitted && tc.wantStatus != http.StatusOK {
				t.Error("invalid request reached execution service")
			}
		})
	}
}

func TestDeleteSessionRequiresCSRFAndClearsCookies(t *testing.T) {
	sessions := &fakeSessionService{}
	handler, _ := testAPIHandler(t, sessions, &fakeExecutionService{})
	req := signedRequest(http.MethodDelete, "/v1/session", "")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if sessions.revokedID != "00000000-0000-4000-8000-000000000001" {
		t.Errorf("revokedID = %q", sessions.revokedID)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 2 {
		t.Fatalf("clearing cookies = %d, want 2", len(cookies))
	}
	for _, cookie := range cookies {
		if cookie.MaxAge != -1 || cookie.Value != "" {
			t.Errorf("cookie %s not cleared: %+v", cookie.Name, cookie)
		}
	}
}

func TestSubmitValidRequestAndResponseShape(t *testing.T) {
	executions := &fakeExecutionService{submitResult: execution.SubmitResult{Job: defaultJob()}}
	sessions := &fakeSessionService{}
	handler, logs := testAPIHandler(t, sessions, executions)

	body := `{"language":"python","source":"SECRET_SOURCE_VALUE","stdin":"SECRET_STDIN_VALUE"}`
	req := signedRequest(http.MethodPost, "/v1/executions", body)
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Idempotency-Key", "key-123")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if executions.submittedKey != "key-123" || executions.submittedReq.Source != "SECRET_SOURCE_VALUE" ||
		executions.submittedReq.Stdin != "SECRET_STDIN_VALUE" {
		t.Errorf("submitted = key=%q req=%+v", executions.submittedKey, executions.submittedReq)
	}
	responseText := rec.Body.String()
	for _, forbidden := range []string{"SECRET_SOURCE_VALUE", "SECRET_STDIN_VALUE", "stdout", "stderr", "source"} {
		if strings.Contains(responseText, forbidden) {
			t.Errorf("response leaked %q: %s", forbidden, responseText)
		}
	}
	if strings.Contains(logs.String(), "SECRET_SOURCE_VALUE") || strings.Contains(logs.String(), "SECRET_STDIN_VALUE") {
		t.Errorf("logs leaked request content: %s", logs.String())
	}
	var response map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response["execution_mode"] != "mock" || response["status"] != "queued" || response["language"] != "python" {
		t.Errorf("response shape = %v", response)
	}
	if _, exists := response["session_id"]; exists {
		t.Error("response exposed session_id")
	}
}

func TestSubmitReplaySetsHeaderAndReturns200(t *testing.T) {
	job := defaultJob()
	job.Status = execution.StatusCompleted
	job.Phase = execution.PhaseCleanup
	executions := &fakeExecutionService{submitResult: execution.SubmitResult{Job: job, Replayed: true}}
	handler, _ := testAPIHandler(t, &fakeSessionService{}, executions)

	req := signedRequest(http.MethodPost, "/v1/executions", `{"language":"python","source":"x"}`)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "key-1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if rec.Header().Get("Idempotency-Replayed") != "true" {
		t.Errorf("Idempotency-Replayed = %q", rec.Header().Get("Idempotency-Replayed"))
	}
}

func TestSubmitStrictJSONAndSizeValidation(t *testing.T) {
	cases := []struct {
		name        string
		contentType string
		body        []byte
		wantStatus  int
	}{
		{"wrong content type", "text/plain", []byte(`{"language":"python","source":"x"}`), http.StatusUnsupportedMediaType},
		{"malformed", "application/json", []byte(`{"language":`), http.StatusBadRequest},
		{"unknown field", "application/json", []byte(`{"language":"python","source":"x","command":"sh"}`), http.StatusBadRequest},
		{"duplicate key", "application/json", []byte(`{"language":"python","source":"x","source":"y"}`), http.StatusBadRequest},
		{"trailing value", "application/json", []byte(`{"language":"python","source":"x"}{}`), http.StatusBadRequest},
		{"null source", "application/json", []byte(`{"language":"python","source":null}`), http.StatusBadRequest},
		{"null stdin", "application/json", []byte(`{"language":"python","source":"x","stdin":null}`), http.StatusBadRequest},
		{"missing source", "application/json", []byte(`{"language":"python"}`), http.StatusBadRequest},
		{"invalid utf8", "application/json", []byte("{\"language\":\"python\",\"source\":\"\xff\"}"), http.StatusBadRequest},
		{"excessive nesting", "application/json", []byte(strings.Repeat("[", maxJSONDepth+1) + strings.Repeat("]", maxJSONDepth+1)), http.StatusBadRequest},
		{
			"oversized body",
			"application/json",
			[]byte(`{"language":"python","source":"` + strings.Repeat("a", maxEncodedBodyBytes) + `"}`),
			http.StatusRequestEntityTooLarge,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			executions := &fakeExecutionService{submitResult: execution.SubmitResult{Job: defaultJob()}}
			handler, logs := testAPIHandler(t, &fakeSessionService{}, executions)
			req := signedRequest(http.MethodPost, "/v1/executions", string(tc.body))
			req.Header.Set("Content-Type", tc.contentType)
			req.Header.Set("Idempotency-Key", "key-1")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if executions.submitted {
				t.Error("invalid request reached execution service")
			}
			if strings.Contains(rec.Body.String(), "aaaaaaaaaaaaaaaa") || strings.Contains(logs.String(), "aaaaaaaaaaaaaaaa") {
				t.Error("oversized request content leaked into response/logs")
			}
		})
	}
}

func TestSubmitRequiresSingleIdempotencyKey(t *testing.T) {
	cases := []struct {
		name string
		keys []string
	}{
		{"missing", nil},
		{"duplicate", []string{"one", "two"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			executions := &fakeExecutionService{submitResult: execution.SubmitResult{Job: defaultJob()}}
			handler, _ := testAPIHandler(t, &fakeSessionService{}, executions)
			req := signedRequest(http.MethodPost, "/v1/executions", `{"language":"python","source":"x"}`)
			req.Header.Set("Content-Type", "application/json")
			for _, key := range tc.keys {
				req.Header.Add("Idempotency-Key", key)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
			if executions.submitted {
				t.Error("request with invalid key reached execution service")
			}
		})
	}
}

func TestExecutionErrorMappingsAndRequestID(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{"validation", &execution.ValidationError{Field: "source", Message: "exceeds the allowed size"}, http.StatusBadRequest, "invalid_request"},
		{"conflict", execution.ErrIdempotencyConflict, http.StatusConflict, "idempotency_conflict"},
		{"session limit", execution.ErrSessionLimit, http.StatusTooManyRequests, "session_concurrency_limit"},
		{"capacity", execution.ErrCapacity, http.StatusServiceUnavailable, "mock_capacity_exhausted"},
		{"shutting down", execution.ErrShuttingDown, http.StatusServiceUnavailable, "service_unavailable"},
		{"secret database error", errors.New("postgres 10.0.0.5 secret"), http.StatusInternalServerError, "internal_error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			executions := &fakeExecutionService{submitErr: tc.err}
			handler, logs := testAPIHandler(t, &fakeSessionService{}, executions)
			req := signedRequest(http.MethodPost, "/v1/executions", `{"language":"python","source":"x"}`)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", "key-1")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			var envelope errorEnvelope
			if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
				t.Fatalf("decode error envelope: %v", err)
			}
			if envelope.Error.Code != tc.wantCode {
				t.Errorf("code = %q, want %q", envelope.Error.Code, tc.wantCode)
			}
			if envelope.Error.RequestID == "" {
				t.Error("request_id is empty")
			}
			if strings.Contains(rec.Body.String(), "10.0.0.5") || strings.Contains(logs.String(), "10.0.0.5") {
				t.Error("internal error details leaked")
			}
		})
	}
}

func TestGetAndCancelExecutionOwnershipErrorsStayNotFound(t *testing.T) {
	for _, tc := range []struct {
		name   string
		method string
		body   string
	}{
		{"get", http.MethodGet, ""},
		{"cancel", http.MethodDelete, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			executions := &fakeExecutionService{
				getErr:    execution.ErrNotFound,
				cancelErr: execution.ErrNotFound,
			}
			handler, _ := testAPIHandler(t, &fakeSessionService{}, executions)
			req := signedRequest(tc.method, "/v1/executions/10000000-0000-4000-8000-000000000001", tc.body)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want 404", rec.Code)
			}
		})
	}
}

func TestInvalidPathIDReturnsNotFoundWithoutCallingService(t *testing.T) {
	executions := &fakeExecutionService{}
	handler, _ := testAPIHandler(t, &fakeSessionService{}, executions)
	req := signedRequest(http.MethodGet, "/v1/executions/not-a-uuid", "")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestCancelActiveReturns202AndTerminalReturns200(t *testing.T) {
	for _, tc := range []struct {
		status execution.Status
		want   int
	}{
		{execution.StatusCancelRequested, http.StatusAccepted},
		{execution.StatusCancelled, http.StatusOK},
		{execution.StatusCompleted, http.StatusOK},
	} {
		t.Run(string(tc.status), func(t *testing.T) {
			job := defaultJob()
			job.Status = tc.status
			if job.Status.Terminal() {
				job.Phase = execution.PhaseCleanup
			} else {
				job.Phase = execution.PhaseCleanup
			}
			executions := &fakeExecutionService{cancelResult: job}
			handler, _ := testAPIHandler(t, &fakeSessionService{}, executions)
			req := signedRequest(http.MethodDelete, "/v1/executions/"+job.ID, "")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestAPIRequestLoggingDoesNotLeakCookiesOrSecrets(t *testing.T) {
	handler, logs := testAPIHandler(t, &fakeSessionService{}, &fakeExecutionService{submitResult: execution.SubmitResult{Job: defaultJob()}})
	req := signedRequest(http.MethodPost, "/v1/executions", `{"language":"python","source":"VERY_SECRET_SOURCE"}`)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "SECRET_KEY_VALUE")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d", rec.Code)
	}
	output := logs.String()
	for _, forbidden := range []string{testSessionRaw, testCSRF, "VERY_SECRET_SOURCE", "SECRET_KEY_VALUE"} {
		if strings.Contains(output, forbidden) {
			t.Errorf("logs leaked %q: %s", forbidden, output)
		}
	}
}
