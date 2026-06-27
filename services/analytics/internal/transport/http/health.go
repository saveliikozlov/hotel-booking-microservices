package http

import (
	"context"
	"net/http"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/httpjson"
)

type HealthChecker interface {
	Ping(ctx context.Context) error
}

func RegisterHealthRoutes(mux interface {
	Get(pattern string, handler http.HandlerFunc)
}, checker HealthChecker, timeout time.Duration) {
	mux.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		httpjson.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		if err := checker.Ping(ctx); err != nil {
			httpjson.WriteError(w, http.StatusServiceUnavailable, "not_ready", "analytics store is not ready")
			return
		}
		httpjson.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
}
