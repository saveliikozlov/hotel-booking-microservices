package app

import (
	"context"
	"fmt"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/daterange"
	"github.com/google/uuid"
)

type ReserveRoomCommand struct {
	BookingID  uuid.UUID
	RoomID     uuid.UUID
	CheckIn    time.Time
	CheckOut   time.Time
	GuestCount int
}

type RoomReserver interface {
	ReserveRoom(context.Context, ReserveRoomCommand) error
}

type SagaHandler struct {
	store RoomReserver
}

func NewSagaHandler(store RoomReserver) *SagaHandler {
	return &SagaHandler{store: store}
}

func (h *SagaHandler) OnReserveRoom(ctx context.Context, event contract.ReserveRoom) error {
	bookingID, err := uuid.Parse(event.BookingID)
	if err != nil {
		return fmt.Errorf("parse booking ID: %w", err)
	}
	roomID, err := uuid.Parse(event.RoomID)
	if err != nil {
		return fmt.Errorf("parse room ID: %w", err)
	}
	checkIn, err := daterange.Parse(event.CheckInDate)
	if err != nil {
		return fmt.Errorf("parse check-in: %w", err)
	}
	checkOut, err := daterange.Parse(event.CheckOutDate)
	if err != nil {
		return fmt.Errorf("parse check-out: %w", err)
	}
	if !checkOut.After(checkIn) {
		return fmt.Errorf("check-out must be after check-in")
	}
	if event.GuestCount < 1 {
		return fmt.Errorf("guest count must be positive")
	}
	return h.store.ReserveRoom(ctx, ReserveRoomCommand{
		BookingID: bookingID, RoomID: roomID, CheckIn: checkIn, CheckOut: checkOut, GuestCount: event.GuestCount,
	})
}
