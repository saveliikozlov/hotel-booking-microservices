package httptransport

import (
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/hotel/internal/observability/correlation"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/httpjson"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func RegisterRoutes(r chi.Router, handler *Handler) {
	r.Route("/", func(r chi.Router) {
		r.Use(middleware.StripSlashes)
		r.Use(middleware.RequestID, middleware.RealIP, middleware.Logger, correlation.Recoverer)
		r.NotFound(httpjson.NotFoundHandler)
		r.MethodNotAllowed(httpjson.MethodNotAllowedHandler)
		r.Get("/api/hotels", handler.listHotels)
		r.Post("/api/hotels", handler.createHotel)
		r.Get("/api/hotels/{id}", handler.getHotel)
		r.Put("/api/hotels/{id}", handler.updateHotel)
		r.Delete("/api/hotels/{id}", handler.deleteHotel)
		r.Get("/api/rooms", handler.listRooms)
		r.Post("/api/rooms", handler.createRoom)
		r.Get("/api/rooms/{id}", handler.getRoom)
		r.Put("/api/rooms/{id}", handler.updateRoom)
		r.Delete("/api/rooms/{id}", handler.deleteRoom)
	})
}

func NewRouter(service Service) chi.Router {
	r := chi.NewRouter()
	RegisterRoutes(r, NewHandler(service))
	return r
}
