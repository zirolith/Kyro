package execution

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zirolith/Kyro/internal/session"
)

type fakeStore struct {
	mu            sync.Mutex
	sessionMu     sync.Mutex
	jobs          map[string]Job
	failInsert    bool
	failComplete  bool
	commitErr     bool
	reconcileErr  error
	reconcileCall int
	failJobCalls  int
	precheckGate  func()
}

func newFakeStore() *fakeStore {
	return &fakeStore{jobs: make(map[string]Job)}
}

func (f *fakeStore) FindJobByIdempotency(_ context.Context, sessionID string, keyHash []byte, _ time.Time) (Job, bool, error) {
	if f.precheckGate != nil {
		f.precheckGate()
	}
	return f.findJob(sessionID, keyHash)
}

func (f *fakeStore) findJob(sessionID string, keyHash []byte) (Job, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, job := range f.jobs {
		if job.SessionID == sessionID && EqualDigest(job.IdempotencyKeyHash, keyHash) {
			return job, true, nil
		}
	}
	return Job{}, false, nil
}

func (f *fakeStore) WithLockedActiveSession(
	ctx context.Context,
	_ string,
	_ time.Time,
	fn func(context.Context, JobTx, time.Time) error,
) error {
	f.sessionMu.Lock()
	defer f.sessionMu.Unlock()
	if err := fn(ctx, &fakeTx{store: f}, time.Now().Add(30*24*time.Hour)); err != nil {
		return err
	}
	if f.commitErr {
		return errors.New("ambiguous commit failure")
	}
	return nil
}

func (f *fakeStore) CountActiveJobs(_ context.Context, sessionID string) (int, error) {
	return f.countActive(sessionID), nil
}

func (f *fakeStore) countActive(sessionID string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	for _, job := range f.jobs {
		if job.SessionID == sessionID && job.Status.Active() {
			count++
		}
	}
	return count
}

func (f *fakeStore) InsertJob(_ context.Context, job Job) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failInsert {
		f.failInsert = false
		return errors.New("insert failed")
	}
	if _, exists := f.jobs[job.ID]; exists {
		return errors.New("duplicate job id")
	}
	f.jobs[job.ID] = job
	return nil
}

func (f *fakeStore) GetOwnedJob(_ context.Context, jobID, sessionID string, _ time.Time) (Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	job, ok := f.jobs[jobID]
	if !ok || job.SessionID != sessionID {
		return Job{}, ErrNotFound
	}
	return job, nil
}

func (f *fakeStore) CancelOwnedJob(_ context.Context, jobID, sessionID string, now time.Time) (Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	job, ok := f.jobs[jobID]
	if !ok || job.SessionID != sessionID {
		return Job{}, ErrNotFound
	}
	if job.Status == StatusQueued || job.Status == StatusMockProcessing {
		job.Status = StatusCancelRequested
		job.Phase = PhaseCleanup
		job.CancelRequestedAt = &now
		job.UpdatedAt = now
		f.jobs[jobID] = job
	}
	return job, nil
}

func (f *fakeStore) ClaimJob(_ context.Context, jobID string, now time.Time) (Job, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	job, ok := f.jobs[jobID]
	if !ok || job.Status != StatusQueued {
		return Job{}, false, nil
	}
	job.Status = StatusMockProcessing
	job.Phase = PhaseMockProcessing
	job.StartedAt = &now
	job.UpdatedAt = now
	f.jobs[jobID] = job
	return job, true, nil
}

func (f *fakeStore) CompleteMockJob(_ context.Context, jobID string, now time.Time) (Job, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failComplete {
		f.failComplete = false
		return Job{}, false, errors.New("complete failed")
	}
	job, ok := f.jobs[jobID]
	if !ok || job.Status != StatusMockProcessing {
		return Job{}, false, nil
	}
	job.Status = StatusCompleted
	job.Phase = PhaseCleanup
	job.FinishedAt = &now
	job.UpdatedAt = now
	f.jobs[jobID] = job
	return job, true, nil
}

func (f *fakeStore) CancelRequestedJob(_ context.Context, jobID string, now time.Time) (Job, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	job, ok := f.jobs[jobID]
	if !ok || job.Status != StatusCancelRequested {
		return Job{}, false, nil
	}
	job.Status = StatusCancelled
	job.FinishedAt = &now
	job.UpdatedAt = now
	f.jobs[jobID] = job
	return job, true, nil
}

func (f *fakeStore) FailJob(_ context.Context, jobID string, now time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failJobCalls++
	job, ok := f.jobs[jobID]
	if !ok || !job.Status.Active() {
		return false, nil
	}
	job.Status = StatusInfrastructureFailed
	job.Phase = PhaseCleanup
	job.FinishedAt = &now
	job.UpdatedAt = now
	f.jobs[jobID] = job
	return true, nil
}

func (f *fakeStore) GetJob(_ context.Context, jobID string) (Job, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	job, ok := f.jobs[jobID]
	return job, ok, nil
}

func (f *fakeStore) ReconcileShutdown(_ context.Context, now time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reconcileCall++
	if f.reconcileErr != nil {
		return f.reconcileErr
	}
	for id, job := range f.jobs {
		switch job.Status {
		case StatusCancelRequested:
			job.Status = StatusCancelled
			job.Phase = PhaseCleanup
			job.FinishedAt = &now
			job.UpdatedAt = now
			f.jobs[id] = job
		case StatusQueued, StatusMockProcessing:
			job.Status = StatusInfrastructureFailed
			job.Phase = PhaseCleanup
			job.FinishedAt = &now
			job.UpdatedAt = now
			f.jobs[id] = job
		}
	}
	return nil
}

type fakeTx struct {
	store *fakeStore
}

func (t *fakeTx) FindJobByIdempotency(_ context.Context, sessionID string, keyHash []byte, _ time.Time) (Job, bool, error) {
	return t.store.findJob(sessionID, keyHash)
}

func (t *fakeTx) CountActiveJobs(_ context.Context, sessionID string) (int, error) {
	return t.store.countActive(sessionID), nil
}

func (t *fakeTx) InsertJob(_ context.Context, job Job) error {
	return t.store.InsertJob(context.Background(), job)
}

func authFor(sessionID string) session.Auth {
	return session.Auth{
		Session:   session.Session{ID: sessionID, ExpiresAt: time.Now().Add(24 * time.Hour)},
		RawToken:  "test-session-token",
		CSRFToken: "csrf",
	}
}

func waitForStatus(t *testing.T, store *fakeStore, jobID string, want Status) Job {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		store.mu.Lock()
		job, ok := store.jobs[jobID]
		store.mu.Unlock()
		if ok && job.Status == want {
			return job
		}
		time.Sleep(time.Millisecond)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	t.Fatalf("job %s did not reach %s; last=%+v", jobID, want, store.jobs[jobID])
	return Job{}
}

func TestSubmitRunsMetadataOnlyMockLifecycle(t *testing.T) {
	store := newFakeStore()
	service := NewService(store, Options{})
	result, err := service.Submit(context.Background(), authFor("session-1"), "key-1", SubmitRequest{
		Language: "python",
		Source:   "SECRET_SOURCE",
		Stdin:    "SECRET_STDIN",
	})
	if err != nil {
		t.Fatalf("Submit() error = %v", err)
	}
	if result.Replayed || result.Job.Status != StatusQueued {
		t.Fatalf("Submit() result = %+v", result)
	}
	job := waitForStatus(t, store, result.Job.ID, StatusCompleted)
	if job.LanguageID != "python" || job.ResolvedMockProfile != "kyro-mock-v1/python" {
		t.Errorf("job metadata = %+v", job)
	}
	// Job is intentionally metadata-only; source/stdin cannot be stored in it.
	if job.FinishedAt == nil || job.StartedAt == nil {
		t.Errorf("timestamps missing: %+v", job)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := service.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown() error = %v", err)
	}
}

func TestReplayBeforeCapacityAndActiveLimit(t *testing.T) {
	store := newFakeStore()
	service := NewService(store, Options{GlobalLimit: 1, PerSessionLimit: 1})
	claimed := make(chan struct{})
	release := make(chan struct{})
	service.afterClaim = func(context.Context) {
		close(claimed)
		<-release
	}
	first, err := service.Submit(context.Background(), authFor("session-1"), "key-1", SubmitRequest{Language: "python", Source: "print(1)"})
	if err != nil {
		t.Fatalf("first Submit() error = %v", err)
	}
	<-claimed

	replay, err := service.Submit(context.Background(), authFor("session-1"), "key-1", SubmitRequest{Language: "python", Source: "print(1)"})
	if err != nil {
		t.Fatalf("replay Submit() error = %v, want replay despite full capacity", err)
	}
	if !replay.Replayed || replay.Job.ID != first.Job.ID {
		t.Fatalf("replay result = %+v", replay)
	}

	if _, err := service.Submit(context.Background(), authFor("session-1"), "key-2", SubmitRequest{Language: "python", Source: "print(2)"}); !errors.Is(err, ErrSessionLimit) {
		t.Fatalf("different key same session error = %v, want ErrSessionLimit", err)
	}
	if _, err := service.Submit(context.Background(), authFor("session-2"), "key-3", SubmitRequest{Language: "python", Source: "print(3)"}); !errors.Is(err, ErrCapacity) {
		t.Fatalf("different session error = %v, want ErrCapacity", err)
	}

	close(release)
	service.BeginShutdown()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := service.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown() error = %v", err)
	}
}

func TestConcurrentSameKeyRechecksBeforeCapacityInsideTransaction(t *testing.T) {
	store := newFakeStore()
	service := NewService(store, Options{GlobalLimit: 1, PerSessionLimit: 1})
	claimed := make(chan struct{})
	release := make(chan struct{})
	service.afterClaim = func(context.Context) {
		close(claimed)
		<-release
	}

	enteredPrecheck := make(chan struct{}, 2)
	releasePrecheck := make(chan struct{})
	var precheckCalls atomic.Int32
	store.precheckGate = func() {
		if precheckCalls.Add(1) <= 2 {
			enteredPrecheck <- struct{}{}
			<-releasePrecheck
		}
	}

	type response struct {
		res SubmitResult
		err error
	}
	results := make(chan response, 2)
	submit := func() {
		res, err := service.Submit(context.Background(), authFor("session-1"), "same-key", SubmitRequest{Language: "python", Source: "print(1)"})
		results <- response{res, err}
	}
	go submit()
	go submit()

	for i := 0; i < 2; i++ {
		select {
		case <-enteredPrecheck:
		case <-time.After(time.Second):
			t.Fatal("both requests did not reach precheck")
		}
	}
	close(releasePrecheck)

	var created, replayed int
	for i := 0; i < 2; i++ {
		select {
		case result := <-results:
			if result.err != nil {
				t.Fatalf("concurrent Submit() error = %v, want created or replay", result.err)
			}
			if result.res.Replayed {
				replayed++
			} else {
				created++
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for concurrent submit")
		}
	}
	if created != 1 || replayed != 1 {
		t.Fatalf("created=%d replayed=%d, want 1 and 1", created, replayed)
	}

	close(release)
	service.BeginShutdown()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := service.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown() error = %v", err)
	}
}

func TestReplayUsesStoredProfileAndDifferentBodyConflicts(t *testing.T) {
	store := newFakeStore()
	auth := authFor("session-1")
	storedProfile := "kyro-mock-v0/python"
	job := Job{
		ID:                  "job-1",
		SessionID:           auth.Session.ID,
		IdempotencyKeyHash:  IdempotencyKeyHash(auth.RawToken, "key-1"),
		RequestFingerprint:  RequestFingerprint(auth.RawToken, "python", "print(1)", "", storedProfile),
		LanguageID:          "python",
		ResolvedMockProfile: storedProfile,
		Status:              StatusCompleted,
		Phase:               PhaseCleanup,
		CreatedAt:           time.Now().UTC(),
		UpdatedAt:           time.Now().UTC(),
		ExpiresAt:           time.Now().UTC().Add(time.Hour),
	}
	store.jobs[job.ID] = job
	service := NewService(store, Options{})

	replay, err := service.Submit(context.Background(), auth, "key-1", SubmitRequest{Language: "python", Source: "print(1)"})
	if err != nil || !replay.Replayed {
		t.Fatalf("stored-profile replay = %+v, %v", replay, err)
	}
	if _, err := service.Submit(context.Background(), auth, "key-1", SubmitRequest{Language: "python", Source: "print(2)"}); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("different-body error = %v, want ErrIdempotencyConflict", err)
	}
}

func TestInsertFailureReleasesSemaphore(t *testing.T) {
	store := newFakeStore()
	service := NewService(store, Options{GlobalLimit: 1})
	store.failInsert = true
	if _, err := service.Submit(context.Background(), authFor("session-1"), "key-1", SubmitRequest{Language: "python", Source: "x"}); err == nil {
		t.Fatal("first Submit() error = nil, want insert failure")
	}
	result, err := service.Submit(context.Background(), authFor("session-1"), "key-2", SubmitRequest{Language: "python", Source: "x"})
	if err != nil {
		t.Fatalf("second Submit() error = %v, want slot released", err)
	}
	waitForStatus(t, store, result.Job.ID, StatusCompleted)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := service.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown() error = %v", err)
	}
	if len(service.sem) != 0 {
		t.Errorf("semaphore length = %d, want 0 after shutdown", len(service.sem))
	}
}

func TestAmbiguousCommitFailureIsFailClosedAndReleasesSlot(t *testing.T) {
	store := newFakeStore()
	store.commitErr = true
	service := NewService(store, Options{GlobalLimit: 1})
	if _, err := service.Submit(context.Background(), authFor("session-1"), "key-1", SubmitRequest{Language: "python", Source: "x"}); err == nil {
		t.Fatal("Submit() error = nil, want ambiguous commit failure")
	}
	select {
	case <-service.Fatal():
	case <-time.After(time.Second):
		t.Fatal("ambiguous commit failure did not report Fatal")
	}
	if _, err := service.Submit(context.Background(), authFor("session-2"), "key-2", SubmitRequest{Language: "python", Source: "x"}); !errors.Is(err, ErrShuttingDown) {
		t.Fatalf("Submit after ambiguous commit = %v, want ErrShuttingDown", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := service.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown() error = %v", err)
	}
	if len(service.sem) != 0 {
		t.Errorf("semaphore length = %d, want 0", len(service.sem))
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	for _, job := range store.jobs {
		if job.Status != StatusInfrastructureFailed {
			t.Errorf("committed row status = %q, want infrastructure_failed", job.Status)
		}
	}
}

func TestLifecycleDatabaseFailureIsFailClosed(t *testing.T) {
	store := newFakeStore()
	store.failComplete = true
	service := NewService(store, Options{GlobalLimit: 1})
	result, err := service.Submit(context.Background(), authFor("session-1"), "key-1", SubmitRequest{Language: "python", Source: "x"})
	if err != nil {
		t.Fatalf("Submit() error = %v", err)
	}
	select {
	case <-service.Fatal():
	case <-time.After(2 * time.Second):
		t.Fatal("lifecycle failure did not report Fatal")
	}
	waitForStatus(t, store, result.Job.ID, StatusInfrastructureFailed)
	if _, err := service.Submit(context.Background(), authFor("session-2"), "key-2", SubmitRequest{Language: "python", Source: "x"}); !errors.Is(err, ErrShuttingDown) {
		t.Fatalf("Submit after fatal error = %v, want ErrShuttingDown", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := service.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown() error = %v", err)
	}
	if len(service.sem) != 0 {
		t.Errorf("semaphore length = %d, want 0", len(service.sem))
	}
}

func TestShutdownCancelsMockGoroutineAndReconciles(t *testing.T) {
	store := newFakeStore()
	service := NewService(store, Options{GlobalLimit: 1})
	claimed := make(chan struct{})
	cancelled := make(chan struct{})
	service.afterClaim = func(ctx context.Context) {
		close(claimed)
		<-ctx.Done()
		close(cancelled)
	}
	result, err := service.Submit(context.Background(), authFor("session-1"), "key-1", SubmitRequest{Language: "python", Source: "x"})
	if err != nil {
		t.Fatalf("Submit() error = %v", err)
	}
	<-claimed
	service.BeginShutdown()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := service.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown() error = %v", err)
	}
	select {
	case <-cancelled:
	default:
		t.Fatal("mock goroutine did not observe cancellation")
	}
	if store.reconcileCall != 1 {
		t.Errorf("reconcileCall = %d, want 1", store.reconcileCall)
	}
	store.mu.Lock()
	job := store.jobs[result.Job.ID]
	store.mu.Unlock()
	if job.Status != StatusInfrastructureFailed {
		t.Errorf("job status after shutdown = %q, want infrastructure_failed", job.Status)
	}
	if len(service.sem) != 0 {
		t.Errorf("semaphore length = %d, want 0", len(service.sem))
	}
}

func TestShutdownReturnsReconciliationError(t *testing.T) {
	store := newFakeStore()
	store.reconcileErr = errors.New("database unavailable")
	service := NewService(store, Options{})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := service.Shutdown(ctx); !errors.Is(err, store.reconcileErr) {
		t.Fatalf("Shutdown() error = %v, want reconciliation error", err)
	}
}

func TestSemaphoreSlotReleasesExactlyOnce(t *testing.T) {
	sem := make(chan struct{}, 1)
	sem <- struct{}{}
	var releases atomic.Int32
	slot := &semaphoreSlot{release: func() {
		<-sem
		releases.Add(1)
	}}
	slot.Release()
	slot.Release()
	slot.Release()
	if releases.Load() != 1 {
		t.Fatalf("releases = %d, want 1", releases.Load())
	}
	if len(sem) != 0 {
		t.Fatalf("semaphore length = %d, want 0", len(sem))
	}
}

func TestRunMockJobConfirmsCancellationBeforeClaim(t *testing.T) {
	store := newFakeStore()
	now := time.Now().UTC()
	job := Job{
		ID:        "job-1",
		SessionID: "session-1",
		Status:    StatusCancelRequested,
		Phase:     PhaseCleanup,
		CreatedAt: now,
		UpdatedAt: now,
		ExpiresAt: now.Add(time.Hour),
	}
	store.jobs[job.ID] = job
	service := NewService(store, Options{})
	service.runMockJob(context.Background(), job.ID)

	store.mu.Lock()
	got := store.jobs[job.ID]
	store.mu.Unlock()
	if got.Status != StatusCancelled {
		t.Fatalf("status = %q, want cancelled after zero-row claim", got.Status)
	}
}

func TestRunMockJobConfirmsCancellationAfterClaim(t *testing.T) {
	store := newFakeStore()
	now := time.Now().UTC()
	job := Job{
		ID:        "job-1",
		SessionID: "session-1",
		Status:    StatusQueued,
		Phase:     PhaseQueue,
		CreatedAt: now,
		UpdatedAt: now,
		ExpiresAt: now.Add(time.Hour),
	}
	store.jobs[job.ID] = job
	service := NewService(store, Options{})
	service.afterClaim = func(ctx context.Context) {
		if _, err := store.CancelOwnedJob(ctx, job.ID, job.SessionID, now.Add(time.Second)); err != nil {
			t.Errorf("CancelOwnedJob() error = %v", err)
		}
	}
	service.runMockJob(context.Background(), job.ID)

	store.mu.Lock()
	got := store.jobs[job.ID]
	store.mu.Unlock()
	if got.Status != StatusCancelled {
		t.Fatalf("status = %q, want cancelled after zero-row completion", got.Status)
	}
}

func TestValidationErrorsOccurBeforeStoreAccess(t *testing.T) {
	store := newFakeStore()
	service := NewService(store, Options{})
	cases := []struct {
		key string
		req SubmitRequest
	}{
		{"", SubmitRequest{Language: "python", Source: "x"}},
		{"key", SubmitRequest{Language: "ruby", Source: "x"}},
		{"key", SubmitRequest{Language: "python"}},
	}
	for _, tc := range cases {
		if _, err := service.Submit(context.Background(), authFor("session-1"), tc.key, tc.req); err == nil {
			t.Fatal("Submit() error = nil, want validation error")
		}
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.jobs) != 0 {
		t.Fatalf("validation failure inserted %d jobs", len(store.jobs))
	}
}
