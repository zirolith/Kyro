package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zirolith/Kyro/internal/session"
)

// CreateSession persists a new anonymous session with only its token verifier.
func (s *Store) CreateSession(ctx context.Context, stored session.Session) error {
	if s == nil || s.pool == nil {
		return errors.New("postgres store is not initialized")
	}
	_, err := s.pool.Exec(ctx,
		`INSERT INTO anonymous_sessions (id, token_hash, created_at, expires_at)
		 VALUES ($1::uuid, $2, $3, $4)`,
		stored.ID, stored.TokenHash, stored.CreatedAt, stored.ExpiresAt,
	)
	return err
}

// GetActiveSessionByTokenHash returns an unexpired, non-revoked session whose
// verifier matches the supplied hash.
func (s *Store) GetActiveSessionByTokenHash(ctx context.Context, tokenHash []byte, now time.Time) (session.Session, bool, error) {
	if s == nil || s.pool == nil {
		return session.Session{}, false, errors.New("postgres store is not initialized")
	}
	var stored session.Session
	err := s.pool.QueryRow(ctx,
		`SELECT id::text, token_hash, created_at, expires_at, revoked_at
		 FROM anonymous_sessions
		 WHERE token_hash = $1
		   AND revoked_at IS NULL
		   AND expires_at > $2`,
		tokenHash, now,
	).Scan(&stored.ID, &stored.TokenHash, &stored.CreatedAt, &stored.ExpiresAt, &stored.RevokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return session.Session{}, false, nil
	}
	if err != nil {
		return session.Session{}, false, err
	}
	return stored, true, nil
}

// RevokeSession marks a session revoked and requests cancellation for its
// active jobs in one transaction. Physical deletion remains asynchronous.
func (s *Store) RevokeSession(ctx context.Context, sessionID string, now time.Time) error {
	if s == nil || s.pool == nil {
		return errors.New("postgres store is not initialized")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	if _, err := tx.Exec(ctx,
		`UPDATE anonymous_sessions
		 SET revoked_at = COALESCE(revoked_at, $2)
		 WHERE id = $1::uuid`,
		sessionID, now,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE execution_jobs
		 SET status = 'cancel_requested',
		     phase = 'cleanup',
		     cancel_requested_at = COALESCE(cancel_requested_at, $2),
		     updated_at = $2
		 WHERE session_id = $1::uuid
		   AND status IN ('queued', 'mock_processing')`,
		sessionID, now,
	); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
