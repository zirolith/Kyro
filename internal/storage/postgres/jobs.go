package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zirolith/Kyro/internal/execution"
)

const jobColumns = `id::text, session_id::text, idempotency_key_hash, request_fingerprint,
	language_id, resolved_mock_profile, status, phase, created_at, updated_at,
	started_at, finished_at, expires_at, cancel_requested_at`

const prefixedJobColumns = `j.id::text, j.session_id::text, j.idempotency_key_hash, j.request_fingerprint,
	j.language_id, j.resolved_mock_profile, j.status, j.phase, j.created_at, j.updated_at,
	j.started_at, j.finished_at, j.expires_at, j.cancel_requested_at`

type rowScanner interface {
	Scan(dest ...any) error
}

type queryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type jobTx struct {
	tx pgx.Tx
}

// WithLockedActiveSession serializes job creation for one active session.
func (s *Store) WithLockedActiveSession(
	ctx context.Context,
	sessionID string,
	now time.Time,
	fn func(context.Context, execution.JobTx, time.Time) error,
) error {
	if s == nil || s.pool == nil {
		return errors.New("postgres store is not initialized")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var expiresAt time.Time
	err = tx.QueryRow(ctx,
		`SELECT expires_at
		 FROM anonymous_sessions
		 WHERE id = $1::uuid
		   AND revoked_at IS NULL
		   AND expires_at > $2
		 FOR UPDATE`,
		sessionID, now,
	).Scan(&expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return execution.ErrSessionInactive
	}
	if err != nil {
		return err
	}

	if err := fn(ctx, &jobTx{tx: tx}, expiresAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// FindJobByIdempotency returns a session's existing job for a key digest.
func (s *Store) FindJobByIdempotency(
	ctx context.Context,
	sessionID string,
	keyHash []byte,
	now time.Time,
) (execution.Job, bool, error) {
	if s == nil || s.pool == nil {
		return execution.Job{}, false, errors.New("postgres store is not initialized")
	}
	return findJobByIdempotency(ctx, s.pool, sessionID, keyHash, now)
}

func findJobByIdempotency(
	ctx context.Context,
	q queryRower,
	sessionID string,
	keyHash []byte,
	now time.Time,
) (execution.Job, bool, error) {
	job, err := scanJob(q.QueryRow(ctx,
		`SELECT `+prefixedJobColumns+`
		 FROM execution_jobs j
		 JOIN anonymous_sessions s ON s.id = j.session_id
		 WHERE j.session_id = $1::uuid
		   AND j.idempotency_key_hash = $2
		   AND j.expires_at > $3
		   AND s.revoked_at IS NULL
		   AND s.expires_at > $3`,
		sessionID, keyHash, now,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return execution.Job{}, false, nil
	}
	if err != nil {
		return execution.Job{}, false, err
	}
	return job, true, nil
}

// CountActiveJobs counts jobs in the exact active-status set for a session.
func (s *Store) CountActiveJobs(ctx context.Context, sessionID string) (int, error) {
	if s == nil || s.pool == nil {
		return 0, errors.New("postgres store is not initialized")
	}
	var count int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*)
		 FROM execution_jobs
		 WHERE session_id = $1::uuid
		   AND status IN ('queued', 'mock_processing', 'cancel_requested')`,
		sessionID,
	).Scan(&count)
	return count, err
}

// InsertJob persists metadata-only job state.
func (s *Store) InsertJob(ctx context.Context, job execution.Job) error {
	if s == nil || s.pool == nil {
		return errors.New("postgres store is not initialized")
	}
	_, err := s.pool.Exec(ctx,
		`INSERT INTO execution_jobs (
			id, session_id, idempotency_key_hash, request_fingerprint,
			language_id, resolved_mock_profile, status, phase,
			created_at, updated_at, started_at, finished_at, expires_at, cancel_requested_at
		) VALUES (
			$1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14
		)`,
		job.ID, job.SessionID, job.IdempotencyKeyHash, job.RequestFingerprint,
		job.LanguageID, job.ResolvedMockProfile, string(job.Status), string(job.Phase),
		job.CreatedAt, job.UpdatedAt, job.StartedAt, job.FinishedAt, job.ExpiresAt, job.CancelRequestedAt,
	)
	return err
}

func (t *jobTx) FindJobByIdempotency(ctx context.Context, sessionID string, keyHash []byte, now time.Time) (execution.Job, bool, error) {
	return findJobByIdempotency(ctx, t.tx, sessionID, keyHash, now)
}

func (t *jobTx) CountActiveJobs(ctx context.Context, sessionID string) (int, error) {
	var count int
	err := t.tx.QueryRow(ctx,
		`SELECT count(*)
		 FROM execution_jobs
		 WHERE session_id = $1::uuid
		   AND status IN ('queued', 'mock_processing', 'cancel_requested')`,
		sessionID,
	).Scan(&count)
	return count, err
}

func (t *jobTx) InsertJob(ctx context.Context, job execution.Job) error {
	_, err := t.tx.Exec(ctx,
		`INSERT INTO execution_jobs (
			id, session_id, idempotency_key_hash, request_fingerprint,
			language_id, resolved_mock_profile, status, phase,
			created_at, updated_at, started_at, finished_at, expires_at, cancel_requested_at
		) VALUES (
			$1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14
		)`,
		job.ID, job.SessionID, job.IdempotencyKeyHash, job.RequestFingerprint,
		job.LanguageID, job.ResolvedMockProfile, string(job.Status), string(job.Phase),
		job.CreatedAt, job.UpdatedAt, job.StartedAt, job.FinishedAt, job.ExpiresAt, job.CancelRequestedAt,
	)
	return err
}

// GetOwnedJob returns an active-session-owned, unexpired job or ErrNotFound.
func (s *Store) GetOwnedJob(ctx context.Context, jobID, sessionID string, now time.Time) (execution.Job, error) {
	if s == nil || s.pool == nil {
		return execution.Job{}, errors.New("postgres store is not initialized")
	}
	job, err := scanJob(s.pool.QueryRow(ctx,
		`SELECT `+prefixedJobColumns+`
		 FROM execution_jobs j
		 JOIN anonymous_sessions s ON s.id = j.session_id
		 WHERE j.id = $1::uuid
		   AND j.session_id = $2::uuid
		   AND s.revoked_at IS NULL
		   AND s.expires_at > $3
		   AND j.expires_at > $3`,
		jobID, sessionID, now,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return execution.Job{}, execution.ErrNotFound
	}
	return job, err
}

// CancelOwnedJob requests cancellation for an owned active job, or returns the
// existing terminal/cancel-requested state unchanged.
func (s *Store) CancelOwnedJob(ctx context.Context, jobID, sessionID string, now time.Time) (execution.Job, error) {
	if s == nil || s.pool == nil {
		return execution.Job{}, errors.New("postgres store is not initialized")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return execution.Job{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	job, err := scanJob(tx.QueryRow(ctx,
		`SELECT `+prefixedJobColumns+`
		 FROM execution_jobs j
		 JOIN anonymous_sessions s ON s.id = j.session_id
		 WHERE j.id = $1::uuid
		   AND j.session_id = $2::uuid
		   AND s.revoked_at IS NULL
		   AND s.expires_at > $3
		   AND j.expires_at > $3
		 FOR UPDATE OF j`,
		jobID, sessionID, now,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return execution.Job{}, execution.ErrNotFound
	}
	if err != nil {
		return execution.Job{}, err
	}
	if job.Status == execution.StatusQueued || job.Status == execution.StatusMockProcessing {
		job, err = scanJob(tx.QueryRow(ctx,
			`UPDATE execution_jobs
			 SET status = 'cancel_requested',
			     phase = 'cleanup',
			     cancel_requested_at = COALESCE(cancel_requested_at, $2),
			     updated_at = $2
			 WHERE id = $1::uuid
			   AND status IN ('queued', 'mock_processing')
			 RETURNING `+jobColumns,
			jobID, now,
		))
		if err != nil {
			return execution.Job{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return execution.Job{}, err
	}
	return job, nil
}

// ClaimJob atomically claims a queued job for the mock driver, requiring an
// active owning session. A false result is an expected race outcome.
func (s *Store) ClaimJob(ctx context.Context, jobID string, now time.Time) (execution.Job, bool, error) {
	if s == nil || s.pool == nil {
		return execution.Job{}, false, errors.New("postgres store is not initialized")
	}
	job, err := scanJob(s.pool.QueryRow(ctx,
		`UPDATE execution_jobs j
		 SET status = 'mock_processing',
		     phase = 'mock_processing',
		     started_at = COALESCE(started_at, $2),
		     updated_at = $2
		 WHERE j.id = $1::uuid
		   AND j.status = 'queued'
		   AND j.expires_at > $2
		   AND EXISTS (
		       SELECT 1
		       FROM anonymous_sessions s
		       WHERE s.id = j.session_id
		         AND s.revoked_at IS NULL
		         AND s.expires_at > $2
		   )
		 RETURNING `+jobColumns,
		jobID, now,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return execution.Job{}, false, nil
	}
	if err != nil {
		return execution.Job{}, false, err
	}
	return job, true, nil
}

// CompleteMockJob conditionally completes a mock-processing job.
func (s *Store) CompleteMockJob(ctx context.Context, jobID string, now time.Time) (execution.Job, bool, error) {
	return s.transitionJob(ctx, jobID,
		`UPDATE execution_jobs
		 SET status = 'completed',
		     phase = 'cleanup',
		     finished_at = $2,
		     updated_at = $2
		 WHERE id = $1::uuid
		   AND status = 'mock_processing'
		 RETURNING `+jobColumns,
		now,
	)
}

// CancelRequestedJob conditionally finalizes a requested cancellation.
func (s *Store) CancelRequestedJob(ctx context.Context, jobID string, now time.Time) (execution.Job, bool, error) {
	return s.transitionJob(ctx, jobID,
		`UPDATE execution_jobs
		 SET status = 'cancelled',
		     phase = 'cleanup',
		     finished_at = $2,
		     updated_at = $2
		 WHERE id = $1::uuid
		   AND status = 'cancel_requested'
		 RETURNING `+jobColumns,
		now,
	)
}

// FailJob conditionally terminalizes a nonterminal job after a lifecycle error.
func (s *Store) FailJob(ctx context.Context, jobID string, now time.Time) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE execution_jobs
		 SET status = 'infrastructure_failed',
		     phase = 'cleanup',
		     finished_at = $2,
		     updated_at = $2
		 WHERE id = $1::uuid
		   AND status IN ('queued', 'mock_processing', 'cancel_requested')`,
		jobID, now,
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *Store) transitionJob(ctx context.Context, jobID, query string, now time.Time) (execution.Job, bool, error) {
	if s == nil || s.pool == nil {
		return execution.Job{}, false, errors.New("postgres store is not initialized")
	}
	job, err := scanJob(s.pool.QueryRow(ctx, query, jobID, now))
	if errors.Is(err, pgx.ErrNoRows) {
		return execution.Job{}, false, nil
	}
	if err != nil {
		return execution.Job{}, false, err
	}
	return job, true, nil
}

// GetJob reads a job by ID without ownership checks for scheduler recovery.
func (s *Store) GetJob(ctx context.Context, jobID string) (execution.Job, bool, error) {
	if s == nil || s.pool == nil {
		return execution.Job{}, false, errors.New("postgres store is not initialized")
	}
	job, err := scanJob(s.pool.QueryRow(ctx,
		`SELECT `+jobColumns+`
		 FROM execution_jobs
		 WHERE id = $1::uuid`,
		jobID,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return execution.Job{}, false, nil
	}
	if err != nil {
		return execution.Job{}, false, err
	}
	return job, true, nil
}

// RecoverInFlightJobs marks all prior-process nonterminal jobs failed.
func (s *Store) RecoverInFlightJobs(ctx context.Context, now time.Time) (int64, error) {
	if s == nil || s.pool == nil {
		return 0, errors.New("postgres store is not initialized")
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE execution_jobs
		 SET status = 'infrastructure_failed',
		     phase = 'cleanup',
		     finished_at = $1,
		     updated_at = $1
		 WHERE status IN ('queued', 'mock_processing', 'cancel_requested')`,
		now,
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ReconcileShutdown terminalizes remaining jobs during graceful shutdown.
func (s *Store) ReconcileShutdown(ctx context.Context, now time.Time) error {
	if s == nil || s.pool == nil {
		return errors.New("postgres store is not initialized")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	if _, err := tx.Exec(ctx,
		`UPDATE execution_jobs
		 SET status = 'cancelled',
		     phase = 'cleanup',
		     finished_at = $1,
		     updated_at = $1
		 WHERE status = 'cancel_requested'`,
		now,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE execution_jobs
		 SET status = 'infrastructure_failed',
		     phase = 'cleanup',
		     finished_at = $1,
		     updated_at = $1
		 WHERE status IN ('queued', 'mock_processing')`,
		now,
	); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func scanJob(row rowScanner) (execution.Job, error) {
	var job execution.Job
	var status, phase string
	if err := row.Scan(
		&job.ID,
		&job.SessionID,
		&job.IdempotencyKeyHash,
		&job.RequestFingerprint,
		&job.LanguageID,
		&job.ResolvedMockProfile,
		&status,
		&phase,
		&job.CreatedAt,
		&job.UpdatedAt,
		&job.StartedAt,
		&job.FinishedAt,
		&job.ExpiresAt,
		&job.CancelRequestedAt,
	); err != nil {
		return execution.Job{}, err
	}
	job.Status = execution.Status(status)
	job.Phase = execution.Phase(phase)
	job.CreatedAt = job.CreatedAt.UTC()
	job.UpdatedAt = job.UpdatedAt.UTC()
	job.ExpiresAt = job.ExpiresAt.UTC()
	if job.StartedAt != nil {
		v := job.StartedAt.UTC()
		job.StartedAt = &v
	}
	if job.FinishedAt != nil {
		v := job.FinishedAt.UTC()
		job.FinishedAt = &v
	}
	if job.CancelRequestedAt != nil {
		v := job.CancelRequestedAt.UTC()
		job.CancelRequestedAt = &v
	}
	return job, nil
}
