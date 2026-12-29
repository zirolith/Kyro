package httpapi

import (
	"context"
	"net/http"

	"github.com/zirolith/Kyro/internal/secureid"
)

type requestIDKey struct{}

func withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := secureid.NewUUID()
		if err != nil {
			id = "unavailable"
		}
		w.Header().Set("X-Request-ID", id)
		ctx := context.WithValue(r.Context(), requestIDKey{}, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func requestIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

type errorEnvelope struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Code      string       `json:"code"`
	Message   string       `json:"message"`
	RequestID string       `json:"request_id"`
	Fields    []fieldError `json:"fields,omitempty"`
}

type fieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type httpError struct {
	status  int
	code    string
	message string
	fields  []fieldError
}

func (e *httpError) Error() string { return e.code }

func writeAPIError(w http.ResponseWriter, r *http.Request, err *httpError) {
	writeJSON(w, err.status, errorEnvelope{Error: apiError{
		Code:      err.code,
		Message:   err.message,
		RequestID: requestIDFromContext(r.Context()),
		Fields:    err.fields,
	}})
}

func internalError() *httpError {
	return &httpError{
		status:  http.StatusInternalServerError,
		code:    "internal_error",
		message: "The request could not be completed.",
	}
}

func invalidRequest(field, message string) *httpError {
	e := &httpError{
		status:  http.StatusBadRequest,
		code:    "invalid_request",
		message: "The request is invalid.",
	}
	if field != "" {
		e.fields = []fieldError{{Field: field, Message: message}}
	}
	return e
}
