package http

import (
	"crypto/subtle"
	"net/http"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/httpjson"
	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(r chi.Router, h *Handler) {
	RegisterAdminRoutes(r, h)
	RegisterGuestScoreRoutes(r, h)
}

func RegisterAdminRoutes(r chi.Router, h *Handler) {
	r.Get("/analytics/hotels-by-city", h.HotelsByCity)
	r.Get("/analytics/hotel-capacity", h.HotelCapacity)
	r.Get("/analytics/room-price-summary", h.RoomPriceSummary)
	r.Get("/analytics/guests-summary", h.GuestsSummary)
}

func RegisterGuestScoreRoutes(r chi.Router, h *Handler) {
	r.Get("/analytics/guest-booking-summary", h.GuestBookingSummary)
}

func RegisterInternalRoutes(r chi.Router, h *Handler, token string) {
	r.Group(func(r chi.Router) {
		r.Use(internalTokenMiddleware(token))
		RegisterGuestScoreRoutes(r, h)
	})
}

func RegisterAuthenticatedRoutes(r chi.Router, h *Handler, middlewares ...func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		for _, m := range middlewares {
			r.Use(m)
		}
		RegisterAdminRoutes(r, h)
	})
}

func internalTokenMiddleware(token string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got := r.Header.Get("X-Internal-Token")
			if token == "" || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
				httpjson.WriteError(w, http.StatusUnauthorized, "unauthorized", "internal token is required")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
