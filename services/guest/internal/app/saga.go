package app

import (
	"context"
	"fmt"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/google/uuid"
)

type GuestValidator interface {
	ValidateGuests(ctx context.Context, command ValidateGuestsCommand) error
}

type ValidateGuestsCommand struct {
	MessageID uuid.UUID
	BookingID uuid.UUID
	GuestIDs  []uuid.UUID
}

type SagaHandler struct {
	store GuestValidator
}

func NewSagaHandler(store GuestValidator) *SagaHandler {
	return &SagaHandler{store: store}
}

func (h *SagaHandler) OnValidateGuests(ctx context.Context, messageID uuid.UUID, event contract.ValidateGuests) error {
	bookingID, err := uuid.Parse(event.BookingID)
	if err != nil {
		return fmt.Errorf("parse booking ID: %w", err)
	}
	guestIDs := make([]uuid.UUID, len(event.GuestIDs))
	for i, value := range event.GuestIDs {
		guestIDs[i], err = uuid.Parse(value)
		if err != nil {
			return fmt.Errorf("parse guest ID %q: %w", value, err)
		}
	}
	return h.store.ValidateGuests(ctx, ValidateGuestsCommand{
		MessageID: messageID,
		BookingID: bookingID,
		GuestIDs:  guestIDs,
	})
}
