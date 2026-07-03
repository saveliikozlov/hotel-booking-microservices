package proxy_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	adminproxy "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/admin-gateway/internal/proxy"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/health"
	"github.com/go-chi/chi/v5"
)

func TestRegisterRoutesProxiesAdminRoutes(t *testing.T) {
	analytics := upstreamServer(t, "analytics")
	hotel := upstreamServer(t, "hotel")

	router := chi.NewRouter()
	adminproxy.RegisterRoutes(router, adminproxy.Targets{
		AnalyticsServiceURL: analytics.URL,
		HotelServiceURL:     hotel.URL,
	})

	tests := []struct {
		name       string
		path       string
		wantTarget string
		wantURI    string
	}{
		{name: "analytics collection rewrite", path: "/api/analytics/hotels-by-city?city=Kyiv", wantTarget: "analytics", wantURI: "/analytics/hotels-by-city?city=Kyiv"},
		{name: "analytics root rewrite", path: "/api/analytics", wantTarget: "analytics", wantURI: "/analytics"},
		{name: "hotel write", path: "/api/hotels/123", wantTarget: "hotel", wantURI: "/api/hotels/123"},
		{name: "room write", path: "/api/rooms/456", wantTarget: "hotel", wantURI: "/api/rooms/456"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
			}
			var got upstreamResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if got.Target != tt.wantTarget {
				t.Fatalf("target = %q, want %q", got.Target, tt.wantTarget)
			}
			if got.RequestURI != tt.wantURI {
				t.Fatalf("requestURI = %q, want %q", got.RequestURI, tt.wantURI)
			}
		})
	}
}

func TestRegisterRoutesReturnsNotFoundForUnknownAdminRoute(t *testing.T) {
	analytics := upstreamServer(t, "analytics")
	hotel := upstreamServer(t, "hotel")

	router := chi.NewRouter()
	adminproxy.RegisterRoutes(router, adminproxy.Targets{
		AnalyticsServiceURL: analytics.URL,
		HotelServiceURL:     hotel.URL,
	})

	req := httptest.NewRequest(http.MethodGet, "/api/bookings", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestRegisterRoutesLeavesHealthRoutesPublic(t *testing.T) {
	analytics := upstreamServer(t, "analytics")
	hotel := upstreamServer(t, "hotel")

	router := chi.NewRouter()
	health.RegisterLiveness(router)
	adminproxy.RegisterRoutes(router, adminproxy.Targets{
		AnalyticsServiceURL: analytics.URL,
		HotelServiceURL:     hotel.URL,
	}, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "auth middleware ran", http.StatusTeapot)
		})
	})

	for _, path := range []string{"/healthz", "/readyz"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200; body = %s", path, rec.Code, rec.Body.String())
		}
	}
}

type upstreamResponse struct {
	Target     string `json:"target"`
	RequestURI string `json:"requestUri"`
}

func upstreamServer(t *testing.T, target string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(upstreamResponse{
			Target:     target,
			RequestURI: r.URL.RequestURI(),
		})
	}))
	t.Cleanup(server.Close)
	return server
}
