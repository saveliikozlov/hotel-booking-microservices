package httptransport

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/hotel/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/pagination"

	"github.com/google/uuid"
)

func TestInvalidRoomIDReturnsStandardValidationError(t *testing.T) {
	router := NewRouter(nil)

	req := httptest.NewRequest(http.MethodGet, "/api/rooms/not-a-uuid", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if !strings.Contains(rec.Body.String(), `"code":"validation_error"`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestUpdateRoomRejectsHotelID(t *testing.T) {
	router := NewRouter(nil)

	body := `{"hotelId":"11111111-1111-1111-1111-111111111111","roomNumber":"102","type":"Double","pricePerNightCents":800000,"maxGuests":2}`
	req := httptest.NewRequest(http.MethodPut, "/api/rooms/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if !strings.Contains(rec.Body.String(), `"code":"validation_error"`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestListHotelsUsesService(t *testing.T) {
	service := &fakeHotelService{hotels: []app.Hotel{{Name: "Grand Kyiv Hotel"}}}
	router := NewRouter(service)

	req := httptest.NewRequest(http.MethodGet, "/api/hotels", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if service.listHotelsCalls != 1 {
		t.Fatalf("ListHotels calls = %d, want 1", service.listHotelsCalls)
	}
}

type fakeHotelService struct {
	hotels          []app.Hotel
	listHotelsCalls int
}

func (f *fakeHotelService) ListHotels(_ context.Context, _ pagination.Page, _ bool) ([]app.Hotel, error) {
	f.listHotelsCalls++
	return f.hotels, nil
}
func (f *fakeHotelService) GetHotel(context.Context, uuid.UUID, bool) (app.Hotel, error) {
	return app.Hotel{}, nil
}
func (f *fakeHotelService) CreateHotel(context.Context, app.CreateHotelArgs) (app.Hotel, error) {
	return app.Hotel{}, nil
}
func (f *fakeHotelService) UpdateHotel(context.Context, uuid.UUID, app.UpdateHotelArgs) (app.Hotel, error) {
	return app.Hotel{}, nil
}
func (f *fakeHotelService) DeleteHotel(context.Context, uuid.UUID) error { return nil }
func (f *fakeHotelService) ListRooms(_ context.Context, _ *uuid.UUID, _ pagination.Page) ([]app.Room, error) {
	return nil, nil
}
func (f *fakeHotelService) GetRoom(context.Context, uuid.UUID) (app.Room, error) {
	return app.Room{}, nil
}
func (f *fakeHotelService) CreateRoom(context.Context, app.CreateRoomArgs) (app.Room, error) {
	return app.Room{}, nil
}
func (f *fakeHotelService) UpdateRoom(context.Context, uuid.UUID, app.UpdateRoomArgs) (app.Room, error) {
	return app.Room{}, nil
}
func (f *fakeHotelService) DeleteRoom(context.Context, uuid.UUID) error { return nil }
