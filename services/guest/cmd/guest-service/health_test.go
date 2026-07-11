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
	for _, test := range []struct {
		path        string
		want, calls int
	}{{"/health/live", 200, 0}, {"/health/ready", 503, 1}} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, test.path, nil))
		if recorder.Code != test.want || pinger.calls != test.calls {
			t.Errorf("GET %s = %d/calls %d, want %d/%d", test.path, recorder.Code, pinger.calls, test.want, test.calls)
		}
	}
}

type recordingPostgresPinger struct {
	calls int
	err   error
}

func (p *recordingPostgresPinger) Ping(context.Context) error { p.calls++; return p.err }
