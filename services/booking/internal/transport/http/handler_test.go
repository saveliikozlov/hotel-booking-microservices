package httptransport

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/clock"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/pagination"

	"github.com/google/uuid"
)

var fixedNow = time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

func TestBookingUnknownRouteReturnsJSONNotFound(t *testing.T) {
	router := NewRouter(app.NewService(&fakeStore{}, nil, nil, nil, app.Metrics{}))
	req := httptest.NewRequest(http.MethodGet, "/api/nonexistent", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content-type = %q, want application/json", ct)
	}
	if !strings.Contains(rec.Body.String(), `"code":"not_found"`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestCreateRejectsMissingGuestsBeforeCallingDependencies(t *testing.T) {
	fixedClk := clock.Clock(func() time.Time { return fixedNow })
	router := NewRouter(app.NewService(&fakeStore{}, nil, nil, fixedClk, app.Metrics{}))

	body := `{"roomId":"` + uuid.NewString() + `","guestIds":[],"checkInDate":"2099-06-01","checkOutDate":"2099-06-03"}`
	req := httptest.NewRequest(http.MethodPost, "/api/bookings", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if !strings.Contains(rec.Body.String(), `"code":"validation_error"`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

type fakeStore struct{}

func (f *fakeStore) List(context.Context, pagination.Page) ([]app.Booking, error) { return nil, nil }
func (f *fakeStore) Get(context.Context, uuid.UUID) (app.Booking, error) {
	return app.Booking{}, nil
}
func (f *fakeStore) HasActiveOverlap(context.Context, uuid.UUID, time.Time, time.Time, time.Time) (bool, error) {
	return false, nil
}
func (f *fakeStore) CreatePending(context.Context, uuid.UUID, time.Time, time.Time, int, []uuid.UUID, time.Time) (app.Booking, error) {
	return app.Booking{}, nil
}
func (f *fakeStore) Confirm(context.Context, uuid.UUID, time.Time) (app.Booking, error) {
	return app.Booking{}, nil
}
func (f *fakeStore) Cancel(context.Context, uuid.UUID, time.Time) (app.Booking, error) {
	return app.Booking{}, nil
}
func (f *fakeStore) Complete(context.Context, uuid.UUID) (app.Booking, error) {
	return app.Booking{}, nil
}
func (f *fakeStore) Delete(context.Context, uuid.UUID) error { return nil }
