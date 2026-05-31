package correlation

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type problemDetails struct {
	Title         string `json:"title"`
	Status        int    `json:"status"`
	Detail        string `json:"detail,omitempty"`
	Instance      string `json:"instance,omitempty"`
	TraceID       string `json:"traceId,omitempty"`
	CorrelationID string `json:"correlationId,omitempty"`
}

func Recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}

			err, ok := rec.(error)
			if !ok {
				err = fmt.Errorf("%v", rec)
			}

			span := trace.SpanFromContext(r.Context())
			span.SetStatus(codes.Error, "panic in handler")
			span.RecordError(err, trace.WithAttributes(
				attribute.String("exception.stacktrace", string(debug.Stack())),
			))

			slog.ErrorContext(r.Context(), "panic recovered",
				"error", err.Error(),
				"path", r.URL.Path,
				"method", r.Method,
			)

			problem := problemDetails{
				Title:         "Internal Server Error",
				Status:        http.StatusInternalServerError,
				Detail:        "An unexpected error occurred",
				Instance:      r.URL.Path,
				TraceID:       trace.SpanContextFromContext(r.Context()).TraceID().String(),
				CorrelationID: FromContext(r.Context()),
			}
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(problem)
		}()
		next.ServeHTTP(w, r)
	})
}
