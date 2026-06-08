package health

import (
	"context"
	"net/http"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/httpjson"

	"github.com/jackc/pgx/v5/pgxpool"
)

func RegisterLiveness(mux interface {
	Get(pattern string, h http.HandlerFunc)
}) {
	mux.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		httpjson.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		httpjson.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
}

func Register(mux interface {
	Get(pattern string, h http.HandlerFunc)
}, pool *pgxpool.Pool) {
	mux.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		httpjson.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			httpjson.WriteError(w, http.StatusServiceUnavailable, "not_ready", "database is not ready")
			return
		}
		httpjson.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
}
