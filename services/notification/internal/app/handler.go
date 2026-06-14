package app

import (
	"context"
	"log/slog"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"
)

type Handler struct {
	publisher ReplyPublisher
	logger    *slog.Logger
}

type ReplyPublisher interface {
	PublishNotificationSent(context.Context, string) error
}

func NewHandler(publisher ReplyPublisher, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{publisher: publisher, logger: logger}
}

func (h *Handler) Handle(ctx context.Context, event contract.BookingConfirmed) error {
	h.logger.InfoContext(ctx, "notification: booking confirmed",
		"bookingId", event.BookingID,
		"roomId", event.RoomID,
		"totalPriceCents", event.TotalPriceCents,
		"correlation_id", correlation.IDFromContext(ctx),
	)
	return h.publisher.PublishNotificationSent(ctx, event.BookingID)
}
