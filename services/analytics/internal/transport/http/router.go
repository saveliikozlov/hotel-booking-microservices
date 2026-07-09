package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(r chi.Router, h *Handler) {
	RegisterAdminRoutes(r, h)
}

func RegisterAdminRoutes(r chi.Router, h *Handler) {
	r.Get("/analytics/hotels-by-city", h.HotelsByCity)
	r.Get("/analytics/hotel-capacity", h.HotelCapacity)
	r.Get("/analytics/room-price-summary", h.RoomPriceSummary)
	r.Get("/analytics/guests-summary", h.GuestsSummary)
}

func RegisterAuthenticatedRoutes(r chi.Router, h *Handler, middlewares ...func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		for _, m := range middlewares {
			r.Use(m)
		}
		RegisterAdminRoutes(r, h)
	})
}
