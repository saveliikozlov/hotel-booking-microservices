package http_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/analytics/internal/app"
	transport "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/analytics/internal/transport/http"
)

type fakeService struct {
	cities     []app.HotelsByCity
	capacity   []app.HotelCapacity
	roomPrices []app.RoomPriceSummary
	guests     app.GuestsSummary
	booking    app.GuestBookingSummary
	err        error
}

func (f fakeService) HotelsByCity(context.Context) ([]app.HotelsByCity, error) {
	return f.cities, f.err
}

func (f fakeService) HotelCapacity(context.Context) ([]app.HotelCapacity, error) {
	return f.capacity, f.err
}

func (f fakeService) RoomPriceSummary(context.Context) ([]app.RoomPriceSummary, error) {
	return f.roomPrices, f.err
}

func (f fakeService) GuestsSummary(context.Context) (app.GuestsSummary, error) {
	return f.guests, f.err
}

func (f fakeService) GuestBookingSummary(_ context.Context, guestID string) (app.GuestBookingSummary, error) {
	result := f.booking
	result.GuestID = guestID
	return result, f.err
}

func newRouter(s transport.AnalyticsService) *chi.Mux {
	r := chi.NewRouter()
	transport.RegisterRoutes(r, transport.NewHandler(s))
	return r
}

func TestHotelsByCityReturnsRows(t *testing.T) {
	r := newRouter(fakeService{cities: []app.HotelsByCity{{City: "Kyiv", HotelCount: 4}}})

	req := httptest.NewRequest(http.MethodGet, "/analytics/hotels-by-city", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var rows []app.HotelsByCity
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(rows) != 1 || rows[0].City != "Kyiv" || rows[0].HotelCount != 4 {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestHotelCapacityReturnsRows(t *testing.T) {
	r := newRouter(fakeService{capacity: []app.HotelCapacity{{HotelID: "h1", HotelName: "Grand", City: "Kyiv", RoomCount: 3, TotalCapacity: 9}}})

	req := httptest.NewRequest(http.MethodGet, "/analytics/hotel-capacity", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var rows []app.HotelCapacity
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(rows) != 1 || rows[0].TotalCapacity != 9 {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestRoomPriceSummaryReturnsRows(t *testing.T) {
	r := newRouter(fakeService{roomPrices: []app.RoomPriceSummary{{
		RoomType:          "Double",
		RoomCount:         2,
		MinPriceCents:     9000,
		MaxPriceCents:     12000,
		AveragePriceCents: 10500,
	}}})

	req := httptest.NewRequest(http.MethodGet, "/analytics/room-price-summary", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var rows []app.RoomPriceSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(rows) != 1 || rows[0].RoomType != "Double" || rows[0].AveragePriceCents != 10500 {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestGuestsSummaryReturnsAggregate(t *testing.T) {
	r := newRouter(fakeService{guests: app.GuestsSummary{
		TotalGuests:             2,
		GuestsCreatedLast30Days: 1,
		UniqueEmailDomains:      2,
	}})

	req := httptest.NewRequest(http.MethodGet, "/analytics/guests-summary", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var summary app.GuestsSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &summary); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if summary.TotalGuests != 2 || summary.GuestsCreatedLast30Days != 1 || summary.UniqueEmailDomains != 2 {
		t.Fatalf("summary = %+v", summary)
	}
}

func TestGuestBookingSummaryReturnsAggregate(t *testing.T) {
	r := newRouter(fakeService{booking: app.GuestBookingSummary{
		CompletedBookings: 3,
		CancelledBookings: 1,
		RecentBookings:    1,
	}})

	req := httptest.NewRequest(http.MethodGet, "/analytics/guest-booking-summary?guestId=guest-1", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var summary app.GuestBookingSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &summary); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if summary.GuestID != "guest-1" || summary.CompletedBookings != 3 || summary.CancelledBookings != 1 || summary.RecentBookings != 1 {
		t.Fatalf("summary = %+v", summary)
	}
}

func TestGuestBookingSummaryRequiresGuestID(t *testing.T) {
	r := newRouter(fakeService{})

	req := httptest.NewRequest(http.MethodGet, "/analytics/guest-booking-summary", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestHandlerReturns503OnQueryError(t *testing.T) {
	r := newRouter(fakeService{err: errors.New("clickhouse down")})

	for _, path := range []string{"/analytics/hotels-by-city", "/analytics/hotel-capacity", "/analytics/room-price-summary", "/analytics/guests-summary", "/analytics/guest-booking-summary?guestId=guest-1"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("GET %s = %d, want 503", path, rec.Code)
		}
	}
}
