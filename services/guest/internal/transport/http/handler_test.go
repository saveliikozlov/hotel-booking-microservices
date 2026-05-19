package httptransport

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"booking/services/guest/internal/app"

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

type fakeGuestService struct {
	guests    []app.Guest
	listCalls int
}

func (f *fakeGuestService) List(context.Context) ([]app.Guest, error) {
	f.listCalls++
	return f.guests, nil
}
func (f *fakeGuestService) Get(context.Context, uuid.UUID) (app.Guest, error) {
	return app.Guest{}, nil
}
func (f *fakeGuestService) GetByEmail(context.Context, string) (app.Guest, error) {
	return app.Guest{}, nil
}
func (f *fakeGuestService) Create(context.Context, app.CreateGuestArgs) (app.Guest, error) {
	return app.Guest{}, nil
}
func (f *fakeGuestService) Update(context.Context, uuid.UUID, app.UpdateGuestArgs) (app.Guest, error) {
	return app.Guest{}, nil
}
func (f *fakeGuestService) Delete(context.Context, uuid.UUID) error { return nil }
