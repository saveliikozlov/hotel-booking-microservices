package health

import (
	"context"
	"net/http"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/httpjson"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const ReadinessTimeout = 2 * time.Second

// Checker reports whether a dependency required to serve traffic is available.
// Checkers are used by readiness only; liveness deliberately remains process-only.
type Checker interface {
	Check(context.Context) error
}

type CheckFunc func(context.Context) error

func (f CheckFunc) Check(ctx context.Context) error { return f(ctx) }

// NewHandler builds the handler served by a pod's private management listener.
func NewHandler(checkers ...Checker) http.Handler {
	router := chi.NewRouter()
	router.Get("/health/live", func(w http.ResponseWriter, _ *http.Request) {
		httpjson.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	router.Get("/health/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), ReadinessTimeout)
		defer cancel()

		for _, checker := range checkers {
			if err := checker.Check(ctx); err != nil {
				httpjson.WriteError(w, http.StatusServiceUnavailable, "not_ready", "dependency is not ready")
				return
			}
		}
		httpjson.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	return router
}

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
		ctx, cancel := context.WithTimeout(r.Context(), ReadinessTimeout)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			httpjson.WriteError(w, http.StatusServiceUnavailable, "not_ready", "database is not ready")
			return
		}
		httpjson.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
}
