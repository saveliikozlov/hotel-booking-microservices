package ratelimit

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	gatewayauth "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/auth"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/httpjson"
	"github.com/ulule/limiter/v3"
	"github.com/ulule/limiter/v3/drivers/store/memory"
)

func TestMiddlewareLimitsAuthenticatedSubject(t *testing.T) {
	handlerCalls := 0
	handler := New(memory.NewStore(), limiter.Rate{Limit: 2, Period: time.Minute}, slog.Default())(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			handlerCalls++
			w.WriteHeader(http.StatusOK)
		}),
	)

	for i, remoteAddr := range []string{"192.0.2.10:1001", "192.0.2.11:1002", "192.0.2.12:1003"} {
		req := requestWithPrincipal("alice", remoteAddr)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if i < 2 {
			if rec.Code != http.StatusOK {
				t.Fatalf("request %d status = %d, want 200", i+1, rec.Code)
			}
			continue
		}
		assertRateLimited(t, rec)
	}

	if handlerCalls != 2 {
		t.Fatalf("handler calls = %d, want 2", handlerCalls)
	}
}

func TestMiddlewareKeepsSubjectsIndependent(t *testing.T) {
	handler := New(memory.NewStore(), limiter.Rate{Limit: 1, Period: time.Minute}, slog.Default())(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	)

	for _, subject := range []string{"alice", "bob"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, requestWithPrincipal(subject, "192.0.2.10:1234"))
		if rec.Code != http.StatusOK {
			t.Fatalf("subject %q status = %d, want 200", subject, rec.Code)
		}
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, requestWithPrincipal("alice", "192.0.2.10:1234"))
	assertRateLimited(t, rec)
}

func TestMiddlewareFallsBackToRemoteIP(t *testing.T) {
	handler := New(memory.NewStore(), limiter.Rate{Limit: 1, Period: time.Minute}, slog.Default())(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	)

	first := httptest.NewRequest(http.MethodGet, "/api/rooms", nil)
	first.RemoteAddr = "192.0.2.10:1001"
	firstRec := httptest.NewRecorder()
	handler.ServeHTTP(firstRec, first)
	if firstRec.Code != http.StatusOK {
		t.Fatalf("first status = %d, want 200", firstRec.Code)
	}

	second := httptest.NewRequest(http.MethodGet, "/api/rooms", nil)
	second.RemoteAddr = "192.0.2.10:2002"
	secondRec := httptest.NewRecorder()
	handler.ServeHTTP(secondRec, second)
	assertRateLimited(t, secondRec)

	otherIP := httptest.NewRequest(http.MethodGet, "/api/rooms", nil)
	otherIP.RemoteAddr = "192.0.2.11:1001"
	otherIPRec := httptest.NewRecorder()
	handler.ServeHTTP(otherIPRec, otherIP)
	if otherIPRec.Code != http.StatusOK {
		t.Fatalf("other IP status = %d, want 200", otherIPRec.Code)
	}
}

func requestWithPrincipal(subject, remoteAddr string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/api/rooms", nil)
	req.RemoteAddr = remoteAddr
	ctx := gatewayauth.WithPrincipal(context.Background(), gatewayauth.Principal{Subject: subject})
	return req.WithContext(ctx)
}

func assertRateLimited(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429; body = %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-RateLimit-Limit") == "" || rec.Header().Get("X-RateLimit-Reset") == "" {
		t.Fatalf("rate limit headers = %v", rec.Header())
	}

	var envelope httpjson.ErrorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if envelope.Error.Code != "rate_limit_exceeded" {
		t.Fatalf("error code = %q, want rate_limit_exceeded", envelope.Error.Code)
	}
}
