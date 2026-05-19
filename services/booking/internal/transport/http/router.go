package httptransport

import (
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func RegisterRoutes(r chi.Router, handler *Handler) {
	r.Route("/", func(r chi.Router) {
		r.Use(middleware.RequestID, middleware.RealIP, middleware.Logger, middleware.Recoverer)
		r.Get("/api/bookings", handler.list)
		r.Post("/api/bookings", handler.create)
		r.Get("/api/bookings/availability", handler.availability)
		r.Get("/api/bookings/{id}", handler.get)
		r.Patch("/api/bookings/{id}/confirm", handler.confirm)
		r.Patch("/api/bookings/{id}/cancel", handler.cancel)
		r.Patch("/api/bookings/{id}/complete", handler.complete)
		r.Delete("/api/bookings/{id}", handler.delete)
	})
}

func NewRouter(service Service) chi.Router {
	r := chi.NewRouter()
	RegisterRoutes(r, NewHandler(service))
	return r
}
