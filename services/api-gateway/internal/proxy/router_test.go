package proxy_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	gatewayproxy "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/api-gateway/internal/proxy"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/health"
	"github.com/go-chi/chi/v5"
)

func TestRegisterRoutesProxiesUserRoutes(t *testing.T) {
	hotel := upstreamServer(t, "hotel")
	booking := upstreamServer(t, "booking")
	guestScore := upstreamServer(t, "guest-score")

	router := chi.NewRouter()
	gatewayproxy.RegisterRoutes(router, gatewayproxy.Targets{
		HotelServiceURL:      hotel.URL,
		BookingServiceURL:    booking.URL,
		GuestScoreServiceURL: guestScore.URL,
	})

	tests := []struct {
		name       string
		path       string
		wantTarget string
	}{
		{name: "hotels collection", path: "/api/hotels?city=Kyiv", wantTarget: "hotel"},
		{name: "hotel resource", path: "/api/hotels/123?expand=rooms", wantTarget: "hotel"},
		{name: "rooms collection", path: "/api/rooms?type=single", wantTarget: "hotel"},
		{name: "room resource", path: "/api/rooms/456", wantTarget: "hotel"},
		{name: "bookings collection", path: "/api/bookings?status=active", wantTarget: "booking"},
		{name: "booking resource", path: "/api/bookings/789", wantTarget: "booking"},
		{name: "guest score evaluate", path: "/guest-score/evaluate", wantTarget: "guest-score"},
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
			if got.RequestURI != tt.path {
				t.Fatalf("requestURI = %q, want %q", got.RequestURI, tt.path)
			}
		})
	}
}

func TestRegisterRoutesReturnsNotFoundForUnknownRoute(t *testing.T) {
	hotel := upstreamServer(t, "hotel")
	booking := upstreamServer(t, "booking")
	guestScore := upstreamServer(t, "guest-score")

	router := chi.NewRouter()
	gatewayproxy.RegisterRoutes(router, gatewayproxy.Targets{
		HotelServiceURL:      hotel.URL,
		BookingServiceURL:    booking.URL,
		GuestScoreServiceURL: guestScore.URL,
	})

	req := httptest.NewRequest(http.MethodGet, "/api/guests", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestRegisterRoutesLeavesHealthRoutesPublic(t *testing.T) {
	hotel := upstreamServer(t, "hotel")
	booking := upstreamServer(t, "booking")
	guestScore := upstreamServer(t, "guest-score")

	router := chi.NewRouter()
	health.RegisterLiveness(router)
	gatewayproxy.RegisterRoutes(router, gatewayproxy.Targets{
		HotelServiceURL:      hotel.URL,
		BookingServiceURL:    booking.URL,
		GuestScoreServiceURL: guestScore.URL,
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
