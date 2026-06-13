package app

import (
	"context"
	"log/slog"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"
)

type Handler struct {
	logger *slog.Logger
}

func NewHandler(logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{logger: logger}
}

func (h *Handler) Handle(ctx context.Context, event contract.BookingCreated) error {
	h.logger.InfoContext(ctx, "notification: booking created",
		"bookingId", event.BookingID,
		"roomId", event.RoomID,
		"status", event.Status,
		"correlation_id", correlation.IDFromContext(ctx),
	)
	return nil
}
