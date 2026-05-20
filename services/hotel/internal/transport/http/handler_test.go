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

func TestUnknownRouteReturnsJSONNotFound(t *testing.T) {
	router := NewRouter(nil)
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

func TestWrongMethodReturnsJSONMethodNotAllowed(t *testing.T) {
	router := NewRouter(nil)
	req := httptest.NewRequest(http.MethodDelete, "/api/hotels", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
	if !strings.Contains(rec.Body.String(), `"code":"method_not_allowed"`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestCreateRoomDuplicateReturnsContextualMessage(t *testing.T) {
	svc := &fakeHotelService{createRoomErr: app.ErrDuplicate}
	router := NewRouter(svc)
	body := `{"hotelId":"11111111-1111-1111-1111-111111111111","roomNumber":"101","type":"Double","pricePerNightCents":10000,"maxGuests":2}`
	req := httptest.NewRequest(http.MethodPost, "/api/rooms", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusConflict)
	}
	if !strings.Contains(rec.Body.String(), "room number already exists") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestDeleteHotelReferencedReturnsContextualMessage(t *testing.T) {
	svc := &fakeHotelService{deleteHotelErr: app.ErrReferenced}
	router := NewRouter(svc)
	req := httptest.NewRequest(http.MethodDelete, "/api/hotels/11111111-1111-1111-1111-111111111111", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusConflict)
	}
	if !strings.Contains(rec.Body.String(), "referenced") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

type fakeHotelService struct {
	hotels          []app.Hotel
	listHotelsCalls int
	createRoomErr   error
	deleteHotelErr  error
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
func (f *fakeHotelService) DeleteHotel(context.Context, uuid.UUID) error { return f.deleteHotelErr }
func (f *fakeHotelService) ListRooms(_ context.Context, _ *uuid.UUID, _ pagination.Page) ([]app.Room, error) {
	return nil, nil
}
func (f *fakeHotelService) GetRoom(context.Context, uuid.UUID) (app.Room, error) {
	return app.Room{}, nil
}
func (f *fakeHotelService) CreateRoom(context.Context, app.CreateRoomArgs) (app.Room, error) {
	return app.Room{}, f.createRoomErr
}
func (f *fakeHotelService) UpdateRoom(context.Context, uuid.UUID, app.UpdateRoomArgs) (app.Room, error) {
	return app.Room{}, nil
}
func (f *fakeHotelService) DeleteRoom(context.Context, uuid.UUID) error { return nil }
