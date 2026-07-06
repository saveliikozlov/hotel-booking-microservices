package httptransport

import "github.com/go-chi/chi/v5"

func RegisterRoutes(r chi.Router, h *Handler) {
	r.Post("/guest-score/evaluate", h.Evaluate)
}
