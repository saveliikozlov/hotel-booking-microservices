//go:build integration

package httpclient_test

import (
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

func TestGuestScoreTimeoutCutsOffSlowParallelLegEndToEnd(t *testing.T) {
	guestID := uuid.MustParse("f2570722-f904-4e9f-be64-e13c6bcefc5e")
	roomID := uuid.MustParse("28b9efb7-e076-4dda-9693-5589e05115a3")
	var guestRequests atomic.Uint32
	var roomRequests atomic.Uint32
	roomCancelled := make(chan struct{}, 1)

	downstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/guests/" + guestID.String():
			guestRequests.Add(1)
			writeJSON(t, w, map[string]any{
				"id":        guestID,
				"email":     "timeout@example.com",
				"phone":     "+380501234567",
				"createdAt": "2025-01-01T12:00:00Z",
			})
		case "/api/rooms/" + roomID.String():
			roomRequests.Add(1)
			select {
			case <-r.Context().Done():
				roomCancelled <- struct{}{}
			case <-time.After(2 * time.Second):
				writeJSON(t, w, map[string]any{
					"id":                 roomID,
					"type":               "Double",
					"pricePerNightCents": 12500,
					"maxGuests":          2,
				})
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(downstream.Close)

	settings := resilience.DefaultSettings()
	settings.MaxRetries = 0
	settings.PerAttemptTimeout = 75 * time.Millisecond
	settings.TotalRequestTimeout = 750 * time.Millisecond

	client := httpclient.NewWithSettings(downstream.URL, downstream.URL, settings)
	service := app.NewService(client, client, func() time.Time {
		return time.Date(2026, 7, 21, 12, 0, 0, 0, time.UTC)
	})
	router := chi.NewRouter()
	httptransport.RegisterRoutes(router, httptransport.NewHandler(service))
	body := []byte(`{"guestId":"` + guestID.String() + `","roomId":"` + roomID.String() + `","guestCount":1,"nights":2}`)

	startedAt := time.Now()
	evaluation := evaluateGuestScore(t, router, body)
	elapsed := time.Since(startedAt)

	if !evaluation.Degraded {
		t.Fatalf("evaluation is not degraded: %+v", evaluation)
	}
	if !slices.Contains(evaluation.Reasons, "room_signal_unavailable") {
		t.Fatalf("evaluation reasons = %v, want room_signal_unavailable", evaluation.Reasons)
	}
	if slices.Contains(evaluation.Reasons, "guest_signal_unavailable") {
		t.Fatalf("evaluation reasons = %v, guest leg was expected to succeed", evaluation.Reasons)
	}
	if elapsed >= settings.TotalRequestTimeout/2 {
		t.Fatalf("GuestScore request took %s, want less than %s", elapsed, settings.TotalRequestTimeout/2)
	}
	if got := guestRequests.Load(); got != 1 {
		t.Fatalf("GuestService requests = %d, want 1", got)
	}
	if got := roomRequests.Load(); got != 1 {
		t.Fatalf("HotelService requests = %d, want 1", got)
	}
	select {
	case <-roomCancelled:
	case <-time.After(250 * time.Millisecond):
		t.Fatal("HotelService request context was not cancelled")
	}
}
