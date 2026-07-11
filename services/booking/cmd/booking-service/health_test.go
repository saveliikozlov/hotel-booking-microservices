package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPostgresFailureAffectsReadinessOnly(t *testing.T) {
	pinger := &recordingPostgresPinger{err: errors.New("postgres down")}
	handler := newPostgresManagementHandler(pinger)
	assertProbeStatus(t, handler, "/health/live", http.StatusOK)
	if pinger.calls != 0 {
		t.Fatalf("liveness called postgres %d times, want 0", pinger.calls)
	}
	assertProbeStatus(t, handler, "/health/ready", http.StatusServiceUnavailable)
	if pinger.calls != 1 {
		t.Fatalf("readiness called postgres %d times, want 1", pinger.calls)
	}
}

type recordingPostgresPinger struct {
	calls int
	err   error
}

func (p *recordingPostgresPinger) Ping(context.Context) error {
	p.calls++
	return p.err
}

func assertProbeStatus(t *testing.T, handler http.Handler, path string, want int) {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	if recorder.Code != want {
		t.Errorf("GET %s = %d, want %d", path, recorder.Code, want)
	}
}
