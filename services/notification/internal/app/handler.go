package app

import (
	"context"
	"log/slog"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"
)

type Handler struct {
	store  Store
	logger *slog.Logger
}

type Store interface {
	DeliverConfirmation(context.Context, contract.BookingConfirmed) error
}

func NewHandler(store Store, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{store: store, logger: logger}
}

func (h *Handler) Handle(ctx context.Context, event contract.BookingConfirmed) error {
	if err := h.store.DeliverConfirmation(ctx, event); err != nil {
		return err
	}
	h.logger.InfoContext(ctx, "notification: booking confirmed",
		"bookingId", event.BookingID,
		"roomId", event.RoomID,
		"totalPriceCents", event.TotalPriceCents,
		"correlation_id", correlation.IDFromContext(ctx),
	)
	return nil
}
