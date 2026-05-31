package httptransport

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

type contextKey string

const (
	loggerKey contextKey = "logger"
)

func CorrelationIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Correlation-Id")
		if id == "" {
			id = uuid.New().String()
		}
		ctx := correlation.WithID(r.Context(), id)
		logger := slog.Default().With("correlation_id", id)
		ctx = context.WithValue(ctx, loggerKey, logger)
		w.Header().Set("X-Correlation-Id", id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func LoggerFromContext(ctx context.Context) *slog.Logger {
	if l, ok := ctx.Value(loggerKey).(*slog.Logger); ok {
		return l
	}
	return slog.Default()
}

// RouteAttrMiddleware sets http.route on the OTel span and metric labeler after
// the chi router has resolved the matched route pattern.
func RouteAttrMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		route := chi.RouteContext(r.Context()).RoutePattern()
		if route == "" {
			return
		}
		r.Pattern = route
		trace.SpanFromContext(r.Context()).SetAttributes(attribute.String("http.route", route))
		if labeler, ok := otelhttp.LabelerFromContext(r.Context()); ok {
			labeler.Add(attribute.String("http.route", route))
		}
	})
}

// SpanNameMiddleware renames the active OTel span to "METHOD /route/template"
// after chi resolves the route, so Tempo shows human-readable
// trace name like "POST api/bookings" instead of plain "booking-service".
func SpanNameMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		route := chi.RouteContext(r.Context()).RoutePattern()
		if route == "" {
			return
		}
		trace.SpanFromContext(r.Context()).SetName(r.Method + " " + route)
	})
}
