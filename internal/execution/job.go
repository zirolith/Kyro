// Package execution defines the metadata-only execution job contract and its
// bounded mock lifecycle. It never accepts or runs submitted code.
package execution

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

const (
	// MaxSourceBytes and MaxStdinBytes are the bounded request-field ceilings.
	MaxSourceBytes = 256 * 1024
	MaxStdinBytes  = 64 * 1024
	// MaxIdempotencyKeyBytes bounds the printable ASCII idempotency key.
	MaxIdempotencyKeyBytes = 128

	// DefaultJobRetention is the upper bound for job metadata retention.
	DefaultJobRetention = 30 * 24 * time.Hour
)

// Status is the public lifecycle status of an execution job.
type Status string

const (
	StatusQueued               Status = "queued"
	StatusMockProcessing       Status = "mock_processing"
	StatusCancelRequested      Status = "cancel_requested"
	StatusCompleted            Status = "completed"
	StatusCancelled            Status = "cancelled"
	StatusInfrastructureFailed Status = "infrastructure_failed"
)

// Phase is the public lifecycle phase of an execution job.
type Phase string

const (
	PhaseQueue          Phase = "queue"
	PhaseMockProcessing Phase = "mock_processing"
	PhaseCleanup        Phase = "cleanup"
)

// Active reports whether status consumes per-session concurrency capacity.
func (s Status) Active() bool {
	switch s {
	case StatusQueued, StatusMockProcessing, StatusCancelRequested:
		return true
	default:
		return false
	}
}

// Terminal reports whether status is an immutable terminal state.
func (s Status) Terminal() bool {
	switch s {
	case StatusCompleted, StatusCancelled, StatusInfrastructureFailed:
		return true
	default:
		return false
	}
}

// Job is the persistence-safe execution metadata. It intentionally contains no
// source, stdin, output, worker lease, or result fields.
type Job struct {
	ID                  string
	SessionID           string
	IdempotencyKeyHash  []byte
	RequestFingerprint  []byte
	LanguageID          string
	ResolvedMockProfile string
	Status              Status
	Phase               Phase
	CreatedAt           time.Time
	UpdatedAt           time.Time
	StartedAt           *time.Time
	FinishedAt          *time.Time
	ExpiresAt           time.Time
	CancelRequestedAt   *time.Time
}

// SubmitRequest contains client-provided fields. Source and stdin are used only
// for validation and transient fingerprinting.
type SubmitRequest struct {
	Language string
	Source   string
	Stdin    string
}

// SubmitResult reports whether a job was created or replayed idempotently.
type SubmitResult struct {
	Job      Job
	Replayed bool
}

// ValidationError describes a user-correctable request-field error without
// reflecting submitted content.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("invalid %s: %s", e.Field, e.Message)
}

var (
	ErrIdempotencyConflict = errors.New("idempotency key conflict")
	ErrSessionLimit        = errors.New("session active job limit reached")
	ErrCapacity            = errors.New("mock execution capacity exhausted")
	ErrNotFound            = errors.New("execution not found")
	ErrSessionInactive     = errors.New("session is no longer active")
	ErrShuttingDown        = errors.New("service is shutting down")
	ErrInvariant           = errors.New("execution lifecycle invariant violated")
)

var mockProfiles = map[string]string{
	"c":          "kyro-mock-v1/c",
	"cpp":        "kyro-mock-v1/cpp",
	"python":     "kyro-mock-v1/python",
	"java":       "kyro-mock-v1/java",
	"rust":       "kyro-mock-v1/rust",
	"javascript": "kyro-mock-v1/javascript",
}

// MockProfileFor resolves the server-owned mock profile for a language.
func MockProfileFor(language string) (string, bool) {
	profile, ok := mockProfiles[language]
	return profile, ok
}

// ValidateSubmit validates request shape and bounded field sizes without
// retaining or logging the content.
func ValidateSubmit(req SubmitRequest) error {
	if _, ok := MockProfileFor(req.Language); !ok {
		return &ValidationError{Field: "language", Message: "must be a supported language identifier"}
	}
	if req.Source == "" {
		return &ValidationError{Field: "source", Message: "is required"}
	}
	if len(req.Source) > MaxSourceBytes {
		return &ValidationError{Field: "source", Message: "exceeds the allowed size"}
	}
	if len(req.Stdin) > MaxStdinBytes {
		return &ValidationError{Field: "stdin", Message: "exceeds the allowed size"}
	}
	return nil
}

// ValidateIdempotencyKey validates a single bounded printable ASCII key.
func ValidateIdempotencyKey(key string) error {
	if len(key) == 0 || len(key) > MaxIdempotencyKeyBytes {
		return &ValidationError{Field: "Idempotency-Key", Message: "must be 1 to 128 printable ASCII characters"}
	}
	for i := 0; i < len(key); i++ {
		if key[i] < 0x21 || key[i] > 0x7e {
			return &ValidationError{Field: "Idempotency-Key", Message: "must be 1 to 128 printable ASCII characters"}
		}
	}
	return nil
}

// IdempotencyKeyHash binds a client key to the raw session token without
// persisting either value.
func IdempotencyKeyHash(rawSessionToken, key string) []byte {
	return hmacParts(rawSessionToken, "kyro/idempotency-key/v1", []byte(key))
}

// RequestFingerprint binds all client-controlled semantic inputs and the
// server-resolved mock profile to the raw session token.
func RequestFingerprint(rawSessionToken, language, source, stdin, profile string) []byte {
	return hmacParts(
		rawSessionToken,
		"kyro/request-fingerprint/v1",
		[]byte(language),
		[]byte(source),
		[]byte(stdin),
		[]byte(profile),
	)
}

func hmacParts(rawSessionToken, domain string, parts ...[]byte) []byte {
	mac := hmac.New(sha256.New, []byte(rawSessionToken))
	mac.Write([]byte(domain))
	mac.Write([]byte{0})
	var length [4]byte
	for _, part := range parts {
		binary.BigEndian.PutUint32(length[:], uint32(len(part)))
		mac.Write(length[:])
		mac.Write(part)
	}
	return mac.Sum(nil)
}

// EqualDigest compares fixed-size digests in constant time.
func EqualDigest(a, b []byte) bool {
	return hmac.Equal(a, b)
}
