package http

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/analytics/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/httpjson"
)

type AnalyticsService interface {
	HotelsByCity(ctx context.Context) ([]app.HotelsByCity, error)
	HotelCapacity(ctx context.Context) ([]app.HotelCapacity, error)
	RoomPriceSummary(ctx context.Context) ([]app.RoomPriceSummary, error)
	GuestsSummary(ctx context.Context) (app.GuestsSummary, error)
	GuestBookingSummary(ctx context.Context, guestID string) (app.GuestBookingSummary, error)
}

type Handler struct {
	service AnalyticsService
}

func NewHandler(service AnalyticsService) *Handler {
	return &Handler{service: service}
}

func (h *Handler) HotelsByCity(w http.ResponseWriter, r *http.Request) {
	rows, err := h.service.HotelsByCity(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "hotels-by-city query failed", "error", err)
		httpjson.WriteError(w, http.StatusServiceUnavailable, "analytics_unavailable", "analytics store is unavailable")
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, rows)
}

func (h *Handler) HotelCapacity(w http.ResponseWriter, r *http.Request) {
	rows, err := h.service.HotelCapacity(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "hotel-capacity query failed", "error", err)
		httpjson.WriteError(w, http.StatusServiceUnavailable, "analytics_unavailable", "analytics store is unavailable")
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, rows)
}

func (h *Handler) RoomPriceSummary(w http.ResponseWriter, r *http.Request) {
	rows, err := h.service.RoomPriceSummary(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "room-price-summary query failed", "error", err)
		httpjson.WriteError(w, http.StatusServiceUnavailable, "analytics_unavailable", "analytics store is unavailable")
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, rows)
}

func (h *Handler) GuestsSummary(w http.ResponseWriter, r *http.Request) {
	summary, err := h.service.GuestsSummary(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "guests-summary query failed", "error", err)
		httpjson.WriteError(w, http.StatusServiceUnavailable, "analytics_unavailable", "analytics store is unavailable")
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, summary)
}

func (h *Handler) GuestBookingSummary(w http.ResponseWriter, r *http.Request) {
	guestID := r.URL.Query().Get("guestId")
	if guestID == "" {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "guestId is required")
		return
	}
	summary, err := h.service.GuestBookingSummary(r.Context(), guestID)
	if err != nil {
		slog.ErrorContext(r.Context(), "guest-booking-summary query failed", "error", err)
		httpjson.WriteError(w, http.StatusServiceUnavailable, "analytics_unavailable", "analytics store is unavailable")
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, summary)
}
