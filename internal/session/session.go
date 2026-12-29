// Package session manages anonymous browser-session issuance and verification.
// Raw session tokens are never persisted or logged.
package session

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"

	"github.com/zirolith/Kyro/internal/secureid"
)

// DefaultLifetime is the absolute anonymous session lifetime.
const DefaultLifetime = 30 * 24 * time.Hour

// ErrUnauthorized indicates a missing, invalid, expired, or revoked session.
var ErrUnauthorized = errors.New("session unauthorized")

// Session is the persistence-safe representation of an anonymous session.
type Session struct {
	ID        string
	TokenHash []byte
	CreatedAt time.Time
	ExpiresAt time.Time
	RevokedAt *time.Time
}

// Auth carries a verified session and request-scoped secrets. It must not be
// logged.
type Auth struct {
	Session   Session
	RawToken  string
	CSRFToken string
}

// BootstrapResult is returned after creating or reusing a session.
type BootstrapResult struct {
	Session   Session
	RawToken  string
	CSRFToken string
	Created   bool
}

// Store is the persistence boundary for anonymous sessions.
type Store interface {
	CreateSession(ctx context.Context, session Session) error
	GetActiveSessionByTokenHash(ctx context.Context, tokenHash []byte, now time.Time) (Session, bool, error)
	RevokeSession(ctx context.Context, sessionID string, now time.Time) error
}

// Options configures a session Service.
type Options struct {
	Lifetime       time.Duration
	Now            func() time.Time
	TokenGenerator func() (string, error)
	IDGenerator    func() (string, error)
}

// Service issues and verifies anonymous sessions.
type Service struct {
	store    Store
	lifetime time.Duration
	now      func() time.Time
	newToken func() (string, error)
	newID    func() (string, error)
}

// NewService constructs a session Service.
func NewService(store Store, opts Options) *Service {
	if opts.Lifetime <= 0 {
		opts.Lifetime = DefaultLifetime
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.TokenGenerator == nil {
		opts.TokenGenerator = secureid.NewToken
	}
	if opts.IDGenerator == nil {
		opts.IDGenerator = secureid.NewUUID
	}
	return &Service{
		store:    store,
		lifetime: opts.Lifetime,
		now:      opts.Now,
		newToken: opts.TokenGenerator,
		newID:    opts.IDGenerator,
	}
}

// HashToken returns the SHA-256 verifier stored for a raw session token.
func HashToken(rawToken string) []byte {
	sum := sha256.Sum256([]byte(rawToken))
	return sum[:]
}

// DeriveCSRF deterministically derives the CSRF token bound to a session. It
// uses the raw session token as an HMAC key and never stores either value.
func DeriveCSRF(rawSessionToken, sessionID string) string {
	mac := hmac.New(sha256.New, []byte(rawSessionToken))
	mac.Write([]byte("kyro/csrf/v1\x00"))
	mac.Write([]byte(sessionID))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Bootstrap reuses a valid session or creates a new one. A raw cookie token is
// never accepted without its stored verifier matching an active session.
func (s *Service) Bootstrap(ctx context.Context, rawToken string) (BootstrapResult, error) {
	now := s.now().UTC()
	if rawToken != "" {
		existing, ok, err := s.store.GetActiveSessionByTokenHash(ctx, HashToken(rawToken), now)
		if err != nil {
			return BootstrapResult{}, err
		}
		if ok {
			return BootstrapResult{
				Session:   existing,
				RawToken:  rawToken,
				CSRFToken: DeriveCSRF(rawToken, existing.ID),
				Created:   false,
			}, nil
		}
	}

	id, err := s.newID()
	if err != nil {
		return BootstrapResult{}, err
	}
	raw, err := s.newToken()
	if err != nil {
		return BootstrapResult{}, err
	}
	expiresAt := now.Add(s.lifetime)
	session := Session{
		ID:        id,
		TokenHash: HashToken(raw),
		CreatedAt: now,
		ExpiresAt: expiresAt,
	}
	if err := s.store.CreateSession(ctx, session); err != nil {
		return BootstrapResult{}, err
	}
	return BootstrapResult{
		Session:   session,
		RawToken:  raw,
		CSRFToken: DeriveCSRF(raw, session.ID),
		Created:   true,
	}, nil
}

// Authenticate returns an active session for a raw token or ErrUnauthorized.
func (s *Service) Authenticate(ctx context.Context, rawToken string) (Auth, error) {
	if rawToken == "" {
		return Auth{}, ErrUnauthorized
	}
	session, ok, err := s.store.GetActiveSessionByTokenHash(ctx, HashToken(rawToken), s.now().UTC())
	if err != nil {
		return Auth{}, err
	}
	if !ok {
		return Auth{}, ErrUnauthorized
	}
	return Auth{
		Session:   session,
		RawToken:  rawToken,
		CSRFToken: DeriveCSRF(rawToken, session.ID),
	}, nil
}

// Revoke ends a session immediately and requests cancellation of active jobs.
func (s *Service) Revoke(ctx context.Context, sessionID string) error {
	return s.store.RevokeSession(ctx, sessionID, s.now().UTC())
}
