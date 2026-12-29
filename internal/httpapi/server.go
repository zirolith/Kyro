package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/zirolith/Kyro/internal/logging"
)

const readinessTimeout = 2 * time.Second

// ReadinessChecker verifies database connectivity and required schema state
// for /readyz.
type ReadinessChecker interface {
	Ready(ctx context.Context) error
}

// Dependencies configures the versioned API in addition to operational
// readiness checks. A nil Sessions or Executions disables /v1 routes.
type Dependencies struct {
	Ready        ReadinessChecker
	Sessions     SessionService
	Executions   ExecutionService
	PublicOrigin string
	CookiePolicy CookiePolicy
}

type server struct {
	logger       *slog.Logger
	ready        ReadinessChecker
	sessions     SessionService
	executions   ExecutionService
	publicOrigin string
	cookies      CookiePolicy
}

type statusResponse struct {
	Status string `json:"status"`
}

// New constructs the HTTP handler for the Kyro API foundation with only the
// operational health endpoints. It is retained for callers that do not need
// versioned API services.
func New(logger *slog.Logger, ready ReadinessChecker) http.Handler {
	handler, _ := NewWithDependencies(logger, Dependencies{Ready: ready})
	return handler
}

// NewWithDependencies constructs the HTTP handler including versioned API
// routes when both session and execution services are configured. API routes
// require a cookie policy that exactly matches the canonical PublicOrigin
// scheme; missing or inconsistent policies are rejected rather than defaulted.
//
// /healthz and /readyz are provisional operational endpoints and are not part
// of the versioned /v1 public API contract.
func NewWithDependencies(logger *slog.Logger, deps Dependencies) (http.Handler, error) {
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	enableAPI := deps.Sessions != nil && deps.Executions != nil
	if enableAPI {
		expected, err := CookiePolicyForOrigin(deps.PublicOrigin)
		if err != nil {
			return nil, errors.New("invalid public origin for API cookie policy")
		}
		if deps.CookiePolicy != expected {
			return nil, errors.New("API cookie policy does not match public origin scheme")
		}
	}

	s := &server{
		logger:       logger,
		ready:        deps.Ready,
		sessions:     deps.Sessions,
		executions:   deps.Executions,
		publicOrigin: deps.PublicOrigin,
		cookies:      deps.CookiePolicy,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /readyz", s.readyz)
	if enableAPI {
		mux.HandleFunc("POST /v1/session", s.bootstrapSession)
		mux.HandleFunc("DELETE /v1/session", s.deleteSession)
		mux.HandleFunc("POST /v1/executions", s.submitExecution)
		mux.HandleFunc("GET /v1/executions/{id}", s.getExecution)
		mux.HandleFunc("DELETE /v1/executions/{id}", s.cancelExecution)
	}
	return withRequestID(requestLogger(logger, mux)), nil
}

func (s *server) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, statusResponse{Status: "ok"})
}

func (s *server) readyz(w http.ResponseWriter, r *http.Request) {
	if s.ready == nil {
		writeJSON(w, http.StatusServiceUnavailable, statusResponse{Status: "unavailable"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), readinessTimeout)
	defer cancel()

	if err := s.ready.Ready(ctx); err != nil {
		s.logger.Warn(logging.MessageReadinessCheckFailed, "dependency", "postgres")
		writeJSON(w, http.StatusServiceUnavailable, statusResponse{Status: "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, statusResponse{Status: "ready"})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.status != 0 {
		return
	}
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(body []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(body)
}

// Unwrap lets http.ResponseController reach optional interfaces on the
// underlying writer (flush, deadlines, hijacking) for future SSE handlers.
func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

// Flush preserves the http.Flusher contract required for streaming responses
// and records the implicit 200 status sent by flushing an unstarted response.
func (r *statusRecorder) Flush() {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	if flusher, ok := r.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func requestLogger(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		status := rec.status
		if status == 0 {
			status = http.StatusOK
		}
		route := r.Pattern
		if route == "" {
			route = "unmatched"
		}
		logger.Info(logging.MessageHTTPRequest,
			"method", r.Method,
			"route", route,
			"status", status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}
