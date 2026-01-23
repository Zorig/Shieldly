package observability

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"

	"go.opentelemetry.io/otel/trace"
	"shieldly/internal/tenant"
)

type Logger struct {
	writer io.Writer
	mu     sync.Mutex
}

type Fields map[string]interface{}

func NewLogger(writer io.Writer) *Logger {
	return &Logger{writer: writer}
}

func (l *Logger) Info(ctx context.Context, message string, fields Fields) {
	l.log(ctx, "info", message, fields)
}

func (l *Logger) Error(ctx context.Context, message string, fields Fields) {
	l.log(ctx, "error", message, fields)
}

func (l *Logger) log(ctx context.Context, level, message string, fields Fields) {
	if l == nil || l.writer == nil {
		return
	}
	if fields == nil {
		fields = Fields{}
	}
	fields["level"] = level
	fields["message"] = message
	fields["timestamp"] = time.Now().UTC().Format(time.RFC3339Nano)
	if requestID, ok := RequestIDFromContext(ctx); ok {
		fields["request_id"] = requestID
	}
	span := trace.SpanContextFromContext(ctx)
	if span.IsValid() {
		fields["trace_id"] = span.TraceID().String()
		fields["span_id"] = span.SpanID().String()
	}

	data, err := json.Marshal(fields)
	if err != nil {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	_, _ = l.writer.Write(append(data, '\n'))
}

func LoggingMiddleware(next http.Handler, logger *Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if logger == nil {
			next.ServeHTTP(w, r)
			return
		}
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(recorder, r)
		duration := time.Since(start)

		fields := Fields{
			"method":      r.Method,
			"route":       routeLabel(r),
			"status":      recorder.status,
			"duration_ms": float64(duration.Milliseconds()),
		}
		if tenantID, ok := TenantIDFromContext(r.Context()); ok {
			fields["tenant_id"] = tenantID
		}

		logger.Info(r.Context(), "request_completed", fields)
	})
}

func TenantIDFromContext(ctx context.Context) (string, bool) {
	if id, ok := tenant.IDFromContext(ctx); ok {
		return id.String(), true
	}
	return "", false
}
