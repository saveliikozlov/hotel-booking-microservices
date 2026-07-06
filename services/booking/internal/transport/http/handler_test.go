package httptransport

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	gatewayauth "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/auth"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/clock"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/httpjson"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/pagination"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

var fixedNow = time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

func TestBookingUnknownRouteReturnsJSONNotFound(t *testing.T) {
	router := NewRouter(&fakeService{})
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

func TestRegisterAuthenticatedRoutesRequiresAuthForBookingAPI(t *testing.T) {
	router := chi.NewRouter()
	RegisterAuthenticatedRoutes(router, NewHandler(&fakeService{}), requireTestBearer)

	req := httptest.NewRequest(http.MethodGet, "/api/bookings", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if !strings.Contains(rec.Body.String(), `"code":"unauthorized"`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestRegisterAuthenticatedRoutesAllowsAuthenticatedBookingAPI(t *testing.T) {
	router := chi.NewRouter()
	RegisterAuthenticatedRoutes(router, NewHandler(&fakeService{}), requireTestBearer)

	req := httptest.NewRequest(http.MethodGet, "/api/bookings", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestCreateRejectsMissingGuestsBeforeCallingDependencies(t *testing.T) {
	fixedClk := clock.Clock(func() time.Time { return fixedNow })
	router := NewRouter(app.NewService(&fakeStore{}, &fakeSagaRepo{}, nil, nil, fixedClk, app.Metrics{}))

	body := `{"roomId":"` + uuid.NewString() + `","guestIds":[],"checkInDate":"2099-06-01","checkOutDate":"2099-06-03"}`
	req := httptest.NewRequest(http.MethodPost, "/api/bookings", bytes.NewBufferString(body))
	req = req.WithContext(gatewayauth.WithPrincipal(req.Context(), gatewayauth.Principal{Subject: "alice-sub"}))
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if !strings.Contains(rec.Body.String(), `"code":"validation_error"`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestCreateReturns202WithLocation(t *testing.T) {
	bookingID := uuid.New()
	svc := &fakeService{
		createResult: app.Booking{
			ID:     bookingID,
			Status: app.StatusPending,
		},
	}
	router := NewRouter(svc)

	body := `{"roomId":"` + uuid.NewString() + `","guestIds":["` + uuid.NewString() + `"],"checkInDate":"2099-06-01","checkOutDate":"2099-06-03"}`
	req := httptest.NewRequest(http.MethodPost, "/api/bookings", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", rec.Code)
	}
	if loc := rec.Header().Get("Location"); !strings.Contains(loc, bookingID.String()) {
		t.Fatalf("Location = %q, want to contain %s", loc, bookingID)
	}
	if corr := rec.Header().Get("X-Correlation-Id"); corr == "" {
		t.Fatal("X-Correlation-Id header missing")
	} else {
		var result struct {
			CorrelationID string `json:"correlationId"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&result); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if result.CorrelationID != corr {
			t.Fatalf("body correlationId = %q, want header value %q", result.CorrelationID, corr)
		}
	}
}

func TestCreateReturnsServiceUnavailableWhenRoomReplicaFails(t *testing.T) {
	router := NewRouter(&fakeService{createErr: app.ErrRoomReplicaUnavailable})
	body := `{"roomId":"` + uuid.NewString() + `","guestIds":["` + uuid.NewString() + `"],"checkInDate":"2099-06-01","checkOutDate":"2099-06-03"}`
	req := httptest.NewRequest(http.MethodPost, "/api/bookings", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
	if !strings.Contains(rec.Body.String(), `"code":"replica_unavailable"`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestGetReturnsSagaView(t *testing.T) {
	bookingID := uuid.New()
	sagaState := app.SagaReservingRoom
	reason := "room_unavailable: room already reserved"
	svc := &fakeService{
		getViewResult:     app.Booking{ID: bookingID, Status: app.StatusPending},
		getViewSagaResult: &app.SagaView{State: sagaState, CorrelationID: "corr-1", FailureReason: &reason},
	}
	router := NewRouter(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/bookings/"+bookingID.String(), nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	bodyBytes := rec.Body.Bytes()
	var result BookingView
	if err := json.Unmarshal(bodyBytes, &result); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if result.Saga == nil {
		t.Fatal("saga is nil in response")
	}
	if result.Saga.State != sagaState {
		t.Fatalf("saga.state = %q, want %q", result.Saga.State, sagaState)
	}
	if !strings.Contains(string(bodyBytes), `"cancellationReason":"room_unavailable: room already reserved"`) {
		t.Fatalf("body does not expose cancellationReason: %s", bodyBytes)
	}
}

type fakeService struct {
	createResult      app.Booking
	createErr         error
	getViewResult     app.Booking
	getViewSagaResult *app.SagaView
}

func (f *fakeService) List(context.Context, pagination.Page) ([]app.Booking, error) { return nil, nil }
func (f *fakeService) GetView(context.Context, uuid.UUID) (app.Booking, *app.SagaView, error) {
	return f.getViewResult, f.getViewSagaResult, nil
}
func (f *fakeService) Create(_ context.Context, _ app.CreateBookingArgs) (app.Booking, error) {
	return f.createResult, f.createErr
}
func (f *fakeService) Availability(context.Context, app.CheckAvailabilityArgs) (app.Availability, error) {
	return app.Availability{}, nil
}
func (f *fakeService) Cancel(context.Context, uuid.UUID) (app.Booking, error) {
	return app.Booking{}, nil
}
func (f *fakeService) Complete(context.Context, uuid.UUID) (app.Booking, error) {
	return app.Booking{}, nil
}
func (f *fakeService) Delete(context.Context, uuid.UUID) error { return nil }

type fakeStore struct{}

func (f *fakeStore) List(context.Context, pagination.Page) ([]app.Booking, error) { return nil, nil }
func (f *fakeStore) ListByOwner(context.Context, string, pagination.Page) ([]app.Booking, error) {
	return nil, nil
}
func (f *fakeStore) Get(context.Context, uuid.UUID) (app.Booking, error) {
	return app.Booking{}, nil
}
func (f *fakeStore) GetWithSaga(context.Context, uuid.UUID) (app.Booking, *app.SagaView, error) {
	return app.Booking{}, nil, nil
}
func (f *fakeStore) HasActiveOverlap(context.Context, uuid.UUID, time.Time, time.Time) (bool, error) {
	return false, nil
}
func (f *fakeStore) CreatePendingSaga(context.Context, string, uuid.UUID, time.Time, time.Time, int, []uuid.UUID, bool, time.Time) (app.Booking, error) {
	return app.Booking{}, nil
}
func (f *fakeStore) Cancel(context.Context, uuid.UUID, time.Time) (app.Booking, error) {
	return app.Booking{}, nil
}
func (f *fakeStore) Complete(context.Context, uuid.UUID) (app.Booking, error) {
	return app.Booking{}, nil
}
func (f *fakeStore) Delete(context.Context, uuid.UUID) error { return nil }

type fakeSagaRepo struct{}

func (f *fakeSagaRepo) Advance(context.Context, uuid.UUID, string, uuid.UUID, func(app.Saga, app.Booking) (app.SagaStep, bool, error)) (app.SagaAdvanceResult, error) {
	return app.SagaAdvanceResult{}, nil
}

func requireTestBearer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			httpjson.WriteError(w, http.StatusUnauthorized, "unauthorized", "bearer token is required")
			return
		}
		next.ServeHTTP(w, r)
	})
}
