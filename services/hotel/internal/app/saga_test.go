package app

import (
	"context"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/google/uuid"
)

type fakeRoomReserver struct {
	command ReserveRoomCommand
}

func (f *fakeRoomReserver) ReserveRoom(_ context.Context, command ReserveRoomCommand) error {
	f.command = command
	return nil
}

func TestSagaHandlerParsesReserveRoomCommand(t *testing.T) {
	store := &fakeRoomReserver{}
	handler := NewSagaHandler(store)
	bookingID := uuid.New()
	roomID := uuid.New()

	err := handler.OnReserveRoom(context.Background(), contract.ReserveRoom{
		BookingID: bookingID.String(), RoomID: roomID.String(),
		CheckInDate: "2099-06-01", CheckOutDate: "2099-06-03", GuestCount: 2,
	})
	if err != nil {
		t.Fatalf("OnReserveRoom: %v", err)
	}
	if store.command.BookingID != bookingID || store.command.RoomID != roomID || store.command.GuestCount != 2 {
		t.Fatalf("command = %+v", store.command)
	}
	if !store.command.CheckIn.Equal(time.Date(2099, 6, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("check-in = %v", store.command.CheckIn)
	}
}

func TestSagaHandlerRejectsInvalidDateRange(t *testing.T) {
	handler := NewSagaHandler(&fakeRoomReserver{})
	err := handler.OnReserveRoom(context.Background(), contract.ReserveRoom{
		BookingID: uuid.NewString(), RoomID: uuid.NewString(),
		CheckInDate: "2099-06-03", CheckOutDate: "2099-06-01", GuestCount: 1,
	})
	if err == nil {
		t.Fatal("expected invalid date range error")
	}
}
