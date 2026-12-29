package session

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

const (
	testRawToken  = "test-session-token"
	testSessionID = "00000000-0000-4000-8000-000000000001"
)

type fakeStore struct {
	mu       sync.Mutex
	sessions map[string]Session
	revoked  []string
}

func newFakeStore() *fakeStore {
	return &fakeStore{sessions: make(map[string]Session)}
}

func (f *fakeStore) CreateSession(_ context.Context, s Session) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sessions[string(s.TokenHash)] = s
	return nil
}

func (f *fakeStore) GetActiveSessionByTokenHash(_ context.Context, hash []byte, now time.Time) (Session, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.sessions[string(hash)]
	if !ok || s.RevokedAt != nil || !now.Before(s.ExpiresAt) {
		return Session{}, false, nil
	}
	return s, true, nil
}

func (f *fakeStore) RevokeSession(_ context.Context, id string, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revoked = append(f.revoked, id)
	return nil
}

func fixedService(t *testing.T, store Store, now time.Time) *Service {
	t.Helper()
	return NewService(store, Options{
		Now:            func() time.Time { return now },
		TokenGenerator: func() (string, error) { return testRawToken, nil },
		IDGenerator:    func() (string, error) { return testSessionID, nil },
		Lifetime:       testLifetime,
	})
}

const testLifetime = 30 * 24 * time.Hour

func TestDeriveCSRFMatchesIndependentVector(t *testing.T) {
	got := DeriveCSRF(testRawToken, testSessionID)
	const want = "41wPBsnG_hbcI0bSRdCFjp3eZFu-0UWvlLKljjh7phU"
	if got != want {
		t.Fatalf("DeriveCSRF() = %q, want %q", got, want)
	}
}

func TestBootstrapCreatesHashedSessionAndStableCSRF(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	store := newFakeStore()
	service := fixedService(t, store, now)

	result, err := service.Bootstrap(context.Background(), "")
	if err != nil {
		t.Fatalf("Bootstrap() error = %v", err)
	}
	if !result.Created {
		t.Fatal("Bootstrap() Created = false, want true")
	}
	if result.RawToken != testRawToken {
		t.Fatalf("RawToken = %q, want %q", result.RawToken, testRawToken)
	}
	if result.CSRFToken != DeriveCSRF(testRawToken, testSessionID) {
		t.Errorf("CSRFToken = %q, want derived token", result.CSRFToken)
	}
	if string(result.Session.TokenHash) == testRawToken {
		t.Fatal("stored token hash equals raw token")
	}
	if got := HashToken(testRawToken); string(result.Session.TokenHash) != string(got) {
		t.Fatalf("TokenHash = %x, want %x", result.Session.TokenHash, got)
	}
	if !result.Session.ExpiresAt.Equal(now.Add(testLifetime)) {
		t.Errorf("ExpiresAt = %v, want %v", result.Session.ExpiresAt, now.Add(testLifetime))
	}

	again, err := service.Bootstrap(context.Background(), testRawToken)
	if err != nil {
		t.Fatalf("second Bootstrap() error = %v", err)
	}
	if again.Created {
		t.Fatal("second Bootstrap() Created = true, want false")
	}
	if again.CSRFToken != result.CSRFToken {
		t.Errorf("second CSRF token = %q, want stable %q", again.CSRFToken, result.CSRFToken)
	}
}

func TestBootstrapReplacesInvalidExpiredOrRevokedSession(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	store := newFakeStore()
	service := fixedService(t, store, now)

	for name, raw := range map[string]string{
		"missing": "",
		"invalid": "not-a-session",
	} {
		t.Run(name, func(t *testing.T) {
			result, err := service.Bootstrap(context.Background(), raw)
			if err != nil {
				t.Fatalf("Bootstrap() error = %v", err)
			}
			if !result.Created {
				t.Fatal("Bootstrap() Created = false, want true")
			}
		})
	}

	expired := Session{
		ID:        testSessionID,
		TokenHash: HashToken("expired-token"),
		CreatedAt: now.Add(-time.Hour),
		ExpiresAt: now,
	}
	if err := store.CreateSession(context.Background(), expired); err != nil {
		t.Fatal(err)
	}
	result, err := service.Bootstrap(context.Background(), "expired-token")
	if err != nil {
		t.Fatalf("Bootstrap(expired) error = %v", err)
	}
	if !result.Created {
		t.Fatal("Bootstrap(expired) did not issue a new session")
	}
}

func TestConcurrentEstablishedSessionBootstrapConvergesOnCSRF(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	store := newFakeStore()
	service := fixedService(t, store, now)
	first, err := service.Bootstrap(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}

	const workers = 24
	tokens := make([]string, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			result, err := service.Bootstrap(context.Background(), first.RawToken)
			errs[i] = err
			if err == nil {
				tokens[i] = result.CSRFToken
			}
		}(i)
	}
	wg.Wait()
	for i := 0; i < workers; i++ {
		if errs[i] != nil {
			t.Fatalf("worker %d error = %v", i, errs[i])
		}
		if tokens[i] != first.CSRFToken {
			t.Errorf("worker %d token = %q, want %q", i, tokens[i], first.CSRFToken)
		}
	}
}

func TestAuthenticateRejectsMissingAndInvalidTokens(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	service := fixedService(t, newFakeStore(), now)

	for _, raw := range []string{"", "unknown"} {
		if _, err := service.Authenticate(context.Background(), raw); !errors.Is(err, ErrUnauthorized) {
			t.Errorf("Authenticate(%q) error = %v, want ErrUnauthorized", raw, err)
		}
	}
}

func TestAuthenticateReturnsDerivedCSRFForValidSession(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	service := fixedService(t, newFakeStore(), now)
	if _, err := service.Bootstrap(context.Background(), ""); err != nil {
		t.Fatal(err)
	}

	auth, err := service.Authenticate(context.Background(), testRawToken)
	if err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}
	if auth.RawToken != testRawToken {
		t.Errorf("RawToken = %q", auth.RawToken)
	}
	if auth.CSRFToken != DeriveCSRF(testRawToken, testSessionID) {
		t.Errorf("CSRFToken = %q, want derived", auth.CSRFToken)
	}
}
