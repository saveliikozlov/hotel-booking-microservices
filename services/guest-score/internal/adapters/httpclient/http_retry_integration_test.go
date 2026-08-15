//go:build integration

package httpclient_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

func TestDavidGuestScoreRetriesTransientHotelFailuresEndToEnd(t *testing.T) {
	guestID := uuid.MustParse("a9e2f1dd-d165-42ef-a07b-02f1814b3666")
	roomID := uuid.MustParse("00ec550c-8f00-43b9-b7e1-260d417f3cec")
	var guestRequests atomic.Uint32
	var roomRequests atomic.Uint32

	downstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/guests/" + guestID.String():
			guestRequests.Add(1)
			writeJSON(t, w, map[string]any{
				"id":        guestID,
				"email":     "david.retry@example.com",
				"phone":     "+380501234567",
				"createdAt": "2026-01-01T12:00:00Z",
			})
		case "/api/rooms/" + roomID.String():
			attempt := roomRequests.Add(1)
			if attempt <= 2 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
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
	settings.MaxRetries = 2
	settings.RetryDelay = time.Millisecond
	settings.MaxRetryDelay = time.Millisecond
	settings.RetryJitterFactor = 0
	settings.PerAttemptTimeout = 500 * time.Millisecond
	settings.TotalRequestTimeout = time.Second

	client := httpclient.NewWithSettings(downstream.URL, downstream.URL, settings)
	service := app.NewService(client, client, func() time.Time {
		return time.Date(2026, 7, 21, 12, 0, 0, 0, time.UTC)
	})
	router := chi.NewRouter()
	httptransport.RegisterRoutes(router, httptransport.NewHandler(service))

	body := []byte(`{"guestId":"` + guestID.String() + `","roomId":"` + roomID.String() + `","guestCount":1,"nights":2}`)
	request := httptest.NewRequest(http.MethodPost, "/guest-score/evaluate", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("GuestScore response status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	var evaluation app.Evaluation
	if err := json.Unmarshal(response.Body.Bytes(), &evaluation); err != nil {
		t.Fatalf("decode GuestScore response: %v", err)
	}
	if evaluation.Degraded {
		t.Fatalf("evaluation is degraded after successful retry: %+v", evaluation)
	}
	if evaluation.GuestID != guestID || evaluation.RoomID != roomID || evaluation.Decision != app.DecisionApproved {
		t.Fatalf("evaluation = %+v, want approved result for guest %s and room %s", evaluation, guestID, roomID)
	}
	if got := guestRequests.Load(); got != 1 {
		t.Fatalf("GuestService requests = %d, want 1", got)
	}
	if got := roomRequests.Load(); got != 3 {
		t.Fatalf("HotelService requests = %d, want exactly 3 (503, 503, 200)", got)
	}
}

func writeJSON(t *testing.T, w http.ResponseWriter, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Errorf("encode stub response: %v", err)
	}
}
