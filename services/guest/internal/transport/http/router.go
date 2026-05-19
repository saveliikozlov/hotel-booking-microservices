package httptransport

import (
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func RegisterRoutes(r chi.Router, handler *Handler) {
	r.Route("/", func(r chi.Router) {
		r.Use(middleware.RequestID, middleware.RealIP, middleware.Logger, middleware.Recoverer)
		r.Get("/api/guests", handler.list)
		r.Post("/api/guests", handler.create)
		r.Get("/api/guests/by-email", handler.getByEmail)
		r.Post("/api/guests/exists", handler.checkExists)
		r.Get("/api/guests/{id}", handler.get)
		r.Put("/api/guests/{id}", handler.update)
		r.Delete("/api/guests/{id}", handler.delete)
	})
}

func NewRouter(service Service) chi.Router {
	r := chi.NewRouter()
	RegisterRoutes(r, NewHandler(service))
	return r
}
