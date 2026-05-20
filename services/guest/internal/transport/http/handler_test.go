package httptransport

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/pagination"

	"github.com/google/uuid"
)

func TestListGuestsUsesService(t *testing.T) {
	service := &fakeGuestService{guests: []app.Guest{{FirstName: "Oleksii", LastName: "Melnyk"}}}
	router := NewRouter(service)

	req := httptest.NewRequest(http.MethodGet, "/api/guests", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if service.listCalls != 1 {
		t.Fatalf("List calls = %d, want 1", service.listCalls)
	}
}

func TestGuestUnknownRouteReturnsJSONNotFound(t *testing.T) {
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

func TestCreateGuestDuplicateEmailReturnsContextualMessage(t *testing.T) {
	svc := &fakeGuestService{createErr: app.ErrDuplicate}
	router := NewRouter(svc)
	body := `{"firstName":"Alice","lastName":"Smith","email":"alice@example.com","phone":"123"}`
	req := httptest.NewRequest(http.MethodPost, "/api/guests", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusConflict)
	}
	if !strings.Contains(rec.Body.String(), "email already exists") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestDeleteGuestReferencedReturnsContextualMessage(t *testing.T) {
	svc := &fakeGuestService{deleteErr: app.ErrReferenced}
	router := NewRouter(svc)
	req := httptest.NewRequest(http.MethodDelete, "/api/guests/11111111-1111-1111-1111-111111111111", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusConflict)
	}
	if !strings.Contains(rec.Body.String(), "referenced by a booking") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

type fakeGuestService struct {
	guests    []app.Guest
	listCalls int
	createErr error
	deleteErr error
}

func (f *fakeGuestService) List(_ context.Context, _ pagination.Page) ([]app.Guest, error) {
	f.listCalls++
	return f.guests, nil
}
func (f *fakeGuestService) Get(context.Context, uuid.UUID) (app.Guest, error) {
	return app.Guest{}, nil
}
func (f *fakeGuestService) GetByEmail(context.Context, string) (app.Guest, error) {
	return app.Guest{}, nil
}
func (f *fakeGuestService) ExistingIDs(context.Context, []uuid.UUID) ([]uuid.UUID, error) {
	return nil, nil
}
func (f *fakeGuestService) Create(context.Context, app.CreateGuestArgs) (app.Guest, error) {
	return app.Guest{}, f.createErr
}
func (f *fakeGuestService) Update(context.Context, uuid.UUID, app.UpdateGuestArgs) (app.Guest, error) {
	return app.Guest{}, nil
}
func (f *fakeGuestService) Delete(context.Context, uuid.UUID) error { return f.deleteErr }
