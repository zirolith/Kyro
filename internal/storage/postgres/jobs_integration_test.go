package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/zirolith/Kyro/internal/execution"
	"github.com/zirolith/Kyro/internal/session"
	"github.com/zirolith/Kyro/internal/storage/postgres"
)

func sessionID(n int) string {
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", n)
}

func jobID(n int) string {
	return fmt.Sprintf("10000000-0000-4000-8000-%012d", n)
}

func createSessionRow(t *testing.T, store *postgres.Store, id string, now time.Time, expires time.Time) {
	t.Helper()
	if err := store.CreateSession(context.Background(), session.Session{
		ID:        id,
		TokenHash: session.HashToken(id),
		CreatedAt: now,
		ExpiresAt: expires,
	}); err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}
}

func makeJob(sessionID, id string, now time.Time, status execution.Status) execution.Job {
	phase := execution.PhaseQueue
	var started, finished, cancelRequested *time.Time
	switch status {
	case execution.StatusMockProcessing:
		phase = execution.PhaseMockProcessing
		started = &now
	case execution.StatusCancelRequested:
		phase = execution.PhaseCleanup
		cancelRequested = &now
	case execution.StatusCompleted, execution.StatusCancelled, execution.StatusInfrastructureFailed:
		phase = execution.PhaseCleanup
		finished = &now
	}
	key := execution.IdempotencyKeyHash(id, id)
	return execution.Job{
		ID:                  id,
		SessionID:           sessionID,
		IdempotencyKeyHash:  key,
		RequestFingerprint:  execution.RequestFingerprint(id, "python", "x", "", "kyro-mock-v1/python"),
		LanguageID:          "python",
		ResolvedMockProfile: "kyro-mock-v1/python",
		Status:              status,
		Phase:               phase,
		CreatedAt:           now,
		UpdatedAt:           now,
		StartedAt:           started,
		FinishedAt:          finished,
		ExpiresAt:           now.Add(4 * time.Hour),
		CancelRequestedAt:   cancelRequested,
	}
}

func migratedStore(t *testing.T) (*postgres.Store, context.Context) {
	t.Helper()
	pool := newTestPool(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	return postgres.NewStore(pool), ctx
}

func TestExecutionJobConstraintsAndUniqueIdempotency(t *testing.T) {
	store, ctx := migratedStore(t)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	createSessionRow(t, store, sessionID(1), now, now.Add(24*time.Hour))

	job := makeJob(sessionID(1), jobID(1), now, execution.StatusQueued)
	if err := store.InsertJob(ctx, job); err != nil {
		t.Fatalf("InsertJob() error = %v", err)
	}
	if err := store.InsertJob(ctx, job); err == nil {
		t.Fatal("duplicate idempotency insert succeeded, want unique violation")
	}

	bad := makeJob(sessionID(1), jobID(2), now, execution.StatusQueued)
	bad.Status = "running"
	if err := store.InsertJob(ctx, bad); err == nil {
		t.Fatal("invalid status insert succeeded")
	}

	bad = makeJob(sessionID(1), jobID(3), now, execution.StatusCompleted)
	bad.FinishedAt = nil
	if err := store.InsertJob(ctx, bad); err == nil {
		t.Fatal("terminal job without finished_at insert succeeded")
	}
}

func TestCancelAndClaimRaceKeepsTerminalStateImmutable(t *testing.T) {
	store, ctx := migratedStore(t)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	createSessionRow(t, store, sessionID(1), now, now.Add(24*time.Hour))

	// Cancellation wins before claim.
	beforeClaim := makeJob(sessionID(1), jobID(1), now, execution.StatusQueued)
	if err := store.InsertJob(ctx, beforeClaim); err != nil {
		t.Fatal(err)
	}
	cancelled, err := store.CancelOwnedJob(ctx, beforeClaim.ID, sessionID(1), now.Add(time.Second))
	if err != nil || cancelled.Status != execution.StatusCancelRequested {
		t.Fatalf("CancelOwnedJob(queued) = %+v, %v", cancelled, err)
	}
	if _, claimed, err := store.ClaimJob(ctx, beforeClaim.ID, now.Add(2*time.Second)); err != nil || claimed {
		t.Fatalf("ClaimJob(cancel_requested) claimed=%v err=%v", claimed, err)
	}
	final, _, err := store.CancelRequestedJob(ctx, beforeClaim.ID, now.Add(3*time.Second))
	if err != nil || final.Status != execution.StatusCancelled {
		t.Fatalf("CancelRequestedJob() = %+v, %v", final, err)
	}
	if _, completed, err := store.CompleteMockJob(ctx, beforeClaim.ID, now.Add(4*time.Second)); err != nil || completed {
		t.Fatalf("CompleteMockJob(cancelled) completed=%v err=%v", completed, err)
	}

	// Completion wins after claim; cancellation cannot overwrite it.
	claimedJob := makeJob(sessionID(1), jobID(2), now, execution.StatusQueued)
	if err := store.InsertJob(ctx, claimedJob); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.ClaimJob(ctx, claimedJob.ID, now.Add(time.Second)); err != nil || !ok {
		t.Fatalf("ClaimJob(queued) ok=%v err=%v", ok, err)
	}
	cancelled, err = store.CancelOwnedJob(ctx, claimedJob.ID, sessionID(1), now.Add(2*time.Second))
	if err != nil || cancelled.Status != execution.StatusCancelRequested {
		t.Fatalf("CancelOwnedJob(mock_processing) = %+v, %v", cancelled, err)
	}
	if _, completed, err := store.CompleteMockJob(ctx, claimedJob.ID, now.Add(3*time.Second)); err != nil || completed {
		t.Fatalf("CompleteMockJob(cancel_requested) completed=%v err=%v", completed, err)
	}

	// A second job where completion wins first.
	winner := makeJob(sessionID(1), jobID(3), now, execution.StatusQueued)
	if err := store.InsertJob(ctx, winner); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.ClaimJob(ctx, winner.ID, now.Add(time.Second)); err != nil || !ok {
		t.Fatal(err)
	}
	if _, ok, err := store.CompleteMockJob(ctx, winner.ID, now.Add(2*time.Second)); err != nil || !ok {
		t.Fatal(err)
	}
	cancelled, err = store.CancelOwnedJob(ctx, winner.ID, sessionID(1), now.Add(3*time.Second))
	if err != nil || cancelled.Status != execution.StatusCompleted {
		t.Fatalf("CancelOwnedJob(completed) = %+v, %v", cancelled, err)
	}
}

func TestOwnershipAndRevocationCancelActiveJobs(t *testing.T) {
	store, ctx := migratedStore(t)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	createSessionRow(t, store, sessionID(1), now, now.Add(24*time.Hour))
	createSessionRow(t, store, sessionID(2), now, now.Add(24*time.Hour))
	job := makeJob(sessionID(1), jobID(1), now, execution.StatusQueued)
	if err := store.InsertJob(ctx, job); err != nil {
		t.Fatal(err)
	}

	if _, err := store.GetOwnedJob(ctx, job.ID, sessionID(2), now); !errors.Is(err, execution.ErrNotFound) {
		t.Fatalf("foreign GetOwnedJob() error = %v, want ErrNotFound", err)
	}
	if _, err := store.CancelOwnedJob(ctx, job.ID, sessionID(2), now); !errors.Is(err, execution.ErrNotFound) {
		t.Fatalf("foreign CancelOwnedJob() error = %v, want ErrNotFound", err)
	}

	if err := store.RevokeSession(ctx, sessionID(1), now.Add(time.Second)); err != nil {
		t.Fatalf("RevokeSession() error = %v", err)
	}
	if _, err := store.GetOwnedJob(ctx, job.ID, sessionID(1), now.Add(2*time.Second)); !errors.Is(err, execution.ErrNotFound) {
		t.Fatalf("revoked GetOwnedJob() error = %v, want ErrNotFound", err)
	}
	if _, found, err := store.FindJobByIdempotency(ctx, sessionID(1), job.IdempotencyKeyHash, now.Add(2*time.Second)); err != nil || found {
		t.Fatalf("revoked FindJobByIdempotency() found=%v err=%v, want not found", found, err)
	}
	stored, found, err := store.GetJob(ctx, job.ID)
	if err != nil || !found {
		t.Fatalf("GetJob() found=%v err=%v", found, err)
	}
	if stored.Status != execution.StatusCancelRequested {
		t.Fatalf("job status after revoke = %q, want cancel_requested", stored.Status)
	}
}

func TestStartupRecoveryAndShutdownReconciliation(t *testing.T) {
	store, ctx := migratedStore(t)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	createSessionRow(t, store, sessionID(1), now, now.Add(24*time.Hour))
	for i, status := range []execution.Status{
		execution.StatusQueued,
		execution.StatusMockProcessing,
		execution.StatusCancelRequested,
		execution.StatusCompleted,
	} {
		job := makeJob(sessionID(1), jobID(i+1), now, status)
		if err := store.InsertJob(ctx, job); err != nil {
			t.Fatalf("insert status %s (phase %s finished %v): %v", job.Status, job.Phase, job.FinishedAt, err)
		}
	}
	if count, err := store.RecoverInFlightJobs(ctx, now.Add(time.Second)); err != nil || count != 3 {
		t.Fatalf("RecoverInFlightJobs() count=%d err=%v, want 3", count, err)
	}
	stored, _, _ := store.GetJob(ctx, jobID(4))
	if stored.Status != execution.StatusCompleted {
		t.Fatalf("completed job overwritten with %q", stored.Status)
	}
	for _, id := range []string{jobID(1), jobID(2), jobID(3)} {
		stored, _, _ := store.GetJob(ctx, id)
		if stored.Status != execution.StatusInfrastructureFailed {
			t.Errorf("job %s status = %q, want infrastructure_failed", id, stored.Status)
		}
	}

	// ReconcileShutdown must distinguish cancellation requests from other work.
	reconcileSession := sessionID(2)
	createSessionRow(t, store, reconcileSession, now, now.Add(24*time.Hour))
	for i, status := range []execution.Status{
		execution.StatusQueued,
		execution.StatusMockProcessing,
		execution.StatusCancelRequested,
	} {
		job := makeJob(reconcileSession, jobID(10+i), now, status)
		if err := store.InsertJob(ctx, job); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.ReconcileShutdown(ctx, now.Add(time.Minute)); err != nil {
		t.Fatalf("ReconcileShutdown() error = %v", err)
	}
	want := map[string]execution.Status{
		jobID(10): execution.StatusInfrastructureFailed,
		jobID(11): execution.StatusInfrastructureFailed,
		jobID(12): execution.StatusCancelled,
	}
	for id, expected := range want {
		stored, _, _ := store.GetJob(ctx, id)
		if stored.Status != expected {
			t.Errorf("job %s status = %q, want %q", id, stored.Status, expected)
		}
	}
}

func TestBoundedCleanupDeletesJobsBeforeSessions(t *testing.T) {
	store, ctx := migratedStore(t)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	// Active session with an expired job.
	createSessionRow(t, store, sessionID(1), now.Add(-2*time.Hour), now.Add(24*time.Hour))
	expired := makeJob(sessionID(1), jobID(1), now.Add(-2*time.Hour), execution.StatusCompleted)
	expired.ExpiresAt = now.Add(-time.Hour)
	if err := store.InsertJob(ctx, expired); err != nil {
		t.Fatal(err)
	}

	// Revoked session whose job has not reached its nominal expiry.
	createSessionRow(t, store, sessionID(2), now.Add(-2*time.Hour), now.Add(24*time.Hour))
	revokedJob := makeJob(sessionID(2), jobID(2), now.Add(-2*time.Hour), execution.StatusCancelRequested)
	revokedJob.ExpiresAt = now.Add(24 * time.Hour)
	if err := store.InsertJob(ctx, revokedJob); err != nil {
		t.Fatal(err)
	}
	if err := store.RevokeSession(ctx, sessionID(2), now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	// Expired session with a non-expired job.
	createSessionRow(t, store, sessionID(3), now.Add(-2*time.Hour), now.Add(-time.Minute))
	expiredSessionJob := makeJob(sessionID(3), jobID(3), now.Add(-2*time.Hour), execution.StatusQueued)
	expiredSessionJob.ExpiresAt = now.Add(time.Hour)
	if err := store.InsertJob(ctx, expiredSessionJob); err != nil {
		t.Fatal(err)
	}

	// FK RESTRICT prevents deleting a session while children remain.
	if deleted, err := store.DeleteRevokedSessionsBatch(ctx, now, 10); err != nil || deleted != 0 {
		t.Fatalf("DeleteRevokedSessionsBatch(with child) deleted=%d err=%v", deleted, err)
	}
	if deleted, err := store.DeleteExpiredSessionsBatch(ctx, now, 10); err != nil || deleted != 0 {
		t.Fatalf("DeleteExpiredSessionsBatch(with child) deleted=%d err=%v", deleted, err)
	}

	stats, err := store.RunCleanupPass(ctx, postgres.CleanupOptions{Now: now, BatchSize: 10, MaxBatches: 10})
	if err != nil {
		t.Fatalf("RunCleanupPass() error = %v", err)
	}
	if stats.DeletedJobs != 3 || stats.DeletedSessions != 2 {
		t.Fatalf("cleanup stats = %+v, want 3 jobs and 2 sessions deleted", stats)
	}

	if _, found, _ := store.GetJob(ctx, expired.ID); found {
		t.Error("expired job still exists")
	}
	if _, found, _ := store.GetJob(ctx, revokedJob.ID); found {
		t.Error("revoked session job still exists")
	}
	if _, found, _ := store.GetJob(ctx, expiredSessionJob.ID); found {
		t.Error("expired session job still exists")
	}
	// Active session remains after its expired job is removed.
	if _, found, err := store.GetActiveSessionByTokenHash(ctx, session.HashToken(sessionID(1)), now); err != nil || !found {
		t.Errorf("active session found=%v err=%v, want it retained", found, err)
	}
}

func TestCleanupRespectsBatchBoundAndReportsBacklog(t *testing.T) {
	store, ctx := migratedStore(t)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	createSessionRow(t, store, sessionID(1), now.Add(-3*time.Hour), now.Add(24*time.Hour))
	for i := 1; i <= 3; i++ {
		job := makeJob(sessionID(1), jobID(i), now.Add(-3*time.Hour), execution.StatusCompleted)
		job.ExpiresAt = now.Add(-time.Hour)
		if err := store.InsertJob(ctx, job); err != nil {
			t.Fatal(err)
		}
	}
	stats, err := store.RunCleanupPass(ctx, postgres.CleanupOptions{Now: now, BatchSize: 1, MaxBatches: 1})
	if err != nil {
		t.Fatalf("RunCleanupPass() error = %v", err)
	}
	if stats.Batches != 1 || stats.DeletedJobs != 1 || !stats.Backlog {
		t.Fatalf("bounded cleanup stats = %+v, want one batch and backlog", stats)
	}
}
