package httpapi

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"time"

	"github.com/zirolith/Kyro/internal/execution"
	"github.com/zirolith/Kyro/internal/secureid"
	"github.com/zirolith/Kyro/internal/session"
)

// SessionService is the session behavior required by the HTTP API.
type SessionService interface {
	Bootstrap(ctx context.Context, rawToken string) (session.BootstrapResult, error)
	Authenticate(ctx context.Context, rawToken string) (session.Auth, error)
	Revoke(ctx context.Context, sessionID string) error
}

// ExecutionService is the metadata-only execution behavior required by the
// HTTP API.
type ExecutionService interface {
	Submit(ctx context.Context, auth session.Auth, key string, req execution.SubmitRequest) (execution.SubmitResult, error)
	Get(ctx context.Context, auth session.Auth, jobID string) (execution.Job, error)
	Cancel(ctx context.Context, auth session.Auth, jobID string) (execution.Job, error)
}

type sessionResponse struct {
	CSRFToken string    `json:"csrf_token"`
	ExpiresAt time.Time `json:"expires_at"`
}

type revokedResponse struct {
	Status string `json:"status"`
}

type jobResponse struct {
	ID                string     `json:"id"`
	Status            string     `json:"status"`
	Phase             string     `json:"phase"`
	Language          string     `json:"language"`
	MockProfile       string     `json:"mock_profile"`
	ExecutionMode     string     `json:"execution_mode"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
	StartedAt         *time.Time `json:"started_at,omitempty"`
	FinishedAt        *time.Time `json:"finished_at,omitempty"`
	ExpiresAt         time.Time  `json:"expires_at"`
	CancelRequestedAt *time.Time `json:"cancel_requested_at,omitempty"`
	StatusURL         string     `json:"status_url"`
}

func jobToResponse(job execution.Job) jobResponse {
	return jobResponse{
		ID:                job.ID,
		Status:            string(job.Status),
		Phase:             string(job.Phase),
		Language:          job.LanguageID,
		MockProfile:       job.ResolvedMockProfile,
		ExecutionMode:     "mock",
		CreatedAt:         job.CreatedAt,
		UpdatedAt:         job.UpdatedAt,
		StartedAt:         job.StartedAt,
		FinishedAt:        job.FinishedAt,
		ExpiresAt:         job.ExpiresAt,
		CancelRequestedAt: job.CancelRequestedAt,
		StatusURL:         "/v1/executions/" + job.ID,
	}
}

func (s *server) bootstrapSession(w http.ResponseWriter, r *http.Request) {
	if !s.requireOrigin(w, r) {
		return
	}
	if apiErr := requireEmptyBody(w, r); apiErr != nil {
		writeAPIError(w, r, apiErr)
		return
	}

	sessionRaw, sessionStatus := lookupCookie(r, s.cookies.SessionName)
	csrfRaw, csrfStatus := lookupCookie(r, s.cookies.CSRFName)
	hasSessionCookie := sessionStatus != cookieMissing
	hasCSRFCookie := csrfStatus != cookieMissing
	clearedSession := false
	clearedCSRF := false
	clearSessionCookie := func() {
		if !clearedSession {
			clearCookie(w, s.cookies.SessionName, s.cookies)
			clearedSession = true
		}
	}
	clearCSRFCookie := func() {
		if !clearedCSRF {
			clearCookie(w, s.cookies.CSRFName, s.cookies)
			clearedCSRF = true
		}
	}

	raw := ""
	if sessionStatus == cookieSingle && validSessionToken(sessionRaw) {
		raw = sessionRaw
	}
	if sessionStatus == cookieDuplicate || (sessionStatus == cookieSingle && raw == "") {
		clearSessionCookie()
		clearCSRFCookie()
	}
	if csrfStatus == cookieDuplicate {
		clearCSRFCookie()
	}

	result, err := s.sessions.Bootstrap(r.Context(), raw)
	if err != nil {
		writeAPIError(w, r, internalError())
		return
	}
	if result.Created {
		if hasSessionCookie {
			clearSessionCookie()
			clearCSRFCookie()
		} else if hasCSRFCookie {
			clearCSRFCookie()
		}
	} else if csrfStatus == cookieSingle && !constantTimeEqual(csrfRaw, result.CSRFToken) {
		clearCSRFCookie()
	}

	writeCookie(w, s.cookies.SessionName, result.RawToken, result.Session.ExpiresAt, s.cookies)
	writeCookie(w, s.cookies.CSRFName, result.CSRFToken, result.Session.ExpiresAt, s.cookies)
	writeJSON(w, http.StatusOK, sessionResponse{
		CSRFToken: result.CSRFToken,
		ExpiresAt: result.Session.ExpiresAt,
	})
}

func (s *server) deleteSession(w http.ResponseWriter, r *http.Request) {
	if !s.requireOrigin(w, r) {
		return
	}
	auth, ok := s.authenticate(w, r)
	if !ok {
		return
	}
	if !s.requireCSRF(w, r, auth) {
		return
	}
	if apiErr := requireEmptyBody(w, r); apiErr != nil {
		writeAPIError(w, r, apiErr)
		return
	}
	if err := s.sessions.Revoke(r.Context(), auth.Session.ID); err != nil {
		writeAPIError(w, r, internalError())
		return
	}
	clearCookie(w, s.cookies.SessionName, s.cookies)
	clearCookie(w, s.cookies.CSRFName, s.cookies)
	writeJSON(w, http.StatusOK, revokedResponse{Status: "revoked"})
}

func (s *server) submitExecution(w http.ResponseWriter, r *http.Request) {
	if !s.requireOrigin(w, r) {
		return
	}
	auth, ok := s.authenticate(w, r)
	if !ok {
		return
	}
	if !s.requireCSRF(w, r, auth) {
		return
	}
	request, apiErr := readSubmitRequest(w, r)
	if apiErr != nil {
		writeAPIError(w, r, apiErr)
		return
	}
	keyValues := r.Header.Values("Idempotency-Key")
	if len(keyValues) != 1 {
		writeAPIError(w, r, invalidRequest("Idempotency-Key", "exactly one header value is required"))
		return
	}
	result, err := s.executions.Submit(r.Context(), auth, keyValues[0], request)
	if err != nil {
		s.writeExecutionError(w, r, err)
		return
	}
	if result.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
		writeJSON(w, http.StatusOK, jobToResponse(result.Job))
		return
	}
	writeJSON(w, http.StatusAccepted, jobToResponse(result.Job))
}

func (s *server) getExecution(w http.ResponseWriter, r *http.Request) {
	auth, ok := s.authenticate(w, r)
	if !ok {
		return
	}
	jobID := r.PathValue("id")
	if !secureid.IsUUID(jobID) {
		writeAPIError(w, r, notFoundError())
		return
	}
	job, err := s.executions.Get(r.Context(), auth, jobID)
	if err != nil {
		s.writeExecutionError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, jobToResponse(job))
}

func (s *server) cancelExecution(w http.ResponseWriter, r *http.Request) {
	if !s.requireOrigin(w, r) {
		return
	}
	auth, ok := s.authenticate(w, r)
	if !ok {
		return
	}
	if !s.requireCSRF(w, r, auth) {
		return
	}
	if apiErr := requireEmptyBody(w, r); apiErr != nil {
		writeAPIError(w, r, apiErr)
		return
	}
	jobID := r.PathValue("id")
	if !secureid.IsUUID(jobID) {
		writeAPIError(w, r, notFoundError())
		return
	}
	job, err := s.executions.Cancel(r.Context(), auth, jobID)
	if err != nil {
		s.writeExecutionError(w, r, err)
		return
	}
	status := http.StatusOK
	if job.Status == execution.StatusCancelRequested {
		status = http.StatusAccepted
	}
	writeJSON(w, status, jobToResponse(job))
}

func (s *server) requireOrigin(w http.ResponseWriter, r *http.Request) bool {
	values := r.Header.Values("Origin")
	if len(values) == 1 && constantTimeEqual(values[0], s.publicOrigin) {
		return true
	}
	writeAPIError(w, r, &httpError{
		status:  http.StatusForbidden,
		code:    "origin_not_allowed",
		message: "The request origin is not allowed.",
	})
	return false
}

func (s *server) authenticate(w http.ResponseWriter, r *http.Request) (session.Auth, bool) {
	raw, ok := singleCookie(r, s.cookies.SessionName)
	if !ok || raw == "" {
		s.writeUnauthorized(w, r)
		return session.Auth{}, false
	}
	auth, err := s.sessions.Authenticate(r.Context(), raw)
	if err != nil {
		if errors.Is(err, session.ErrUnauthorized) {
			s.writeUnauthorized(w, r)
			return session.Auth{}, false
		}
		writeAPIError(w, r, internalError())
		return session.Auth{}, false
	}
	return auth, true
}

func (s *server) requireCSRF(w http.ResponseWriter, r *http.Request, auth session.Auth) bool {
	headers := r.Header.Values("X-Kyro-CSRF")
	cookieValue, hasCookie := singleCookie(r, s.cookies.CSRFName)
	if len(headers) == 1 && hasCookie &&
		constantTimeEqual(headers[0], cookieValue) &&
		constantTimeEqual(cookieValue, auth.CSRFToken) {
		return true
	}
	writeAPIError(w, r, &httpError{
		status:  http.StatusForbidden,
		code:    "csrf_invalid",
		message: "The request could not be verified.",
	})
	return false
}

func (s *server) writeUnauthorized(w http.ResponseWriter, r *http.Request) {
	writeAPIError(w, r, &httpError{
		status:  http.StatusUnauthorized,
		code:    "unauthorized",
		message: "An active anonymous session is required.",
	})
}

func notFoundError() *httpError {
	return &httpError{
		status:  http.StatusNotFound,
		code:    "not_found",
		message: "The requested resource was not found.",
	}
}

func (s *server) writeExecutionError(w http.ResponseWriter, r *http.Request, err error) {
	var validationErr *execution.ValidationError
	switch {
	case errors.As(err, &validationErr):
		writeAPIError(w, r, invalidRequest(validationErr.Field, validationErr.Message))
	case errors.Is(err, execution.ErrIdempotencyConflict):
		writeAPIError(w, r, &httpError{
			status:  http.StatusConflict,
			code:    "idempotency_conflict",
			message: "The idempotency key was already used for a different request.",
		})
	case errors.Is(err, execution.ErrSessionLimit):
		writeAPIError(w, r, &httpError{
			status:  http.StatusTooManyRequests,
			code:    "session_concurrency_limit",
			message: "Too many active jobs for this session.",
		})
	case errors.Is(err, execution.ErrCapacity):
		writeAPIError(w, r, &httpError{
			status:  http.StatusServiceUnavailable,
			code:    "mock_capacity_exhausted",
			message: "Mock execution capacity is temporarily exhausted.",
		})
	case errors.Is(err, execution.ErrNotFound):
		writeAPIError(w, r, notFoundError())
	case errors.Is(err, execution.ErrSessionInactive), errors.Is(err, session.ErrUnauthorized):
		s.writeUnauthorized(w, r)
	case errors.Is(err, execution.ErrShuttingDown):
		writeAPIError(w, r, &httpError{
			status:  http.StatusServiceUnavailable,
			code:    "service_unavailable",
			message: "The service is shutting down.",
		})
	default:
		writeAPIError(w, r, internalError())
	}
}

func constantTimeEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
