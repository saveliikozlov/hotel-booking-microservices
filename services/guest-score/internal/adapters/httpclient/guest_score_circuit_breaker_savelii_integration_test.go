//go:build integration

package httpclient_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest-score/internal/adapters/httpclient"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest-score/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest-score/internal/resilience"
	httptransport "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest-score/internal/transport/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestGuestScoreCircuitBreakerOpensEndToEnd(t *testing.T) {
	guestID := uuid.MustParse("4f21f14c-b71a-498f-a437-b03c6caeb491")
	roomID := uuid.MustParse("1dc7d74a-1753-47cf-981b-cbbffaf02540")
	var guestRequests atomic.Uint32
	var roomRequests atomic.Uint32

	downstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/guests/" + guestID.String():
			guestRequests.Add(1)
			w.WriteHeader(http.StatusInternalServerError)
		case "/api/rooms/" + roomID.String():
			roomRequests.Add(1)
			writeJSON(t, w, map[string]any{
				"id":                 roomID,
				"type":               "Double",
				"pricePerNightCents": 12500,
				"maxGuests":          2,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(downstream.Close)

	settings := resilience.DefaultSettings()
	settings.MaxRetries = 1
	settings.RetryDelay = time.Nanosecond
	settings.MaxRetryDelay = time.Nanosecond
	settings.RetryJitterFactor = 0
	settings.PerAttemptTimeout = 500 * time.Millisecond
	settings.TotalRequestTimeout = time.Second
	settings.CircuitBreakerFailureRate = 1
	settings.CircuitBreakerMinThroughput = 2
	settings.CircuitBreakerSamplingPeriod = time.Minute
	settings.CircuitBreakerOpenDuration = time.Minute

	client := httpclient.NewWithSettings(downstream.URL, downstream.URL, settings)
	service := app.NewService(client, client, func() time.Time {
		return time.Date(2026, 7, 21, 12, 0, 0, 0, time.UTC)
	})
	router := chi.NewRouter()
	httptransport.RegisterRoutes(router, httptransport.NewHandler(service))
	body := []byte(`{"guestId":"` + guestID.String() + `","roomId":"` + roomID.String() + `","guestCount":1,"nights":2}`)

	assertGuestScoreDegraded(t, evaluateGuestScore(t, router, body))
	if got := guestRequests.Load(); got != 2 {
		t.Fatalf("GuestService requests before open circuit = %d, want 2", got)
	}

	for range 3 {
		assertGuestScoreDegraded(t, evaluateGuestScore(t, router, body))
	}

	if got := guestRequests.Load(); got != 2 {
		t.Fatalf("GuestService requests after open circuit = %d, want 2", got)
	}
	if got := roomRequests.Load(); got != 4 {
		t.Fatalf("HotelService requests = %d, want 4", got)
	}
}

func evaluateGuestScore(t *testing.T, handler http.Handler, body []byte) app.Evaluation {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/guest-score/evaluate", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("GuestScore response status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	var evaluation app.Evaluation
	if err := json.Unmarshal(response.Body.Bytes(), &evaluation); err != nil {
		t.Fatalf("decode GuestScore response: %v", err)
	}
	return evaluation
}

func assertGuestScoreDegraded(t *testing.T, evaluation app.Evaluation) {
	t.Helper()
	if !evaluation.Degraded {
		t.Fatalf("evaluation is not degraded: %+v", evaluation)
	}
	if !slices.Contains(evaluation.Reasons, "guest_signal_unavailable") {
		t.Fatalf("evaluation reasons = %v, want guest_signal_unavailable", evaluation.Reasons)
	}
}
