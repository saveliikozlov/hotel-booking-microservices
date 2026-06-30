package httptransport

import (
	"net/http"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/httpjson"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func RegisterRoutes(r chi.Router, handler *Handler) {
	r.Route("/", func(r chi.Router) {
		r.Use(middleware.StripSlashes)
		r.Use(middleware.RequestID, middleware.RealIP, middleware.Logger, middleware.Recoverer)
		r.Use(CorrelationIDMiddleware)
		r.Use(SpanNameMiddleware)
		r.NotFound(httpjson.NotFoundHandler)
		r.MethodNotAllowed(httpjson.MethodNotAllowedHandler)
		r.Get("/api/bookings", handler.list)
		r.Post("/api/bookings", handler.create)
		r.Get("/api/bookings/availability", handler.availability)
		r.Get("/api/bookings/{id}", handler.get)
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

func RegisterAuthenticatedRoutes(r chi.Router, handler *Handler, authenticate func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(authenticate)
		RegisterRoutes(r, handler)
	})
}
