package http_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	transport "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/analytics/internal/transport/http"
	gatewayauth "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/auth"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/httpjson"

	"github.com/go-chi/chi/v5"
)

func authStub(principal *gatewayauth.Principal) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") == "" {
				httpjson.WriteError(w, http.StatusUnauthorized, "unauthorized", "bearer token is required")
				return
			}
			if principal != nil {
				r = r.WithContext(gatewayauth.WithPrincipal(r.Context(), *principal))
			}
			next.ServeHTTP(w, r)
		})
	}
}

func newAuthedRouter(principal *gatewayauth.Principal) *chi.Mux {
	r := chi.NewRouter()
	transport.RegisterAuthenticatedRoutes(r, transport.NewHandler(fakeService{}), authStub(principal), gatewayauth.RequireRole("admin"))
	return r
}

func TestAnalyticsRejectsMissingToken(t *testing.T) {
	r := newAuthedRouter(&gatewayauth.Principal{Roles: []string{"admin"}})

	req := httptest.NewRequest(http.MethodGet, "/analytics/hotels-by-city", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestAnalyticsForbidsCustomerToken(t *testing.T) {
	r := newAuthedRouter(&gatewayauth.Principal{Subject: "alice-sub", Roles: []string{"customer"}})

	req := httptest.NewRequest(http.MethodGet, "/analytics/hotels-by-city", nil)
	req.Header.Set("Authorization", "Bearer alice")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func TestAnalyticsAllowsAdminToken(t *testing.T) {
	r := newAuthedRouter(&gatewayauth.Principal{Subject: "bob-sub", Roles: []string{"admin", "customer"}})

	req := httptest.NewRequest(http.MethodGet, "/analytics/hotels-by-city", nil)
	req.Header.Set("Authorization", "Bearer bob")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
}
