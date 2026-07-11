package health_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/health"
	"github.com/go-chi/chi/v5"
)

func TestManagementLivenessIsProcessOnly(t *testing.T) {
	dependencyCalls := 0
	handler := health.NewHandler(health.CheckFunc(func(context.Context) error {
		dependencyCalls++
		return errors.New("dependency down")
	}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/health/live", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /health/live = %d, want 200", recorder.Code)
	}
	if dependencyCalls != 0 {
		t.Fatalf("liveness ran dependency checker %d times, want 0", dependencyCalls)
	}
}

func TestManagementReadinessReturnsOKWithoutDependencies(t *testing.T) {
	handler := health.NewHandler()
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/health/ready", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /health/ready = %d, want 200", recorder.Code)
	}
}

func TestManagementReadinessChecksDependencies(t *testing.T) {
	wantErr := errors.New("dependency down")
	handler := health.NewHandler(health.CheckFunc(func(context.Context) error { return wantErr }))
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/health/ready", nil))

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /health/ready = %d, want 503", recorder.Code)
	}
}

func TestManagementReadinessProvidesDeadline(t *testing.T) {
	handler := health.NewHandler(health.CheckFunc(func(ctx context.Context) error {
		deadline, ok := ctx.Deadline()
		if !ok {
			return errors.New("readiness context has no deadline")
		}
		remaining := time.Until(deadline)
		if remaining <= 0 || remaining > health.ReadinessTimeout {
			return errors.New("readiness deadline outside configured timeout")
		}
		return nil
	}))
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/health/ready", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /health/ready = %d, want 200", recorder.Code)
	}
}

func TestManagementHandlerOnlyExposesSplitHealthRoutes(t *testing.T) {
	handler := health.NewHandler()
	for _, path := range []string{"/healthz", "/readyz", "/", "/metrics"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, recorder.Code)
		}
	}
}

func TestRegisterLivenessReturnsOK(t *testing.T) {
	r := chi.NewRouter()
	health.RegisterLiveness(r)

	for _, path := range []string{"/healthz", "/readyz"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", path, rec.Code)
		}
	}
}
