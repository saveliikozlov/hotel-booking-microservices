package ratelimit

import (
	"log/slog"
	"net"
	"net/http"
	"strings"

	gatewayauth "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/auth"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/httpjson"
	"github.com/ulule/limiter/v3"
	"github.com/ulule/limiter/v3/drivers/middleware/stdlib"
)

func New(store limiter.Store, rate limiter.Rate, logger *slog.Logger) func(http.Handler) http.Handler {
	instance := limiter.New(store, rate)
	middleware := stdlib.NewMiddleware(
		instance,
		stdlib.WithKeyGetter(clientKey),
		stdlib.WithLimitReachedHandler(func(w http.ResponseWriter, _ *http.Request) {
			httpjson.WriteError(w, http.StatusTooManyRequests, "rate_limit_exceeded", "too many requests")
		}),
		stdlib.WithErrorHandler(func(w http.ResponseWriter, r *http.Request, err error) {
			logger.ErrorContext(r.Context(), "rate limiter unavailable", "error", err)
			httpjson.WriteError(w, http.StatusServiceUnavailable, "rate_limiter_unavailable", "rate limiter is unavailable")
		}),
	)

	return middleware.Handler
}

func clientKey(r *http.Request) string {
	if principal, ok := gatewayauth.PrincipalFromContext(r.Context()); ok {
		if subject := strings.TrimSpace(principal.Subject); subject != "" {
			return "sub:" + subject
		}
	}

	return "ip:" + remoteIP(r.RemoteAddr)
}

func remoteIP(remoteAddr string) string {
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
		return host
	}
	if remoteAddr = strings.TrimSpace(remoteAddr); remoteAddr != "" {
		return remoteAddr
	}
	return "unknown"
}
