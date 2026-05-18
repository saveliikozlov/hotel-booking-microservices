package booking

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestCreateRejectsMissingGuestsBeforeCallingDependencies(t *testing.T) {
	handler := NewHandler(nil, nil, nil)
	router := chi.NewRouter()
	handler.RegisterRoutes(router)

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

type fakeHotelClient struct {
	room RoomDetails
	err  error
}

func (f fakeHotelClient) GetRoom(context.Context, uuid.UUID) (RoomDetails, error) {
	return f.room, f.err
}

type fakeGuestClient struct {
	exists bool
	err    error
}

func (f fakeGuestClient) GuestExists(context.Context, uuid.UUID) (bool, error) {
	return f.exists, f.err
}
