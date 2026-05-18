package hotel

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestAvailabilityClientCallsBookingService(t *testing.T) {
	roomID := uuid.New()
	client := &HTTPBookingClient{
		baseURL: "http://booking-service:5002",
		client: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path != "/api/bookings/availability" {
				t.Fatalf("path = %s", r.URL.Path)
			}
			if got := r.URL.Query().Get("roomId"); got != roomID.String() {
				t.Fatalf("roomId = %s", got)
			}
			if got := r.URL.Query().Get("checkIn"); got != "2099-06-01" {
				t.Fatalf("checkIn = %s", got)
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"roomId":"` + roomID.String() + `","checkInDate":"2099-06-01","checkOutDate":"2099-06-03","available":true}`)),
			}, nil
		})},
	}

	result, err := client.CheckAvailability(context.Background(), roomID, "2099-06-01", "2099-06-03")
	if err != nil {
		t.Fatalf("CheckAvailability error = %v", err)
	}
	if !result.Available {
		t.Fatal("available = false, want true")
	}
}

func TestAvailabilityClientReturnsStatusError(t *testing.T) {
	client := &HTTPBookingClient{
		baseURL: "http://booking-service:5002",
		client: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusBadRequest,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"error":{"code":"validation_error","message":"checkInDate must not be in the past"}}`)),
			}, nil
		})},
	}

	_, err := client.CheckAvailability(context.Background(), uuid.New(), "2026-05-17", "2026-05-19")
	if err == nil {
		t.Fatal("expected error")
	}
	var statusErr DownstreamStatusError
	if !errors.As(err, &statusErr) {
		t.Fatalf("error type = %T, want DownstreamStatusError", err)
	}
	if statusErr.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", statusErr.StatusCode, http.StatusBadRequest)
	}
	if statusErr.Code != "validation_error" {
		t.Fatalf("code = %q", statusErr.Code)
	}
}

func TestInvalidRoomIDReturnsStandardValidationError(t *testing.T) {
	handler := NewHandler(nil, nil)
	router := chi.NewRouter()
	handler.RegisterRoutes(router)

	req := httptest.NewRequest(http.MethodGet, "/api/rooms/not-a-uuid/availability?checkIn=2099-06-01&checkOut=2099-06-03", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if !strings.Contains(rec.Body.String(), `"code":"validation_error"`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}
