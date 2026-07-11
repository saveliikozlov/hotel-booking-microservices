package httptransport

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest-score/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/httpjson"
	"github.com/google/uuid"
)

type Service interface {
	Evaluate(ctx context.Context, req app.EvaluationRequest) (app.Evaluation, error)
}

type Handler struct {
	service Service
}

func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Evaluate(w http.ResponseWriter, r *http.Request) {
	var req EvaluateRequest
	if err := httpjson.Decode(r, &req); err != nil {
		httpjson.WriteDecodeError(w, err)
		return
	}
	if req.GuestID == uuid.Nil {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "guestId is required")
		return
	}
	if req.RoomID == uuid.Nil {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "roomId is required")
		return
	}
	if req.GuestCount <= 0 {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "guestCount must be positive")
		return
	}
	if req.Nights <= 0 {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "nights must be positive")
		return
	}
	result, err := h.service.Evaluate(r.Context(), app.EvaluationRequest{
		GuestID:    req.GuestID,
		RoomID:     req.RoomID,
		GuestCount: req.GuestCount,
		Nights:     req.Nights,
	})
	if err != nil {
		if errors.Is(err, app.ErrSignalUnavailable) {
			httpjson.WriteError(w, http.StatusServiceUnavailable, "guest_score_unavailable", "guest score service is unavailable")
			return
		}
		slog.ErrorContext(r.Context(), "guest score evaluation failed", "error", err)
		httpjson.WriteError(w, http.StatusServiceUnavailable, "guest_score_unavailable", "guest score service is unavailable")
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, result)
}
