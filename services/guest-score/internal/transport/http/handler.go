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
	Evaluate(ctx context.Context, guestID uuid.UUID) (app.Evaluation, error)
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
	result, err := h.service.Evaluate(r.Context(), req.GuestID)
	if err != nil {
		if errors.Is(err, app.ErrSignalUnavailable) {
			httpjson.WriteJSON(w, http.StatusOK, result)
			return
		}
		slog.ErrorContext(r.Context(), "guest score evaluation failed", "error", err)
		httpjson.WriteError(w, http.StatusServiceUnavailable, "guest_score_unavailable", "guest score service is unavailable")
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, result)
}
