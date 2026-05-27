package correlation

import (
	"context"
	"log/slog"
)

type contextKey string

const key contextKey = "correlation_id"

func WithID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, key, id)
}

func IDFromContext(ctx context.Context) string {
	if id, ok := ctx.Value(key).(string); ok {
		return id
	}
	return ""
}

func Logger(ctx context.Context) *slog.Logger {
	return slog.Default().With("correlation_id", IDFromContext(ctx))
}
