package http

import "github.com/go-chi/chi/v5"

func RegisterRoutes(r chi.Router, h *Handler) {
	r.Get("/analytics/hotels-by-city", h.HotelsByCity)
	r.Get("/analytics/hotel-capacity", h.HotelCapacity)
	r.Get("/analytics/room-price-summary", h.RoomPriceSummary)
	r.Get("/analytics/guests-summary", h.GuestsSummary)
}
