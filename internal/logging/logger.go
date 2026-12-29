package logging

import (
	"context"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"strconv"
	"strings"
)

const (
	redactedMessageValue = "[REDACTED_MESSAGE]"
)

// Log messages are a finite, code-owned vocabulary. Unknown messages are
// redacted rather than heuristically scrubbed: arbitrary text (source code,
// stdin, output, user input) must never be logged accidentally.
const (
	MessageServerStarting         = "server starting"
	MessageDatabaseConnected      = "database connected"
	MessageServerStopping         = "server stopping"
	MessageWildcardBind           = "http server bound to all interfaces"
	MessageHTTPRequest            = "http request"
	MessageReadinessCheckFailed   = "readiness check failed"
	MessageHTTPServerError        = "http server error"
	MessageStartupFailed          = "startup failed"
	MessageRuntimeRoleHasDDL      = "runtime database role can create schema objects"
	MessageRuntimeRoleCheckFailed = "runtime database role privilege check failed"
	MessageMigrationsStarting     = "migrations starting"
	MessageMigrationsApplied      = "migrations applied"
	MessageMigrationFailed        = "migration failed"
	MessageCleanupFailed          = "cleanup failed"
	MessageCleanupBacklog         = "cleanup backlog remains"
	MessageMockLifecycleFailed    = "mock execution lifecycle failed"
)

var allowedMessages = map[string]struct{}{
	MessageServerStarting:         {},
	MessageDatabaseConnected:      {},
	MessageServerStopping:         {},
	MessageWildcardBind:           {},
	MessageHTTPRequest:            {},
	MessageReadinessCheckFailed:   {},
	MessageHTTPServerError:        {},
	MessageStartupFailed:          {},
	MessageRuntimeRoleHasDDL:      {},
	MessageRuntimeRoleCheckFailed: {},
	MessageMigrationsStarting:     {},
	MessageMigrationsApplied:      {},
	MessageMigrationFailed:        {},
	MessageCleanupFailed:          {},
	MessageCleanupBacklog:         {},
	MessageMockLifecycleFailed:    {},
}

type attrValidator func(slog.Value) (slog.Value, bool)

var approvedAttrs = map[string]attrValidator{
	"http_addr":   validateHTTPAddr,
	"error_class": validateErrorClass,
	"dependency":  validateDependency,
	"method":      validateMethod,
	"route":       validateRoute,
	"status":      validateHTTPStatus,
	"duration_ms": validateNonNegativeInt,
	"bytes":       validateNonNegativeInt,
}

var allowedErrorClasses = map[string]struct{}{
	"database":    {},
	"http_server": {},
	"shutdown":    {},
	"migration":   {},
	"execution":   {},
}

var allowedDependencies = map[string]struct{}{
	"postgres": {},
}

var allowedMethods = map[string]struct{}{
	"GET": {}, "HEAD": {}, "POST": {}, "PUT": {}, "PATCH": {},
	"DELETE": {}, "CONNECT": {}, "OPTIONS": {}, "TRACE": {},
}

// New creates a structured slog.Logger with fail-closed attribute filtering.
// Only explicitly approved keys with validated concrete scalar values are
// emitted; unknown keys, groups, maps, structs, errors, arbitrary Any values,
// and custom LogValuer values are dropped without resolving or serializing them.
func New(w io.Writer, level slog.Level, format string) (*slog.Logger, error) {
	opts := &slog.HandlerOptions{Level: level}

	var base slog.Handler
	switch strings.ToLower(format) {
	case "json":
		base = slog.NewJSONHandler(w, opts)
	case "text":
		base = slog.NewTextHandler(w, opts)
	default:
		return nil, fmt.Errorf("unsupported log format %q", format)
	}

	return slog.New(sanitizingHandler{base: base}), nil
}

// NewServerErrorLog adapts net/http Server.ErrorLog to the structured logger.
// The raw standard-library message is deliberately not emitted because it can
// contain request data, network details, or panic stack traces.
func NewServerErrorLog(logger *slog.Logger) *log.Logger {
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return log.New(serverErrorWriter{logger: logger}, "", 0)
}

type serverErrorWriter struct {
	logger *slog.Logger
}

func (w serverErrorWriter) Write(p []byte) (int, error) {
	w.logger.Error(MessageHTTPServerError, "bytes", len(p))
	return len(p), nil
}

type sanitizingHandler struct {
	base slog.Handler
}

func (h sanitizingHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.base.Enabled(ctx, level)
}

func (h sanitizingHandler) Handle(ctx context.Context, record slog.Record) error {
	clean := slog.NewRecord(record.Time, record.Level, sanitizeMessage(record.Message), record.PC)
	record.Attrs(func(attr slog.Attr) bool {
		if cleanAttr, ok := sanitizeAttr(attr); ok {
			clean.AddAttrs(cleanAttr)
		}
		return true
	})
	return h.base.Handle(ctx, clean)
}

func (h sanitizingHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	clean := make([]slog.Attr, 0, len(attrs))
	for _, attr := range attrs {
		if cleanAttr, ok := sanitizeAttr(attr); ok {
			clean = append(clean, cleanAttr)
		}
	}
	if len(clean) == 0 {
		return h
	}
	return sanitizingHandler{base: h.base.WithAttrs(clean)}
}

// WithGroup deliberately drops the group name and does not emit arbitrary
// group names. Approved attributes are still validated independently.
func (h sanitizingHandler) WithGroup(_ string) slog.Handler {
	return h
}

func sanitizeMessage(message string) string {
	if _, ok := allowedMessages[message]; ok {
		return message
	}
	return redactedMessageValue
}

func sanitizeAttr(attr slog.Attr) (slog.Attr, bool) {
	validator, ok := approvedAttrs[attr.Key]
	if !ok {
		return slog.Attr{}, false
	}
	// Do not call Resolve: a custom slog.LogValuer must never be invoked or
	// serialized by the sanitizer.
	value, ok := validator(attr.Value)
	if !ok {
		return slog.Attr{}, false
	}
	return slog.Attr{Key: attr.Key, Value: value}, true
}

func validateString(value slog.Value, minLen, maxLen int, allowed func(byte) bool) (slog.Value, bool) {
	if value.Kind() != slog.KindString {
		return slog.Value{}, false
	}
	s := value.String()
	if len(s) < minLen || len(s) > maxLen {
		return slog.Value{}, false
	}
	for i := 0; i < len(s); i++ {
		if !allowed(s[i]) {
			return slog.Value{}, false
		}
	}
	return slog.StringValue(s), true
}

func validateHTTPAddr(value slog.Value) (slog.Value, bool) {
	value, ok := validateString(value, 1, 255, func(b byte) bool {
		return b >= 0x21 && b <= 0x7e
	})
	if !ok {
		return slog.Value{}, false
	}
	_, port, err := net.SplitHostPort(value.String())
	if err != nil {
		return slog.Value{}, false
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return slog.Value{}, false
	}
	return value, true
}

func validateErrorClass(value slog.Value) (slog.Value, bool) {
	if value.Kind() != slog.KindString {
		return slog.Value{}, false
	}
	if _, ok := allowedErrorClasses[value.String()]; !ok {
		return slog.Value{}, false
	}
	return slog.StringValue(value.String()), true
}

func validateDependency(value slog.Value) (slog.Value, bool) {
	if value.Kind() != slog.KindString {
		return slog.Value{}, false
	}
	if _, ok := allowedDependencies[value.String()]; !ok {
		return slog.Value{}, false
	}
	return slog.StringValue(value.String()), true
}

func validateMethod(value slog.Value) (slog.Value, bool) {
	if value.Kind() != slog.KindString {
		return slog.Value{}, false
	}
	if _, ok := allowedMethods[value.String()]; !ok {
		return slog.Value{}, false
	}
	return slog.StringValue(value.String()), true
}

func validateRoute(value slog.Value) (slog.Value, bool) {
	if value.Kind() != slog.KindString {
		return slog.Value{}, false
	}
	route := value.String()
	if route == "unmatched" {
		return slog.StringValue(route), true
	}
	method, path, ok := strings.Cut(route, " ")
	if !ok || strings.Contains(path, " ") {
		return slog.Value{}, false
	}
	if _, ok := allowedMethods[method]; !ok {
		return slog.Value{}, false
	}
	if path == "" || path[0] != '/' || len(path) > 120 {
		return slog.Value{}, false
	}
	for i := 0; i < len(path); i++ {
		c := path[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '/' || c == '{' || c == '}' || c == '-' || c == '_' || c == '.' {
			continue
		}
		return slog.Value{}, false
	}
	return slog.StringValue(route), true
}

func validateHTTPStatus(value slog.Value) (slog.Value, bool) {
	if value.Kind() != slog.KindInt64 {
		return slog.Value{}, false
	}
	status := value.Int64()
	if status < 100 || status > 599 {
		return slog.Value{}, false
	}
	return slog.Int64Value(status), true
}

func validateNonNegativeInt(value slog.Value) (slog.Value, bool) {
	if value.Kind() != slog.KindInt64 {
		return slog.Value{}, false
	}
	number := value.Int64()
	if number < 0 {
		return slog.Value{}, false
	}
	return slog.Int64Value(number), true
}
