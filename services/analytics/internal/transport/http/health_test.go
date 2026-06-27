package http_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	transport "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/analytics/internal/transport/http"
)

type fakeHealthChecker struct {
	ping func(context.Context) error
}

func (f fakeHealthChecker) Ping(ctx context.Context) error {
	return f.ping(ctx)
}

func TestLivenessDoesNotDependOnClickHouse(t *testing.T) {
	router := chi.NewRouter()
	transport.RegisterHealthRoutes(router, fakeHealthChecker{ping: func(context.Context) error {
		return errors.New("clickhouse unavailable")
	}}, 50*time.Millisecond)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /healthz = %d, want %d", recorder.Code, http.StatusOK)
	}
}

func TestReadinessReturnsOKWhenClickHouseResponds(t *testing.T) {
	router := chi.NewRouter()
	transport.RegisterHealthRoutes(router, fakeHealthChecker{ping: func(context.Context) error {
		return nil
	}}, 50*time.Millisecond)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /readyz = %d, want %d", recorder.Code, http.StatusOK)
	}
}

func TestReadinessReturnsUnavailableWhenClickHouseFails(t *testing.T) {
	router := chi.NewRouter()
	transport.RegisterHealthRoutes(router, fakeHealthChecker{ping: func(context.Context) error {
		return errors.New("clickhouse unavailable")
	}}, 50*time.Millisecond)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /readyz = %d, want %d", recorder.Code, http.StatusServiceUnavailable)
	}
}

func TestReadinessTimesOutSlowClickHousePing(t *testing.T) {
	router := chi.NewRouter()
	transport.RegisterHealthRoutes(router, fakeHealthChecker{ping: func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}}, 10*time.Millisecond)

	recorder := httptest.NewRecorder()
	started := time.Now()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /readyz = %d, want %d", recorder.Code, http.StatusServiceUnavailable)
	}
	if elapsed := time.Since(started); elapsed > 100*time.Millisecond {
		t.Fatalf("GET /readyz took %s, want timeout near 10ms", elapsed)
	}
}
