package postgres

import (
	"context"
	"errors"
	"time"
)

// CleanupOptions bounds one physical-deletion pass.
type CleanupOptions struct {
	Now        time.Time
	BatchSize  int
	MaxBatches int
}

// CleanupStats reports bounded deletion progress for one cleanup pass.
type CleanupStats struct {
	Batches         int
	DeletedJobs     int64
	DeletedSessions int64
	Backlog         bool
}

type cleanupStep func(context.Context, int64) (int64, error)

// RunCleanupPass executes at most MaxBatches deletion transactions. Jobs are
// always deleted before their owning sessions because the FK is RESTRICT.
func (s *Store) RunCleanupPass(ctx context.Context, opts CleanupOptions) (CleanupStats, error) {
	if s == nil || s.pool == nil {
		return CleanupStats{}, errors.New("postgres store is not initialized")
	}
	if opts.BatchSize <= 0 || opts.MaxBatches <= 0 {
		return CleanupStats{}, errors.New("cleanup bounds must be positive")
	}
	now := opts.Now.UTC()
	limit := int64(opts.BatchSize)
	steps := []cleanupStep{
		func(ctx context.Context, lim int64) (int64, error) { return s.DeleteExpiredJobsBatch(ctx, now, lim) },
		func(ctx context.Context, lim int64) (int64, error) {
			return s.DeleteJobsForExpiredSessionsBatch(ctx, now, lim)
		},
		func(ctx context.Context, lim int64) (int64, error) {
			return s.DeleteJobsForRevokedSessionsBatch(ctx, now, lim)
		},
		func(ctx context.Context, lim int64) (int64, error) {
			return s.DeleteExpiredSessionsBatch(ctx, now, lim)
		},
		func(ctx context.Context, lim int64) (int64, error) {
			return s.DeleteRevokedSessionsBatch(ctx, now, lim)
		},
	}

	var stats CleanupStats
	for stats.Batches < opts.MaxBatches {
		deletedAny := false
		for index, step := range steps {
			if stats.Batches >= opts.MaxBatches {
				stats.Backlog = true
				return stats, nil
			}
			deleted, err := step(ctx, limit)
			if err != nil {
				return stats, err
			}
			if deleted == 0 {
				continue
			}
			deletedAny = true
			stats.Batches++
			if index < 3 {
				stats.DeletedJobs += deleted
			} else {
				stats.DeletedSessions += deleted
			}
			if deleted == limit {
				// Revisit this step from the top of the priority order.
				break
			}
		}
		if !deletedAny {
			return stats, nil
		}
	}
	stats.Backlog = true
	return stats, nil
}

// DeleteExpiredJobsBatch deletes up to limit expired jobs using the expiry index.
func (s *Store) DeleteExpiredJobsBatch(ctx context.Context, now time.Time, limit int64) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`WITH candidates AS (
			SELECT id
			FROM execution_jobs
			WHERE expires_at <= $1
			ORDER BY expires_at, id
			LIMIT $2
			FOR UPDATE SKIP LOCKED
		)
		DELETE FROM execution_jobs j
		USING candidates c
		WHERE j.id = c.id`,
		now, limit,
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// DeleteJobsForExpiredSessionsBatch deletes jobs before their expired sessions.
func (s *Store) DeleteJobsForExpiredSessionsBatch(ctx context.Context, now time.Time, limit int64) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`WITH candidate_sessions AS (
			SELECT id
			FROM anonymous_sessions
			WHERE expires_at <= $1
			ORDER BY expires_at, id
			LIMIT $2
			FOR UPDATE SKIP LOCKED
		),
		candidates AS (
			SELECT j.id
			FROM execution_jobs j
			JOIN candidate_sessions s ON s.id = j.session_id
			LIMIT $2
			FOR UPDATE OF j SKIP LOCKED
		)
		DELETE FROM execution_jobs j
		USING candidates c
		WHERE j.id = c.id`,
		now, limit,
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// DeleteJobsForRevokedSessionsBatch deletes jobs before their revoked sessions.
func (s *Store) DeleteJobsForRevokedSessionsBatch(ctx context.Context, now time.Time, limit int64) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`WITH candidate_sessions AS (
			SELECT id
			FROM anonymous_sessions
			WHERE revoked_at IS NOT NULL
			  AND revoked_at <= $1
			ORDER BY revoked_at, id
			LIMIT $2
			FOR UPDATE SKIP LOCKED
		),
		candidates AS (
			SELECT j.id
			FROM execution_jobs j
			JOIN candidate_sessions s ON s.id = j.session_id
			LIMIT $2
			FOR UPDATE OF j SKIP LOCKED
		)
		DELETE FROM execution_jobs j
		USING candidates c
		WHERE j.id = c.id`,
		now, limit,
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// DeleteExpiredSessionsBatch deletes expired sessions with no remaining jobs.
func (s *Store) DeleteExpiredSessionsBatch(ctx context.Context, now time.Time, limit int64) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`WITH candidates AS (
			SELECT s.id
			FROM anonymous_sessions s
			WHERE s.expires_at <= $1
			  AND NOT EXISTS (
			      SELECT 1 FROM execution_jobs j WHERE j.session_id = s.id
			  )
			ORDER BY s.expires_at, s.id
			LIMIT $2
			FOR UPDATE OF s SKIP LOCKED
		)
		DELETE FROM anonymous_sessions s
		USING candidates c
		WHERE s.id = c.id`,
		now, limit,
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// DeleteRevokedSessionsBatch deletes revoked sessions with no remaining jobs.
func (s *Store) DeleteRevokedSessionsBatch(ctx context.Context, now time.Time, limit int64) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`WITH candidates AS (
			SELECT s.id
			FROM anonymous_sessions s
			WHERE s.revoked_at IS NOT NULL
			  AND s.revoked_at <= $1
			  AND NOT EXISTS (
			      SELECT 1 FROM execution_jobs j WHERE j.session_id = s.id
			  )
			ORDER BY s.revoked_at, s.id
			LIMIT $2
			FOR UPDATE OF s SKIP LOCKED
		)
		DELETE FROM anonymous_sessions s
		USING candidates c
		WHERE s.id = c.id`,
		now, limit,
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
